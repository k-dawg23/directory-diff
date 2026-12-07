//go:build linux || darwin

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestFIFO(t *testing.T) {
	a, b := temp(t), temp(t)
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

func TestDeniedSubtree(t *testing.T) {
	a, b := temp(t), temp(t)
	put(t, a, "denied/hidden", "a")
	put(t, b, "denied/other", "b")
	put(t, b, "independent", "b")
	denied := filepath.Join(a, "denied")
	if err := os.Chmod(denied, 0); err != nil {
		t.Skipf("cannot set permissions: %v", err)
	}
	defer os.Chmod(denied, 0700)
	f, err := os.Open(denied)
	if err == nil {
		_, err = f.ReadDir(-1)
		f.Close()
	}
	if err == nil {
		t.Skip("permission denial not enforced for current user")
	}
	r, _ := compare(a, b, false)
	if r.Complete || r.Summary.Errors == 0 {
		t.Fatalf("missing error: %+v", r)
	}
	found := false
	for _, e := range r.Entries {
		if e.Path == "denied/other" && e.Status == "only_in_b" {
			t.Fatal("claimed unverified absence")
		}
		if e.Path == "independent" && e.Status == "only_in_b" {
			found = true
		}
	}
	if !found {
		t.Fatal("independent result lost")
	}
}

func TestDeniedRoot(t *testing.T) {
	a, b := temp(t), temp(t)
	if err := os.Chmod(a, 0); err != nil {
		t.Skipf("cannot set permissions: %v", err)
	}
	defer os.Chmod(a, 0700)
	f, err := os.Open(a)
	if err == nil {
		_, err = f.ReadDir(-1)
		f.Close()
	}
	if err == nil {
		t.Skip("permission denial not enforced for current user")
	}
	r, _ := compare(a, b, false)
	if r.Complete || r.Summary.Errors == 0 {
		t.Fatalf("expected root error: %+v", r)
	}
}
