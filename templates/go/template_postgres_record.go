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

	"github.com/JacobDoucet/forge/internal/postgres"
	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed postgres_record/scalar.go.tmpl
var postgresScalarTemplate string

//go:embed postgres_array/array.go.tmpl
var postgresArraySource string

//go:embed postgres_trace/trace.go.tmpl
var postgresTraceTemplate string

func renderPostgresActorTrace(pkgRoot string) ([]byte, error) {
	tmpl, err := template.New("postgres_trace").Funcs(template.FuncMap{"quote": strconv.Quote}).Parse(postgresTraceTemplate)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, pkgRoot); err != nil {
		return nil, err
	}
	return format.Source(out.Bytes())
}

type postgresScalarField struct {
	Name, GoName, Type, Codec, EnumPackage string
	Required, Array                        bool
}

type postgresScalarRecord struct {
	Package, ValuesImport, Table, Columns string
	Imports                               []string
	Fields                                []postgresScalarField
	HasArrays, HasScalars                 bool
}

func renderPostgresRecords(params GenParams) ([]templates.OutFile, error) {
	tables, err := postgres.Plan(params.Registry)
	if err != nil {
		return nil, err
	}
	tmpl, err := template.New("postgres_record").Funcs(template.FuncMap{"quote": strconv.Quote}).Parse(postgresScalarTemplate)
	if err != nil {
		return nil, err
	}
	var files []templates.OutFile
	var hasArrays bool
	for _, table := range tables {
		record, err := planPostgresScalarRecord(params, table)
		if err != nil {
			return nil, fmt.Errorf("model %q: %w", table.Model, err)
		}
		var out bytes.Buffer
		if err := tmpl.Execute(&out, record); err != nil {
			return nil, fmt.Errorf("model %q: %w", table.Model, err)
		}
		source, err := format.Source(out.Bytes())
		if err != nil {
			return nil, fmt.Errorf("model %q: %w", table.Model, err)
		}
		path := params.OutDir + "internal/postgres_record/" + record.Package + "/scalar.go"
		files = append(files, templates.OutFile{Path: path, Data: source})
		hasArrays = hasArrays || record.HasArrays
	}
	if hasArrays {
		source, err := format.Source([]byte(postgresArraySource))
		if err != nil {
			return nil, fmt.Errorf("format array codec: %w", err)
		}
		files = append(files, templates.OutFile{Path: params.OutDir + "internal/postgres_array/array.go", Data: source})
	}
	return files, nil
}

func planPostgresScalarRecord(params GenParams, table postgres.Table) (postgresScalarRecord, error) {
	obj, ok := params.Registry.Get(table.Model)
	if !ok {
		return postgresScalarRecord{}, fmt.Errorf("missing model in registry")
	}
	record := postgresScalarRecord{
		Package:      templates.GetGoPackageDirname(obj),
		ValuesImport: params.PkgRoot + "persistence/postgres_value",
		Table:        table.Name.SQL(),
	}
	fieldTypes := make(map[string]string, len(obj.Fields))
	for _, field := range obj.Fields {
		fieldTypes[field.Name] = field.Type
	}
	imports := make(map[string]bool)
	var columns []string
	for _, column := range table.Columns {
		name := column.Name.String()
		field := postgresScalarField{Name: name, GoName: utils.UCC(name), Required: column.Required, Array: column.Array}
		switch column.Kind {
		case postgres.CanonicalID:
			columns = append(columns, column.Name.SQL())
			continue
		case postgres.Boolean:
			field.Type = "bool"
		case postgres.Text:
			field.Type, field.Codec = "string", "Text"
		case postgres.Int32:
			field.Type = "int32"
		case postgres.Int64:
			field.Type = "int64"
		case postgres.Timestamp:
			field.Type, field.Codec = "time.Time", "Timestamp"
			imports["time"] = true
		case postgres.TextEnum:
			enum, ok := params.Registry.GetEnum(fieldTypes[name])
			if !ok {
				return postgresScalarRecord{}, fmt.Errorf("column %q has no registered enum", name)
			}
			field.EnumPackage = templates.GetGoEnumPackageDirname(enum)
			field.Type = field.EnumPackage + ".Value"
			imports[params.PkgRoot+field.EnumPackage] = true
		case postgres.ReferenceID, postgres.JSONObject, postgres.JSONObjectList:
			continue
		default:
			return postgresScalarRecord{}, fmt.Errorf("column %q has unrecognized PostgreSQL storage kind %d", name, column.Kind)
		}
		if field.Array {
			record.HasArrays = true
			imports["slices"] = true
			imports[params.PkgRoot+"internal/postgres_array"] = true
		} else {
			record.HasScalars = true
		}
		record.Fields = append(record.Fields, field)
		columns = append(columns, column.Name.SQL())
	}
	record.Columns = strings.Join(columns, ", ")
	record.Imports = slices.Sorted(maps.Keys(imports))
	return record, nil
}
