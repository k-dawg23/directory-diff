//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestJunction(t *testing.T) {
	a, b, target := temp(t), temp(t), temp(t)
	put(t, target, "nested", "secret")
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
	for _, e := range r.Entries {
		if e.Path == "junction/nested" {
			t.Fatal("junction was traversed")
		}
	}
	if r.Status != "incomplete" || r.Summary.Skipped != 1 {
		t.Fatalf("%+v", r)
	}
}
