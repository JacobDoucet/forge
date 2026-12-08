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
	HasMaps                            bool
}

func planPostgresDocument(params GenParams, shape string, documents map[string]postgresDocumentPlan) (postgresDocumentPlan, error) {
	if planned, ok := documents[shape]; ok {
		return planned, nil
	}
	pending := make(map[string]postgresDocumentPlan)
	plan, err := planEmbeddedObject(params, shape, documents, pending)
	if err != nil || plan.Package == "" {
		return plan, err
	}
	// Publish dependencies only after a record can use the complete shape.
	maps.Copy(documents, pending)
	return plan, nil
}

func planEmbeddedObject(params GenParams, shape string, documents, pending map[string]postgresDocumentPlan) (postgresDocumentPlan, error) {
	if planned, ok := documents[shape]; ok {
		return planned, nil
	}
	if planned, ok := pending[shape]; ok {
		return planned, nil
	}
	obj, ok := params.Registry.Get(shape)
	// PostgreSQL schema planning has already checked for cyclic object graphs.
	// Generated actor traces use a separate codec.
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
		field := postgresRecordField{Name: member.Name, GoName: utils.UCC(member.Name), LogicalType: member.Type, Required: member.Required}
		memberShape := member.Type
		if value, isMap := member.ParseKeyVal(); isMap {
			memberShape, field.Map = value, true
		} else if element, isList := member.ParseList(); isList {
			memberShape, field.DocumentList = element, true
		}
		if !field.setScalarValue(params.Registry, memberShape) {
			child, err := planEmbeddedObject(params, memberShape, documents, pending)
			if err != nil {
				return postgresDocumentPlan{}, fmt.Errorf("embedded model %q field %q: %w", shape, member.Name, err)
			}
			if child.Package == "" {
				return postgresDocumentPlan{}, nil
			}
			field.DocumentPackage = child.Package
			field.Type = child.Package + ".Record"
			imports[params.PkgRoot+"internal/postgres_embedded/"+child.Directory] = true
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
		if field.Map {
			plan.HasMaps = true
			imports[params.PkgRoot+"internal/postgres_json_map"] = true
		}
		plan.Fields = append(plan.Fields, field)
	}
	plan.Imports = slices.Sorted(maps.Keys(imports))
	pending[shape] = plan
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
