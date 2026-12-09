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
	JSONPath   []string
	jsonKind   ColumnKind
}

// SQL renders the key expression using only planned identifiers and path literals.
func (key IndexKey) SQL() string {
	if len(key.JSONPath) == 0 {
		return key.Column.SQL()
	}
	args := key.jsonPathArguments()
	if key.jsonKind == Text {
		return "(pg_catalog.jsonb_extract_path_text(" + args + ")" + binaryCollation + ")"
	}
	member := "NULLIF(pg_catalog.jsonb_extract_path(" + args + "), 'null'::pg_catalog.jsonb)"
	if key.jsonKind == Boolean {
		return "(" + member + "::pg_catalog.bool)"
	}
	cast := "pg_catalog.int8"
	if key.jsonKind == Int32 {
		cast = "pg_catalog.int4"
	}
	// Cast through JSON text so strings and fractions are rejected as integers.
	return "(" + member + "::pg_catalog.text::" + cast + ")"
}

func (key IndexKey) jsonPathArguments() string {
	args := make([]string, 1, len(key.JSONPath)+1)
	args[0] = key.Column.SQL()
	for _, part := range key.JSONPath {
		args = append(args, quoteText(part))
	}
	return strings.Join(args, ", ")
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

func planIndexes(table Identifier, columns []Column, model types.Object, registry types.Registry) ([]Index, error) {
	declared := model.Indexes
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
		keys, err := planIndexKeys(byName, spec, model, registry)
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

func planIndexKeys(columns map[string]Column, index types.Index, model types.Object, registry types.Registry) ([]IndexKey, error) {
	fields := index.Fields
	if len(fields) == 0 || len(fields) > maxIndexKeys {
		return nil, fmt.Errorf("PostgreSQL indexes require between 1 and %d keys", maxIndexKeys)
	}
	if index.HasNestedFields() && (len(fields) != 1 || index.Unique || index.Where.Kind != 0) {
		return nil, fmt.Errorf("an embedded index requires one non-unique, unconditional key")
	}
	keys := make([]IndexKey, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	for _, field := range fields {
		root, rest, nested := strings.Cut(field.Name, ".")
		column, ok := columns[root]
		var path []string
		var jsonKind ColumnKind
		if nested {
			leaf, err := types.ResolveIndexField(registry, model, field.Name)
			switch types.FieldType(leaf.Type) {
			case types.FieldTypeBool:
				jsonKind = Boolean
			case types.FieldTypeInt32:
				jsonKind = Int32
			case types.FieldTypeInt, types.FieldTypeInt64:
				jsonKind = Int64
			case types.FieldTypeString:
				jsonKind = Text
			}
			if !ok || column.Array || column.Kind != JSONObject || err != nil || jsonKind == 0 {
				return nil, fmt.Errorf("key %q must name a top-level scalar column or a supported embedded integer, boolean or string leaf", field.Name)
			}
			path = strings.Split(rest, ".")
		} else if !ok || column.Array || column.Kind == JSONObject || column.Kind == JSONObjectList {
			return nil, fmt.Errorf("key %q must name a top-level scalar column", field.Name)
		}
		if seen[field.Name] {
			return nil, fmt.Errorf("key %q is repeated", field.Name)
		}
		if field.Order < -1 || field.Order > 1 {
			return nil, fmt.Errorf("key %q has invalid index direction %d", field.Name, field.Order)
		}
		seen[field.Name] = true
		keys = append(keys, IndexKey{Column: column.Name, Descending: field.Order == -1, JSONPath: path, jsonKind: jsonKind})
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
		if len(key.JSONPath) != 0 {
			if key.Descending {
				direction += " NULLS LAST"
			} else {
				direction += " NULLS FIRST"
			}
		}
		keys = append(keys, key.SQL()+direction)
	}
	cmd, nulls := "CREATE INDEX ", ""
	if index.Unique {
		cmd, nulls = "CREATE UNIQUE INDEX ", " NULLS DISTINCT"
	}
	return cmd + index.Name.SQL() + " ON " + table.SQL() + " (" + strings.Join(keys, ", ") + ")" + nulls + renderIndexWhere(index.Predicates) + ";"
}
