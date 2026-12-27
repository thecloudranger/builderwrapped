#!/bin/sh
# Builds the browser version into site/wrap: the scan compiled to WebAssembly, and the
# Go runtime glue that matches the Go version used to build it.
set -eu
cd "$(dirname "$0")/../.."
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o site/wrap/bw.wasm ./cmd/wasm
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" site/wrap/wasm_exec.js
ls -l site/wrap/bw.wasm
