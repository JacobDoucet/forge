package model_template_go

import (
	"slices"
	"strings"

	"github.com/JacobDoucet/forge/internal/postgres"
	"github.com/JacobDoucet/forge/types"
)

type postgresSearchDocumentField struct {
	Name, SQL, Type, Encode, EnumPackage, StorageType, Normalize                                        string
	Path, EnumValues                                                                                    []string
	Required, PublicInt, JSONList, JSONMap, ProjectionOnly, ListElements, MapElements, ListScalarMember bool
	Read                                                                                                [][]string
	Parents                                                                                             []postgresPageParent
}

// planPostgresSearchDocuments follows object paths accepted by the storage
// planner. The path names are the codec's stored JSON keys.
func planPostgresSearchDocuments(table postgres.Table, record postgresRecordPlan, documents map[string]postgresDocumentPlan, registry types.Registry) []postgresSearchDocumentField {
	if !record.HasDocuments && !record.HasMaps {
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
	model, _ := registry.Get(table.Model)
	var fields []postgresSearchDocumentField
	for _, field := range record.Fields {
		if field.DocumentPackage == "" {
			continue
		}
		document := byPackage[field.DocumentPackage]
		leaves := searchDocumentLeaves(document, byPackage, field.Name, columns[field.Name], nil, nil, registry)
		if field.DocumentList || field.Map {
			logical, ok := model.GetField(field.Name)
			if ok {
				fields = append(fields, documentCollectionProjectionFields(logical, leaves, registry)...)
			}
			continue
		}
		fields = appendSearchDocumentBranch(fields, field.Name, leaves)
	}
	return fields
}

// A collection member is readable with the field, element object and leaf grants.
// Whole-collection selection retains the all-descendant read policy.
func documentCollectionProjectionFields(field types.Field, leaves []postgresSearchDocumentField, registry types.Registry) []postgresSearchDocumentField {
	_, mapElements := field.ParseKeyVal()
	_, listElements := field.ParseList()
	element, ok := mutationEmbedded(field, registry)
	if !ok || (!mapElements && !listElements) {
		return nil
	}
	read := mutationMergeGroups(mutationRoleGroups(field.Permissions.Read), mutationRoleGroups(element.Permissions.Read))
	if len(element.Abac) > 0 {
		read = append(read, []string{})
	}
	var fields []postgresSearchDocumentField
	for _, leaf := range leaves {
		if len(leaf.Path) == 0 || leaf.StorageType == "" || leaf.ProjectionOnly || (mapElements && (leaf.JSONList || leaf.JSONMap)) {
			continue
		}
		memberRead, ok := documentCollectionMemberRead(element, leaf.Path, registry)
		if !ok {
			continue
		}
		leaf.ProjectionOnly, leaf.ListElements, leaf.MapElements = true, listElements, mapElements
		leaf.Read = mutationMergeGroups(read, memberRead)
		if listElements && len(leaf.Path) == 1 && !leaf.JSONList && !leaf.JSONMap {
			switch leaf.Type {
			case "pg_catalog.text":
				leaf.ListScalarMember = leaf.StorageType == "string" || len(leaf.EnumValues) > 0
			case "pg_catalog.int4", "pg_catalog.int8", "pg_catalog.bool", "pg_catalog.timestamptz":
				leaf.ListScalarMember = true
			}
		}
		fields = append(fields, leaf)
	}
	return fields
}

// documentCollectionMemberRead collects the grants for every field and
// embedded object along a leaf path within a collection element.
func documentCollectionMemberRead(object types.Object, path []string, registry types.Registry) ([][]string, bool) {
	var read [][]string
	for i, name := range path {
		field, ok := object.GetField(name)
		if !ok {
			return nil, false
		}
		read = mutationMergeGroups(read, mutationRoleGroups(field.Permissions.Read))
		if i == len(path)-1 {
			return read, true
		}
		object, ok = mutationEmbedded(field, registry)
		if !ok {
			return nil, false
		}
		read = mutationMergeGroups(read, mutationRoleGroups(object.Permissions.Read))
		if len(object.Abac) > 0 {
			read = append(read, []string{})
		}
	}
	return nil, false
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
				JSONList: member.DocumentList, JSONMap: member.Map,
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
				if collection.JSONList {
					switch {
					case member.Type == "string" && member.Codec == "Text":
						collection.Type, collection.Encode = "pg_catalog.text", "postgres_predicate.Normalize(postgres_value.Text)"
					case member.Type == "bool":
						collection.Type, collection.Encode = "pg_catalog.bool", "mutation.EncodeScalar[bool]"
					case member.Codec == "Timestamp":
						collection.Type, collection.Encode = "pg_catalog.timestamptz", "postgres_predicate.Normalize(postgres_value.Timestamp)"
					case member.EnumPackage != "":
						if enum, ok := registry.GetEnum(element); ok && enum.Type == types.FieldTypeString {
							collection.Type = "pg_catalog.text"
							collection.Encode = "postgres_predicate.Normalize(" + collection.Normalize + ")"
							collection.EnumValues = slices.Clone(enum.Values)
						}
					default:
						if sqlType, encode := postgresIntegerSearchOperand(element); sqlType != "" {
							collection.Type, collection.Encode = sqlType, encode
						}
					}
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
		default:
			leaf.Type, leaf.Encode = postgresIntegerSearchOperand(member.LogicalType)
			if leaf.Type == "" {
				continue
			}
		}
		if leaf.Encode == "" {
			leaf.Encode = "postgres_predicate.Normalize(" + leaf.Normalize + ")"
		}
		fields = append(fields, leaf)

	}
	return fields
}

func postgresIntegerSearchOperand(logicalType string) (string, string) {
	switch types.FieldType(logicalType) {
	case types.FieldTypeInt32:
		return "pg_catalog.int4", "mutation.EncodeScalar[int32]"
	case types.FieldTypeInt64:
		return "pg_catalog.int8", "mutation.EncodeScalar[int64]"
	case types.FieldTypeInt:
		return "pg_catalog.int8", "postgres_predicate.Operand(func(v int) (int64, error) { return int64(v), nil })"
	default:
		return "", ""
	}
}
