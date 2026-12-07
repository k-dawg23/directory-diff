package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

var version = "dev"

type entry struct {
	Path      string `json:"path"`
	Status    string `json:"status"`
	Side      string `json:"side,omitempty"`
	TypeA     string `json:"typeA,omitempty"`
	TypeB     string `json:"typeB,omitempty"`
	EntryType string `json:"entryType,omitempty"`
	Operation string `json:"operation,omitempty"`
	Message   string `json:"message,omitempty"`
}
type summary struct {
	OnlyInA        int `json:"onlyInA"`
	OnlyInB        int `json:"onlyInB"`
	Changed        int `json:"changed"`
	Identical      int `json:"identical"`
	TypeMismatches int `json:"typeMismatches"`
	Skipped        int `json:"skipped"`
	Errors         int `json:"errors"`
}
type report struct {
	SchemaVersion int     `json:"schemaVersion"`
	DirectoryA    string  `json:"directoryA"`
	DirectoryB    string  `json:"directoryB"`
	Status        string  `json:"status"`
	Complete      bool    `json:"complete"`
	Summary       summary `json:"summary"`
	Entries       []entry `json:"entries"`
}
type node struct {
	info os.FileInfo
	kind string
}
type tree struct {
	root      *os.Root
	nodes     map[string]node
	dirs      map[string]os.FileInfo
	uncertain map[string]bool
	entries   []entry
	invalid   string
	side      string
}

func kind(i os.FileInfo) string {
	m := i.Mode()
	switch {
	case m.IsRegular():
		return "file"
	case m.Type() == os.ModeDir:
		return "directory"
	case m&os.ModeSymlink != 0:
		return "symlink"
	default:
		return "special"
	}
}
func same(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Mode() == b.Mode() && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}
func (t *tree) failure(p, op string, err error) {
	t.uncertain[p] = true
	t.entries = append(t.entries, entry{Path: p, Status: "error", Side: t.side, Operation: op, Message: err.Error()})
}
func checkRoot(s string) error {
	a := filepath.FromSlash(s)
	if !filepath.IsAbs(a) {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		a = cwd + string(os.PathSeparator) + a
	}
	vol := filepath.VolumeName(a)
	rest := strings.TrimPrefix(a, vol)
	cur := vol + string(os.PathSeparator)
	for _, part := range strings.Split(rest, string(os.PathSeparator)) {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		i, e := os.Lstat(cur)
		if e != nil {
			return e
		}
		if i.Mode().Type() != os.ModeDir {
			return fmt.Errorf("root component %q is not an ordinary directory", cur)
		}
	}
	return nil
}
func scan(s, side string) *tree {
	t := &tree{nodes: map[string]node{}, dirs: map[string]os.FileInfo{}, uncertain: map[string]bool{}, side: side}
	if e := checkRoot(s); e != nil {
		t.failure("", "root", e)
		return t
	}
	r, e := os.OpenRoot(s)
	if e != nil {
		t.failure("", "root", e)
		return t
	}
	t.root = r
	t.walk(".", "")
	return t
}
func (t *tree) walk(name, p string) {
	before, e := t.root.Lstat(name)
	if e != nil {
		t.failure(p, "stat", e)
		return
	}
	if before.Mode().Type() != os.ModeDir {
		t.failure(p, "verify", errors.New("directory changed before enumeration"))
		return
	}
	t.dirs[p] = before
	f, e := t.root.Open(name)
	if e != nil {
		t.failure(p, "open", e)
		return
	}
	opened, e := f.Stat()
	if e != nil || !same(before, opened) {
		f.Close()
		if e == nil {
			e = errors.New("directory changed before open")
		}
		t.failure(p, "verify", e)
		return
	}
	list, e := f.ReadDir(-1)
	if e != nil {
		t.failure(p, "read_dir", e)
	}
	after, err := f.Stat()
	if err != nil || !same(opened, after) {
		if err == nil {
			err = errors.New("directory changed during enumeration")
		}
		t.failure(p, "verify", err)
	}
	if err = f.Close(); err != nil {
		t.failure(p, "close", err)
	}
	current, err := t.root.Lstat(name)
	if err != nil || !same(before, current) {
		if err == nil {
			err = errors.New("directory changed during enumeration")
		}
		t.failure(p, "verify", err)
	}
	for _, d := range list {
		n := d.Name()
		if !utf8.ValidString(n) {
			t.invalid = fmt.Sprintf("invalid UTF-8 filename at %q", filepath.Join(p, n))
			continue
		}
		child := n
		if p != "" {
			child = p + "/" + n
		}
		i, err := t.root.Lstat(filepath.FromSlash(child))
		if err != nil {
			t.failure(child, "stat", err)
			continue
		}
		k := kind(i)
		t.nodes[child] = node{i, k}
		if k == "directory" {
			t.walk(filepath.FromSlash(child), child)
		}
	}
	// Check again after visiting children so observable directory changes invalidate absence claims.
	current, err = t.root.Lstat(name)
	if err != nil || !same(before, current) {
		if err == nil {
			err = errors.New("directory changed during traversal")
		}
		t.failure(p, "verify", err)
	}
}
func uncertain(t *tree, p string) bool {
	for {
		if t.uncertain[p] {
			return true
		}
		i := strings.LastIndex(p, "/")
		if i < 0 {
			return t.uncertain[""]
		}
		p = p[:i]
	}
}

type operationError struct {
	op  string
	err error
}

func (e operationError) Error() string { return e.err.Error() }
func hash(t *tree, p string, n node) ([32]byte, error) {
	var zero [32]byte
	fail := func(op string, e error) ([32]byte, error) { return zero, operationError{op, e} }
	name := filepath.FromSlash(p)
	x, e := t.root.Lstat(name)
	if e != nil {
		return fail("stat", e)
	}
	if !same(n.info, x) || kind(x) != "file" {
		return fail("verify", errors.New("file changed before open"))
	}
	f, e := t.root.Open(name)
	if e != nil {
		return fail("open", e)
	}
	opened, e := f.Stat()
	if e != nil || !same(x, opened) || !opened.Mode().IsRegular() {
		_ = f.Close()
		if e == nil {
			e = errors.New("file changed before open")
		}
		return fail("verify", e)
	}
	h := sha256.New()
	count, e := io.CopyBuffer(h, f, make([]byte, 32*1024))
	op := "read"
	if e == nil && count != opened.Size() {
		e = errors.New("file size changed during read")
		op = "verify"
	}
	after, err := f.Stat()
	if e == nil && (err != nil || !same(opened, after)) {
		e = errors.New("file changed during read")
		op = "verify"
	}
	if err = f.Close(); e == nil && err != nil {
		e = err
		op = "close"
	}
	current, err := t.root.Lstat(name)
	if e == nil && (err != nil || !same(x, current)) {
		e = errors.New("file changed after read")
		op = "verify"
	}
	if e != nil {
		return fail(op, e)
	}
	copy(zero[:], h.Sum(nil))
	return zero, nil
}
func errorOp(err error) string {
	var op operationError
	if errors.As(err, &op) {
		return op.op
	}
	return "read"
}
func verify(t *tree, p string, n node) error {
	x, e := t.root.Lstat(filepath.FromSlash(p))
	if e != nil {
		return e
	}
	if !same(n.info, x) {
		return errors.New("entry changed during comparison")
	}
	return nil
}
func compare(a, b string, show bool) (report, string) {
	r := report{SchemaVersion: 1, DirectoryA: a, DirectoryB: b, Entries: []entry{}}
	if !utf8.ValidString(a) || !utf8.ValidString(b) {
		return r, fmt.Sprintf("invalid UTF-8 root: %q %q", a, b)
	}
	x, y := scan(a, "a"), scan(b, "b")

	if x.invalid != "" || y.invalid != "" {
		if x.root != nil {
			_ = x.root.Close()
		}
		if y.root != nil {
			_ = y.root.Close()
		}
		if x.invalid != "" {
			return r, x.invalid
		}
		return r, y.invalid
	}
	r.Entries = append(r.Entries, x.entries...)
	r.Entries = append(r.Entries, y.entries...)
	paths := map[string]bool{}
	for p := range x.nodes {
		paths[p] = true
	}
	for p := range y.nodes {
		paths[p] = true
	}
	keys := make([]string, 0, len(paths))
	for p := range paths {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	for _, p := range keys {
		u, ua := x.nodes[p]
		v, vb := y.nodes[p]
		parent := p
		if i := strings.LastIndex(p, "/"); i >= 0 {
			parent = p[:i]
		} else {
			parent = ""
		}
		if uncertain(x, parent) || uncertain(y, parent) || (x.uncertain[p] && (!ua || u.kind != "directory")) || (y.uncertain[p] && (!vb || v.kind != "directory")) {
			continue
		} // suppress claims inside unsupported counterpart subtrees
		blocked := false
		q := p
		for {
			i := strings.LastIndex(q, "/")
			if i < 0 {
				break
			}
			q = q[:i]
			if n, ok := x.nodes[q]; ok && n.kind != "directory" && n.kind != "file" {
				blocked = true
			}
			if n, ok := y.nodes[q]; ok && n.kind != "directory" && n.kind != "file" {
				blocked = true
			}
		}
		if blocked {
			continue
		}
		if ua {
			if e := verify(x, p, u); e != nil {
				r.Entries = append(r.Entries, entry{Path: p, Status: "error", Side: "a", Operation: "verify", Message: e.Error()})
				continue
			}
		}
		if vb {
			if e := verify(y, p, v); e != nil {
				r.Entries = append(r.Entries, entry{Path: p, Status: "error", Side: "b", Operation: "verify", Message: e.Error()})
				continue
			}
		}
		if ua && u.kind != "file" && u.kind != "directory" {
			r.Entries = append(r.Entries, entry{Path: p, Status: "skipped", Side: "a", EntryType: u.kind})
		}
		if vb && v.kind != "file" && v.kind != "directory" {
			r.Entries = append(r.Entries, entry{Path: p, Status: "skipped", Side: "b", EntryType: v.kind})
		}
		if ua && vb && u.kind != v.kind {
			r.Entries = append(r.Entries, entry{Path: p, Status: "type_mismatch", TypeA: u.kind, TypeB: v.kind})
			continue
		}
		if !ua && vb && v.kind == "file" {
			r.Entries = append(r.Entries, entry{Path: p, Status: "only_in_b", Side: "b"})
			continue
		}
		if !vb && ua && u.kind == "file" {
			r.Entries = append(r.Entries, entry{Path: p, Status: "only_in_a", Side: "a"})
			continue
		}
		if !ua || !vb || u.kind != "file" || v.kind != "file" {
			continue
		}
		if u.info.Size() != v.info.Size() {
			r.Entries = append(r.Entries, entry{Path: p, Status: "changed"})
			continue
		}
		h1, e1 := hash(x, p, u)
		h2, e2 := hash(y, p, v)
		if e1 != nil {
			r.Entries = append(r.Entries, entry{Path: p, Status: "error", Side: "a", Operation: errorOp(e1), Message: e1.Error()})
		}
		if e2 != nil {
			r.Entries = append(r.Entries, entry{Path: p, Status: "error", Side: "b", Operation: errorOp(e2), Message: e2.Error()})
		}
		if e1 != nil || e2 != nil {
			continue
		}
		s := "identical"
		if h1 != h2 {
			s = "changed"
		}
		r.Entries = append(r.Entries, entry{Path: p, Status: s})
	}
	// Invalidate classifications in directories observed to change during comparison.
	for _, t := range []*tree{x, y} {
		if t.root == nil {
			continue
		}
		for p, before := range t.dirs {
			name := filepath.FromSlash(p)
			if name == "" {
				name = "."
			}
			after, err := t.root.Lstat(name)
			if err != nil || !same(before, after) {
				if err == nil {
					err = errors.New("directory changed during comparison")
				}
				kept := r.Entries[:0]
				for _, v := range r.Entries {
					if v.Status == "error" || !(p == "" || v.Path == p || strings.HasPrefix(v.Path, p+"/")) {
						kept = append(kept, v)
					}
				}
				r.Entries = kept
				r.Entries = append(r.Entries, entry{Path: p, Status: "error", Side: t.side, Operation: "verify", Message: err.Error()})
			}
		}
	}
	for _, t := range []*tree{x, y} {
		if t.root != nil {
			if err := t.root.Close(); err != nil {
				r.Entries = append(r.Entries, entry{Path: "", Status: "error", Side: t.side, Operation: "close", Message: err.Error()})
			}
		}
	}
	sort.Slice(r.Entries, func(i, j int) bool {
		a, b := r.Entries[i], r.Entries[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Status != b.Status {
			return a.Status < b.Status
		}
		if a.Side != b.Side {
			return a.Side < b.Side
		}
		if a.Operation != b.Operation {
			return a.Operation < b.Operation
		}
		return a.Message < b.Message
	})
	visible := make([]entry, 0, len(r.Entries))
	for _, e := range r.Entries {
		switch e.Status {
		case "only_in_a":
			r.Summary.OnlyInA++
		case "only_in_b":
			r.Summary.OnlyInB++
		case "changed":
			r.Summary.Changed++
		case "identical":
			r.Summary.Identical++
		case "type_mismatch":
			r.Summary.TypeMismatches++
		case "skipped":
			r.Summary.Skipped++
		case "error":
			r.Summary.Errors++
		}
		if e.Status != "identical" || show {
			visible = append(visible, e)
		}
	}
	r.Entries = visible
	r.Status = "identical"
	if r.Summary.OnlyInA+r.Summary.OnlyInB+r.Summary.Changed+r.Summary.TypeMismatches > 0 {
		r.Status = "different"
	}
	if r.Summary.Skipped+r.Summary.Errors > 0 {
		r.Status = "incomplete"
	}
	r.Complete = r.Status != "incomplete"
	return r, ""
}

const help = `Usage: directory-diff [--format text|json] [--show-identical] [--] <directory-a> <directory-b>
       directory-diff --help | --version
Compares regular-file content in ordinary, stable, trusted local trees. Unsupported entries and errors make results incomplete. Mounts may be traversed; concurrent changes are not fully detectable. Reports can disclose paths. Redirect output outside both trees.
Exit codes: 0 identical, 1 different, 2 invalid, incomplete or output failure.
`

func run(args []string, out, errout io.Writer) int {
	if len(args) == 1 && args[0] == "--help" {
		if _, e := io.WriteString(out, help); e != nil {
			return 2
		}
		return 0
	}
	if len(args) == 1 && args[0] == "--version" {
		if _, e := fmt.Fprintln(out, "directory-diff "+version); e != nil {
			return 2
		}
		return 0
	}
	format := "text"
	show := false
	pos := []string{}
	end := false
	for i := 0; i < len(args); i++ {
		v := args[i]
		if !end && v == "--" {
			end = true
			continue
		}
		if !end && strings.HasPrefix(v, "-") {
			if len(pos) > 0 {
				fmt.Fprintln(errout, "options must precede directories")
				return 2
			}
			switch {
			case v == "--show-identical":
				show = true
			case v == "--format":
				i++
				if i == len(args) {
					fmt.Fprintln(errout, "--format requires text or json")
					return 2
				}
				format = args[i]
			case strings.HasPrefix(v, "--format="):
				format = strings.TrimPrefix(v, "--format=")
			default:
				fmt.Fprintf(errout, "unknown option %q\n", v)
				return 2
			}
			continue
		}
		pos = append(pos, v)
	}
	if len(pos) != 2 || (format != "text" && format != "json") {
		fmt.Fprintln(errout, "expected two directories and format text or json; see --help")
		return 2
	}
	r, bad := compare(pos[0], pos[1], show)
	if bad != "" {
		fmt.Fprintln(errout, bad)
		return 2
	}
	var e error
	if format == "json" {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		e = enc.Encode(r)
	} else {
		_, e = fmt.Fprintf(out, "Directory A: %q\nDirectory B: %q\nStatus: %s\n", r.DirectoryA, r.DirectoryB, r.Status)
		for _, v := range r.Entries {
			if e != nil {
				break
			}
			_, e = fmt.Fprintf(out, "%s %q", v.Status, v.Path)
			if e == nil && v.Side != "" {
				_, e = fmt.Fprintf(out, " side=%s", v.Side)
			}
			if e == nil && v.TypeA != "" {
				_, e = fmt.Fprintf(out, " %s/%s", v.TypeA, v.TypeB)
			}
			if e == nil && v.EntryType != "" {
				_, e = fmt.Fprintf(out, " type=%s", v.EntryType)
			}
			if e == nil && v.Operation != "" {
				_, e = fmt.Fprintf(out, " %s: %q", v.Operation, v.Message)
			}
			if e == nil {
				_, e = fmt.Fprintln(out)
			}
		}
		if e == nil {
			_, e = fmt.Fprintf(out, "Summary: only_in_a=%d only_in_b=%d changed=%d identical=%d type_mismatches=%d skipped=%d errors=%d\n", r.Summary.OnlyInA, r.Summary.OnlyInB, r.Summary.Changed, r.Summary.Identical, r.Summary.TypeMismatches, r.Summary.Skipped, r.Summary.Errors)
		}
	}
	if e != nil {
		fmt.Fprintf(errout, "output: %v\n", e)
		return 2
	}
	if !r.Complete {
		return 2
	}
	if r.Status == "different" {
		return 1
	}
	return 0
}
func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
