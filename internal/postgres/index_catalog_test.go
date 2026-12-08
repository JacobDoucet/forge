package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPostgresVerifyIndexCatalog(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	registry := partialIndexRegistry(t, `[{field: state, op: eq, value: active}]`)
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 1 || len(stores[0].Statements) != 2 {
		t.Fatalf("DDL = %+v, err = %v", stores, err)
	}
	tableDDL, indexDDL := stores[0].Statements[0], stores[0].Statements[1]
	name := constraintName("idx", Identifier{name: "tasks"}, Identifier{name: "active_work"})
	unique := "CREATE UNIQUE INDEX " + name.SQL() + " ON tasks "
	ordinary := "CREATE INDEX " + name.SQL() + " ON tasks "
	const predicate = " WHERE state = 'active';"
	fixtures := []struct {
		name  string
		index string
		want  string
	}{
		{name: "expected", index: indexDDL},
		{name: "matching with unmanaged index", index: indexDDL + "\nCREATE INDEX unmanaged ON tasks (id);"},
		{name: "wrong order", index: unique + "(key, account) NULLS DISTINCT" + predicate, want: "column 1 differs"},
		{name: "wrong direction", index: unique + "(account DESC, key) NULLS DISTINCT" + predicate, want: "different sort or NULL order"},
		{name: "wrong uniqueness", index: ordinary + "(account, key)" + predicate, want: "uniqueness is false"},
		{name: "wrong null handling", index: unique + "(account, key) NULLS NOT DISTINCT" + predicate, want: "NULLS NOT DISTINCT is true"},
		{name: "wrong predicate", index: unique + "(account, key) NULLS DISTINCT WHERE state = 'complete';", want: "predicate differs"},
		{name: "included column", index: unique + "(account, key) INCLUDE (priority) NULLS DISTINCT" + predicate, want: "column count is 3"},
		{name: "different collation", index: unique + `(account COLLATE pg_catalog."default", key) NULLS DISTINCT` + predicate, want: "column 1 has collation"},
		{name: "different operator class", index: unique + "(account pg_catalog.text_pattern_ops, key) NULLS DISTINCT" + predicate, want: "column 1 has operator class"},
		{name: "different method", index: ordinary + "USING hash (account)" + predicate, want: `method is "hash"`},
		{name: "same name on wrong table", index: "CREATE TABLE shadow (id text); CREATE INDEX " + name.SQL() + " ON shadow (id);", want: "is missing"},
	}
	var script strings.Builder
	script.WriteString("BEGIN;\nSET LOCAL search_path = pg_catalog;\nSET LOCAL standard_conforming_strings = on;\n")
	fmt.Fprintf(&script, "PREPARE forge_catalog(text, text) AS %s;\n", IndexCatalogSQL)
	for _, fixture := range fixtures {
		schema := newFixtureSchema(t, "catalog")
		fmt.Fprintf(&script, "CREATE SCHEMA %s;\nSET LOCAL search_path = %s, pg_catalog;\n%s\n%s\n", schema.SQL(), schema.SQL(), tableDDL, fixture.index)
		fmt.Fprintf(&script, "SET LOCAL search_path = pg_catalog;\nEXECUTE forge_catalog(%s, 'tasks');\n", quoteText(schema.name))
	}
	script.WriteString("ROLLBACK;\n")
	lines := strings.Split(runFixtureSQL(t, ctx, script.String()), "\n")
	if len(lines) != len(fixtures) {
		t.Fatalf("expected %d catalog snapshots, got %d", len(fixtures), len(lines))
	}
	var expected []CatalogIndex
	if err := json.Unmarshal([]byte(lines[0]), &expected); err != nil || len(expected) != 2 {
		t.Fatalf("invalid expected index catalog: %+v, %v", expected, err)
	}
	t.Run("empty expected catalog", func(t *testing.T) {
		if err := VerifyIndexCatalog(nil, expected); err == nil || !strings.Contains(err.Error(), "expected index catalog is empty") {
			t.Fatalf("verification error for an empty expected catalog = %v", err)
		}
	})
	for position, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			var observed []CatalogIndex
			if err := json.Unmarshal([]byte(lines[position]), &observed); err != nil {
				t.Fatal(err)
			}
			err := VerifyIndexCatalog(expected, observed)
			if fixture.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), name.name) || !strings.Contains(err.Error(), fixture.want) {
				t.Fatalf("verification error = %v, want %s", err, fixture.want)
			}
		})
	}
	t.Run("unusable index", func(t *testing.T) {
		observed := slices.Clone(expected)
		for i := range observed {
			if observed[i].Name == name.name {
				observed[i].Ready = false
			}
		}
		if err := VerifyIndexCatalog(expected, observed); err == nil || !strings.Contains(err.Error(), name.name) || !strings.Contains(err.Error(), "ready=false") {
			t.Fatalf("verification error for an unusable index = %v", err)
		}
	})
}
