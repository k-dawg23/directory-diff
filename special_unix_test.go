//go:build linux || darwin

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestFIFO(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	p := filepath.Join(a, "pipe")
	if err := syscall.Mkfifo(p, 0600); err != nil {
		t.Skipf("FIFO unavailable: %v", err)
	}
	r, _ := compare(a, b, false)
	if r.Status != "incomplete" || r.Summary.Skipped != 1 || r.Entries[0].EntryType != "special" {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Lstat(p); err != nil {
		t.Fatal(err)
	}
}
