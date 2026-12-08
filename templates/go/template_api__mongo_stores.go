package model_template_go

import (
	"bytes"
	_ "embed"
	"go/format"
	"text/template"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
)

//go:embed api/mongo_stores.go.tmpl
var apiMongoStoresTemplate string

func newNamedMongoApiGenerator(stores []string, mixed bool) func(types.Registry) (templates.GoGeneratorFunc, error) {
	return func(registry types.Registry) (templates.GoGeneratorFunc, error) {
		var objects []types.Object
		imports := []string{packageContext, packageFmt, packageMongo}
		for _, obj := range registry.ListObjects() {
			if obj.HasCollectionType(types.CollectionTypeMongo) {
				objects = append(objects, obj)
				imports = append(imports, registry.GetGoPkgRoot()+templates.GetApiPackageName(obj), registry.GetGoPkgRoot()+templates.GetMongoPackageName(obj))
			}
		}
		funcs := templates.NewTemplateFuncs(registry, template.FuncMap{
			"GetPackageName":     func(types.Object) string { return "api" },
			"GetImports":         func(types.Object) []string { return imports },
			"ListStoreNames":     func() []string { return stores },
			"HasPostgres":        func() bool { return mixed },
			"ListMongoObjects":   func() []types.Object { return objects },
			"GetCollectionStore": func(obj types.Object) string { return obj.Collection[0].Store },
		})
		tmpl, err := template.New("named_mongo_api").Funcs(funcs).Parse(commonHeaderGoTemplate + apiMongoStoresTemplate)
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
}
