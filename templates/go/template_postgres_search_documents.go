package model_template_go

import (
	"slices"
	"strings"

	"github.com/JacobDoucet/forge/internal/postgres"
	"github.com/JacobDoucet/forge/types"
)

type postgresSearchDocumentField struct {
	Name, SQL, Type, Encode, EnumPackage string
	Path, EnumValues                     []string
	Required                             bool
}

// planPostgresSearchDocuments follows only scalar documents already accepted
// by the storage planner. The path names are the codec's stored JSON keys.
func planPostgresSearchDocuments(table postgres.Table, record postgresRecordPlan, documents map[string]postgresDocumentPlan, registry types.Registry) []postgresSearchDocumentField {
	if !record.HasDocuments {
		return nil
	}
	byPackage := make(map[string]postgresDocumentPlan, len(documents))
	for _, document := range documents {
		byPackage[document.Package] = document
	}
	columns := make(map[string]string, len(table.Columns))
	for _, column := range table.Columns {
		columns[column.Name.String()] = column.Name.SQL()
	}
	var fields []postgresSearchDocumentField
	for _, field := range record.Fields {
		if field.DocumentPackage == "" || field.DocumentList || field.Map {
			continue
		}
		leaves := searchDocumentLeaves(byPackage[field.DocumentPackage], byPackage, field.Name, columns[field.Name], nil, registry)
		if len(leaves) != 0 {
			fields = append(fields, postgresSearchDocumentField{Name: field.Name})
			fields = append(fields, leaves...)
		}
	}
	return fields
}

func searchDocumentLeaves(document postgresDocumentPlan, documents map[string]postgresDocumentPlan, parent, column string, path []string, registry types.Registry) []postgresSearchDocumentField {
	var fields []postgresSearchDocumentField
	for _, member := range document.Fields {
		if member.Map || member.DocumentList || member.Array || strings.ContainsAny(member.Name, ".$") {
			continue
		}
		name := parent + "." + member.Name
		current := slices.Concat(path, []string{member.Name})
		if member.DocumentPackage != "" {
			leaves := searchDocumentLeaves(documents[member.DocumentPackage], documents, name, column, current, registry)
			if len(leaves) != 0 {
				fields = append(fields, postgresSearchDocumentField{Name: name})
				fields = append(fields, leaves...)
			}
			continue
		}
		switch {
		case member.Codec == "Text" && member.Type == "string":
			fields = append(fields, postgresSearchDocumentField{
				Name: name, SQL: column, Path: current, Type: "pg_catalog.text",
				Encode: "postgres_predicate.Normalize(postgres_value.Text)", Required: member.Required,
			})
		case member.EnumPackage != "":
			enum, ok := registry.GetEnum(member.LogicalType)
			if ok && enum.Type == types.FieldTypeString {
				fields = append(fields, postgresSearchDocumentField{
					Name: name, SQL: column, Path: current, Type: "pg_catalog.text",
					Encode:      "postgres_predicate.Normalize(postgres_value.Enum(" + member.EnumPackage + ".Validate))",
					EnumPackage: member.EnumPackage,
					EnumValues:  slices.Clone(enum.Values),
				})
			}
		case member.Codec == "Timestamp":
			fields = append(fields, postgresSearchDocumentField{
				Name: name, SQL: column, Path: current, Type: "pg_catalog.timestamptz",
				Encode: "postgres_predicate.Normalize(postgres_value.Timestamp)",
			})
		case member.Type == "bool":
			fields = append(fields, postgresSearchDocumentField{
				Name: name, SQL: column, Path: current, Type: "pg_catalog.bool",
				Encode: "mutation.EncodeScalar[bool]",
			})
		case member.LogicalType == string(types.FieldTypeInt32):
			fields = append(fields, postgresSearchDocumentField{
				Name: name, SQL: column, Path: current, Type: "pg_catalog.int4",
				Encode: "mutation.EncodeScalar[int32]",
			})
		case member.LogicalType == string(types.FieldTypeInt64):
			fields = append(fields, postgresSearchDocumentField{
				Name: name, SQL: column, Path: current, Type: "pg_catalog.int8",
				Encode: "mutation.EncodeScalar[int64]",
			})
		case member.LogicalType == string(types.FieldTypeInt):
			fields = append(fields, postgresSearchDocumentField{
				Name: name, SQL: column, Path: current, Type: "pg_catalog.int8",
				Encode: "postgres_predicate.Operand(func(v int) (int64, error) { return int64(v), nil })",
			})
		}
	}
	return fields
}
