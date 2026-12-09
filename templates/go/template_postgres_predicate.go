package model_template_go

import (
	_ "embed"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/JacobDoucet/forge/internal/postgres"
	"github.com/JacobDoucet/forge/types"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed postgres_predicate/compile.go.tmpl
var postgresPredicateCompilerTemplate string

//go:embed postgres_patch/patch.go.tmpl
var postgresPatchTemplate string

//go:embed postgres_predicate/model.go.tmpl
var postgresPredicateModelTemplate string

type postgresPredicateField struct {
	Name, SQL, Type, Encode, GoType, EnumPackage, Accessor  string
	ArrayStorageType, Document                              string
	DocumentMembers                                         []string
	Ordered, Writable, Required, RequiredText, DocumentList bool
}

type postgresPageParent struct {
	Accessor          string
	Previous, Reached int
	Required          bool
}

type postgresPageMember struct {
	Name, Root, Accessor, StorageType, Normalize        string
	SQL, Kind, ElementType, ModelPath, ReadRules        string
	Path                                                []string
	Parents                                             []postgresPageParent
	Depth                                               int
	Required, PublicInt, Map, ListElements, MapElements bool
}

type postgresPredicatePlan struct {
	TestSupport             bool
	Package, Model, PkgRoot string
	Imports                 []string
	Fields                  []postgresPredicateField
	Updated                 string
	UpdatedBy               map[string]string
	AuditFields             []postgresAuditField
	SearchDocuments         []postgresSearchDocumentField
	SearchArrays            []postgresPredicateField
	LegacyUpdateArrays      []postgresPredicateField
	LegacyUpdateMaps        []postgresPredicateField
	LegacyUpdateDocuments   []postgresPredicateField
	SearchDocumentLists     []postgresPredicateField
	SearchDocumentMaps      []postgresPredicateField
	PageJSONFields          []postgresPredicateField
	SearchScalarMaps        []postgresPredicateField
	EmbeddedSorts           map[string]string
	HasPlainSearchMaps      bool
	HasSearchIntMaps        bool
	HasSearchIntLists       bool
	HasPageCollections      bool
	PageMembers             []postgresPageMember
	HasPageParents          bool
	HasObjectPageMembers    bool
	HasListPageMembers      bool
	HasMapPageMembers       bool
	HasPageMaps             bool
	SearchArrayText         bool
	SearchDocumentNormalize bool
	SearchDocumentImports   []string
}

func (plan postgresPredicatePlan) HasLegacyUpdateCollections() bool {
	return len(plan.LegacyUpdateArrays) != 0 || len(plan.LegacyUpdateMaps) != 0 || len(plan.LegacyUpdateDocuments) != 0
}

func planPostgresPredicate(params GenParams, table postgres.Table, record postgresRecordPlan, create *postgresCreatePlan) (postgresPredicatePlan, error) {
	obj, ok := params.Registry.Get(table.Model)
	if !ok {
		return postgresPredicatePlan{}, fmt.Errorf("missing model in registry")
	}
	stored := make(map[string]postgresRecordField, len(record.Fields))
	for _, field := range record.Fields {
		stored[field.Name] = field
	}

	plan := postgresPredicatePlan{Package: record.Package, Model: table.Model, PkgRoot: params.PkgRoot, UpdatedBy: make(map[string]string)}
	auditColumns := make(map[string]string)
	for _, column := range table.Columns {
		auditColumns[column.Name.String()] = column.Name.SQL()
	}
	plan.Updated = auditColumns["updated"]
	if plan.Updated == "" {
		return postgresPredicatePlan{}, fmt.Errorf("missing PostgreSQL updated trace column")
	}
	for _, actor := range params.Registry.ListActors() {
		actorType := utils.UCC(actor.Name)
		key := "updatedBy" + actorType
		column, found := auditColumns[key]
		if !found {
			return postgresPredicatePlan{}, fmt.Errorf("missing PostgreSQL trace column %q", key)
		}
		plan.UpdatedBy[actorType] = column
	}
	imports := make(map[string]bool)
	var documents map[string]postgresCreateField
	if create != nil && create.HasDocuments {
		documents = make(map[string]postgresCreateField)
		for _, field := range create.Fields {
			if field.Document != "" {
				documents[field.LogicalName] = field
			}
		}
	}
	for _, column := range table.Columns {
		name := column.Name.String()
		field := postgresPredicateField{Name: name, SQL: column.Name.SQL(), Required: column.Required, Accessor: utils.UCC(name)}
		if document, supported := documents[name]; supported {
			logical, _ := obj.GetField(name)
			if !mutationProtected(obj, logical) {
				replacement := field
				replacement.Document = document.Document
				replacement.DocumentMembers = document.Members
				replacement.DocumentList = document.DocumentList
				plan.LegacyUpdateDocuments = append(plan.LegacyUpdateDocuments, replacement)
				imports[params.PkgRoot+"internal/postgres_embedded/"+document.Element] = true
				if document.DocumentList {
					imports[params.PkgRoot+"internal/postgres_document"] = true
				}
			}
		}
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
			logical, _ := obj.GetField(name)
			elementType := logical.Type
			if element, list := logical.ParseList(); list {
				elementType = element
			}
			if elementType == string(types.FieldTypeInt) {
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
				return postgresPredicatePlan{}, fmt.Errorf("missing enum package for %q", name)
			}
			field.EnumPackage = enumPackage
			imports[params.PkgRoot+enumPackage] = true
			field.Encode = "postgres_predicate.Normalize(postgres_value.Enum(" + enumPackage + ".Validate))"
		case postgres.JSONObjectList:
			storedField := stored[name]
			if storedField.DocumentList && !storedField.Map && storedField.DocumentPackage != "" {
				plan.SearchDocumentLists = append(plan.SearchDocumentLists, field)
				plan.PageJSONFields = append(plan.PageJSONFields, field)
			}
			continue
		case postgres.JSONObject:
			storedField := stored[name]
			if storedField.Map || storedField.DocumentPackage != "" {
				plan.PageJSONFields = append(plan.PageJSONFields, field)
			}
			if storedField.Map && storedField.DocumentPackage != "" {
				plan.SearchDocumentMaps = append(plan.SearchDocumentMaps, field)
			}
			if storedField.Map && storedField.DocumentPackage == "" {
				logical, _ := obj.GetField(name)
				field.GoType, _ = logical.ParseKeyVal()
				if field.GoType == "" {
					return postgresPredicatePlan{}, fmt.Errorf("missing map value type for %q", name)
				}
				plan.SearchScalarMaps = append(plan.SearchScalarMaps, field)
				plan.HasPlainSearchMaps = plan.HasPlainSearchMaps || field.GoType != string(types.FieldTypeInt)
				plan.HasSearchIntMaps = plan.HasSearchIntMaps || field.GoType == string(types.FieldTypeInt)
			}
			continue
		case postgres.ReferenceID:
			continue
		default:
			return postgresPredicatePlan{}, fmt.Errorf("column %q has unrecognized PostgreSQL storage kind %d", name, column.Kind)
		}
		if column.Array {
			field.ArrayStorageType = stored[name].Type
			logical, _ := obj.GetField(name)
			field.GoType, _ = logical.ParseList()
			if field.ArrayStorageType == "" || field.GoType == "" {
				return postgresPredicatePlan{}, fmt.Errorf("missing native array storage type for %q", name)
			}
			plan.SearchArrayText = plan.SearchArrayText || column.Kind == postgres.Text
			plan.HasSearchIntLists = plan.HasSearchIntLists || field.GoType == string(types.FieldTypeInt)
			plan.SearchArrays = append(plan.SearchArrays, field)
			if record.SupportsInsert && !record.HasMaps && !record.HasDocuments &&
				len(obj.ListRefFields()) == 0 && !mutationProtected(obj, logical) {
				plan.LegacyUpdateArrays = append(plan.LegacyUpdateArrays, field)
			}
			continue
		}
		logical, found := obj.GetField(name)
		if !found {
			return postgresPredicatePlan{}, fmt.Errorf("missing logical field %q", name)
		}
		field.GoType = getGoModelType(logical, params.Registry)
		field.Writable = !mutationProtected(obj, logical)
		field.RequiredText = column.Kind == postgres.Text && column.Required
		plan.Fields = append(plan.Fields, field)
	}
	if record.SupportsInsert && !record.HasArrays && !record.HasDocuments &&
		len(plan.SearchDocumentMaps) == 0 && len(obj.ListRefFields()) == 0 {
		plan.LegacyUpdateMaps = planPostgresLegacyUpdateMaps(obj, plan.SearchScalarMaps)
	}
	for _, index := range table.Indexes {
		for _, key := range index.Keys {
			if len(key.JSONPath) == 0 {
				continue
			}
			if plan.EmbeddedSorts == nil {
				plan.EmbeddedSorts = make(map[string]string)
			}
			plan.EmbeddedSorts[key.Column.String()+"."+strings.Join(key.JSONPath, ".")] = key.SQL()
		}
	}
	plan.Imports = slices.Sorted(maps.Keys(imports))
	return plan, nil
}

func planPostgresLegacyUpdateMaps(obj types.Object, candidates []postgresPredicateField) []postgresPredicateField {
	var fields []postgresPredicateField
	for _, field := range candidates {
		normalize, supported := plainPostgresMapNormalizer(field.GoType)
		if !supported {
			return nil
		}
		logical, _ := obj.GetField(field.Name)
		if mutationProtected(obj, logical) {
			continue
		}
		field.Encode = fmt.Sprintf("postgres_json_map.EncodeAssignment[%s](%s)", field.GoType, normalize)
		fields = append(fields, field)
	}
	return fields
}

func plainPostgresMapNormalizer(valueType string) (string, bool) {
	switch types.FieldType(valueType) {
	case types.FieldTypeString:
		return "postgres_value.Text", true
	case types.FieldTypeBool, types.FieldTypeInt32, types.FieldTypeInt64, types.FieldTypeInt:
		return "nil", true
	default:
		return "", false
	}
}
