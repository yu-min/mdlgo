package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"unsafe"
)

func ioctlTerm(fd uintptr, req uintptr, t *syscall.Termios) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(unsafe.Pointer(t)))
	if errno != 0 {
		return errno
	}
	return nil
}
func secretPrompt(prompt string) ([]byte, error) {
	f, e := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if e != nil {
		return nil, errors.New("interactive TTY required; secrets are not accepted via arguments or environment")
	}
	defer f.Close()
	var old syscall.Termios
	if e = ioctlTerm(f.Fd(), termGet, &old); e != nil {
		return nil, e
	}
	next := old
	next.Lflag &^= syscall.ECHO | syscall.ECHONL
	if e = ioctlTerm(f.Fd(), termSet, &next); e != nil {
		return nil, e
	}
	defer func() { _ = ioctlTerm(f.Fd(), termSet, &old); fmt.Fprintln(f) }()
	sig := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGTSTP)
	defer signal.Stop(sig)
	defer close(done)
	go func() {
		select {
		case <-sig:
			_ = ioctlTerm(f.Fd(), termSet, &old)
			fmt.Fprintln(f)
			os.Exit(130)
		case <-done:
		}
	}()
	fmt.Fprint(f, prompt)
	r := bufio.NewReaderSize(f, 8194)
	b, e := r.ReadSlice('\n')
	defer clear(b)
	if e != nil {
		return nil, errors.New("secret input failed or too long")
	}
	b = b[:len(b)-1]
	if len(b) > 0 && b[len(b)-1] == '\r' {
		b = b[:len(b)-1]
	}
	v := append([]byte(nil), b...)
	return v, nil
}
func checkClaudeStopped() error { // Best effort guard; cannot lock Claude's own state writer.
	if claudeRunning() {
		return errors.New("close all Claude Code processes before changing onboarding state")
	}
	return nil
}
