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
		Property, Field, Comparison string
		Membership, Negated         bool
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
	comparisons := map[SearchOperator]string{
		SearchOperatorEqual:              "Eq",
		SearchOperatorNotEqual:           "Ne",
		SearchOperatorGreaterThan:        "Gt",
		SearchOperatorGreaterThanOrEqual: "Gte",
		SearchOperatorLessThan:           "Lt",
		SearchOperatorLessThanOrEqual:    "Lte",
	}
	for _, field := range model.ListFields() {
		for _, option := range getWhereClause(field, params.Registry) {
			op := option.Operator
			next := searchOption{Property: option.FormatSearchOptionName(), Field: field.Name}
			if scalar[field.Name] {
				next.Comparison = comparisons[op]
				next.Membership = op == SearchOperatorIn || op == SearchOperatorNotIn
				next.Negated = op == SearchOperatorNotIn
			}
			plan.Options = append(plan.Options, next)
		}
	}
	for _, field := range templates.ListAllIndexFields(model) {
		plan.SortOptions = append(plan.SortOptions, sortOption{
			Property: field.FormatSortParam(), Field: field.Name, Supported: scalar[field.Name],
		})
	}

	return renderPostgresTemplate("postgres_search_filter", postgresSearchFilterTemplate, plan)
}
