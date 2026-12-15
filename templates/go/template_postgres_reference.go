package model_template_go

import (
	_ "embed"
	"fmt"

	"github.com/JacobDoucet/forge/internal/postgres"
	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed postgres_read/reference.go.tmpl
var postgresReferenceTemplate string

type postgresReferencePlan struct {
	PkgRoot, Method, Source, Target, LinkField, LinkColumn string
}

func renderPostgresReferences(params GenParams, tables []postgres.Table) ([]templates.OutFile, error) {
	type tableKey struct{ store, table string }
	models := make(map[tableKey]string, len(tables))
	for _, table := range tables {
		models[tableKey{table.Store, table.Name.String()}] = table.Model
	}

	var files []templates.OutFile
	for _, table := range tables {
		for _, column := range table.Columns {
			if column.Kind != postgres.ReferenceID {
				continue
			}
			targetModel := models[tableKey{table.Store, column.References.String()}]
			if targetModel == "" {
				return nil, fmt.Errorf("model %q field %q: missing same-store reference target", table.Model, column.Name.String())
			}
			source, _ := params.Registry.Get(table.Model)
			target, _ := params.Registry.Get(targetModel)
			plan := postgresReferencePlan{
				PkgRoot: params.PkgRoot, Method: "Lookup" + utils.UCC(table.Model) + "_" + utils.UCC(column.Name.String()),
				Source: templates.GetGoPackageDirname(source), Target: templates.GetGoPackageDirname(target),
				LinkField: column.Name.String(), LinkColumn: column.Name.SQL(),
			}
			file, err := renderPostgresTemplate("postgres_reference", postgresReferenceTemplate, plan)
			if err != nil {
				return nil, fmt.Errorf("model %q field %q: render PostgreSQL reference read: %w", table.Model, plan.LinkField, err)
			}
			// A hyphen separates the Go package name from the exact field name.
			// A fixed suffix prevents Go interpreting an alias as a build constraint.
			files = append(files, templates.OutFile{
				Path: params.OutDir + "internal/postgres_reference/" + plan.Source + "-" + plan.LinkField + "_lookup.go",
				Data: file,
			})
		}
	}
	return files, nil
}
