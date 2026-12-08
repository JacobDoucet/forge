package model_template_go

import _ "embed"

//go:embed postgres_read/read.go.tmpl
var postgresReadTemplate string

//go:embed postgres_read/model.go.tmpl
var postgresReadModelTemplate string

//go:embed postgres_read/client.go.tmpl
var postgresLookupClientTemplate string
