package model_template_go

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/JacobDoucet/forge/internal/postgres"
	"github.com/JacobDoucet/forge/types"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed postgres_read/nested_lookup.go.tmpl
var postgresNestedLookupTemplate string

type postgresNestedLookup struct {
	Method, KeyPath, KeyAccessor, KeyType string
}

func renderPostgresNestedLookups(params GenParams, model types.Object, table postgres.Table, predicate postgresPredicatePlan, resource string) ([]byte, error) {
	searchable := make(map[string]bool, len(predicate.SearchDocuments))
	for _, field := range predicate.SearchDocuments {
		searchable[field.Name] = !field.ProjectionOnly && !field.ListScalarMember && field.Encode != ""
	}
	enabled := make(map[string]bool, len(model.Indexes))
	for _, index := range model.Indexes {
		enabled[index.Name] = index.ExposesLookup()
	}
	var lookups []postgresNestedLookup
	seen := map[string]bool{"SelectById": true}
	for _, index := range table.Indexes {
		if !enabled[index.DeclaredName] || !index.Unique || len(index.Keys) != 1 || len(index.Predicates) != 0 {
			continue
		}
		key := index.Keys[0]
		if len(key.JSONPath) == 0 {
			continue
		}
		path := key.Column.String() + "." + strings.Join(key.JSONPath, ".")
		if !searchable[path] {
			continue
		}
		field, err := types.ResolveIndexField(params.Registry, model, path)
		if err != nil {
			return nil, err
		}
		method := "SelectBy" + utils.UCC(index.DeclaredName)
		if seen[method] {
			return nil, fmt.Errorf("colliding nested lookup method %s", method)
		}
		seen[method] = true
		indexField := types.IndexField{Name: path}
		lookups = append(lookups, postgresNestedLookup{
			Method: method, KeyPath: path, KeyAccessor: indexField.FormatSortParam(), KeyType: getGoModelType(field, params.Registry),
		})
	}
	if len(lookups) == 0 {
		return nil, nil
	}
	return renderPostgresTemplate("postgres_nested_lookup", postgresNestedLookupTemplate, struct {
		postgresPredicatePlan
		Resource string
		Lookups  []postgresNestedLookup
	}{postgresPredicatePlan: predicate, Resource: resource, Lookups: lookups})
}
