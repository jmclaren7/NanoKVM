#!/bin/bash
#
# Run `go vet` and the Go tests for server/ on a build machine.
#
# Three packages link against libkvm.so, which ships only as a riscv64 binary.
# This script builds a host stand-in (scripts/ci/libkvm_stub.c) and puts it on
# the linker and loader paths so every package can be tested without a device.
#
# Usage: scripts/ci/go-test.sh [go test arguments...]   (default: ./...)

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
STUB_DIR="$(mktemp -d)"
trap 'rm -rf "$STUB_DIR"' EXIT

"${CC:-gcc}" -shared -fPIC -Wall -Wextra -Werror \
    -I "$ROOT/server/include" \
    -o "$STUB_DIR/libkvm.so" \
    "$ROOT/scripts/ci/libkvm_stub.c"

export CGO_ENABLED=1
export CGO_LDFLAGS="-L$STUB_DIR ${CGO_LDFLAGS:-}"
export LD_LIBRARY_PATH="$STUB_DIR${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"

cd "$ROOT/server"

if [ "$#" -eq 0 ]; then
    set -- ./...
fi

echo "[go vet] ./..."
go vet ./...

echo "[go test] $*"
go test "$@"
