#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
forge="${1:?pass the absolute path to the Forge binary}"
fixture="$(mktemp -d)"
trap 'rm -rf -- "$fixture"' EXIT

input="$root/example/testdata/postgres_mixed"
cp -- "$input/"{.forge.yml,go.mod,go.sum} "$fixture/"
cp -R -- "$input/spec" "$fixture/spec"
cd "$fixture"
"$forge" build --config .forge.yml </dev/null
test -s generated/api/postgres.go
mkdir -p generated/internal/postgres_search_fixture
cp -- "$root/example/testdata/postgres_schema/postgres_search_fixture.go" generated/internal/postgres_search_fixture/fixture.go
cp -- "$input/"{mixed_fixture_test.go,mixed_root_client_test.go,mixed_http_test.go,mixed_mcp_test.go,shared_search_test.go} generated/api/
GOWORK=off go test -mod=readonly -count=1 -v ./...
