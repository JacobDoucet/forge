package postgres

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/JacobDoucet/forge/types"
	"gopkg.in/yaml.v3"
)

type predicateOperator string

const (
	opEqual        predicateOperator = "="
	opNotEqual     predicateOperator = "<>"
	opLess         predicateOperator = "<"
	opLessEqual    predicateOperator = "<="
	opGreater      predicateOperator = ">"
	opGreaterEqual predicateOperator = ">="
	opPresent      predicateOperator = "IS NOT NULL"
	opMissing      predicateOperator = "IS NULL"
)

type indexPredicate struct {
	Column   Identifier
	Operator predicateOperator
	Kind     ColumnKind
	Text     string
	Integer  int64
	Boolean  bool
}

func planIndexPredicates(columns map[string]Column, spec types.Index) ([]indexPredicate, error) {
	terms, err := spec.Predicates()
	if err != nil || len(terms) == 0 {
		return nil, err
	}
	predicates := make([]indexPredicate, 0, len(terms))
	for _, term := range terms {
		column, ok := columns[term.Field]
		if !ok || column.Array || !predicateKindSupported(column.Kind) {
			return nil, fmt.Errorf("where field %q must name a supported top-level scalar column", term.Field)
		}
		predicate, err := planIndexPredicate(column, term)
		if err != nil {
			return nil, fmt.Errorf("where field %q: %w", term.Field, err)
		}
		predicates = append(predicates, predicate)
	}
	return predicates, nil
}

func predicateKindSupported(kind ColumnKind) bool {
	switch kind {
	case Boolean, Text, TextEnum, Int32, Int64:
		return true
	default:
		return false
	}
}

func planIndexPredicate(column Column, term types.IndexPredicate) (indexPredicate, error) {
	operator := parsePredicateOperator(term.Op)
	predicate := indexPredicate{Column: column.Name, Kind: column.Kind, Operator: operator}
	if operator == "" {
		return indexPredicate{}, fmt.Errorf("unsupported predicate operator %q", term.Op)
	}
	if operator == opPresent || operator == opMissing {
		if term.Value.Kind != 0 {
			return indexPredicate{}, fmt.Errorf("operator %q takes no value", term.Op)
		}
		return predicate, nil
	}
	if term.Value.Kind != yaml.ScalarNode {
		return indexPredicate{}, fmt.Errorf("operator %q requires a typed scalar value", term.Op)
	}
	switch column.Kind {
	case Boolean:
		if operator != opEqual && operator != opNotEqual {
			return indexPredicate{}, fmt.Errorf("operator %q is unsupported for boolean columns", term.Op)
		}
		if term.Value.ShortTag() != "!!bool" || term.Value.Decode(&predicate.Boolean) != nil {
			return indexPredicate{}, fmt.Errorf("expected a boolean value")
		}
	case Text, TextEnum:
		if term.Value.ShortTag() != "!!str" || !utf8.ValidString(term.Value.Value) || strings.ContainsRune(term.Value.Value, '\x00') {
			return indexPredicate{}, fmt.Errorf("expected a PostgreSQL text value")
		}
		if column.Kind == TextEnum && !slices.Contains(column.EnumValues, term.Value.Value) {
			return indexPredicate{}, fmt.Errorf("value %q is not a declared enum value", term.Value.Value)
		}
		predicate.Text = term.Value.Value
	case Int32, Int64:
		if term.Value.ShortTag() != "!!int" || term.Value.Decode(&predicate.Integer) != nil ||
			(column.Kind == Int32 && (predicate.Integer < math.MinInt32 || predicate.Integer > math.MaxInt32)) {
			return indexPredicate{}, fmt.Errorf("expected an in-range integer value")
		}
	}
	return predicate, nil
}

func parsePredicateOperator(op string) predicateOperator {
	switch op {
	case "eq":
		return opEqual
	case "ne":
		return opNotEqual
	case "lt":
		return opLess
	case "lte":
		return opLessEqual
	case "gt":
		return opGreater
	case "gte":
		return opGreaterEqual
	case "present":
		return opPresent
	case "missing":
		return opMissing
	default:
		return ""
	}
}

func renderIndexWhere(predicates []indexPredicate) string {
	if len(predicates) == 0 {
		return ""
	}
	terms := make([]string, 0, len(predicates))
	for _, predicate := range predicates {
		name := predicate.Column.SQL()
		if predicate.Operator == opPresent || predicate.Operator == opMissing {
			terms = append(terms, "("+name+" "+string(predicate.Operator)+")")
			continue
		}
		var value string
		switch predicate.Kind {
		case Boolean:
			value = "false"
			if predicate.Boolean {
				value = "true"
			}
		case Text, TextEnum:
			value = quoteText(predicate.Text)
		case Int32:
			value = "(" + strconv.FormatInt(predicate.Integer, 10) + ")::pg_catalog.int4"
		case Int64:
			value = "(" + strconv.FormatInt(predicate.Integer, 10) + ")::pg_catalog.int8"
		}
		terms = append(terms, "("+name+" OPERATOR(pg_catalog."+string(predicate.Operator)+") "+value+")")
	}
	return " WHERE " + strings.Join(terms, " AND ")
}
