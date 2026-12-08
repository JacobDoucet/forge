package model_template_go

import (
	"slices"
	"strings"

	"github.com/JacobDoucet/forge/internal/postgres"
	"github.com/JacobDoucet/forge/types"
)

type postgresSearchDocumentField struct {
	Name, SQL, Type, Encode, EnumPackage, StorageType, Normalize string
	Path, EnumValues                                             []string
	Required, PublicInt, JSONList, ProjectionOnly                bool
	Parents                                                      []postgresPageParent
}

// planPostgresSearchDocuments follows object paths accepted by the storage
// planner. The path names are the codec's stored JSON keys.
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
		leaves := searchDocumentLeaves(byPackage[field.DocumentPackage], byPackage, field.Name, columns[field.Name], nil, nil, registry)
		fields = appendSearchDocumentBranch(fields, field.Name, leaves)
	}
	return fields
}

func appendSearchDocumentBranch(fields []postgresSearchDocumentField, name string, leaves []postgresSearchDocumentField) []postgresSearchDocumentField {
	if slices.ContainsFunc(leaves, func(leaf postgresSearchDocumentField) bool { return !leaf.ProjectionOnly }) {
		fields = append(fields, postgresSearchDocumentField{Name: name})
	}
	return append(fields, leaves...)
}

func searchDocumentLeaves(document postgresDocumentPlan, documents map[string]postgresDocumentPlan, parent, column string, path []string, parents []postgresPageParent, registry types.Registry) []postgresSearchDocumentField {
	var fields []postgresSearchDocumentField
	for _, member := range document.Fields {
		if (member.Map && member.DocumentPackage != "") || member.Array || strings.ContainsAny(member.Name, ".$") {
			continue
		}
		name := parent + "." + member.Name
		current := slices.Concat(path, []string{member.Name})
		if member.DocumentList || member.Map {
			collection := postgresSearchDocumentField{
				Name: name, SQL: column, Type: "pg_catalog.jsonb", Path: current,
				JSONList: member.DocumentList, ProjectionOnly: member.Map,
			}
			if member.DocumentPackage == "" {
				collection.StorageType, collection.EnumPackage, collection.Normalize = member.Type, member.EnumPackage, "nil"
				collection.Required, collection.Parents = member.Required, parents
				element, _, _ := (types.Field{Type: member.LogicalType}).ResolveRootType(registry)
				collection.PublicInt = element == string(types.FieldTypeInt)
				switch {
				case member.Codec != "":
					collection.Normalize = "postgres_value." + member.Codec
				case member.EnumPackage != "":
					collection.Normalize = "postgres_value.Enum(" + member.EnumPackage + ".Validate)"
				}
			}
			fields = append(fields, collection)
			continue
		}
		if member.DocumentPackage != "" {
			ancestors := slices.Concat(parents, []postgresPageParent{{
				Accessor: member.GoName, Previous: len(parents), Reached: len(parents) + 1, Required: member.Required,
			}})
			leaves := searchDocumentLeaves(documents[member.DocumentPackage], documents, name, column, current, ancestors, registry)
			fields = appendSearchDocumentBranch(fields, name, leaves)
			continue
		}
		leaf := postgresSearchDocumentField{
			Name: name, SQL: column, Path: current, Required: member.Required,
			StorageType: member.Type, Normalize: "nil", Parents: parents, PublicInt: member.LogicalType == string(types.FieldTypeInt),
		}
		switch {
		case member.Codec == "Text" && member.Type == "string":
			leaf.Type, leaf.Normalize = "pg_catalog.text", "postgres_value.Text"
		case member.EnumPackage != "":
			enum, ok := registry.GetEnum(member.LogicalType)
			if !ok || enum.Type != types.FieldTypeString {
				continue
			}
			leaf.Type = "pg_catalog.text"
			leaf.Normalize = "postgres_value.Enum(" + member.EnumPackage + ".Validate)"
			leaf.EnumPackage, leaf.EnumValues = member.EnumPackage, slices.Clone(enum.Values)
		case member.Codec == "Timestamp":
			leaf.Type, leaf.Normalize = "pg_catalog.timestamptz", "postgres_value.Timestamp"
		case member.Type == "bool":
			leaf.Type, leaf.Encode = "pg_catalog.bool", "mutation.EncodeScalar[bool]"
		case member.LogicalType == string(types.FieldTypeInt32):
			leaf.Type, leaf.Encode = "pg_catalog.int4", "mutation.EncodeScalar[int32]"
		case member.LogicalType == string(types.FieldTypeInt64):
			leaf.Type, leaf.Encode = "pg_catalog.int8", "mutation.EncodeScalar[int64]"
		case member.LogicalType == string(types.FieldTypeInt):
			leaf.Type = "pg_catalog.int8"
			leaf.Encode = "postgres_predicate.Operand(func(v int) (int64, error) { return int64(v), nil })"
		default:
			continue
		}
		if leaf.Encode == "" {
			leaf.Encode = "postgres_predicate.Normalize(" + leaf.Normalize + ")"
		}
		fields = append(fields, leaf)

	}
	return fields
}
