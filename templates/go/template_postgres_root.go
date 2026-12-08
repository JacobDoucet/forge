package model_template_go

import (
	_ "embed"
	"slices"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed api/postgres.go.tmpl
var postgresRootTemplate string

//go:embed postgres_patch/client_factory.go.tmpl
var postgresClientFactoryTemplate string

type postgresRootModel struct {
	Model, Package, Store string
}

func hasPostgresRootLookups(model types.Object, lookups []postgresUniqueLookup) bool {
	for _, index := range templates.ListIndexes(model) {
		if !index.Unique || index.Name == "id" {
			continue
		}
		method := "SelectBy" + utils.UCC(index.Name)
		if !slices.ContainsFunc(lookups, func(lookup postgresUniqueLookup) bool { return lookup.Method == method }) {
			return false
		}
	}
	return true
}

func renderPostgresRootClient(params GenParams, models []postgresRootModel, mixed bool) ([]templates.OutFile, error) {
	root, err := renderPostgresTemplate("postgres_root", postgresRootTemplate, struct {
		PkgRoot string
		Models  []postgresRootModel
		Mixed   bool
	}{PkgRoot: params.PkgRoot, Models: models, Mixed: mixed})
	if err != nil {
		return nil, err
	}
	files := []templates.OutFile{{Path: params.OutDir + "api/postgres.go", Data: root}}
	for _, model := range models {
		source, err := renderPostgresTemplate("postgres_client_factory", postgresClientFactoryTemplate, struct {
			PkgRoot, Package string
		}{PkgRoot: params.PkgRoot, Package: model.Package})
		if err != nil {
			return nil, err
		}
		files = append(files, templates.OutFile{Path: params.OutDir + model.Package + "_api/postgres_factory.go", Data: source})
	}
	return files, nil
}
