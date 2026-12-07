package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func temp(t *testing.T) string {
	t.Helper()
	p := t.TempDir()
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}
func put(t *testing.T, root, p, s string) {
	t.Helper()
	n := filepath.Join(root, filepath.FromSlash(p))
	if e := os.MkdirAll(filepath.Dir(n), 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(n, []byte(s), 0644); e != nil {
		t.Fatal(e)
	}
}
func TestComparison(t *testing.T) {
	a, b := temp(t), temp(t)
	put(t, a, "same", "abc")
	put(t, b, "same", "abc")
	os.Chtimes(filepath.Join(a, "same"), time.Unix(100, 0), time.Unix(100, 0))
	put(t, a, "changed", "abc")
	put(t, b, "changed", "abd")
	os.Chtimes(filepath.Join(a, "changed"), time.Unix(100, 0), time.Unix(100, 0))
	os.Chtimes(filepath.Join(b, "changed"), time.Unix(100, 0), time.Unix(100, 0))
	put(t, a, ".hidden/nested", "A")
	put(t, b, "extra", "B")
	put(t, a, "collision", "A")
	put(t, b, "collision/child", "B")
	os.Mkdir(filepath.Join(a, "empty"), 0755)
	put(t, a, "A", "1")
	put(t, b, "a", "1")
	name := "space \n雪"
	if runtime.GOOS == "windows" {
		name = "space 雪"
	}
	put(t, a, name, "x")
	r, bad := compare(a, b, false)
	if bad != "" {
		t.Fatal(bad)
	}
	if r.Status != "different" || r.Summary != (summary{OnlyInA: 3, OnlyInB: 3, Changed: 1, Identical: 1, TypeMismatches: 1}) {
		t.Fatalf("unexpected report: %+v %+v", r.Summary, r.Entries)
	}
	for _, e := range r.Entries {
		if e.Status == "identical" {
			t.Fatal("identical should be hidden")
		}
	}
	r, _ = compare(a, b, true)
	if len(r.Entries) != 9 {
		t.Fatalf("entries: %+v", r.Entries)
	}
	for i := 1; i < len(r.Entries); i++ {
		if r.Entries[i-1].Path > r.Entries[i].Path {
			t.Fatal("not sorted")
		}
	}
}
func TestCLI(t *testing.T) {
	a, b := temp(t), temp(t)
	put(t, a, "same", "x")
	put(t, b, "same", "x")
	var out, err bytes.Buffer
	if c := run([]string{"--format=json", a, b}, &out, &err); c != 0 {
		t.Fatal(c, err.String())
	}
	var r report
	if e := json.Unmarshal(out.Bytes(), &r); e != nil {
		t.Fatal(e)
	}
	if r.SchemaVersion != 1 || !r.Complete || r.Summary.Identical != 1 || r.Entries == nil || len(r.Entries) != 0 {
		t.Fatalf("%+v", r)
	}
	for _, args := range [][]string{{}, {"--format=bad", a, b}, {a, "--show-identical", b}, {"--help", a}, {"--format"}} {
		if c := run(args, &bytes.Buffer{}, &bytes.Buffer{}); c != 2 {
			t.Fatalf("args %q: %d", args, c)
		}
	}
	if run([]string{"--help"}, &bytes.Buffer{}, &bytes.Buffer{}) != 0 || run([]string{"--version"}, &bytes.Buffer{}, &bytes.Buffer{}) != 0 {
		t.Fatal("help/version")
	}
	if run([]string{a, b}, badWriter{}, &bytes.Buffer{}) != 2 {
		t.Fatal("write failure")
	}
	out.Reset()
	if c := run([]string{"--format=json", a, filepath.Join(b, "missing")}, &out, &err); c != 2 {
		t.Fatal(c)
	}
	if e := json.Unmarshal(out.Bytes(), &r); e != nil || r.Complete || r.Summary.Errors == 0 {
		t.Fatal(e, r)
	}
}

type badWriter struct{}

func (badWriter) Write([]byte) (int, error) { return 0, errors.New("injected write failure") }
func TestLinksAndMismatch(t *testing.T) {
	a, b := temp(t), temp(t)
	put(t, a, "target", "x")
	put(t, b, "link/child", "x")
	if e := os.Symlink("missing", filepath.Join(a, "link")); e != nil {
		t.Skipf("symlink unavailable: %v", e)
	}
	r, _ := compare(a, b, false)
	if r.Status != "incomplete" || r.Summary.Skipped != 1 || r.Summary.TypeMismatches != 1 {
		t.Fatalf("%+v %+v", r.Summary, r.Entries)
	}
	for _, v := range r.Entries {
		if v.Path == "link/child" {
			t.Fatal("claimed absence beneath unsupported entry")
		}
	}
	if run([]string{filepath.Join(a, "link"), b}, &bytes.Buffer{}, &bytes.Buffer{}) != 2 {
		t.Fatal("root link accepted")
	}
}
func TestNestedAndSame(t *testing.T) {
	a := temp(t)
	put(t, a, "sub/file", "x")
	r, _ := compare(a, a, false)
	if r.Status != "identical" || r.Summary.Identical != 1 {
		t.Fatal(r)
	}
	r, _ = compare(a, filepath.Join(a, "sub"), false)
	if !r.Complete || r.Status != "different" {
		t.Fatal(r)
	}
}
func TestInvalidUTF8(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows filenames are Unicode")
	}
	a, b := temp(t), temp(t)
	if err := os.WriteFile(filepath.Join(a, string([]byte{0xff})), []byte("x"), 0600); err != nil {
		t.Skipf("filesystem does not permit invalid UTF-8 names: %v", err)
	}
	var out, err bytes.Buffer
	if run([]string{"--format=json", a, b}, &out, &err) != 2 || out.Len() != 0 || !strings.Contains(err.String(), `\xff`) {
		t.Fatal(out.String(), err.String())
	}
}
func TestLarge(t *testing.T) {
	a, b := temp(t), temp(t)
	data := bytes.Repeat([]byte("abcdef01"), 1024*1024)
	put(t, a, "large", string(data))
	put(t, b, "large", string(data))
	r, _ := compare(a, b, false)
	if !r.Complete || r.Summary.Identical != 1 {
		t.Fatal(r)
	}
}

func TestObservableReplacement(t *testing.T) {
	a := temp(t)
	put(t, a, "file", "one")
	tr := scan(a, "a")
	defer tr.root.Close()
	n := tr.nodes["file"]
	if err := os.Remove(filepath.Join(a, "file")); err != nil {
		t.Fatal(err)
	}
	put(t, a, "file", "different")
	if verify(tr, "file", n) == nil {
		t.Fatal("replacement was not detected")
	}
	if _, err := hash(tr, "file", n); err == nil {
		t.Fatal("replacement was hashed")
	}
}
func TestUncertainty(t *testing.T) {
	tr := &tree{uncertain: map[string]bool{"blocked": true}}
	if !uncertain(tr, "blocked/child") || uncertain(tr, "other") {
		t.Fatal("uncertainty scope")
	}
}

func TestUnsupportedCountsAndOrdering(t *testing.T) {
	a, b := temp(t), temp(t)
	put(t, b, "x", "file")
	if err := os.Symlink("missing", filepath.Join(a, "x")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := os.Symlink("missing", filepath.Join(a, "z")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", filepath.Join(b, "z")); err != nil {
		t.Fatal(err)
	}
	r, _ := compare(a, b, false)
	if r.Status != "incomplete" || r.Summary.Skipped != 3 || r.Summary.TypeMismatches != 1 {
		t.Fatalf("%+v", r)
	}
	want := []string{"x:skipped:a", "x:type_mismatch:", "z:skipped:a", "z:skipped:b"}
	for i, e := range r.Entries {
		if i >= len(want) || e.Path+":"+e.Status+":"+e.Side != want[i] {
			t.Fatalf("order: %+v", r.Entries)
		}
	}
	if len(r.Entries) != len(want) {
		t.Fatalf("entries: %+v", r.Entries)
	}
}

func TestTextEscapingAndJSONShape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not allow newline in names")
	}
	a, b := temp(t), temp(t)
	put(t, a, "line\nbreak", "x")
	var textOut, stderr bytes.Buffer
	if code := run([]string{a, b}, &textOut, &stderr); code != 1 || !strings.Contains(textOut.String(), `"line\nbreak"`) {
		t.Fatalf("code=%d text=%q stderr=%q", code, textOut.String(), stderr.String())
	}
	var out bytes.Buffer
	if code := run([]string{"--format=json", a, b}, &out, &stderr); code != 1 {
		t.Fatal(code)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &object); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"schemaVersion", "directoryA", "directoryB", "status", "complete", "summary", "entries"} {
		if _, ok := object[key]; !ok {
			t.Fatalf("missing %s", key)
		}
	}
	if len(object) != 7 {
		t.Fatalf("unexpected keys: %s", out.String())
	}
}
func TestInvalidUTF8Root(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows paths are Unicode")
	}
	var out, err bytes.Buffer
	code := run([]string{"--format=json", string([]byte{0xff}), temp(t)}, &out, &err)
	if code != 2 || out.Len() != 0 || !strings.Contains(err.String(), `\xff`) {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), err.String())
	}
}
func TestInjectedClosedRoot(t *testing.T) {
	a := temp(t)
	put(t, a, "file", "data")
	tr := scan(a, "a")
	n := tr.nodes["file"]
	if err := tr.root.Close(); err != nil {
		t.Fatal(err)
	}
	_, err := hash(tr, "file", n)
	if err == nil || errorOp(err) != "stat" {
		t.Fatalf("expected stat error, got %v", err)
	}
}

func TestDifferentSizesAndOptionTerminator(t *testing.T) {
	base := temp(t)
	a := filepath.Join(base, "-a")
	b := filepath.Join(base, "-b")
	if err := os.Mkdir(a, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(b, 0700); err != nil {
		t.Fatal(err)
	}
	put(t, a, "file", "a")
	put(t, b, "file", "longer")
	r, _ := compare(a, b, false)
	if r.Summary.Changed != 1 || r.Status != "different" {
		t.Fatal(r)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir(base); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)
	var out, stderr bytes.Buffer
	if code := run([]string{"--", "-a", "-b"}, &out, &stderr); code != 1 {
		t.Fatalf("code %d: %s", code, stderr.String())
	}
}

func TestUsabilityValidation(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{nil, "Two directory paths are required."},
		{[]string{"one"}, "only one was supplied"},
		{[]string{"one", "two", "three"}, "Too many directory paths"},
		{[]string{"--bad\noption"}, `Unknown option "--bad\noption"`},
		{[]string{"--format"}, "requires a value"},
		{[]string{"--format=xml", "a", "b"}, `Unsupported output format "xml"`},
		{[]string{"a", "--show-identical", "b"}, "Options must precede"},
	}
	for _, tc := range cases {
		var out, errout bytes.Buffer
		if code := run(tc.args, &out, &errout); code != 2 || out.Len() != 0 || !strings.Contains(errout.String(), tc.want) {
			t.Errorf("args %q: code %d stdout %q stderr %q", tc.args, code, out.String(), errout.String())
		}
	}
}

func TestUsabilityTextPresentation(t *testing.T) {
	r := report{DirectoryA: "Old\nProject", DirectoryB: "New Project", Status: "incomplete", Complete: false,
		Summary: summary{OnlyInA: 1, OnlyInB: 1, Changed: 1, Identical: 1, TypeMismatches: 1, Skipped: 1, Errors: 1},
		Entries: []entry{{Path: "a", Status: "only_in_a", Side: "a"}, {Path: "b", Status: "only_in_b", Side: "b"}, {Path: "c", Status: "changed"}, {Path: "d", Status: "identical"}, {Path: "e", Status: "type_mismatch", TypeA: "file", TypeB: "directory"}, {Path: "f", Status: "skipped", Side: "a", EntryType: "symlink"}, {Path: "g\n", Status: "error", Side: "b", Operation: "read", Message: "failure\nunsafe"}}}
	var out bytes.Buffer
	if err := writeText(&out, r); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`Directory A: "Old\nProject"`, "Result: Comparison incomplete", `Only in A     "a"`, `Only in B     "b"`, `Changed       "c"`, `Identical     "d"`, `Type mismatch "e" (A: file, B: directory)`, `Skipped       "f" (Directory A, unsupported symlink)`, `Path: "g\n"`, `Detail: "failure\nunsafe"`, "Files only in A:       1", "Comparison incomplete. Results cannot be considered definitive."} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "side=a") {
		t.Fatal(out.String())
	}
}

func TestUsabilityRootErrors(t *testing.T) {
	root := temp(t)
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, want string }{{filepath.Join(root, "missing"), "Directory B could not be found"}, {file, "Directory B is not a directory"}} {
		var out, errout bytes.Buffer
		if code := run([]string{root, tc.path}, &out, &errout); code != 2 || !strings.Contains(out.String(), tc.want) || errout.Len() != 0 {
			t.Errorf("code %d output %q stderr %q", code, out.String(), errout.String())
		}
	}
}

func TestHelpAndMissingFormatValue(t *testing.T) {
	var out, errout bytes.Buffer
	if code := run([]string{"--help"}, &out, &errout); code != 0 || errout.Len() != 0 {
		t.Fatalf("help: code %d stderr %q", code, errout.String())
	}
	for _, want := range []string{"<directory-b> > <report-file>", "case-sensitive lexical order", "Use shell output redirection (>) to save reports to a file.", "Save reports outside both compared directories."} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help missing %q", want)
		}
	}
	out.Reset()
	errout.Reset()
	want := "Error: --format requires a value.\nSupported formats are \"text\" and \"json\".\n\nRun directory-diff --help for usage information.\n"
	if code := run([]string{"--format"}, &out, &errout); code != 2 || out.Len() != 0 || errout.String() != want {
		t.Errorf("missing format: code %d stdout %q stderr %q", code, out.String(), errout.String())
	}
}
