package model_template_go

import (
	_ "embed"

	"github.com/JacobDoucet/forge/types"
)

//go:embed postgres_search/filter.go.tmpl
var postgresSearchFilterTemplate string

func renderPostgresSearchFilter(params GenParams, model types.Object, predicate postgresPredicatePlan) ([]byte, error) {
	type searchOption struct {
		Property, Field string
		Equal, In       bool
	}
	plan := struct {
		Package, Model, PkgRoot string
		Options                 []searchOption
	}{Package: predicate.Package, Model: model.Name, PkgRoot: params.PkgRoot}
	scalar := make(map[string]bool, len(predicate.Fields))
	for _, field := range predicate.Fields {
		scalar[field.Name] = true
	}
	for _, field := range model.ListFields() {
		for _, option := range getWhereClause(field, params.Registry) {
			plan.Options = append(plan.Options, searchOption{
				Property: option.FormatSearchOptionName(),
				Field:    field.Name,
				Equal:    scalar[field.Name] && option.Operator == SearchOperatorEqual,
				In:       scalar[field.Name] && option.Operator == SearchOperatorIn,
			})
		}
	}
	return renderPostgresTemplate("postgres_search_filter", postgresSearchFilterTemplate, plan)
}
