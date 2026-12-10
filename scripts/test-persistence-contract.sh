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
    cp -- "$input/contract_models.yml" "$dir/spec/contract_models.yml"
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
        GOWORK=off go build -mod=readonly ./generated/...
    )
done
diff -r "$fixture/postgres/frontend" "$fixture/mongo/frontend"
diff -r "$fixture/postgres/kotlin" "$fixture/mongo/kotlin"
for file in model.go projection.go; do
    cmp "$fixture/postgres/generated/work_record/$file" "$fixture/mongo/generated/work_record/$file"
done

compare_output_files() {
    local expected="$1" actual="$2" name
    diff <(cd "$expected" && find . -type f | sort) <(cd "$actual" && find . -type f | sort)
    while IFS= read -r name; do
        cmp "$expected/$name" "$actual/$name"
    done < <(cd "$expected" && find . -type f | sort)
}

# Start from the real clean PostgreSQL build, then switch both ways in place.
cp -R -- "$fixture/postgres" "$fixture/switch"
(
    cd "$fixture/switch"
    for engine in mongo postgres; do
        cp -- "$fixture/$engine/.forge.yml" .forge.yml
        "$forge" build --config .forge.yml </dev/null
        for target in generated frontend kotlin; do
            compare_output_files "$fixture/$engine/$target" "$target"
        done
        GOWORK=off go build -mod=readonly ./generated/...
        printf 'Verified in-place switch to %s against clean generation.\n' "$engine"
    done
)

for engine in postgres mongo; do
    (
        cd "$fixture/$engine"
        mkdir -p generated/internal/postgres_search_fixture
        cp -- "$root/example/testdata/postgres_schema/postgres_search_fixture.go" generated/internal/postgres_search_fixture/fixture.go
        cp -- "$input/"{mixed_fixture_test.go,contract_test.go,contract_review_test.go} generated/api/
        cp -- "$input/contract_${engine}_binding.go" generated/api/contract_binding_test.go
        GOWORK=off go test -mod=readonly -count=1 -v -run '^TestStoreEngineContract' ./generated/api
    )
done
