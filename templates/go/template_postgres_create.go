package model_template_go

import (
	_ "embed"
	"fmt"
	"maps"
	"slices"

	"github.com/JacobDoucet/forge/internal/postgres"
	"github.com/JacobDoucet/forge/types"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed postgres_create/batch.go.tmpl
var postgresBatchCreateTemplate string

//go:embed postgres_create/create.go.tmpl
var postgresCreateTemplate string

type postgresCreateField struct {
	GoName, LogicalName                 string
	MapValue, MapStorage                string
	Document, Element                   string
	Members                             []string
	Array, Int, Timestamp, DocumentList bool
}

type postgresCreatePlan struct {
	Package, Model, PkgRoot                                         string
	Fields                                                          []postgresCreateField
	ScopeFields, DocumentImports                                    []string
	HasArrays, HasMaps, HasDocuments, HasDocumentLists, HasRequired bool
}

func planPostgresCreate(params GenParams, table postgres.Table, record postgresRecordPlan, documents map[string]postgresDocumentPlan) (*postgresCreatePlan, error) {
	if !record.SupportsInsert || record.HasArrays && record.HasMaps || record.HasDocuments && (record.HasArrays || record.HasMaps) {
		return nil, nil
	}
	obj, ok := params.Registry.Get(table.Model)
	if !ok {
		return nil, fmt.Errorf("missing model in registry")
	}
	if (record.HasArrays || record.HasMaps || record.HasDocuments) && len(obj.ListRefFields()) != 0 {
		return nil, nil
	}
	// The shared read predicate combines role scopes by field. Evaluate only
	// single-field scopes until combinations can be checked role by role.
	if len(obj.Abac) > 1 {
		return nil, nil
	}
	plan := postgresCreatePlan{
		Package: record.Package + "_api", Model: record.Package, PkgRoot: params.PkgRoot, HasArrays: record.HasArrays,
		HasMaps: record.HasMaps, HasDocuments: record.HasDocuments,
	}
	for _, rule := range obj.Abac {
		field, found := obj.GetField(rule.Field)
		if !found || rule.Field == "id" || field.Type != string(types.FieldTypeString) {
			return nil, nil
		}
		plan.ScopeFields = append(plan.ScopeFields, utils.UCC(field.Name))
	}
	documentImports := make(map[string]bool)
	for _, stored := range record.Fields {
		field, found := obj.GetField(stored.Name)
		if !found {
			return nil, fmt.Errorf("missing logical field %q", stored.Name)
		}
		plan.HasRequired = plan.HasRequired || field.Required
		if stored.DocumentPackage != "" {
			if stored.Map {
				return nil, nil
			}
			shape := field.Type
			if stored.DocumentList {
				shape, _ = field.ParseList()
				plan.HasDocumentLists = true
			}
			document := documents[shape]
			members, supported := postgresCreateTextMembers(params.Registry, shape)
			if document.Package == "" || !supported {
				return nil, nil
			}
			plan.Fields = append(plan.Fields, postgresCreateField{
				GoName: stored.GoName, LogicalName: stored.Name,
				Document: document.Package, Element: document.Directory, Members: members, DocumentList: stored.DocumentList,
			})
			documentImports[params.PkgRoot+"internal/postgres_embedded/"+document.Directory] = true
			documentImports[params.PkgRoot+document.Directory] = true
			continue
		}
		valueType := field.Type
		var mapValue, mapStorage string
		if stored.Array {
			valueType, _ = field.ParseList()
		} else if stored.Map {
			valueType, _ = field.ParseKeyVal()
			if _, supported := plainPostgresMapNormalizer(valueType); !supported {
				return nil, nil
			}
			mapValue, mapStorage = valueType, stored.Type
		}
		plan.Fields = append(plan.Fields, postgresCreateField{
			GoName: stored.GoName, LogicalName: stored.Name, Array: stored.Array,
			MapValue: mapValue, MapStorage: mapStorage,
			Int: valueType == string(types.FieldTypeInt), Timestamp: valueType == string(types.FieldTypeTimestamp),
		})
	}
	plan.DocumentImports = slices.Sorted(maps.Keys(documentImports))
	return &plan, nil
}

// A direct text document has no descendant-specific grants to propagate through Create.
func postgresCreateTextMembers(registry types.Registry, shape string) ([]string, bool) {
	document, ok := registry.Get(shape)
	if !ok || len(document.Fields) == 0 || len(document.Abac) != 0 ||
		len(document.Permissions.Read) != 0 || len(document.Permissions.Write) != 0 {
		return nil, false
	}
	members := make([]string, 0, len(document.Fields))
	for _, field := range document.Fields {
		enum, isEnum := registry.GetEnum(field.Type)
		text := field.Type == string(types.FieldTypeString) || isEnum && enum.Type == types.FieldTypeString
		if !text ||
			len(field.Permissions.Read) != 0 || len(field.Permissions.Write) != 0 || mutationProtected(document, field) {
			return nil, false
		}
		members = append(members, utils.UCC(field.Name))
	}
	return members, true
}
