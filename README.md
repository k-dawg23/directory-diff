# Directory Diff

Directory Diff compares two local directory trees by exact relative path and regular-file content. It is an offline, read-only command-line tool for ordinary, stable, trusted local trees. It uses only the Go standard library. The intended platforms are Linux AMD64, Windows AMD64 and macOS ARM64.

## Build and run

Install Go 1.27.4, clone this repository, and run:

```sh
GOTOOLCHAIN=local go build -o directory-diff .
./directory-diff --help
./directory-diff [--format text|json] [--show-identical] [--] directory-a directory-b
```

On Windows use `go build -o directory-diff.exe .` and run `./directory-diff.exe`. PowerShell users can set `$env:GOTOOLCHAIN = 'local'`. `--format=json` is also accepted. Options must precede both directory arguments. `--` permits roots beginning with a hyphen. `--help` and `--version` are standalone. Build-time version stamping uses `go build -ldflags "-X main.version=v1.0.0"`; unstamped builds report `dev`.

```text
Directory Diff
==============

Directory A: "a"
Directory B: "b"

Result: Differences found

Only in A     "notes.txt"

Summary
-------
Files only in A:       1
Files only in B:       0
Changed files:         0
Identical files:       0
Type mismatches:       0
Skipped entries:       0
Errors:                0

Comparison complete.
```

Text reports quote and escape paths for unambiguous representation. For example, a Windows path displayed as `C:\\Users\\Example\\Documents` represents `C:\Users\Example\Documents`; this does not affect comparison behavior. JSON uses standard JSON string escaping.

JSON schema version 1 returns a single object, for example:

```json
{"schemaVersion":1,"directoryA":"a","directoryB":"b","status":"different","complete":true,"summary":{"onlyInA":1,"onlyInB":0,"changed":0,"identical":0,"typeMismatches":0,"skipped":0,"errors":0},"entries":[{"path":"notes.txt","status":"only_in_a","side":"a"}]}
```

Each entry has `path` and `status`; one-sided, skipped and error entries include `side`. Mismatches include `typeA` and `typeB`, skips include `entryType`, and errors include `operation` and `message`. Identical file counts are always included; identical entries appear only with `--show-identical`. Entries are sorted by relative path using case-sensitive bytewise lexical ordering, not locale-specific alphabetical order; equal paths are ordered by status, side, operation and message using the same lexical rules. This is consistent across supported platforms for the same paths and results. Invalid UTF-8 names fail closed with a diagnostic on stderr.

Exit codes: **0** complete and identical, **1** complete with differences, **2** invalid invocation, root or output failure, or an incomplete comparison. Errors and skipped entries take precedence over differences. A JSON root failure is represented in an incomplete report; invalid arguments produce diagnostics on stderr.

## Comparison semantics

Files, including hidden files, match by exact case-sensitive path components without Unicode normalization. Different sizes differ; equal sizes are compared using streaming SHA-256, independent of timestamps. Hash equality is practical evidence, not proof of equality or authenticity. Empty directories alone do not count. A file against a directory is one mismatch; supported regular descendants of the directory are counted on its side. Matching directories are not counted. Symlinks, junctions and special entries are skipped, making the result incomplete; known type differences also count as mismatches. No absence is inferred beneath unsupported or unreadable subtrees. Same-root and nested-root comparisons are allowed.

The tool checks observed metadata and file handles for changes, but does not take a snapshot and cannot detect every race. Rooted access may follow an internal symlink replaced between inspection and open; replacement with a special file can block. Ordinary mounts and bind mounts can be traversed; some Windows reparse points may not be exposed as irregular. Do not use on adversarial or actively changing trees. Permissions, timestamps, ownership, links, ACLs and extended attributes are not compared. Inventory memory grows with the number of paths, while file content is streamed.

The tool makes no intentional writes to the compared trees and uses no network; operating-system access times may change. Root names, paths and diagnostics can be sensitive. Review reports before sharing, and redirect output to a location **outside both trees** so the report does not alter the input being compared.

## Development

Run `gofmt -l .`, `GOTOOLCHAIN=local go vet ./...`, `GOTOOLCHAIN=local go test ./...`, and on supported Linux systems `GOTOOLCHAIN=local go test -race ./...`. Tests use synthetic data. See [LICENSE](LICENSE).
