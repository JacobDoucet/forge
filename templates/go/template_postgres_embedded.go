package model_template_go

import (
	"bytes"
	_ "embed"
	"fmt"
	"go/format"
	"maps"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"unicode/utf8"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed postgres_document/document.go.tmpl
var postgresDocumentSource string

//go:embed postgres_embedded/scalar.go.tmpl
var postgresEmbeddedTemplate string

type postgresDocumentPlan struct {
	Package, Directory, DocumentImport string
	Imports                            []string
	Fields                             []postgresRecordField
}

func planPostgresDocument(params GenParams, shape string) (postgresDocumentPlan, error) {
	obj, ok := params.Registry.Get(shape)
	// Generated actor traces have their own codec. Other container shapes will
	// become eligible when all their nested values have codecs.
	if !ok || obj.HasCollection() || shape == "ActorTrace" {
		return postgresDocumentPlan{}, nil
	}
	directory := templates.GetGoPackageDirname(obj)
	plan := postgresDocumentPlan{
		Package:        "postgres_embedded_" + directory,
		Directory:      directory,
		DocumentImport: params.PkgRoot + "internal/postgres_document",
	}
	imports := make(map[string]bool)
	for _, member := range obj.Fields {
		field := postgresRecordField{Name: member.Name, GoName: utils.UCC(member.Name), Required: member.Required}
		if !field.setScalarValue(params.Registry, member.Type) {
			return postgresDocumentPlan{}, nil
		}
		if !utf8.ValidString(member.Name) || strings.ContainsRune(member.Name, '\x00') {
			return postgresDocumentPlan{}, fmt.Errorf("embedded model %q has an invalid JSONB field name %q", shape, member.Name)
		}
		if field.Type == "time.Time" {
			imports["time"] = true
		}
		if field.EnumPackage != "" {
			imports[params.PkgRoot+field.EnumPackage] = true
		}
		if field.Codec != "" || field.EnumPackage != "" {
			imports[params.PkgRoot+"persistence/postgres_value"] = true
		}
		plan.Fields = append(plan.Fields, field)
	}
	plan.Imports = slices.Sorted(maps.Keys(imports))
	return plan, nil
}

func renderPostgresDocuments(outDir string, documents map[string]postgresDocumentPlan) ([]templates.OutFile, error) {
	if len(documents) == 0 {
		return nil, nil
	}
	shared, err := format.Source([]byte(postgresDocumentSource))
	if err != nil {
		return nil, err
	}
	tmpl, err := template.New("postgres_embedded").Funcs(template.FuncMap{"quote": strconv.Quote}).Parse(postgresEmbeddedTemplate)
	if err != nil {
		return nil, err
	}
	files := []templates.OutFile{{Path: outDir + "internal/postgres_document/document.go", Data: shared}}
	for _, model := range slices.Sorted(maps.Keys(documents)) {
		plan := documents[model]
		var out bytes.Buffer
		if err := tmpl.Execute(&out, plan); err != nil {
			return nil, fmt.Errorf("embedded model %q: %w", model, err)
		}
		source, err := format.Source(out.Bytes())
		if err != nil {
			return nil, fmt.Errorf("embedded model %q: %w", model, err)
		}
		path := outDir + "internal/postgres_embedded/" + plan.Directory + "/scalar.go"
		files = append(files, templates.OutFile{Path: path, Data: source})
	}
	return files, nil
}
