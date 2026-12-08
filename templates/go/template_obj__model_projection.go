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

//go:embed obj__model/projection.go.tmpl
var objModelProjectionTemplate string

func NewObjModelProjectionGoGenerator(registry types.Registry) (templates.GoGeneratorFunc, error) {
	newTmpl := func() *template.Template {
		return template.
			New("projection_go").
			Funcs(templates.NewTemplateFuncs(registry, template.FuncMap{
				"GetPackageName": func(obj types.Object) string {
					return templates.GetModelPackageName(obj)
				},
				"GetImports": func(obj types.Object) []string {
					var imports []string
					objFields := obj.ListObjectFields(registry, true)
					for _, ref := range objFields {
						imports = append(imports, registry.GetGoPkgRoot()+templates.GetModelPackageName(ref))
					}
					return imports
				},
				"ProjectionFieldDef": func(field types.Field) string {
					return getProjectionFieldDef(field, registry)
				},
				"ProjectionDefaultValueDef": func(field types.Field) string {
					return getProjectionDefaultValueDef(field, registry)
				},
			}))
	}

	headerTmpl, err := newTmpl().Parse(commonHeaderGoTemplate)
	if err != nil {
		return nil, err
	}
	projectionTmpl, err := newTmpl().Parse(objModelProjectionTemplate)
	if err != nil {
		return nil, err
	}

	return func(ctx templates.GoTemplateContext) ([]byte, error) {
		var buf bytes.Buffer
		if err := headerTmpl.Execute(&buf, ctx); err != nil {
			return nil, err
		}
		if err := projectionTmpl.Execute(&buf, ctx); err != nil {
			return nil, err
		}
		return format.Source(buf.Bytes())
	}, err
}

func getProjectionFieldDef(field types.Field, registry types.Registry) string {
	if field.Name == "id" {
		return "Id bool `json:\"id\"`"
	}
	rootType, rootClass, _ := field.ResolveRootType(registry)
	if rootClass == types.RootFieldTypePrimitive || rootClass == types.RootFieldTypeEnum {
		return fmt.Sprintf(
			"%s bool `json:\"%s\"`",
			utils.UCC(field.Name),
			utils.LCC(field.Name),
		)
	}

	_, isRef := field.ParseRef()
	if isRef {
		return fmt.Sprintf("%s bool", utils.UCC(field.Name))
	}

	refObj, _ := registry.Get(rootType)

	return strings.Join([]string{
		fmt.Sprintf("%s bool `json:\"%s\"`",
			utils.UCC(field.Name),
			utils.LCC(field.Name),
		),
		fmt.Sprintf("%sFields %s.Projection `json:\"%sFields,omitempty\"`",
			utils.UCC(field.Name),
			templates.GetModelPackageName(refObj),
			utils.LCC(field.Name),
		),
	}, "\n")
}

func getProjectionDefaultValueDef(field types.Field, registry types.Registry) string {
	if field.Name == "id" {
		return "Id: defaultVal"
	}
	rootType, rootClass, _ := field.ResolveRootType(registry)
	_, isRef := field.ParseRef()
	if rootClass == types.RootFieldTypeObject && !isRef {
		refObj, _ := registry.Get(rootType)
		return strings.Join([]string{
			fmt.Sprintf("%s: defaultVal,", utils.UCC(field.Name)),
			fmt.Sprintf("%sFields: %s.NewProjection(defaultVal)", utils.UCC(field.Name), templates.GetModelPackageName(refObj)),
		}, "\n")
	}

	return fmt.Sprintf("%s: defaultVal", utils.UCC(field.Name))
}
