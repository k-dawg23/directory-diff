import hashlib, json, os, pathlib, platform, shutil, stat, subprocess, tempfile

def run(args, cwd=None, expected=0, env=None):
    p = subprocess.run(args, cwd=cwd, env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    print('COMMAND', args, 'EXIT', p.returncode, flush=True)
    if p.returncode != expected:
        print(p.stdout.decode(errors='replace'), p.stderr.decode(errors='replace'), flush=True)
        raise AssertionError('unexpected exit')
    return p

def digest(p):
    return hashlib.sha256(pathlib.Path(p).read_bytes()).hexdigest()

assert platform.system() == 'Darwin' and platform.machine() == 'arm64'
print('RUNNER', platform.platform(), platform.machine(), flush=True)
workspace = pathlib.Path(os.environ['GITHUB_WORKSPACE'])
source = workspace / 'source'
assert run(['git', 'rev-parse', 'HEAD'], source).stdout.decode().strip() == 'f5382eebe3e46e792d574baad38d3aeff5a9fd5e'
assert not run(['git', 'status', '--porcelain'], source).stdout
assert run(['go', 'version']).stdout.decode().startswith('go version go1.27.4 ')
root = pathlib.Path(tempfile.mkdtemp(prefix='directory-diff-rc-', dir=os.path.realpath(tempfile.gettempdir())))
pkg = root / 'package'; pkg.mkdir()
env = dict(os.environ, GOOS='darwin', GOARCH='arm64')
run(['go', 'build', '-trimpath', '-buildvcs=true', '-ldflags', '-X main.version=v1.0.0', '-o', str(pkg / 'directory-diff'), '.'], source, env=env)
for name in ('README.md', 'LICENSE'): shutil.copyfile(source / name, pkg / name)
for name, mode in (('directory-diff', 0o775), ('README.md', 0o664), ('LICENSE', 0o664)): (pkg / name).chmod(mode)
gtar = subprocess.check_output(['brew', '--prefix', 'gnu-tar'], text=True).strip() + '/bin/gtar'
gzip = subprocess.check_output(['brew', '--prefix', 'gzip'], text=True).strip() + '/bin/gzip'
run([gtar, '--version']); run([gzip, '--version'])
archive = root / 'candidate.tar.gz'
run([gtar, '--format=gnu', '--owner=kdawg:1000', '--group=kdawg:1000', '--mtime=@1796674049', '--use-compress-program=' + gzip, '-cf', str(archive), '-C', str(pkg), 'directory-diff', 'README.md', 'LICENSE'])
archive_hash = digest(archive); print('ARCHIVE SHA256', archive_hash, flush=True)
assert archive_hash == '4d14895add6eeb0ee02f011a8b5137b85c6b93c4f33b21a3c404cd4d6cea24b5', 'archive identity failed; no tests executed'
extract = root / 'extracted'; extract.mkdir()
run([gtar, '-xzf', str(archive), '-C', str(extract)])
assert sorted(x.name for x in extract.iterdir()) == ['LICENSE', 'README.md', 'directory-diff']
exe = extract / 'directory-diff'
assert exe.stat().st_mode & stat.S_IXUSR
exehash = digest(exe); print('EXECUTABLE SHA256', exehash, flush=True)
assert exehash == '371d1061b2d8c88e7c09b02be11f56b615c568d558ecbcd268cd980b13a900c3'
assert b'arm64' in run(['file', str(exe)]).stdout and b'Mach-O' in run(['file', str(exe)]).stdout
for name in ('README.md', 'LICENSE'): assert (extract / name).read_bytes() == (source / name).read_bytes()
a = root / 'a'; b = root / 'b'; a.mkdir(); b.mkdir()
(a / 'file.txt').write_text('old'); (b / 'file.txt').write_text('new')
p = run([str(exe), '--version']); assert p.stdout == b'directory-diff v1.0.0\n' and not p.stderr
print('TEST 1 PASS: version', flush=True)
p = run([str(exe), str(a), str(a)]); s = p.stdout.decode()
assert 'No differences found' in s and 'Comparison complete.' in s
for label, n in [('Files only in A:',0),('Files only in B:',0),('Changed files:',0),('Identical files:',1),('Type mismatches:',0),('Skipped entries:',0),('Errors:',0)]:
    assert any(line.startswith(label) and line[len(label):].strip() == str(n) for line in s.splitlines()), label
assert not p.stderr
print('TEST 2 PASS: identical', flush=True)
p = run([str(exe), '--format=json', str(a), str(b)], expected=1); j = json.loads(p.stdout)
assert j['schemaVersion'] == 1 and j['status'] == 'different' and j['complete'] is True
assert j['summary'] == {'onlyInA':0,'onlyInB':0,'changed':1,'identical':0,'typeMismatches':0,'skipped':0,'errors':0}
assert j['entries'] == [{'path':'file.txt','status':'changed'}] and not p.stderr
print('TEST 3 PASS: different JSON', flush=True)
p = run([str(exe), '--format'], expected=2)
assert not p.stdout and p.stderr == b'Error: --format requires a value.\nSupported formats are "text" and "json".\n\nRun directory-diff --help for usage information.\n'
print('TEST 4 PASS: missing format', flush=True)
