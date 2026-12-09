package postgres

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/JacobDoucet/forge/types"
)

const maxIdentifierBytes = 63

// Identifier is a validated PostgreSQL table or column name.
type Identifier struct {
	name string
}

// String returns the original spelling for matching schema metadata to fields.
func (id Identifier) String() string { return id.name }

func parseIdentifier(name string) (Identifier, error) {
	if strings.TrimSpace(name) == "" || !utf8.ValidString(name) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return Identifier{}, fmt.Errorf("invalid PostgreSQL identifier %q", name)
	}
	if len(name) > maxIdentifierBytes {
		return Identifier{}, fmt.Errorf("PostgreSQL identifier %q exceeds %d bytes", name, maxIdentifierBytes)
	}
	return Identifier{name: name}, nil
}

// SQL quotes the identifier while preserving the declared spelling.
func (id Identifier) SQL() string {
	return `"` + strings.ReplaceAll(id.name, `"`, `""`) + `"`
}

func (id Identifier) fold() string {
	return strings.Map(func(r rune) rune {
		lowest := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			lowest = min(lowest, next)
		}
		return lowest
	}, id.name)
}

type ColumnKind uint8

const (
	CanonicalID ColumnKind = iota + 1
	Boolean
	Text
	Int32
	Int64
	Timestamp
	TextEnum
	JSONObject
	JSONObjectList
	ReferenceID
)

type Column struct {
	Name       Identifier
	Kind       ColumnKind
	Array      bool
	Required   bool
	EnumValues []string
	References Identifier
}

type Table struct {
	Model     string
	Store     string
	Name      Identifier
	Columns   []Column
	Indexes   []Index
	Junctions []Junction
}

// Plan builds the schema from a registry with resolved collection
// bindings. It rejects storage shapes that the planner cannot represent yet.
func Plan(registry types.Registry) ([]Table, error) {
	type tableKey struct{ store, foldedName string }
	names := make(map[tableKey]string)
	embedded := make(map[string]bool)
	var tables []Table
	for _, obj := range registry.ListObjects() {
		if !obj.HasCollectionType(types.CollectionTypePostgres) {
			continue
		}
		collection, err := validatedCollection(registry, obj)
		if err != nil {
			return nil, fmt.Errorf("model %q: %w", obj.Name, err)
		}
		name, err := parseIdentifier(collection.Name)
		if err != nil {
			return nil, fmt.Errorf("model %q: %w", obj.Name, err)
		}
		key := tableKey{store: collection.Store, foldedName: name.fold()}
		if previous, ok := names[key]; ok {
			return nil, fmt.Errorf("PostgreSQL table %q for model %q collides with model %q in store %q", name.name, obj.Name, previous, collection.Store)
		}
		columns, junctions, err := planTableStorage(registry, collection.Store, name, obj.Fields, embedded)
		if err != nil {
			return nil, fmt.Errorf("model %q: %w", obj.Name, err)
		}
		indexes, err := planIndexes(name, columns, obj, registry)
		if err != nil {
			return nil, fmt.Errorf("model %q: %w", obj.Name, err)
		}
		names[key] = obj.Name
		tables = append(tables, Table{Model: obj.Name, Store: collection.Store, Name: name, Columns: columns, Indexes: indexes, Junctions: junctions})
	}
	return tables, nil
}

func validatedCollection(registry types.Registry, obj types.Object) (types.Collection, error) {
	if len(obj.Collection) != 1 || obj.Collection[0].Store == "" || types.CollectionType(obj.Collection[0].Type) != types.CollectionTypePostgres {
		return types.Collection{}, fmt.Errorf("requires one named PostgreSQL collection")
	}
	collection := obj.Collection[0]
	if err := collection.Validate(registry); err != nil {
		return types.Collection{}, err
	}
	return collection, nil
}

// planTableStorage receives declared fields without generated reverse references.
func planTableStorage(registry types.Registry, store string, table Identifier, fields []types.Field, embedded map[string]bool) ([]Column, []Junction, error) {
	columns := make([]Column, 0, len(fields)+1)
	var junctions []Junction
	columns = append(columns, Column{Name: Identifier{name: "id"}, Kind: CanonicalID, Required: true})
	// The primary key and PostgreSQL system columns are reserved in every table.
	seen := make(map[string]string)
	for _, reserved := range []string{"id", "tableoid", "xmin", "cmin", "xmax", "cmax", "ctid"} {
		seen[(Identifier{name: reserved}).fold()] = reserved
	}
	for _, field := range fields {
		name, err := parseIdentifier(field.Name)
		if err != nil {
			return nil, nil, fmt.Errorf("field %q: %w", field.Name, err)
		}
		key := name.fold()
		if previous, ok := seen[key]; ok {
			return nil, nil, fmt.Errorf("field %q collides with PostgreSQL column %q", field.Name, previous)
		}
		seen[key] = name.name
		if target, isJunction := junctionTarget(field); isJunction {
			junction, err := planJunction(registry, store, table, name, target, field.Required)
			if err != nil {
				return nil, nil, fmt.Errorf("field %q: %w", field.Name, err)
			}
			if junction.Presence.name != "" {
				presence := junction.Presence.fold()
				if previous, ok := seen[presence]; ok {
					return nil, nil, fmt.Errorf("field %q: junction presence column %q collides with column %q", field.Name, junction.Presence.name, previous)
				}
				seen[presence] = junction.Presence.name
			}
			junctions = append(junctions, junction)
			continue
		}
		column, err := planColumn(registry, store, name, field, embedded)
		if err != nil {
			return nil, nil, fmt.Errorf("field %q: %w", field.Name, err)
		}
		columns = append(columns, column)
	}
	return columns, junctions, nil
}

func planColumn(registry types.Registry, store string, name Identifier, field types.Field, embedded map[string]bool) (Column, error) {
	column := Column{Name: name, Required: field.Required}
	if target, isRef := field.ParseRef(); isRef {
		if !field.IsRef() {
			return Column{}, fmt.Errorf("unsupported PostgreSQL storage type %q", field.Type)
		}
		relation, err := referenceTable(registry, store, target)
		if err != nil {
			return Column{}, err
		}
		column.Kind, column.References = ReferenceID, relation
		return column, nil
	}
	if value, isMap := field.ParseKeyVal(); isMap {
		if err := validateJSONValue(registry, value, embedded); err != nil {
			return Column{}, fmt.Errorf("map value: %w", err)
		}
		column.Kind = JSONObject
		return column, nil
	}
	fieldType, isList := field.ParseList()
	if !isList {
		fieldType = field.Type
	}
	if kind := primitiveKind(fieldType); kind != 0 {
		if isList && !kind.supportsArray() {
			return Column{}, fmt.Errorf("unsupported PostgreSQL storage type %q", field.Type)
		}
		column.Kind = kind
		column.Array = isList
		return column, nil
	}
	if obj, ok := registry.Get(fieldType); ok {
		if err := validateEmbeddedObject(registry, obj, embedded); err != nil {
			return Column{}, err
		}
		column.Kind = JSONObject
		if isList {
			column.Kind = JSONObjectList
		}
		return column, nil
	}
	if isList {
		return Column{}, fmt.Errorf("unsupported PostgreSQL storage type %q", field.Type)
	}
	enum, err := resolveTextEnum(registry, fieldType)
	if err != nil {
		return Column{}, err
	}
	column.Kind = TextEnum
	column.EnumValues = slices.Clone(enum.Values)
	return column, nil
}

func resolveTextEnum(registry types.Registry, fieldType string) (types.Enum, error) {
	enum, ok := registry.GetEnum(fieldType)
	if !ok || enum.Type != types.FieldTypeString {
		return types.Enum{}, fmt.Errorf("unsupported PostgreSQL storage type %q", fieldType)
	}
	if err := enum.Validate(); err != nil {
		return types.Enum{}, fmt.Errorf("enum %q: %w", enum.Name, err)
	}
	seen := make(map[string]bool, len(enum.Values))
	for _, value := range enum.Values {
		if !utf8.ValidString(value) || strings.ContainsRune(value, '\x00') || seen[value] {
			return types.Enum{}, fmt.Errorf("enum %q has an invalid or repeated PostgreSQL value %q", enum.Name, value)
		}
		seen[value] = true
	}
	return enum, nil
}

func primitiveKind(fieldType string) ColumnKind {
	switch types.FieldType(fieldType) {
	case types.FieldTypeBool:
		return Boolean
	case types.FieldTypeString:
		return Text
	case types.FieldTypeInt32:
		return Int32
	case types.FieldTypeInt, types.FieldTypeInt64:
		return Int64
	case types.FieldTypeTimestamp:
		return Timestamp
	default:
		return 0
	}
}

func (kind ColumnKind) supportsArray() bool {
	return kind == Boolean || kind == Text || kind == Int32 || kind == Int64
}
