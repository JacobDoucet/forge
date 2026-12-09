package model_template_go

import (
	_ "embed"
	"fmt"

	"github.com/JacobDoucet/forge/internal/postgres"
	"github.com/JacobDoucet/forge/types"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed postgres_create/batch.go.tmpl
var postgresBatchCreateTemplate string

//go:embed postgres_create/create.go.tmpl
var postgresCreateTemplate string

type postgresCreateField struct {
	GoName, LogicalName   string
	Array, Int, Timestamp bool
}

type postgresCreatePlan struct {
	Package, Model, PkgRoot string
	Fields                  []postgresCreateField
	ScopeFields             []string
	HasArrays, HasRequired  bool
}

func renderPostgresCreate(params GenParams, table postgres.Table, record postgresRecordPlan) ([]byte, error) {
	if !record.SupportsInsert || record.HasMaps || record.HasDocuments {
		return nil, nil
	}
	obj, ok := params.Registry.Get(table.Model)
	if !ok {
		return nil, fmt.Errorf("missing model in registry")
	}
	if record.HasArrays && len(obj.ListRefFields()) != 0 {
		return nil, nil
	}
	// The shared read predicate combines role scopes by field. Evaluate only
	// single-field scopes until combinations can be checked role by role.
	if len(obj.Abac) > 1 {
		return nil, nil
	}
	plan := postgresCreatePlan{
		Package: record.Package + "_api", Model: record.Package, PkgRoot: params.PkgRoot, HasArrays: record.HasArrays,
	}
	for _, rule := range obj.Abac {
		field, found := obj.GetField(rule.Field)
		if !found || rule.Field == "id" || field.Type != string(types.FieldTypeString) {
			return nil, nil
		}
		plan.ScopeFields = append(plan.ScopeFields, utils.UCC(field.Name))
	}
	for _, stored := range record.Fields {
		field, found := obj.GetField(stored.Name)
		if !found {
			return nil, fmt.Errorf("missing logical field %q", stored.Name)
		}
		valueType := field.Type
		if stored.Array {
			valueType, _ = field.ParseList()
		}
		plan.Fields = append(plan.Fields, postgresCreateField{
			GoName: stored.GoName, LogicalName: stored.Name, Array: stored.Array,
			Int: valueType == string(types.FieldTypeInt), Timestamp: valueType == string(types.FieldTypeTimestamp),
		})
		plan.HasRequired = plan.HasRequired || field.Required
	}
	return renderPostgresTemplate("postgres_create", postgresCreateTemplate, plan)
}
