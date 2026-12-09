#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
command -v psql >/dev/null || { echo "Install the PostgreSQL client (psql) to test the host endpoint" >&2; exit 1; }
compose=(bash "$root/scripts/persistence-compose.sh")
"${compose[@]}" up -d --wait --wait-timeout 120 postgres
endpoint="$("${compose[@]}" port postgres 5432)"
if [[ ! "$endpoint" =~ ^127\.0\.0\.1:([0-9]+)$ ]]; then
  echo "Expected a loopback-only PostgreSQL fixture endpoint" >&2
  exit 1
fi
port="${BASH_REMATCH[1]}"
# Test from the host, not within the server container. Resolve the published
# fixture port from Compose; never accept an external DSN or libpq service.
unset PGSERVICE PGSERVICEFILE PGOPTIONS
export PGPASSFILE=/dev/null
conn="host=127.0.0.1 hostaddr=127.0.0.1 port=$port user=forge_test dbname=forge_test connect_timeout=5 sslmode=disable"
PGPASSWORD=forge_test psql -X -w -v ON_ERROR_STOP=1 --dbname="$conn" < "$root/test/persistence/postgres-smoke.sql"
# Verify that the host endpoint really enforces password authentication.
if PGPASSWORD=forge_test_wrong_password psql -X -w -v ON_ERROR_STOP=1 --dbname="$conn" -c 'SELECT 1' >/dev/null 2>&1; then
  echo "PostgreSQL fixture accepted an incorrect password" >&2
  exit 1
fi
# A second valid connection rules out a transient server/network failure
# being mistaken for password rejection.
PGPASSWORD=forge_test psql -X -w -v ON_ERROR_STOP=1 --dbname="$conn" -c 'SELECT 1' >/dev/null
echo "Host connectivity and password authentication verified."

echo "Testing rendered PostgreSQL schema"
cd "$root"
FORGE_TEST_SCHEMA_POSTGRES_PORT="$port" go test -count=1 ./internal/postgres
FORGE_TEST_SCHEMA_POSTGRES_PORT="$port" go test -count=1 -v -run '^TestGeneratedPostgres(SchemaBootstrap|RootClient|MixedRootClient)$' ./templates/go

forge_build="$(mktemp -d)"
trap 'rm -rf -- "$forge_build"' EXIT
go build -o "$forge_build/forge" .
FORGE_TEST_SCHEMA_POSTGRES_PORT="$port" bash "$root/scripts/test-postgres-event-cli.sh" "$forge_build/forge"

if [[ -n "${FORGE_TEST_MIXED_MONGO_URI:-}" ]]; then
  FORGE_TEST_SCHEMA_POSTGRES_PORT="$port" bash "$root/scripts/test-mixed-go-cli.sh" "$forge_build/forge"
  FORGE_TEST_SCHEMA_POSTGRES_PORT="$port" bash "$root/scripts/test-persistence-contract.sh" "$forge_build/forge"
  frontend_dependencies="$root/example/apps/frontend/node_modules"
  if [[ -f "$frontend_dependencies/typescript/bin/tsc" ]]; then
    FORGE_TEST_SCHEMA_POSTGRES_PORT="$port" bash "$root/scripts/test-mixed-typescript.sh" "$forge_build/forge" "$frontend_dependencies"
  fi
  if command -v gradle >/dev/null && command -v java >/dev/null; then
    FORGE_TEST_SCHEMA_POSTGRES_PORT="$port" bash "$root/scripts/test-mixed-kotlin.sh" "$forge_build/forge"
  fi
fi
