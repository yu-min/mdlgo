package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCIAtomicWriteDirectorySyncBoundary(t *testing.T) {
	a := isolatedCLIHome(t)
	dir := filepath.Join(a.Home, "private")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "data")
	if err := writeAtomic(path, []byte("original")); err != nil {
		t.Fatal(err)
	}
	// A searchable/writable but unreadable directory permits atomic rename.
	// Opening it for the durability fsync must fail, and the error must not
	// be silently treated as success. After rename the new bytes can exist.
	if err := os.Chmod(dir, 0300); err != nil {
		t.Fatal(err)
	}
	err := writeAtomic(path, []byte("replacement"))
	restore := os.Chmod(dir, 0700)
	if restore != nil {
		t.Fatal(restore)
	}
	if !errors.Is(err, syscall.EACCES) {
		t.Fatal("directory-open failure not propagated", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "replacement" {
		t.Fatal("post-rename durability failure semantics changed", err)
	}
	if leftovers, err := filepath.Glob(filepath.Join(dir, ".mdlgo-*")); err != nil || len(leftovers) != 0 {
		t.Fatal("temporary file leaked", leftovers, err)
	}
}

func TestCISettingsMissingWorkingDirectory(t *testing.T) {
	a := isolatedCLIHome(t)
	dir := filepath.Join(a.Home, "removed-cwd")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dir); err != nil {
		_ = os.Chdir(a.Home)
		t.Fatal(err)
	}
	err := a.checkSettings()
	restore := os.Chdir(a.Home)
	if restore != nil {
		t.Fatal(restore)
	}
	if err == nil {
		t.Fatal("missing working directory silently accepted")
	}
}
