package model_template_go

import (
	_ "embed"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
)

//go:embed postgres_search/filter.go.tmpl
var postgresSearchFilterTemplate string

func renderPostgresSearchFilter(params GenParams, model types.Object, predicate postgresPredicatePlan) ([]byte, error) {
	type searchOption struct {
		Property, Field                 string
		Comparison, Membership, Negated bool
	}
	type sortOption struct {
		Property, Field string
		Supported       bool
	}
	plan := struct {
		Package, Model, PkgRoot string
		Options                 []searchOption
		SortOptions             []sortOption
	}{Package: predicate.Package, Model: model.Name, PkgRoot: params.PkgRoot}
	scalar := make(map[string]bool, len(predicate.Fields))
	for _, field := range predicate.Fields {
		scalar[field.Name] = true
	}
	for _, field := range model.ListFields() {
		for _, option := range getWhereClause(field, params.Registry) {
			op := option.Operator
			plan.Options = append(plan.Options, searchOption{
				Property:   option.FormatSearchOptionName(),
				Field:      field.Name,
				Comparison: scalar[field.Name] && (op == SearchOperatorEqual || op == SearchOperatorNotEqual),
				Membership: scalar[field.Name] && (op == SearchOperatorIn || op == SearchOperatorNotIn),
				Negated:    op == SearchOperatorNotEqual || op == SearchOperatorNotIn,
			})
		}
	}
	for _, field := range templates.ListAllIndexFields(model) {
		plan.SortOptions = append(plan.SortOptions, sortOption{
			Property: field.FormatSortParam(), Field: field.Name, Supported: scalar[field.Name],
		})
	}

	return renderPostgresTemplate("postgres_search_filter", postgresSearchFilterTemplate, plan)
}
