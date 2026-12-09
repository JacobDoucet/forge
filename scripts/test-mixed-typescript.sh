#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
forge="${1:?pass the absolute path to the Forge binary}"
dependencies="$(cd "${2:?pass an installed frontend node_modules directory}" && pwd)"
fixture="$(mktemp -d)"
trap 'rm -rf -- "$fixture"' EXIT

input="$root/example/testdata/postgres_mixed"
frontend="$fixture/frontend"
mkdir -p "$frontend/src"
cp -- "$input/.forge.yml" "$fixture/.forge.yml"
cp -R -- "$input/spec" "$fixture/spec"
cat >> "$fixture/.forge.yml" <<'CONFIG'
typescript:
  outDir: frontend/src/generated
CONFIG
cd "$fixture"
"$forge" build --config .forge.yml </dev/null
test -s generated/api/postgres.go
test -s "$frontend/src/generated/api/work-record-endpoints.ts"
test -s "$frontend/src/generated/api/audit-record-endpoints.ts"
test -s "$frontend/src/generated/api/profile-record-endpoints.ts"

ln -s -- "$dependencies" "$frontend/node_modules"
cp -- "$root/example/apps/frontend/"{tsconfig.json,tsconfig.node.json,vite.config.ts} "$frontend/"
cp -- "$input/read-contract.ts" "$frontend/src/"
compiler="$dependencies/typescript/bin/tsc"
(cd "$frontend" && node "$compiler" --noEmit)
node "$compiler" --target ES2022 --module CommonJS --moduleResolution node --skipLibCheck   --rootDir "$frontend/src/generated" --outDir "$fixture/wire"   "$frontend/src/generated/api/"{work-record-endpoints.ts,directory-record-endpoints.ts,audit-record-endpoints.ts,profile-record-endpoints.ts}
cp -- "$input/read-client.test.cjs" "$fixture/wire/"
node "$fixture/wire/read-client.test.cjs" "$fixture/wire/api/"{work-record-endpoints.js,directory-record-endpoints.js,audit-record-endpoints.js,profile-record-endpoints.js}

if [[ -n "${FORGE_TEST_SCHEMA_POSTGRES_PORT:-}" && -n "${FORGE_TEST_MIXED_MONGO_URI:-}" ]]; then
  cp -- "$input/"{go.mod,go.sum} "$fixture/"
  mkdir -p generated/internal/postgres_search_fixture
  cp -- "$root/example/testdata/postgres_schema/postgres_search_fixture.go" generated/internal/postgres_search_fixture/fixture.go
  cp -- "$input/"{mixed_fixture_test.go,mixed_root_client_test.go,mixed_http_test.go} generated/api/
  GOWORK=off FORGE_TEST_MIXED_TYPESCRIPT_WIRE="$fixture/wire"     go test -mod=readonly -count=1 -v -run '^TestMixedHTTPReads$' ./generated/api
fi
