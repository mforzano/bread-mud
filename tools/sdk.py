"""Produce link-only imports and verify the real output ABI against Bread SDK."""
import json
from pathlib import Path
import re
import runpy
import sys

mode, sdk, *paths = sys.argv[1:]
sdk = Path(sdk)
if mode == 'imports':
    code, out = map(Path, paths)
    src = (sdk / 'runtime/source/app.c').read_text(encoding='utf-8-sig')
    names = sorted(set(re.findall(r'\b(bread_app_\w+)\s*\(', code.read_text())))
    for name in names:
        assert re.search(r'\b' + name + r'\s*\(', src), name
    out.write_text('.syntax unified\n.text\n' + ''.join(
        f'.global {s}\n.type {s}, %function\n{s}:\n bx lr\n.size {s}, .-{s}\n' for s in names), encoding='ascii')
    print(f'{len(names)} link-only imports matched the pinned SDK source')
elif mode == 'abi':
    binary, = map(Path, paths)
    m = runpy.run_path(str(sdk / 'build/check-target-abi.py'))
    r = m['inspect_abi'](binary.read_bytes())
    assert r['elf_type'] == 'ET_EXEC' and r['interpreter'] == '/lib/ld-linux-armhf.so.3'
    assert r['runpath'] == '/opt/lib/bread-app-runtime' and r['rpath'] is None and r['soname'] is None
    assert set(r['needed']) == {'libbread-app.so', 'libc.so.6', 'libpthread.so.0'}, r['needed']
    assert r['versions'] and all(v.startswith('GLIBC_') for v in r['versions'])
    m['check_versions'](' '.join(r['versions']))
    print(json.dumps(r, sort_keys=True, indent=2))
else:
    raise SystemExit('Unknown SDK operation')
