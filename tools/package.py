"""Build the legacy opkg gzip-tar variant used by Leaven."""
import gzip
import io
from pathlib import Path, PurePosixPath
import sys
import tarfile

base, goenv = map(Path, sys.argv[1:])
goroot = Path(goenv.read_text().strip())
control = b'''Package: bread-mud
Version: 0.1.3-1
Architecture: armv7-3.2
Section: net
Priority: optional
Maintainer: Bread MUD
Depends: bread-app-runtime (>= 0.4-5), bread-menuext (>= 0.4-2)
Description: Braille-native Telnet and TLS client for MUD and MOO worlds with session-only command history.
'''
registration = b'''app_id=org.breadmud.Reader
name=Bread MUD
exec=/opt/bin/bread-app-run /opt/lib/bread-mud/bread-mud
menu=Bread MUD
service=bread_mud
group=Mess_AppOnlineServiceMenu
'''


def pack(entries):
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode='w', format=tarfile.GNU_FORMAT) as t:
        for name, data, perms in entries:
            item = tarfile.TarInfo('./' + name)
            item.mode = perms
            if data is None:
                item.type = tarfile.DIRTYPE
                t.addfile(item)
            else:
                item.size = len(data)
                t.addfile(item, io.BytesIO(data))
    return gzip.compress(buf.getvalue(), compresslevel=9, mtime=0)


data = [(f'opt/lib/bread-mud/{n}', (base / n).read_bytes(), 0o755) for n in ('bread-mud', 'bread-mud-ui')]
data += [('opt/etc/bread-menu/apps.d/bread-mud.conf', registration, 0o644),
         ('opt/share/licenses/bread-mud/Go.txt', (goroot / 'LICENSE').read_bytes(), 0o644)]
# Older opkg needs explicit, directory-first parents even for package-private directories.
dirs = {str(p) for n, _, _ in data for p in PurePosixPath(n).parents if p != PurePosixPath('.')}
data = [(n, None, 0o755) for n in sorted(dirs, key=lambda n: (n.count('/'), n))] + data
(base / 'bread-mud_0.1.3-1_armv7-3.2.ipk').write_bytes(pack([
    ('debian-binary', b'2.0\n', 0o644),
    ('data.tar.gz', pack(data), 0o644),
    ('control.tar.gz', pack([('control', control, 0o644)]), 0o644),
]))
