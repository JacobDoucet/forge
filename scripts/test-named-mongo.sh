#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
forge="${1:?pass the absolute path to the Forge binary}"
fixture="$(mktemp -d)"
trap 'rm -rf -- "$fixture"' EXIT
cp -R "$root/example/testdata/named_mongo/." "$fixture/"
cp "$root/example/apps/backend/"{go.mod,go.sum} "$fixture/"
cd "$fixture"
"$forge" build --config .forge.yml </dev/null
go test -count=1 -timeout=2m ./...
