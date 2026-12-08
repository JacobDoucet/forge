package model_template_go

import (
	"bytes"
	_ "embed"
	"fmt"
	"go/format"
	"strings"
	"text/template"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed obj__model/mongo.go.tmpl
var objModelMongoTemplate string

//go:embed obj__model/search_mongo.tmpl
var objModelSearchMongoTemplate string

func NewObjModelMongoGoGenerator(registry types.Registry) (templates.GoGeneratorFunc, error) {
	newTmpl := func() *template.Template {
		return template.
			New("mongo_go").
			Funcs(templates.NewTemplateFuncs(registry, template.FuncMap{
				"GetPackageName": func(obj types.Object) string {
					return templates.GetModelPackageName(obj)
				},
				"GetImports": func(obj types.Object) []string {
					var hasTimestampField bool
					for _, field := range obj.Fields {
						if rootFieldType, _, _ := field.ResolveRootType(registry); rootFieldType == string(types.FieldTypeTimestamp) {
							hasTimestampField = true
							break
						}
					}

					var imports []string
					if hasTimestampField {
						imports = append(imports, packageTime)
					}

					imports = append(imports, packageBson)
					if obj.HasCollection() {
						imports = append(imports, packageBsonPrimitive, packageErrors)
					}
					objFields := obj.ListObjectFields(registry, true)
					for _, ref := range objFields {
						imports = append(imports, registry.GetGoPkgRoot()+templates.GetModelPackageName(ref))
					}
					enumField := obj.ListEnumFieldEnums(registry)
					for _, enum := range enumField {
						imports = append(imports, registry.GetGoPkgRoot()+templates.GetEnumPackageName(enum))
					}
					return imports
				},
				"GetBsonFieldTag": func(field types.Field) string {
					return getBsonFieldTag(field)
				},
				"GetFieldType": func(field types.Field) string {
					return getGoMongoType(field, registry)
				},
				"MongoRecordToModelTransform": func(field types.Field, obj types.Object, receiverVarName, returnVarName string) string {
					return transformMongoFieldToModelField(field, obj, registry, receiverVarName, returnVarName)
				},
				"SearchType": func() string {
					return "Mongo"
				},
				"GetWhereClause": func(field types.Field) []QueryOption {
					return getWhereClause(field, registry)
				},
				"FormatSearchOptionTypeDef": func(opt QueryOption, obj types.Object) string {
					return opt.FormatMongoFieldDef(obj, registry)
				},
				"FormatSearchOptionName": func(opt QueryOption) string {
					return opt.FormatSearchOptionName()
				},
				"FormatToMongoQuery": func(opt QueryOption, obj types.Object) string {
					return opt.FormatToMongoQuery(obj)
				},
				"SortType": func() string {
					return "Mongo"
				},
				"FormatSortParam": func(field types.IndexField) string {
					return field.FormatSortParam() + " int8"
				},
				"ModelToMongoRecordTransform": func(field types.Field, obj types.Object, receiverVarName, returnVarName string) string {
					return modelFieldToProjectedFieldTransform(fieldTransformParams{
						Field:             field,
						Obj:               obj,
						Registry:          registry,
						RefStructName:     "MongoRecord",
						IdTransformType:   IdTransformStringToMongo,
						ReturnVarName:     returnVarName,
						ReceiverVarName:   receiverVarName,
						FieldName:         receiverVarName + "." + utils.UCC(field.Name),
						TransformFuncArgs: "projection." + utils.UCC(field.Name) + "Fields",
						ResolveFieldType: func(field types.Field) string {
							return getGoMongoType(field, registry)
						},
						BuildIterVar: func(field types.Field, n int) string {
							return receiverVarName + fmt.Sprintf("%s%d", utils.LCC(field.Name), n)
						},
						BuildKeyVar: func(field types.Field, n int) string {
							return receiverVarName + "Key" + fmt.Sprintf("%s%d", utils.LCC(field.Name), n)
						},
						BuildElemVar: func(field types.Field, n int) string {
							return "elem" + fmt.Sprintf("%s%d", utils.LCC(field.Name), n)
						},
						IsValueToPointer: true,
					})
				},
				"FromSearchType": func() string {
					return "WhereClause"
				},
				"ToSearchType": func() string {
					return "MongoWhereClause"
				},
				"ToSelectType": func() string {
					return "Mongo"
				},
				"TransformSelectByField": func(field types.Field, obj types.Object) string {
					return valueFieldTransform(fieldTransformParams{
						Field:           field,
						Obj:             obj,
						Registry:        registry,
						RefStructName:   "MongoWhereClause",
						IdTransformType: IdTransformStringToMongo,
						ReturnVarName:   "to",
						ReceiverVarName: "o",
						FieldName:       "o" + "." + utils.UCC(field.Name),
						ResolveFieldType: func(field types.Field) string {
							return getGoMongoType(field, registry)
						},
						BuildIterVar: func(field types.Field, n int) string {
							return "o" + fmt.Sprintf("%s%d", utils.LCC(field.Name), n)
						},
						BuildKeyVar: func(field types.Field, n int) string {
							return "oKey" + fmt.Sprintf("%s%d", utils.LCC(field.Name), n)
						},
						BuildElemVar: func(field types.Field, n int) string {
							return "elem" + fmt.Sprintf("%s%d", utils.LCC(field.Name), n)
						},
					})
				},
				"TransformSearchField": func(opt QueryOption, obj types.Object) string {
					asField := opt.AsField(obj, registry)
					return valueFieldTransform(fieldTransformParams{
						Field:           asField,
						Obj:             obj,
						Registry:        registry,
						RefStructName:   "MongoWhereClause",
						IdTransformType: IdTransformStringToMongo,
						ReturnVarName:   "to",
						ReceiverVarName: "o",
						FieldName:       "o" + "." + opt.FormatSearchOptionName(),
						ResolveFieldType: func(field types.Field) string {
							return getGoMongoType(field, registry)
						},
						BuildIterVar: func(field types.Field, n int) string {
							return "o" + fmt.Sprintf("%s%d", utils.LCC(field.Name), n)
						},
						BuildKeyVar: func(field types.Field, n int) string {
							return "oKey" + fmt.Sprintf("%s%d", utils.LCC(field.Name), n)
						},
						BuildElemVar: func(field types.Field, n int) string {
							return "elem" + fmt.Sprintf("%s%d", utils.LCC(field.Name), n)
						},
						IsPointerToPointer: true,
					})
				},
				"ToSortType": func() string {
					return "Mongo"
				},
				"TransformSortParam": func(field types.IndexField) string {
					return "to." + field.FormatSortParam() + " = s." + field.FormatSortParam()
				},
			}))
	}

	headerTmpl, err := newTmpl().Parse(commonHeaderGoTemplate)
	if err != nil {
		return nil, err
	}
	recordTmpl, err := newTmpl().Parse(objModelMongoTemplate)
	if err != nil {
		return nil, err
	}
	searchTypesTmpl, err := newTmpl().Parse(objSearchTypesTemplate)
	if err != nil {
		return nil, err
	}
	searchMongoTmpl, err := newTmpl().Parse(objModelSearchMongoTemplate)
	if err != nil {
		return nil, err
	}
	sortTmpl, err := newTmpl().Parse(objSortGoTemplate)
	if err != nil {
		return nil, err
	}

	searchTransformTmpl, err := newTmpl().Funcs(template.FuncMap{
		"SearchType": func() string { return "" },
	}).Parse(objSearchTypesTransformTemplate)
	if err != nil {
		return nil, err
	}
	sortTransformTmpl, err := newTmpl().Funcs(template.FuncMap{
		"SortType": func() string { return "" },
	}).Parse(objSortTransformGoTemplate)
	if err != nil {
		return nil, err
	}

	return func(ctx templates.GoTemplateContext) ([]byte, error) {
		var buf bytes.Buffer
		if err := headerTmpl.Execute(&buf, ctx); err != nil {
			return nil, err
		}
		if err := recordTmpl.Execute(&buf, ctx); err != nil {
			return nil, err
		}
		if err := searchTypesTmpl.Execute(&buf, ctx); err != nil {
			return nil, err
		}
		if err := searchMongoTmpl.Execute(&buf, ctx); err != nil {
			return nil, err
		}
		if err := sortTmpl.Execute(&buf, ctx); err != nil {
			return nil, err
		}
		if err := searchTransformTmpl.Execute(&buf, ctx); err != nil {
			return nil, err
		}
		if err := sortTransformTmpl.Execute(&buf, ctx); err != nil {
			return nil, err
		}
		return format.Source(buf.Bytes())
	}, err
}

func transformMongoFieldToModelField(field types.Field, obj types.Object, registry types.Registry, receiverVarName, returnVarName string) string {
	return mongoFieldToModelFieldTransform(fieldTransformParams{
		Field:           field,
		Obj:             obj,
		Registry:        registry,
		RefStructName:   "Model",
		IdTransformType: IdTransformMongoToString,
		ReturnVarName:   returnVarName,
		ReceiverVarName: receiverVarName,
		FieldName:       receiverVarName + "." + utils.UCC(field.Name),
		ResolveFieldType: func(field types.Field) string {
			return getGoModelType(field, registry)
		},
		BuildIterVar: func(field types.Field, n int) string {
			return receiverVarName + fmt.Sprintf("%s%d", utils.LCC(field.Name), n)
		},
		BuildKeyVar: func(field types.Field, n int) string {
			return receiverVarName + "Key" + fmt.Sprintf("%s%d", utils.LCC(field.Name), n)
		},
		BuildElemVar: func(field types.Field, n int) string {
			return "elem" + fmt.Sprintf("%s%d", utils.LCC(field.Name), n)
		},
		IsPointerToValue: true,
	})
}

func mongoFieldToModelFieldTransform(params fieldTransformParams) string {
	return strings.Join([]string{
		"if " + params.ReceiverVarName + "." + utils.UCC(params.Field.Name) + " != nil {",
		valueFieldTransform(params),
		"}",
	}, "\n")
}

func getBsonFieldTag(field types.Field) string {
	if field.Name == "id" {
		return "_id"
	}
	return field.Name
}
