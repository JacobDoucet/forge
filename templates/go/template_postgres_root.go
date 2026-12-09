package model_template_go

import (
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"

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

type postgresRootOperations struct {
	selectByID, search, create, update                bool
	transportCreate, transportUpdate, transportDelete bool
	uniqueLookups                                     []postgresUniqueLookup
}

func (operations postgresRootOperations) validate(model types.Object, record postgresRecordPlan) error {
	var failures []error
	var paths []string
	for _, field := range model.Fields {
		if mutationProtected(model, field) {
			continue
		}
		// Collection and document assignments, reference keys and nontext
		// scalars are the shapes that can limit these clients.
		if field.Type != string(types.FieldTypeString) {
			paths = append(paths, field.Name)
		}
	}
	if len(paths) == 0 {
		paths = append(paths, "id")
	}
	shape := strings.Join(paths, ", ")
	unavailable := func(path, operation, reason string) {
		failures = append(failures, fmt.Errorf("PostgreSQL model %q, path %q, %s: %s", model.Name, path, operation, reason))
	}
	if !operations.selectByID {
		unavailable(shape, "SelectById", "the model shape has no authorized ID lookup")
	}
	if !operations.search {
		unavailable(shape, "Search", "the model shape cannot be fully projected and filtered")
	}
	if !operations.create {
		reason := "the model shape or ownership rule has no authorized insertion plan"
		switch {
		case record.HasArrays && record.HasMaps:
			reason = "native arrays and maps cannot be combined in Create"
		case record.HasDocuments && (record.HasArrays || record.HasMaps):
			reason = "documents cannot be combined with native arrays or maps in Create"
		case len(model.Abac) > 1:
			reason = "Create does not support multiple ownership attributes"
		case len(model.ListRefFields()) != 0:
			reason = "the model has reference operations outside authorized Create support"
		}
		unavailable(shape, "Create", reason)
	}
	if !operations.update {
		unavailable(shape, "Update", "the model shape has no authorized legacy assignment plan")
	}
	if model.HasAggregation() {
		unavailable(shape, "Aggregate", "the requested native aggregate is not implemented")
	}
	for _, method := range model.HTTP.Methods {
		supported := false
		switch strings.ToUpper(method) {
		case string(types.HttpGET):
			supported = operations.selectByID && operations.search
		case string(types.HttpPOST):
			supported = operations.transportCreate
		case string(types.HttpPATCH):
			supported = operations.transportUpdate
		case string(types.HttpDELETE):
			supported = operations.transportDelete
		}
		if !supported {
			unavailable(model.HTTP.Endpoint, "HTTP "+strings.ToUpper(method), "no authorized route for model fields "+shape)
		}
	}
	for _, method := range model.MCP.Methods {
		supported := false
		switch strings.ToUpper(method) {
		case string(types.MCPGet):
			supported = operations.selectByID
		case string(types.MCPSearch):
			supported = operations.search
		case string(types.MCPCreate):
			supported = operations.transportCreate
		case string(types.MCPUpdate):
			supported = operations.transportUpdate
		case string(types.MCPDelete):
			supported = operations.transportDelete
		}
		if !supported {
			unavailable(shape, "MCP "+strings.ToUpper(method), "no authorized tool for the model shape")
		}
	}
	for _, index := range templates.ListIndexes(model) {
		if !index.Unique || index.Name == "id" {
			continue
		}
		method := "SelectBy" + utils.UCC(index.Name)
		if !slices.ContainsFunc(operations.uniqueLookups, func(lookup postgresUniqueLookup) bool { return lookup.Method == method }) {
			var keys []string
			for _, field := range index.Fields {
				keys = append(keys, field.Name)
			}
			unavailable(strings.Join(keys, ", "), method, fmt.Sprintf("index %q cannot supply an authorized unique lookup; use lookup: false for a physical-only index", index.Name))
		}
	}
	return errors.Join(failures...)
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
