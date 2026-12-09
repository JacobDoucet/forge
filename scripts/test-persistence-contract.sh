#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
forge="${1:?pass the absolute path to the Forge binary}"
fixture="$(mktemp -d)"
trap 'rm -rf -- "$fixture"' EXIT
input="$root/example/testdata/postgres_mixed"

for engine in postgres mongo; do
    dir="$fixture/$engine"
    mkdir -p "$dir"
    cp -- "$input/"{.forge.yml,go.mod,go.sum} "$dir/"
    cp -R -- "$input/spec" "$dir/spec"
    if [[ "$engine" == mongo ]]; then
        sed -i 's/^    work: postgres$/    work: mongo/' "$dir/.forge.yml"
    fi
    cat >> "$dir/.forge.yml" <<'CONFIG'
typescript:
  outDir: frontend
kotlin:
  outDir: kotlin
  pkgRoot: com.forge.readfixture
CONFIG
    (
        cd "$dir"
        "$forge" build --config .forge.yml </dev/null
        mkdir -p generated/internal/postgres_search_fixture
        cp -- "$root/example/testdata/postgres_schema/postgres_search_fixture.go" generated/internal/postgres_search_fixture/fixture.go
        cp -- "$input/"{mixed_fixture_test.go,contract_test.go} generated/api/
        cp -- "$input/contract_${engine}_binding.go" generated/api/contract_binding_test.go
        GOWORK=off go build -mod=readonly ./generated/...
        GOWORK=off go test -mod=readonly -count=1 -v -run '^TestStoreEngineContract$' ./generated/api
    )
done
diff -r "$fixture/postgres/frontend" "$fixture/mongo/frontend"
diff -r "$fixture/postgres/kotlin" "$fixture/mongo/kotlin"
for file in model.go projection.go; do
    cmp "$fixture/postgres/generated/work_record/$file" "$fixture/mongo/generated/work_record/$file"
done
