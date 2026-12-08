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

//go:embed obj__model/projection_mongo.go.tmpl
var objModelMongoProjectionTemplate string

func NewObjModelMongoProjectionGoGenerator(registry types.Registry) (templates.GoGeneratorFunc, error) {
	funcs := templates.NewTemplateFuncs(registry, template.FuncMap{
		"GetPackageName": templates.GetModelPackageName,
		"GetImports":     func(types.Object) []string { return []string{packageBson} },
		"ProjectionToBSON": func(field types.Field) string {
			return getProjectionToBSON(field, registry, nil)
		},
	})
	tmpl, err := template.New("projection_mongo_go").Funcs(funcs).Parse(commonHeaderGoTemplate + objModelMongoProjectionTemplate)
	if err != nil {
		return nil, err
	}
	return func(ctx templates.GoTemplateContext) ([]byte, error) {
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, ctx); err != nil {
			return nil, err
		}
		return format.Source(buf.Bytes())
	}, nil
}

func getProjectionToBSON(field types.Field, registry types.Registry, fieldPath []types.Field) string {
	if len(fieldPath) > 10 {
		var p []string
		for _, f := range fieldPath {
			p = append(p, f.Name)
		}
		panic("projection depth too deep for field " + field.Name + " " + strings.Join(p, "."))
	}

	fieldPath = append(fieldPath, field)
	fieldPathLength := len(fieldPath)
	if field.Name == "id" {
		return "projection[\"_id\"] = 1"
	}

	_, isRef := field.ParseRef()
	rootType, rootClass, _ := field.ResolveRootType(registry)
	if isRef || rootClass == types.RootFieldTypePrimitive || rootClass == types.RootFieldTypeEnum {
		return strings.Join(
			[]string{
				fmt.Sprintf("if p.%s {", fmtFieldPath(fieldPath, func(i int, f types.Field) string {
					suffix := ""
					if i < fieldPathLength-1 {
						suffix = "Fields"
					}
					return utils.UCC(f.Name) + suffix
				})),
				fmt.Sprintf("projection[\"%s\"] = 1", fmtFieldPath(fieldPath, func(_ int, f types.Field) string {
					return getBsonFieldTag(f)
				})),
				"}",
			}, "\n")
	}
	var s []string
	obj, _ := registry.Get(rootType)
	for _, objField := range obj.Fields {
		s = append(
			s,
			[]string{getProjectionToBSON(objField, registry, fieldPath)}...,
		)
	}
	return strings.Join([]string{
		fmt.Sprintf("if p.%s {", fmtFieldPath(fieldPath, func(i int, f types.Field) string {
			suffix := ""
			if i < fieldPathLength-1 {
				suffix = "Fields"
			}
			return utils.UCC(f.Name) + suffix
		})),
		strings.Join(s, "\n"),
		"}",
	}, "\n")
}

func fmtFieldPath(fieldPath []types.Field, transform func(i int, field types.Field) string) string {
	var s []string
	for i, f := range fieldPath {
		s = append(s, transform(i, f))
	}
	return strings.Join(s, ".")
}
