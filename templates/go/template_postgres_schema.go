package model_template_go

import (
	"bytes"
	_ "embed"
	"go/format"
	"text/template"

	"github.com/JacobDoucet/forge/internal/postgres"
	"github.com/JacobDoucet/forge/types"
)

//go:embed postgres_schema/schema.go.tmpl
var postgresBootstrapTemplate string

//go:embed postgres_value/value.go.tmpl
var postgresValueSource string

func renderPostgresBootstrap(registry types.Registry) ([]byte, error) {
	stores, err := postgres.RenderDDL(registry)
	if err != nil || len(stores) == 0 {
		return nil, err
	}
	tmpl, err := template.New("postgres_schema").Parse(postgresBootstrapTemplate)
	if err != nil {
		return nil, err
	}
	var output bytes.Buffer
	if err := tmpl.Execute(&output, stores); err != nil {
		return nil, err
	}
	return format.Source(output.Bytes())
}
