#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
forge="${1:?pass the absolute path to the Forge binary}"
gradle="${2:-gradle}"
fixture="$(mktemp -d)"
trap 'rm -rf -- "$fixture"' EXIT

input="$root/example/testdata/postgres_mixed"
cp -- "$input/.forge.yml" "$fixture/.forge.yml"
cp -R -- "$input/spec" "$fixture/spec"
mkdir -p "$fixture/kotlin"
cp -R -- "$root/example/apps/kotlin/read-tests/." "$fixture/kotlin/"
cat >> "$fixture/.forge.yml" <<'CONFIG'
kotlin:
  outDir: kotlin/build/generated-kotlin
  pkgRoot: com.forge.readfixture
CONFIG
cd "$fixture"
"$forge" build --config .forge.yml </dev/null
test -s generated/api/postgres.go
test -s kotlin/build/generated-kotlin/com/forge/readfixture/api/WorkRecordApiClient.kt
test -s kotlin/build/generated-kotlin/com/forge/readfixture/api/AuditRecordApiClient.kt
test -s kotlin/build/generated-kotlin/com/forge/readfixture/api/ProfileRecordApiClient.kt
"$gradle" --no-daemon --max-workers 2 -p "$fixture/kotlin" test writeLiveReadClasspath

if [[ -n "${FORGE_TEST_SCHEMA_POSTGRES_PORT:-}" && -n "${FORGE_TEST_MIXED_MONGO_URI:-}" ]]; then
  cp -- "$input/"{go.mod,go.sum} "$fixture/"
  mkdir -p generated/internal/postgres_search_fixture
  cp -- "$root/example/testdata/postgres_schema/postgres_search_fixture.go" generated/internal/postgres_search_fixture/fixture.go
  cp -- "$input/"{mixed_fixture_test.go,mixed_root_client_test.go,mixed_http_test.go} generated/api/
  GOWORK=off FORGE_TEST_MIXED_KOTLIN_CLASSPATH="$fixture/kotlin/build/live-read-classpath.txt"     go test -mod=readonly -count=1 -v -run '^TestMixedHTTPReads$' ./generated/api
fi
