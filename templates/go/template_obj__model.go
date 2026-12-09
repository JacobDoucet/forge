package model_template_go

import (
	"bytes"
	_ "embed"
	"fmt"
	"go/format"
	"sort"
	"strings"
	"text/template"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed obj__model/model.go.tmpl
var objModelGoTemplate string

func NewObjModelGoGenerator(registry types.Registry) (templates.GoGeneratorFunc, error) {
	newTmpl := func() *template.Template {
		return template.
			New("domain_model_go").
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
					clone := cloneModelSource(obj, registry)
					if clone.slices {
						imports = append(imports, "slices")
					}
					if clone.maps {
						imports = append(imports, "maps")
					}
					if hasTimestampField {
						imports = append(imports, packageTime)
					}
					objFields := obj.ListObjectFields(registry, true)
					for _, field := range objFields {
						imports = append(imports, registry.GetGoPkgRoot()+templates.GetModelPackageName(field))
					}

					enumField := obj.ListEnumFieldEnums(registry)
					for _, enum := range enumField {
						imports = append(imports, registry.GetGoPkgRoot()+templates.GetEnumPackageName(enum))
					}
					sort.Slice(imports, func(i, j int) bool {
						return imports[i] < imports[j]
					})
					return imports
				},
				"CloneModelBody": func(obj types.Object) string {
					return cloneModelSource(obj, registry).code.String()
				},
				"GetFieldType": func(field types.Field) string {
					return getGoModelType(field, registry)
				},
				"GetHTTPFieldType": func(field types.Field) string {
					return getGoHTTPType(field, registry)
				},
				"GetFieldDerefType": func(field types.Field) string {
					return getGoDerefType(field, registry, "Model")
				},
				"ModelToHTTPRecordTransform": func(field types.Field, obj types.Object, receiverVarName, returnVarName string) string {
					return modelFieldToProjectedFieldTransform(fieldTransformParams{
						Field:             field,
						Obj:               obj,
						Registry:          registry,
						RefStructName:     "HTTPRecord",
						ReturnVarName:     returnVarName,
						ReceiverVarName:   receiverVarName,
						FieldName:         receiverVarName + "." + utils.UCC(field.Name),
						TransformFuncArgs: "projection." + utils.UCC(field.Name) + "Fields",
						ResolveFieldType: func(field types.Field) string {
							return getGoHTTPType(field, registry)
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
				"SearchType": func() string {
					return ""
				},
				"GetWhereClause": func(field types.Field) []QueryOption {
					return getWhereClause(field, registry)
				},
				"FormatSearchOptionTypeDef": func(opt QueryOption, obj types.Object) string {
					return opt.FormatModelFieldDef(obj, registry)
				},
				"FormatSearchOptionName": func(opt QueryOption) string {
					return opt.FormatSearchOptionName()
				},
				"SortType": func() string {
					return ""
				},
				"FormatSortParam": func(field types.IndexField) string {
					return field.FormatSortParam() + " int8"
				},
			}))
	}

	headerTmpl, err := newTmpl().Parse(commonHeaderGoTemplate)
	if err != nil {
		return nil, err
	}

	modelTmpl, err := newTmpl().Parse(objModelGoTemplate)
	if err != nil {
		return nil, err
	}

	searchTypesTmpl, err := newTmpl().Parse(objSearchTypesTemplate)
	if err != nil {
		return nil, err
	}

	orderTmpl, err := newTmpl().Parse(objSortGoTemplate)
	if err != nil {
		return nil, err
	}

	return func(ctx templates.GoTemplateContext) ([]byte, error) {
		var buf bytes.Buffer
		err := headerTmpl.Execute(&buf, ctx)
		if err != nil {
			return nil, err
		}
		err = modelTmpl.Execute(&buf, ctx)
		if err != nil {
			return nil, err
		}
		if err := searchTypesTmpl.Execute(&buf, ctx); err != nil {
			return nil, err
		}
		if err := orderTmpl.Execute(&buf, ctx); err != nil {
			return nil, err
		}
		return format.Source(buf.Bytes())
	}, err
}

func modelFieldToProjectedFieldTransform(params fieldTransformParams) string {
	if params.Field.Name == "id" {
		return strings.Join([]string{
			"if " + params.ReceiverVarName + "." + utils.UCC(params.Field.Name) + " !=\"\" {",
			valueFieldTransform(params),
			"}",
		}, "\n")
	}
	if params.Field.IsRef() {
		return strings.Join([]string{
			"if projection." + utils.UCC(params.Field.Name) + " && " + params.ReceiverVarName + "." + utils.UCC(params.Field.Name) + " !=\"\" {",
			valueFieldTransform(params),
			"}",
		}, "\n")
	}
	return strings.Join([]string{
		"if projection." + utils.UCC(params.Field.Name) + "{",
		valueFieldTransform(params),
		"}",
	}, "\n")
}

func abacFieldToWhereClause(abac types.AbacImpl, obj types.Object, registry types.Registry) string {
	field, _ := obj.GetField(abac.Field)
	mongoType := getGoMongoType(field, registry)

	whereFieldName := utils.UCC(field.Name) + "In"

	assign := "*where." + whereFieldName + " = append(*where." + whereFieldName + ", val)"
	if _, isRef := field.ParseRef(); isRef {
		assign = strings.Join(
			transformStringToObjectId(transformStringToObjectIdParams{
				ElemVar:          "oid",
				FieldName:        utils.LCC(field.Name),
				ReturnVarName:    "where",
				Field:            field,
				ShouldDerefToVar: true,
				TransformElemVarAssignment: func(_ string) string {
					return "append(*where." + whereFieldName + ", oid)"
				},
				TransformReturnField: func(_ string) string {
					return whereFieldName
				},
			}),
			"\n")
	}

	strs := []string{
		"if where." + whereFieldName + "== nil {",
		"where." + whereFieldName + " = &[]" + mongoType + "{}",
		"}",
		utils.LCC(field.Name) + " := role." + utils.UCC(abac.Name),
		"if " + utils.LCC(field.Name) + " != \"\" {",
		assign,
		"}",
	}

	return strings.Join(strs, "\n")
}

type modelClone struct {
	code         strings.Builder
	slices, maps bool
}

func cloneModelSource(model types.Object, registry types.Registry) *modelClone {
	clone := &modelClone{}
	for _, field := range model.ListFields() {
		clone.writeField(registry, model, field, "value."+utils.UCC(field.Name), 0)
	}
	return clone
}

func modelFieldNeedsClone(registry types.Registry, field types.Field) bool {
	_, list := field.ParseList()
	_, dictionary := field.ParseKeyVal()
	_, embedded := registry.Get(field.Type)
	return list || dictionary || embedded
}

func (clone *modelClone) writeField(registry types.Registry, owner types.Object, field types.Field, access string, depth int) {
	if elementType, list := field.ParseList(); list {
		clone.slices = true
		fmt.Fprintf(&clone.code, "%s = slices.Clone(%s)\n", access, access)
		element := types.Field{Type: elementType}
		if modelFieldNeedsClone(registry, element) {
			index := fmt.Sprintf("index%d", depth)
			fmt.Fprintf(&clone.code, "for %s := range %s {\n", index, access)
			clone.writeField(registry, owner, element, access+"["+index+"]", depth+1)
			clone.code.WriteString("}\n")
		}
		return
	}
	if elementType, dictionary := field.ParseKeyVal(); dictionary {
		clone.maps = true
		fmt.Fprintf(&clone.code, "%s = maps.Clone(%s)\n", access, access)
		element := types.Field{Type: elementType}
		if modelFieldNeedsClone(registry, element) {
			key, entry := fmt.Sprintf("key%d", depth), fmt.Sprintf("entry%d", depth)
			fmt.Fprintf(&clone.code, "for %s, %s := range %s {\n", key, entry, access)
			clone.writeField(registry, owner, element, entry, depth+1)
			fmt.Fprintf(&clone.code, "%s[%s] = %s\n}\n", access, key, entry)
		}
		return
	}
	if embedded, ok := registry.Get(field.Type); ok {
		pkg := templates.GetModelPackageName(embedded)
		if embedded.Name == owner.Name {
			fmt.Fprintf(&clone.code, "%s = CloneModel(%s)\n", access, access)
		} else {
			fmt.Fprintf(&clone.code, "%s = %s.CloneModel(%s)\n", access, pkg, access)
		}
	}
}
