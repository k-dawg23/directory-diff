//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestJunction(t *testing.T) {
	a, b, target := t.TempDir(), t.TempDir(), t.TempDir()
	p := filepath.Join(a, "junction")
	out, err := exec.Command("cmd", "/c", "mklink", "/J", p, target).CombinedOutput()
	if err != nil {
		t.Skipf("junction unavailable: %v: %s", err, out)
	}
	i, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	if kind(i) == "directory" || kind(i) == "file" {
		t.Fatalf("junction treated as supported: %v", i.Mode())
	}
	r, _ := compare(a, b, false)
	if r.Status != "incomplete" || r.Summary.Skipped != 1 {
		t.Fatalf("%+v", r)
	}
}
