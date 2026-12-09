#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
forge="${1:?pass the absolute path to the Forge binary}"
fixture="$(mktemp -d)"
trap 'rm -rf -- "$fixture"' EXIT

input="$root/example/testdata/postgres_event"
shared="$root/example/testdata/postgres_schema"
cp -- "$input/"{.forge.yml,go.mod,go.sum} "$fixture/"
cp -R -- "$input/spec" "$fixture/spec"
cd "$fixture"
"$forge" build --config .forge.yml </dev/null
test -s generated/api/postgres.go
GOWORK=off go list -mod=readonly -deps ./generated/... > dependencies.txt
if grep '^go\.mongodb\.org/' dependencies.txt; then
  echo "Unexpected MongoDB driver in PostgreSQL-only generated packages" >&2
  exit 1
fi
echo "PostgreSQL-only generated packages have no MongoDB driver dependency."
mkdir -p generated/internal/postgres_search_fixture
cp -- "$shared/postgres_search_fixture.go" generated/internal/postgres_search_fixture/fixture.go
cp -- "$input/"{event_client_test.go,event_sort_test.go,embedded_client_test.go} generated/api/
GOWORK=off go test -mod=readonly -count=1 -v ./...
