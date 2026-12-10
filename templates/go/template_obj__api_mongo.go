package model_template_go

import (
	"bytes"
	_ "embed"
	"go/format"
	"strings"
	"text/template"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed obj__api/mongo.go.tmpl
var objApiMongoGoTemplate string

func NewObjApiMongoGoGenerator(registry types.Registry) (templates.GoGeneratorFunc, error) {
	newTmpl := func() *template.Template {
		return template.
			New("domain_model_go").
			Funcs(templates.NewTemplateFuncs(registry, template.FuncMap{
				"GetPackageName": func(obj types.Object) string {
					return templates.GetApiPackageName(obj)
				},
				"MongoReadScopeImports": func(obj types.Object) map[string]string {
					imports := make(map[string]string)
					for _, field := range obj.ListFields() {
						if !mutationProtected(obj, field) {
							imports["core"] = registry.GetGoPkgRoot() + "mutation/core"
							break
						}
					}
					add := func(model types.Object) {
						imports["readFields"+utils.UCC(model.Name)] = registry.GetGoPkgRoot() + "mutation/fields/" + templates.GetGoPackageDirname(model)
					}
					add(obj)
					for _, field := range obj.ListRefFields() {
						rootType, _, _ := field.ResolveRootType(registry)
						target, ok := registry.Get(rootType)
						if ok && target.HasCollectionType(types.CollectionTypeMongo) {
							add(target)
						}
					}
					return imports
				},
				"BsonFieldTag":              getBsonFieldTag,
				"ListActors":                registry.ListActors,
				"ProtectedMongoUpdateField": mutationProtected,
				"CollectionDepth":           collectionDepth,
				"MongoUpdateShape": func(field types.Field) string {
					return strings.ReplaceAll(mutationShapeLiteral(field, registry, map[string]bool{}), "mutation.Shape", "core.Shape")
				},
				"MongoUpdateProtected": func(obj types.Object) []types.Field {
					var protected []types.Field
					for _, field := range obj.ListFields() {
						if mutationProtected(obj, field) {
							protected = append(protected, field)
						}
					}
					return protected
				},
				"GetImports": func(obj types.Object) []string {
					imports := []string{
						registry.GetGoPkgRoot() + templates.GetModelPackageName(obj),
						registry.GetGoPkgRoot() + templates.GetMongoPackageName(obj),
						registry.GetGoPkgRoot() + "coded_error",
						registry.GetGoPkgRoot() + "actor_trace",
						registry.GetGoPkgRoot() + "permissions",
						registry.GetGoPkgRoot() + "mutation/mongocompiler",
						registry.GetGoPkgRoot() + "mutation",
						packageErrors,
						packageMongo,
						packageContext,
						"go.mongodb.org/mongo-driver/bson",
						"go.mongodb.org/mongo-driver/mongo/options",
						"go.mongodb.org/mongo-driver/mongo/readpref",
						packageBsonPrimitive,
					}

					refFields := obj.ListRefFields()
					for _, field := range refFields {
						if _, isList := field.ParseList(); !isList {
							continue
						}
						rootType, _, _ := field.ResolveRootType(registry)
						refObj, _ := registry.Get(rootType)
						imports = append(imports, registry.GetGoPkgRoot()+templates.GetModelPackageName(refObj))
					}
					return imports
				},
				"GetFieldDerefType": func(field types.Field) string {
					return getGoDerefType(field, registry, "Model")
				},
				"ToApiModelTransform": func(field types.Field) string {
					return fieldToApiModelTransform(field, registry)
				},
			}))
	}

	headerTmpl, err := newTmpl().Parse(commonHeaderGoTemplate)
	if err != nil {
		return nil, err
	}

	apiTmpl, err := newTmpl().Parse(objApiMongoGoTemplate)
	if err != nil {
		return nil, err
	}

	return func(ctx templates.GoTemplateContext) ([]byte, error) {
		var buf bytes.Buffer
		err := headerTmpl.Execute(&buf, ctx)
		if err != nil {
			return nil, err
		}
		err = apiTmpl.Execute(&buf, ctx)
		if err != nil {
			return nil, err
		}
		return format.Source(buf.Bytes())
	}, err
}
