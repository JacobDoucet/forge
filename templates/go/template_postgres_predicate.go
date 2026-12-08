package model_template_go

import (
	_ "embed"
	"fmt"
	"maps"
	"slices"

	"github.com/JacobDoucet/forge/internal/postgres"
	"github.com/JacobDoucet/forge/types"
)

//go:embed postgres_predicate/compile.go.tmpl
var postgresPredicateCompilerTemplate string

//go:embed postgres_predicate/model.go.tmpl
var postgresPredicateModelTemplate string

type postgresPredicateField struct {
	Name, SQL, Type, Encode string
	Ordered                 bool
}

func renderPostgresPredicate(params GenParams, table postgres.Table, record postgresRecordPlan) ([]byte, error) {
	obj, ok := params.Registry.Get(table.Model)
	if !ok {
		return nil, fmt.Errorf("missing model in registry")
	}
	stored := make(map[string]postgresRecordField, len(record.Fields))
	for _, field := range record.Fields {
		stored[field.Name] = field
	}

	plan := struct {
		Package, Model, PkgRoot string
		Imports                 []string
		Fields                  []postgresPredicateField
	}{Package: record.Package, Model: table.Model, PkgRoot: params.PkgRoot}
	imports := make(map[string]bool)
	for _, column := range table.Columns {
		if column.Array {
			continue
		}
		name := column.Name.String()
		field := postgresPredicateField{Name: name, SQL: column.Name.SQL()}
		switch column.Kind {
		case postgres.CanonicalID:
			field.Type = "pg_catalog.text"
			field.Encode = "postgres_predicate.Operand(postgres_value.NormalizeID)"
		case postgres.Boolean:
			field.Type = "pg_catalog.bool"
			field.Encode = "mutation.EncodeScalar[bool]"
		case postgres.Text:
			field.Type = "pg_catalog.text"
			field.Encode = "postgres_predicate.Normalize(postgres_value.Text)"
		case postgres.Int32:
			field.Type = "pg_catalog.int4"
			field.Ordered = true
			field.Encode = "mutation.EncodeScalar[int32]"
		case postgres.Int64:
			field.Type = "pg_catalog.int8"
			field.Ordered = true
			field.Encode = "mutation.EncodeScalar[int64]"
			logical, found := obj.GetField(name)
			if !found {
				return nil, fmt.Errorf("missing logical field %q", name)
			}
			if logical.Type == string(types.FieldTypeInt) {
				field.Encode = "postgres_predicate.Operand(func(v int) (int64, error) { return int64(v), nil })"
			}
		case postgres.Timestamp:
			field.Type = "pg_catalog.timestamptz"
			field.Ordered = true
			field.Encode = "postgres_predicate.Normalize(postgres_value.Timestamp)"
		case postgres.TextEnum:
			field.Type = "pg_catalog.text"
			enumPackage := stored[name].EnumPackage
			if enumPackage == "" {
				return nil, fmt.Errorf("missing enum package for %q", name)
			}
			imports[params.PkgRoot+enumPackage] = true
			field.Encode = "postgres_predicate.Normalize(postgres_value.Enum(" + enumPackage + ".Validate))"
		case postgres.ReferenceID, postgres.JSONObject, postgres.JSONObjectList:
			continue
		default:
			return nil, fmt.Errorf("column %q has unrecognized PostgreSQL storage kind %d", name, column.Kind)
		}
		plan.Fields = append(plan.Fields, field)
	}
	plan.Imports = slices.Sorted(maps.Keys(imports))
	return renderPostgresTemplate("postgres_predicate_model", postgresPredicateModelTemplate, plan)
}
