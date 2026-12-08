#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
frontend=false
case "${1:-}" in
  "") ;;
  --frontend) frontend=true ;;
  *) echo "Usage: bash scripts/setup-dev.sh [--frontend]" >&2; exit 2 ;;
esac
if (( $# > 1 )); then
  echo "Usage: bash scripts/setup-dev.sh [--frontend]" >&2
  exit 2
fi
for cmd in go git; do
  command -v "$cmd" >/dev/null || { echo "Required tool missing: $cmd" >&2; exit 1; }
done
cd "$root"
go version
go mod download
(cd example/apps/backend && go version && go mod download)
if "$frontend"; then
  command -v npm >/dev/null || { echo "npm is required for --frontend" >&2; exit 1; }
  (cd example/apps/frontend && npm ci)
fi
if ! command -v task >/dev/null; then
  echo "Task is not installed; see Taskfile.yml for equivalent commands."
fi
if ! command -v docker >/dev/null || ! docker compose version >/dev/null 2>&1; then
  echo "Docker Compose unavailable; use CI for real database tests."
fi
if ! command -v psql >/dev/null; then
  echo "PostgreSQL client (psql) unavailable; install it or use CI for host connectivity tests."
fi
echo "Go dependencies downloaded. Run applicable tests before publishing."
