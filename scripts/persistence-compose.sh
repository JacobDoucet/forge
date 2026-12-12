#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
# Different worktrees must never share a default Compose project.
checksum="$(printf '%s' "$root" | cksum)"
project="${FORGE_TEST_PROJECT:-forge-persistence-${checksum%% *}}"
if [[ ! "$project" =~ ^forge-persistence-[a-z0-9][a-z0-9_-]*$ ]]; then
  echo "FORGE_TEST_PROJECT must use the forge-persistence- prefix and lowercase Compose project characters" >&2
  exit 2
fi
export FORGE_TEST_MONGO_PORT="${FORGE_TEST_MONGO_PORT:-27018}"
export FORGE_TEST_POSTGRES_PORT="${FORGE_TEST_POSTGRES_PORT:-55432}"
for port in "$FORGE_TEST_MONGO_PORT" "$FORGE_TEST_POSTGRES_PORT"; do
  if [[ ! "$port" =~ ^[1-9][0-9]{0,4}$ ]] || (( port > 65535 )); then
    echo "Fixture ports must be integers from 1 to 65535" >&2
    exit 2
  fi
done
if [[ "$FORGE_TEST_MONGO_PORT" == "$FORGE_TEST_POSTGRES_PORT" ]]; then
  echo "Fixture ports must be distinct" >&2
  exit 2
fi
# Keep interpolation and lifecycle commands bound to the same fixture project.
# Ignore implicit .env files; explicit FORGE_TEST_* variables are the contract.
exec docker compose --env-file /dev/null -p "$project" -f "$root/test/persistence/compose.yml" "$@"
