#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root/example"
# Match CI: use the checkout's generator without prompting to install the
# released version. Keep relative paths and the committed release pin intact.
config="$(mktemp .forge-dev.XXXXXX.yml)"
trap 'rm -f "$config"' EXIT
sed '/^forgeVersion:/d' .forge.yml > "$config"
"$root/forge" build --config "$config" </dev/null
test -s apps/backend/generated/task/model.go
test -s apps/frontend/src/generated/model/task-model.ts
test -n "$(find apps/kotlin/generated -type f -name '*.kt' -print -quit)"
