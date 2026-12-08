package nested_record_api

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/document"
	"example.com/forge-bootstrap-fixture/generated/document_link"
	"example.com/forge-bootstrap-fixture/generated/enum_state"
	"example.com/forge-bootstrap-fixture/generated/envelope"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/nested_record"
	"github.com/jackc/pgx/v5"
)

func nestedValue[T any](value T) *T { return &value }

func nestedWhere(leaf document.WhereClause) nested_record.WhereClause {
	return nested_record.WhereClause{Body: &envelope.WhereClause{Attached: &document_link.WhereClause{Document: &leaf}}}
}

func TestGeneratedLegacyNestedTextFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_where")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}

	const missingDocument = "000000000000000000000001"
	const missingLeaf = "000000000000000000000002"
	const explicitNull = "000000000000000000000003"
	const emptyText = "000000000000000000000004"
	const match = "000000000000000000000005"
	const other = "000000000000000000000006"
	const nullAncestor = "000000000000000000000007"
	const literal = "O'Reilly $3"
	table := store.Table(record.TableName)
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),
        ($2,'{"empty":{},"attached":{"document":{"count":0}}}'),
        ($3,'{"empty":{},"attached":{"document":{"count":0,"nullableText":null}}}'),
        ($4,'{"empty":{},"attached":{"document":{"count":0,"nullableText":""}}}'),
        ($5,'{"empty":{},"attached":{"document":{"count":0,"nullableText":"O''Reilly $3","privateText":"hidden"}}}'),
        ($6,'{"empty":{},"attached":{"document":{"count":0,"nullableText":"o''reilly $3"}}}'),
        ($7,'{"empty":{},"attached":null}')`,
		missingDocument, missingLeaf, explicitNull, emptyText, match, other, nullAncestor); err != nil {
		t.Fatal(err)
	}

	var nilList []string
	rootAndNested := nestedWhere(document.WhereClause{NullableTextIn: nestedValue([]string{literal, ""})})
	rootAndNested.IdEq = nestedValue(emptyText)
	for _, tc := range []struct {
		name  string
		where nested_record.WhereClause
		want  []string
	}{
		{"empty embedded clause", nested_record.WhereClause{Body: &envelope.WhereClause{}}, []string{missingDocument, missingLeaf, explicitNull, emptyText, match, other, nullAncestor}},
		{"equality", nestedWhere(document.WhereClause{NullableTextEq: nestedValue(literal)}), []string{match}},
		{"membership", nestedWhere(document.WhereClause{NullableTextIn: nestedValue([]string{literal, ""})}), []string{emptyText, match}},
		{"same-leaf conjunction", nestedWhere(document.WhereClause{NullableTextEq: nestedValue(literal), NullableTextIn: nestedValue([]string{literal, ""})}), []string{match}},
		{"contradictory same-leaf conjunction", nestedWhere(document.WhereClause{NullableTextEq: nestedValue(literal), NullableTextIn: nestedValue([]string{""})}), nil},
		{"empty list", nestedWhere(document.WhereClause{NullableTextIn: nestedValue([]string{})}), nil},
		{"nil list", nestedWhere(document.WhereClause{NullableTextIn: &nilList}), nil},

		{"present includes explicit null", nestedWhere(document.WhereClause{NullableTextExists: nestedValue(true)}), []string{explicitNull, emptyText, match, other}},
		{"missing excludes explicit null", nestedWhere(document.WhereClause{NullableTextExists: nestedValue(false)}), []string{missingDocument, missingLeaf, nullAncestor}},
		{"present and equal", nestedWhere(document.WhereClause{NullableTextExists: nestedValue(true), NullableTextEq: nestedValue(literal)}), []string{match}},
		{"missing and equal", nestedWhere(document.WhereClause{NullableTextExists: nestedValue(false), NullableTextEq: nestedValue(literal)}), nil},
		{"root and nested conjunction", rootAndNested, []string{emptyText}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter, args, err := preparePostgresSearchFilter(ctx, store, actor, tc.where, 1)
			if err != nil || strings.Contains(filter, literal) || strings.Contains(filter, "nullableText") {
				t.Fatalf("unsafe or invalid filter %q: %v", filter, err)
			}
			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::pg_catalog.bool AND "+filter+" ORDER BY id", append([]any{true}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v, err=%v", got, tc.want, err)
			}
		})
	}
	filter, args, err := preparePostgresSearchFilter(ctx, store, actor, nestedWhere(document.WhereClause{NullableTextExists: nestedValue(true)}), 1)
	if err != nil || len(args) != 1 || !strings.Contains(filter, "$2::pg_catalog.text[]") {
		t.Fatalf("nested presence must bind its path without a scalar operand: %q, %v, %v", filter, args, err)
	}

	for _, tc := range []struct {
		name  string
		where nested_record.WhereClause
		err   error
	}{
		{"hidden leaf", nestedWhere(document.WhereClause{PrivateTextEq: nestedValue("hidden")}), core.ErrUnauthorized},
		{"hidden leaf exists", nestedWhere(document.WhereClause{PrivateTextExists: nestedValue(true)}), core.ErrUnauthorized},
		{"hidden leaf missing", nestedWhere(document.WhereClause{PrivateTextExists: nestedValue(false)}), core.ErrUnauthorized},
		{"hidden leaf with empty membership", nestedWhere(document.WhereClause{PrivateTextIn: nestedValue([]string{})}), core.ErrUnauthorized},
		{"unsupported sibling", nestedWhere(document.WhereClause{NullableTextIn: nestedValue([]string{}), StateEq: nestedValue(enum_state.Draft)}), core.ErrUnsupported},
		{"unsupported operator", nestedWhere(document.WhereClause{NullableTextNe: nestedValue("other")}), core.ErrUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter, args, err := preparePostgresSearchFilter(ctx, store, actor, tc.where, 0)
			if filter != "" || args != nil || !errors.Is(err, tc.err) {
				t.Fatalf("invalid nested WhereClause returned %q, %v, %v", filter, args, err)
			}
		})
	}
}
