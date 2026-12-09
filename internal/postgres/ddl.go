package postgres

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/JacobDoucet/forge/types"
)

type StoreDDL struct {
	Store      string
	Statements []string
}

const maxTableColumns = 1600
const binaryCollation = ` COLLATE pg_catalog."C"`
const comparableText = `pg_catalog.text` + binaryCollation

// RenderDDL creates one set of statements per resolved PostgreSQL store.
// Applying the statements requires a clean target schema.
func RenderDDL(registry types.Registry) ([]StoreDDL, error) {
	tables, err := Plan(registry)
	if err != nil {
		return nil, err
	}
	type relationKey struct{ store, name string }
	relations := make(map[relationKey]string)
	for _, table := range tables {
		relations[relationKey{table.Store, table.Name.fold()}] = table.Name.name
	}
	for _, table := range tables {
		for _, junction := range table.Junctions {
			for _, name := range []Identifier{junction.Name, junctionPrimaryKey(junction)} {
				key := relationKey{table.Store, name.fold()}
				if previous, exists := relations[key]; exists {
					return nil, fmt.Errorf("model %q: junction for %q uses name %q that collides with relation %q in store %q", table.Model, junction.Field.name, name.name, previous, table.Store)
				}
				relations[key] = name.name
			}
		}
	}

	statements := make(map[string][]string)
	for _, table := range tables {
		pk := constraintName("pk", table.Name, Identifier{name: "id"})
		key := relationKey{table.Store, pk.fold()}
		if previous, exists := relations[key]; exists {
			return nil, fmt.Errorf("model %q: primary key index %q collides with relation %q in store %q", table.Model, pk.name, previous, table.Store)
		}
		statement, err := renderTable(table, pk)
		if err != nil {
			return nil, fmt.Errorf("model %q: %w", table.Model, err)
		}
		relations[key] = pk.name
		statements[table.Store] = append(statements[table.Store], statement)
		for _, index := range table.Indexes {
			key := relationKey{table.Store, index.Name.fold()}
			if previous, exists := relations[key]; exists {
				return nil, fmt.Errorf("model %q: index %q collides with relation %q in store %q", table.Model, index.DeclaredName, previous, table.Store)
			}
			relations[key] = index.Name.name
			statements[table.Store] = append(statements[table.Store], renderIndex(table.Name, index))
		}
	}
	// All tables must exist before adding references, including cyclic pairs.
	for _, table := range tables {
		for _, junction := range table.Junctions {
			statements[table.Store] = append(statements[table.Store], renderJunction(table.Name, junction))
		}
		for _, column := range table.Columns {
			if column.Kind == ReferenceID {
				statements[table.Store] = append(statements[table.Store], renderForeignKey(table.Name, column))
			}
		}
	}
	var stores []StoreDDL
	for _, store := range slices.Sorted(maps.Keys(statements)) {
		stores = append(stores, StoreDDL{Store: store, Statements: statements[store]})
	}
	return stores, nil
}

func renderTable(table Table, pk Identifier) (string, error) {
	columnCount := len(table.Columns)
	for _, junction := range table.Junctions {
		if junction.Presence.name != "" {
			columnCount++
		}
	}
	if columnCount > maxTableColumns {
		return "", fmt.Errorf("PostgreSQL table has %d columns, exceeding the %d-column limit", columnCount, maxTableColumns)
	}
	columns := make([]string, 0, columnCount)
	constraints := []string{"CONSTRAINT " + pk.SQL() + ` PRIMARY KEY ("id")`}
	names := map[Identifier]bool{pk: true}
	for _, column := range table.Columns {
		sqlType, check, err := columnSQL(column)
		if err != nil {
			return "", fmt.Errorf("field %q: %w", column.Name.name, err)
		}
		definition := column.Name.SQL() + " " + sqlType
		if column.Required {
			definition += " NOT NULL"
		}
		columns = append(columns, definition)
		if check != "" {
			name := constraintName("ck", table.Name, column.Name)
			if names[name] {
				return "", fmt.Errorf("field %q: generated check constraint name %q collides", column.Name.name, name.name)
			}
			names[name] = true
			constraints = append(constraints, "CONSTRAINT "+name.SQL()+" CHECK ("+check+")")
		}
	}
	checkedPaths := make(map[string]bool)
	for _, index := range table.Indexes {
		for _, key := range index.Keys {
			if key.jsonKind != Text {
				continue
			}
			path := key.Column.name + "." + strings.Join(key.JSONPath, ".")
			if checkedPaths[path] {
				continue
			}
			checkedPaths[path] = true
			name := constraintName("ck", table.Name, Identifier{name: path})
			if names[name] {
				return "", fmt.Errorf("field %q: generated check constraint name %q collides", path, name.name)
			}
			names[name] = true
			// Text extraction also accepts other JSON types. Require strings
			// while preserving explicit JSON null and missing paths.
			check := "pg_catalog.jsonb_typeof(pg_catalog.jsonb_extract_path(" + key.jsonPathArguments() +
				")) OPERATOR(pg_catalog.=) ANY (ARRAY['string', 'null']::pg_catalog.text[])"
			constraints = append(constraints, "CONSTRAINT "+name.SQL()+" CHECK ("+check+")")
		}
	}
	for _, junction := range table.Junctions {
		if junction.Presence.name != "" {
			columns = append(columns, junction.Presence.SQL()+" pg_catalog.bool NOT NULL DEFAULT false")
		}
	}
	return "CREATE TABLE " + table.Name.SQL() + " (\n    " + strings.Join(append(columns, constraints...), ",\n    ") + "\n);", nil
}

func columnSQL(column Column) (sqlType, check string, err error) {
	name := column.Name.SQL()
	var suffix, shape string
	if column.Array {
		if !column.Kind.supportsArray() {
			return "", "", fmt.Errorf("unsupported array element kind %d", column.Kind)
		}
		suffix = "[]"
		// array_position handles one-dimensional arrays only. CASE guards the
		// call from malformed dimensions and preserves SQL NULL and empty arrays.
		shape = fmt.Sprintf(`CASE
        WHEN %[1]s IS NULL OR pg_catalog.cardinality(%[1]s) OPERATOR(pg_catalog.=) 0 THEN true
        WHEN pg_catalog.array_ndims(%[1]s) OPERATOR(pg_catalog.=) 1 AND pg_catalog.array_lower(%[1]s, 1) OPERATOR(pg_catalog.=) 1
            THEN pg_catalog.array_position(%[1]s, NULL) IS NULL
        ELSE false
    END`, name)
	}
	switch column.Kind {
	case CanonicalID, ReferenceID:
		return comparableText, name + ` OPERATOR(pg_catalog.~) '^[0-9a-f]{24}$'`, nil
	case Boolean:
		return "pg_catalog.bool" + suffix, shape, nil
	case Text:
		return "pg_catalog.text" + suffix + binaryCollation, shape, nil
	case Int32:
		return "pg_catalog.int4" + suffix, shape, nil
	case Int64:
		return "pg_catalog.int8" + suffix, shape, nil
	case Timestamp:
		return "pg_catalog.timestamptz", fmt.Sprintf("pg_catalog.isfinite(%s) AND pg_catalog.date_trunc('milliseconds', %s) OPERATOR(pg_catalog.=) %s", name, name, name), nil
	case TextEnum:
		if len(column.EnumValues) == 0 {
			return "", "", fmt.Errorf("missing enum values")
		}
		values := make([]string, 0, len(column.EnumValues))
		for _, value := range column.EnumValues {
			values = append(values, quoteText(value))
		}
		return comparableText, name + " OPERATOR(pg_catalog.=) ANY (ARRAY[" + strings.Join(values, ", ") + "]::pg_catalog.text[])", nil
	case JSONObject:
		return "pg_catalog.jsonb", "pg_catalog.jsonb_typeof(" + name + ") OPERATOR(pg_catalog.=) 'object'", nil
	case JSONObjectList:
		return "pg_catalog.jsonb", fmt.Sprintf(`CASE
        WHEN %[1]s IS NULL THEN true
        WHEN pg_catalog.jsonb_typeof(%[1]s) OPERATOR(pg_catalog.=) 'array'
            THEN NOT pg_catalog.jsonb_path_exists(%[1]s, 'strict $[*] ? (@.type() != "object")')
        ELSE false
    END`, name), nil
	default:
		return "", "", fmt.Errorf("unsupported schema column kind %d", column.Kind)
	}
}

func quoteText(value string) string {
	return "E'" + strings.NewReplacer(`\`, `\\`, `'`, `''`).Replace(value) + "'"
}

func constraintName(kind string, table, column Identifier) Identifier {
	hash := sha256.Sum256([]byte(table.name + "\x00" + column.name))
	return Identifier{name: fmt.Sprintf("forge_%s_%x", kind, hash[:16])}
}
