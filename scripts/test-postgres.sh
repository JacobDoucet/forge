#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
compose=(docker compose -p forge-persistence -f "$root/test/persistence/compose.yml")
"${compose[@]}" up -d --wait --wait-timeout 120 postgres
# Run only inside the disposable service; never accept an external DSN.
"${compose[@]}" exec -T postgres psql -X -v ON_ERROR_STOP=1 -U forge_test -d forge_test < "$root/test/persistence/postgres-smoke.sql"
