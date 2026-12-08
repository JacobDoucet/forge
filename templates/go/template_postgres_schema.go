package model_template_go

import (
	_ "embed"

	"github.com/JacobDoucet/forge/internal/postgres"
	"github.com/JacobDoucet/forge/types"
)

//go:embed postgres_schema/schema.go.tmpl
var postgresBootstrapTemplate string

//go:embed postgres_binding/binding.go.tmpl
var postgresBindingTemplate string

//go:embed postgres_value/value.go.tmpl
var postgresValueSource string

func renderPostgresBootstrap(registry types.Registry, pkgRoot string) (schema, bindings []byte, err error) {
	stores, err := postgres.RenderDDL(registry)
	if err != nil || len(stores) == 0 {
		return nil, nil, err
	}
	schema, err = renderPostgresTemplate("postgres_schema", postgresBootstrapTemplate, struct {
		Stores        []postgres.StoreDDL
		BindingImport string
	}{stores, pkgRoot + "internal/postgres_binding"})
	if err != nil {
		return nil, nil, err
	}
	bindings, err = renderPostgresTemplate("postgres_binding", postgresBindingTemplate, stores)
	return schema, bindings, err
}
