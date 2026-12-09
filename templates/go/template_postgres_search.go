package model_template_go

import (
	_ "embed"
	"strings"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
)

//go:embed postgres_search/filter.go.tmpl
var postgresSearchFilterTemplate string

func renderPostgresSearchFilter(params GenParams, model types.Object, predicate postgresPredicatePlan) ([]byte, error) {
	type searchOption struct {
		Access, Field, Comparison                               string
		Membership, Negated, Presence, ArrayEmpty, ArrayElement bool
		Nested, ListPresence                                    bool
		Children                                                []searchOption
	}
	type sortOption struct {
		Property, Field string
		Supported       bool
	}
	plan := struct {
		Package, Model, PkgRoot string
		TestSupport             bool
		Options                 []searchOption
		SortOptions             []sortOption
	}{Package: predicate.Package, Model: model.Name, PkgRoot: params.PkgRoot, TestSupport: params.postgresTestSupport}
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
	arrays := make(map[string]bool, len(predicate.SearchArrays))
	for _, field := range predicate.SearchArrays {
		arrays[field.Name] = true
	}
	documentLists := make(map[string]bool, len(predicate.SearchDocumentLists))
	for _, field := range predicate.SearchDocumentLists {
		documentLists[field.Name] = true
	}
	documents := make(map[string]bool, len(predicate.SearchDocuments))
	scalarMaps := make(map[string]bool)
	listScalarMembers, listScalarParents := make(map[string]bool), make(map[string]bool)
	for _, field := range predicate.SearchDocuments {
		if field.ListScalarMember {
			listScalarMembers[field.Name] = true
			parent, _, _ := strings.Cut(field.Name, ".")
			listScalarParents[parent] = true
		}
		if field.ProjectionOnly {
			continue
		}
		documents[field.Name] = len(field.Path) != 0
		if field.JSONMap {
			scalarMaps[field.Name] = true
		}
		if field.JSONList {
			if field.Encode != "" {
				arrays[field.Name] = true
			} else {
				documentLists[field.Name] = true
			}
		}
	}
	var options func(types.Object, string, string) []searchOption
	options = func(object types.Object, parent, access string) []searchOption {
		var result []searchOption
		for _, field := range object.ListFields() {
			name := mutationJoin(parent, field.Name)
			leaf, documentPath := documents[name]
			for _, option := range getWhereClause(field, params.Registry) {
				op := option.Operator
				next := searchOption{Access: access + "." + option.FormatSearchOptionName(), Field: name}
				if scalar[name] {
					next.Comparison = comparisons[op]
					next.Membership = op == SearchOperatorIn || op == SearchOperatorNotIn
					next.Negated = op == SearchOperatorNotIn
					next.Presence = name == "id" && op == SearchOperatorExists
				} else if arrays[name] {
					next.ArrayEmpty = op == SearchOperatorIsEmpty
					next.ListPresence = op == SearchOperatorExists && documentPath && leaf
					next.ArrayElement = op == SearchOperatorEqual || op == SearchOperatorNotEqual
					if !next.ArrayElement {
						next.Comparison = comparisons[op]
					}
					next.Membership = op == SearchOperatorIn || op == SearchOperatorNotIn
					next.Negated = op == SearchOperatorNotEqual || op == SearchOperatorNotIn
				} else if listScalarMembers[name] {
					next.Presence = op == SearchOperatorExists
					next.Comparison = comparisons[op]
					next.Membership = op == SearchOperatorIn || op == SearchOperatorNotIn
					next.Negated = op == SearchOperatorNotIn
				} else if op == SearchOperatorNestedObject && ((documentPath && !leaf) || listScalarParents[name]) {
					if child, ok := mutationEmbedded(field, params.Registry); ok {
						next.Nested = true
						next.Children = options(child, name, next.Access)
					}
				} else if documentLists[name] {
					next.ArrayEmpty = op == SearchOperatorIsEmpty
				} else if scalarMaps[name] {
					next.Presence = op == SearchOperatorExists
				} else if documentPath && leaf {
					next.Comparison = comparisons[op]
					next.Membership = op == SearchOperatorIn || op == SearchOperatorNotIn
					next.Negated = op == SearchOperatorNotIn
					next.Presence = op == SearchOperatorExists
				}
				result = append(result, next)
			}
		}
		return result
	}
	plan.Options = options(model, "", "where")
	for _, field := range templates.ListAllIndexFields(model) {
		plan.SortOptions = append(plan.SortOptions, sortOption{
			Property: field.FormatSortParam(), Field: field.Name, Supported: scalar[field.Name] || predicate.EmbeddedSorts[field.Name] != "",
		})
	}

	return renderPostgresTemplate("postgres_search_filter", postgresSearchFilterTemplate, plan)
}
