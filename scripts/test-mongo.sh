#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
compose=(bash "$root/scripts/persistence-compose.sh")
"${compose[@]}" up -d --wait --wait-timeout 120 mongo
endpoint="$("${compose[@]}" port mongo 27017)"
if [[ ! "$endpoint" =~ ^127\.0\.0\.1:[0-9]+$ ]]; then
  echo "Expected a loopback-only MongoDB fixture endpoint" >&2
  exit 1
fi
export FORGE_TEST_MONGO_URI="mongodb://$endpoint"
(cd "$root/example/apps/backend" && go test -count=1 -timeout=10m ./...)
bash "$root/scripts/test-named-mongo.sh" "$root/forge"
