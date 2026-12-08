package model_template_go

import _ "embed"

//go:embed postgres_delete/delete.go.tmpl
var postgresDeleteTemplate string

//go:embed postgres_delete/model.go.tmpl
var postgresDeleteModelTemplate string

//go:embed postgres_delete/client.go.tmpl
var postgresDeleteClientTemplate string
