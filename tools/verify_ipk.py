"""Independent package allowlist: no scripts, links, other apps or runtime payload."""
import hashlib
import io
from pathlib import Path, PurePosixPath
import struct
import sys
import tarfile

archive, binaries = map(Path, sys.argv[1:])


def files(blob, expected_files, expected_dirs=()):
    expected_dirs = set(expected_dirs)
    seen = set()
    result = {}
    with tarfile.open(fileobj=io.BytesIO(blob), mode='r:gz') as t:
        for item in t:
            assert item.name.startswith('./'), item.name
            path = item.name[2:]
            assert path not in seen, path
            parent = str(PurePosixPath(path).parent)
            assert parent == '.' or parent in seen, f'legacy opkg missing preceding directory: {path}'
            seen.add(path)
            assert item.uid == item.gid == 0, path
            if item.isdir():
                assert path in expected_dirs and item.mode == 0o755, path
            else:
                assert path in expected_files and item.isfile() and item.mode == expected_files[path], path
                data = t.extractfile(item)
                assert data is not None
                result[path] = data.read()
    assert set(result) == set(expected_files) and seen == set(expected_files) | expected_dirs
    return result


blob = archive.read_bytes()
inner = files(blob, {'debian-binary': 0o644, 'data.tar.gz': 0o644, 'control.tar.gz': 0o644})
assert inner['debian-binary'] == b'2.0\n'
controls = files(inner['control.tar.gz'], {'control': 0o644})
control = dict(line.split(': ', 1) for line in controls['control'].decode().splitlines())
assert control['Package'] == 'bread-mud' and control['Version'] == '0.1.6-1'
assert control['Architecture'] == 'armv7-3.2'
assert control['Depends'] == 'bread-app-runtime (>= 0.4-5), bread-menuext (>= 0.4-2)'
paths = {'opt/lib/bread-mud/bread-mud': 0o755, 'opt/lib/bread-mud/bread-mud-ui': 0o755,
         'opt/etc/bread-menu/apps.d/bread-mud.conf': 0o644, 'opt/share/licenses/bread-mud/Go.txt': 0o644}
parents = {str(p) for f in paths for p in PurePosixPath(f).parents if p != PurePosixPath('.')}
payload = files(inner['data.tar.gz'], paths, parents)
reg = dict(line.split('=', 1) for line in payload['opt/etc/bread-menu/apps.d/bread-mud.conf'].decode().splitlines())
assert reg == dict(app_id='org.breadmud.Reader', name='Bread MUD',
                   exec='/opt/bin/bread-app-run /opt/lib/bread-mud/bread-mud',
                   menu='Bread MUD', service='bread_mud', group='Mess_AppOnlineServiceMenu')
for name in ('bread-mud', 'bread-mud-ui'):
    elf = payload['opt/lib/bread-mud/' + name]
    assert elf == (binaries / name).read_bytes(), name
    assert elf[:6] == b'\x7fELF\x01\x01' and struct.unpack_from('<H', elf, 18)[0] == 40, name
    phoff, = struct.unpack_from('<I', elf, 28)
    entsize, count = struct.unpack_from('<HH', elf, 42)
    interp = any(struct.unpack_from('<I', elf, phoff + i * entsize)[0] == 3 for i in range(count))
    assert interp == name.endswith('-ui'), name
    print(name, 'ELF32 ARM:', 'native dynamic SDK UI' if interp else 'static Go companion')
assert b'Copyright' in payload['opt/share/licenses/bread-mud/Go.txt']
print('Legacy opkg: exact file allowlist, directory order, modes, dependencies and no scripts verified')
print('Online Services registration:', reg['menu'], reg['app_id'])
for path in paths:
    print(' /' + path)
print('SHA-256:', hashlib.sha256(blob).hexdigest())
print('IPK:', archive.resolve())
