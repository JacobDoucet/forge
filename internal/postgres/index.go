package postgres

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/JacobDoucet/forge/types"
)

const maxIndexKeys = 32

type Index struct {
	Name         Identifier
	DeclaredName string
	Unique       bool
	Keys         []IndexKey
	Predicates   []indexPredicate
}

type IndexKey struct {
	Column     Identifier
	Descending bool
}

// EqualityOnKeysImpliesPredicate reports whether a non-null equality on
// every index key guarantees that the row satisfies the index predicate.
func (i Index) EqualityOnKeysImpliesPredicate() bool {
	for _, predicate := range i.Predicates {
		if predicate.Operator != opPresent || !slices.ContainsFunc(i.Keys, func(key IndexKey) bool {
			return key.Column == predicate.Column
		}) {
			return false
		}
	}
	return true
}

func planIndexes(table Identifier, columns []Column, declared []types.Index) ([]Index, error) {
	if len(declared) == 0 {
		return nil, nil
	}
	byName := make(map[string]Column, len(columns))
	for _, column := range columns {
		byName[column.Name.name] = column
	}
	names := make(map[string]string, len(declared))
	indexes := make([]Index, 0, len(declared))
	for _, spec := range declared {
		if spec.IsMongoOnly() {
			continue
		}
		name, err := parseIdentifier(spec.Name)
		if err != nil {
			return nil, fmt.Errorf("index %q: %w", spec.Name, err)
		}
		key := name.fold()
		if previous, ok := names[key]; ok {
			return nil, fmt.Errorf("index %q collides with index %q", spec.Name, previous)
		}
		if spec.Expiration || spec.IncludeNull {
			return nil, fmt.Errorf("index %q uses unsupported MongoDB expiration or null options", spec.Name)
		}
		keys, err := planIndexKeys(byName, spec.Fields)
		if err != nil {
			return nil, fmt.Errorf("index %q: %w", spec.Name, err)
		}
		predicates, err := planIndexPredicates(byName, spec)
		if err != nil {
			return nil, fmt.Errorf("index %q: %w", spec.Name, err)
		}
		names[key] = spec.Name
		indexes = append(indexes, Index{
			Name: constraintName("idx", table, name), DeclaredName: spec.Name, Unique: spec.Unique, Keys: keys, Predicates: predicates,
		})
	}
	slices.SortFunc(indexes, func(a, b Index) int { return cmp.Compare(a.DeclaredName, b.DeclaredName) })
	return indexes, nil
}

func planIndexKeys(columns map[string]Column, fields []types.IndexField) ([]IndexKey, error) {
	if len(fields) == 0 || len(fields) > maxIndexKeys {
		return nil, fmt.Errorf("PostgreSQL indexes require between 1 and %d keys", maxIndexKeys)
	}
	keys := make([]IndexKey, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	for _, field := range fields {
		column, ok := columns[field.Name]
		if !ok || column.Array || column.Kind == JSONObject || column.Kind == JSONObjectList {
			return nil, fmt.Errorf("key %q must name a top-level scalar column", field.Name)
		}
		if seen[field.Name] {
			return nil, fmt.Errorf("key %q is repeated", field.Name)
		}
		if field.Order < -1 || field.Order > 1 {
			return nil, fmt.Errorf("key %q has invalid index direction %d", field.Name, field.Order)
		}
		seen[field.Name] = true
		keys = append(keys, IndexKey{Column: column.Name, Descending: field.Order == -1})
	}
	return keys, nil
}

func renderIndex(table Identifier, index Index) string {
	keys := make([]string, 0, len(index.Keys))
	for _, key := range index.Keys {
		direction := " ASC"
		if key.Descending {
			direction = " DESC"
		}
		keys = append(keys, key.Column.SQL()+direction)
	}
	cmd, nulls := "CREATE INDEX ", ""
	if index.Unique {
		cmd, nulls = "CREATE UNIQUE INDEX ", " NULLS DISTINCT"
	}
	return cmd + index.Name.SQL() + " ON " + table.SQL() + " (" + strings.Join(keys, ", ") + ")" + nulls + renderIndexWhere(index.Predicates) + ";"
}
