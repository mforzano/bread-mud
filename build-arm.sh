#!/bin/sh
# GO, ZIG and PYTHON may name absolute executables (Windows-native paths work).
set -eu
sdk=${1:?Supply the pinned Bread SDK checkout}
go=${GO:-go}; zig=${ZIG:-zig}; python=${PYTHON:-python3}
rev=e36973ea30e89bf7620b8ce0aa2cf7b881e1d09e
[ "$(git -C "$sdk" rev-parse HEAD)" = "$rev" ] || { printf '%s\n' 'Wrong Bread SDK revision' >&2; exit 1; }
[ -z "$(git -C "$sdk" status --porcelain --untracked-files=no)" ] || { printf '%s\n' 'Bread SDK must be clean' >&2; exit 1; }
out=dist/v0.1.7
cpu=cortex_a5-neon-d32 # NLS ARMv7 lacks NEON and the upper VFP registers
mkdir -p "$out" build/imports
"$python" -I tools/sdk.py imports "$sdk" native/ui.c build/imports/bread.S
"$zig" cc -target arm-linux-gnueabihf.2.26 -mcpu="$cpu" -nostdlib -shared \
    -Wl,-soname,libbread-app.so -o build/imports/libbread-app.so build/imports/bread.S
"$zig" cc -target arm-linux-gnueabihf.2.26 -mcpu="$cpu" -std=c11 -O2 -Wall -Wextra -Werror \
    -I"$sdk/runtime/source" -no-pie native/ui.c -o "$out"/bread-mud-ui \
    -Lbuild/imports -lbread-app -Wl,--enable-new-dtags,-rpath,/opt/lib/bread-app-runtime
"$python" -I tools/sdk.py abi "$sdk" "$out"/bread-mud-ui > "$out"/ui-abi.json
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 "$go" build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o "$out"/bread-mud .
"$go" env GOROOT > build/goroot.txt
"$python" -I tools/package.py "$out" build/goroot.txt
"$python" -I tools/verify_ipk.py "$out"/bread-mud_0.1.7-1_armv7-3.2.ipk "$out"
