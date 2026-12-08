package model_template_go

import (
	_ "embed"
	"maps"
	"slices"
)

//go:embed postgres_patch/fields.go.tmpl
var postgresPatchFieldsTemplate string

//go:embed postgres_patch/model_fields.go.tmpl
var postgresMutationFieldsTemplate string

//go:embed postgres_patch/legacy_update.go.tmpl
var postgresLegacyUpdateTemplate string

//go:embed postgres_patch/client.go.tmpl
var postgresMutationClientTemplate string

func renderPostgresMutationFields(p postgresPredicatePlan) ([]byte, error) {
	type descriptor struct {
		Name, Accessor, GoType, Constructor, Capability string
	}
	plan := struct {
		Package, Model, PkgRoot string
		Imports                 []string
		Fields                  []descriptor
	}{Package: p.Package, Model: p.Model, PkgRoot: p.PkgRoot}
	imports := make(map[string]bool)
	for _, field := range p.Fields {
		if field.EnumPackage != "" {
			imports[p.PkgRoot+field.EnumPackage] = true
		}
		if field.GoType == "time.Time" {
			imports["time"] = true
		}
		d := descriptor{Name: field.Name, Accessor: field.Accessor, GoType: field.GoType}
		if field.Ordered {
			d.Constructor, d.Capability = "ReadOrderedField", "OrderedGuard"
			if field.Writable {
				d.Constructor, d.Capability = "OrderedField", "OrderedPatchField"
			}
		} else {
			d.Constructor, d.Capability = "ReadScalarField", "ScalarGuard"
			if field.Writable {
				d.Constructor, d.Capability = "ScalarField", "ScalarPatchField"
			}
		}
		if field.Writable && !field.Required {
			d.Constructor = "Optional" + d.Constructor
			d.Capability = "Optional" + d.Capability
		}
		plan.Fields = append(plan.Fields, d)
	}
	plan.Imports = slices.Sorted(maps.Keys(imports))
	return renderPostgresTemplate("postgres_mutation_fields", postgresMutationFieldsTemplate, plan)
}
