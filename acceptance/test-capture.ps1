param([Parameter(Mandatory=$true)][string]$Executable)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'directory-diff-native-capture.ps1')
$exe = (Resolve-Path -LiteralPath $Executable).Path
$help = Invoke-NativeCapture $exe @('--help')
if ($help.ExitCode -ne 0 -or $help.Stderr -ne '' -or $help.Stdout -notmatch 'Use shell output redirection') { throw 'Help capture failed' }
$missing = Invoke-NativeCapture $exe @('--format')
$expected = "Error: --format requires a value.`nSupported formats are `"text`" and `"json`".`n`nRun directory-diff --help for usage information.`n"
if ($missing.ExitCode -ne 2 -or $missing.Stdout -ne '' -or $missing.Stderr.Replace("`r`n", "`n") -cne $expected) { throw "Missing-format capture failed: $($missing.Stderr)" }
$base = Join-Path ([IO.Path]::GetTempPath()) ('capture space ' + [guid]::NewGuid())
try {
  $a=Join-Path $base 'a space'; $b=Join-Path $base 'b space'
  New-Item -ItemType Directory -Path $a,$b -Force | Out-Null
  [IO.File]::WriteAllText((Join-Path $a 'x'), 'x')
  $diff=Invoke-NativeCapture $exe @('--format=json', $a, $b)
  $json=$diff.Stdout | ConvertFrom-Json
  if ($diff.ExitCode -ne 1 -or $diff.Stderr -ne '' -or $json.status -ne 'different' -or $json.directoryA -cne $a -or $json.directoryB -cne $b) { throw 'Argument or stdout capture failed' }
} finally { Remove-Item -LiteralPath $base -Recurse -Force -ErrorAction SilentlyContinue }
Write-Host 'Native capture regression checks passed.'
