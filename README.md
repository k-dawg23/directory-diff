# Directory Diff

[![CI](https://github.com/k-dawg23/directory-diff/actions/workflows/ci.yml/badge.svg)](https://github.com/k-dawg23/directory-diff/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/k-dawg23/directory-diff?label=release)](https://github.com/k-dawg23/directory-diff/releases)
[![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue.svg)](LICENSE)

Directory Diff is an offline, read-only command-line utility for comparing two local directory trees by relative path and regular-file content. Use it to check changes between project copies, compare a backup with its source, or review differences in release packages and website output.

- Finds files present on one side, changed files and file/directory type mismatches.
- Compares file contents independently of timestamps, including hidden files.
- Produces readable text or structured JSON reports, with optional identical-file entries.
- Runs locally without a service, network connection or administrator privileges.

## Download and quick start

The planned v1.0.0 release has **not yet been published**. Once available, download the archive for your system and `SHA256SUMS` from the [releases page](https://github.com/k-dawg23/directory-diff/releases), placing both in the same directory:

| Platform | Planned archive |
| --- | --- |
| Linux AMD64 (x86-64) | `directory-diff-v1.0.0-linux-amd64.tar.gz` |
| Windows AMD64 (x86-64) | `directory-diff-v1.0.0-windows-amd64.zip` |
| macOS ARM64 (Apple silicon) | `directory-diff-v1.0.0-darwin-arm64.tar.gz` |

Each archive is planned to contain the executable, README and MIT licence. **Go is not required** to run a pre-built executable. Verify the downloaded archive against its entry in `SHA256SUMS` before extracting. A matching checksum checks integrity against that file; it is not a signature and does not establish authenticity.

### Linux

In a terminal, change to the download directory:

```sh
sha256sum directory-diff-v1.0.0-linux-amd64.tar.gz
# Compare the printed hash with the matching entry in SHA256SUMS.
tar -xzf directory-diff-v1.0.0-linux-amd64.tar.gz
./directory-diff --help
./directory-diff /path/to/first /path/to/second
```

### macOS

In Terminal, change to the download directory:

```sh
shasum -a 256 directory-diff-v1.0.0-darwin-arm64.tar.gz
# Compare the printed hash with the matching entry in SHA256SUMS.
tar -xzf directory-diff-v1.0.0-darwin-arm64.tar.gz
./directory-diff --help
./directory-diff /path/to/first /path/to/second
```

### Windows

In PowerShell, change to the download directory:

```powershell
Get-FileHash .\directory-diff-v1.0.0-windows-amd64.zip -Algorithm SHA256
Get-Content .\SHA256SUMS
# Compare the hash with the matching archive entry.
Expand-Archive .\directory-diff-v1.0.0-windows-amd64.zip -DestinationPath .\directory-diff
cd .\directory-diff
.\directory-diff.exe --help
.\directory-diff.exe 'C:\path\to\first' 'C:\path\to\second'
```

## Usage

```text
directory-diff [--format text|json] [--show-identical] [--] directory-a directory-b
```

Options must precede both directories. `--format=json` is also accepted; text is the default. Use `--` before directories whose names begin with a hyphen. `--help` and `--version` are standalone commands. Quote paths containing spaces.

For example, on Linux or macOS (replace `./directory-diff` with `.\directory-diff.exe` and use Windows paths in PowerShell):

```sh
./directory-diff --show-identical "project copy" "backup copy"
./directory-diff "project copy" "backup copy" > /tmp/directory-report.txt
./directory-diff --format json "project copy" "backup copy" > /tmp/directory-report.json
```

In PowerShell, save reports to a location outside both trees:

```powershell
.\directory-diff.exe 'C:\Projects\Original' 'C:\Backups\Copy' > 'C:\Reports\directory-report.txt'
$LASTEXITCODE
.\directory-diff.exe --format json 'C:\Projects\Original' 'C:\Backups\Copy' > 'C:\Reports\directory-report.json'
$LASTEXITCODE
```

Create the report directory first. Windows PowerShell 5.1 writes redirected output as UTF-16LE; account for this when reading JSON in other programs. Redirection writes to the report even when differences or errors occur; check the exit code immediately after each invocation (`$?` in a POSIX shell, `$LASTEXITCODE` in PowerShell). Exit code 1 means differences were found, not an invocation failure. Keep report files outside both input trees.

Example text output:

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

## Report format

Text reports quote and escape paths for unambiguous representation. For example, a Windows path displayed as `C:\\Users\\Example\\Documents` represents `C:\Users\Example\Documents`; this does not affect comparison behavior. JSON uses standard JSON string escaping.

JSON schema version 1 returns a single object, for example:

```json
{"schemaVersion":1,"directoryA":"a","directoryB":"b","status":"different","complete":true,"summary":{"onlyInA":1,"onlyInB":0,"changed":0,"identical":0,"typeMismatches":0,"skipped":0,"errors":0},"entries":[{"path":"notes.txt","status":"only_in_a","side":"a"}]}
```

Each entry has `path` and `status`; one-sided, skipped and error entries include `side`. Mismatches include `typeA` and `typeB`, skips include `entryType`, and errors include `operation` and `message`. Identical file counts are always included; identical entries appear only with `--show-identical`. Entries are sorted by relative path using case-sensitive bytewise lexical ordering, not locale-specific alphabetical order; equal paths are ordered by status, side, operation and message using the same lexical rules. This is consistent across supported platforms for the same paths and results. Invalid UTF-8 names fail closed with a diagnostic on stderr.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Comparison complete; files are identical. |
| 1 | Comparison complete; differences found. |
| 2 | Invalid invocation, root or output failure, or incomplete comparison. |

Errors and skipped entries take precedence over differences. A JSON root failure is represented in an incomplete report; invalid arguments produce diagnostics on stderr.

## Comparison semantics

Files, including hidden files, match by exact case-sensitive path components without Unicode normalization. Different sizes differ; equal sizes are compared using streaming SHA-256, independent of timestamps. Hash equality is practical evidence, not proof of equality or authenticity. Empty directories alone do not count. A file against a directory is one mismatch; supported regular descendants of the directory are counted on its side. Matching directories are not counted. Symlinks, junctions and special entries are skipped, making the result incomplete; known type differences also count as mismatches. No absence is inferred beneath unsupported or unreadable subtrees. Same-root and nested-root comparisons are allowed.

The tool checks observed metadata and file handles for changes, but does not take a snapshot and cannot detect every race. Rooted access may follow an internal symlink replaced between inspection and open; replacement with a special file can block. Ordinary mounts and bind mounts can be traversed; some Windows reparse points may not be exposed as irregular. Do not use on adversarial or actively changing trees. Permissions, timestamps, ownership, links, ACLs and extended attributes are not compared. Inventory memory grows with the number of paths, while file content is streamed.

The tool makes no intentional writes to the compared trees and uses no network; operating-system access times may change. Root names, paths and diagnostics can be sensitive. Review reports before sharing, and redirect output to a location **outside both trees** so the report does not alter the input being compared.

## Building from source

Install Go 1.27.4 and Git, then:

```sh
git clone https://github.com/k-dawg23/directory-diff.git
cd directory-diff
GOTOOLCHAIN=local go build -o directory-diff .
./directory-diff --help
```

On Windows PowerShell, set `$env:GOTOOLCHAIN = 'local'`, build with `go build -o directory-diff.exe .`, and run `.\directory-diff.exe --help`. An unstamped build reports `dev`; to stamp a version use `go build -ldflags "-X main.version=v1.0.0"`.

## Development

The project uses only the Go standard library. Run `gofmt -l .`, `GOTOOLCHAIN=local go vet ./...`, `GOTOOLCHAIN=local go test ./...`, and on supported Linux systems `GOTOOLCHAIN=local go test -race ./...`. Tests use synthetic data.

## Attribution and licence

Directory Diff is a [One Week Builds](https://k-dawg.uk/one-week-builds/) Week 4 project, developed with the assistance of ChatGPT and Codex. It is available under the [MIT licence](LICENSE).
