//go:build linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// Test-only, per-thread fault injection. The locked thread is retired when the
// goroutine exits; never unlock it or use TSYNC. No production hook or global
// syscall replacement is introduced. EIO is a real kernel-returned errno.
func withInjectedIOFailure(t *testing.T, call uintptr, operation func() error) error {
	t.Helper()
	type result struct {
		setup error
		op    error
	}
	ch := make(chan result, 1)
	go func() {
		runtime.LockOSThread()
		// Intentionally do not UnlockOSThread: Go terminates this OS thread
		// when the goroutine exits, so the restrictive filter cannot escape.
		const (
			prSetNoNewPrivs   = 38
			prSetSeccomp      = 22
			seccompModeFilter = 2
			retErrno          = 0x00050000
			retAllow          = 0x7fff0000
		)
		filters := []syscall.SockFilter{
			{Code: 0x20, K: 0}, // load seccomp_data.nr
			{Code: 0x15, Jf: 1, K: uint32(call)},
			{Code: 0x06, K: retErrno | uint32(syscall.EIO)},
			{Code: 0x06, K: retAllow},
		}
		prog := syscall.SockFprog{Len: uint16(len(filters)), Filter: &filters[0]}
		if _, _, e := syscall.Syscall6(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0, 0, 0, 0); e != 0 {
			ch <- result{setup: e}
			return
		}
		_, _, e := syscall.Syscall6(syscall.SYS_PRCTL, prSetSeccomp, seccompModeFilter, uintptr(unsafe.Pointer(&prog)), 0, 0, 0)
		runtime.KeepAlive(filters)
		runtime.KeepAlive(prog)
		if e != 0 {
			ch <- result{setup: e}
			return
		}
		ch <- result{op: operation()}
	}()
	r := <-ch
	if r.setup != nil {
		t.Fatal("required CI fault injection unavailable", r.setup)
	}
	return r.op
}

func TestCIAtomicWriteInjectedIOFailures(t *testing.T) {
	a := isolatedCLIHome(t)
	path := filepath.Join(a.Home, "original")
	for _, tc := range []struct {
		name string
		call uintptr
	}{
		{"chmod", syscall.SYS_FCHMOD},
		{"write", syscall.SYS_WRITE},
		{"fsync", syscall.SYS_FSYNC},
		{"rename", syscall.SYS_RENAMEAT},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := writeAtomic(path, []byte("original")); err != nil {
				t.Fatal(err)
			}
			err := withInjectedIOFailure(t, tc.call, func() error {
				return writeAtomic(path, []byte("replacement"))
			})
			if !errors.Is(err, syscall.EIO) {
				t.Fatal("expected injected I/O failure", err)
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != "original" {
				t.Fatal("pre-rename failure changed existing data", err)
			}
			if leftovers, err := filepath.Glob(filepath.Join(a.Home, ".mdlgo-*")); err != nil || len(leftovers) != 0 {
				t.Fatal("temporary file leaked", leftovers, err)
			}
		})
	}
	if err := writeAtomic(path, []byte("normal after fault tests")); err != nil {
		t.Fatal("fault filter escaped its thread", err)
	}
}

func TestCISafeClaudeSymlinkResolutionFailure(t *testing.T) {
	a := isolatedCLIHome(t)
	bin := filepath.Join(a.Home, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(bin, "synthetic")
	if err := os.WriteFile(executable, []byte("#!/bin/sh\nexit 99\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(executable, filepath.Join(bin, "claude")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if got, err := safeClaude(); err != nil || got != executable {
		t.Fatal("valid symlink fixture rejected", got, err)
	}
	err := withInjectedIOFailure(t, syscall.SYS_READLINKAT, func() error {
		_, err := safeClaude()
		return err
	})
	if !errors.Is(err, syscall.EIO) {
		t.Fatal("symlink resolution failure not propagated", err)
	}
	if got, err := safeClaude(); err != nil || got != executable {
		t.Fatal("fault filter escaped its thread", got, err)
	}
}
