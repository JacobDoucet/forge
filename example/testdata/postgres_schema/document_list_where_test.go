package document_group_api

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/document"
	"example.com/forge-bootstrap-fixture/generated/document_group"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/document_group"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"github.com/jackc/pgx/v5"
)

func documentListFilterValue[T any](value T) *T { return &value }

func TestGeneratedDocumentListEmptiness(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "document_list_where")[record.StoreName]
	privileged := permissions.NewSuperActor()
	actor := &postgres_search_fixture.Worker{}
	table := store.Table(record.TableName)
	const missing = "000000000000000000000001"
	const null = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const single = "000000000000000000000004"
	const repeated = "000000000000000000000005"
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+" (id) VALUES ($1)", missing); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,profiles) VALUES
        ($1,NULL), ($2,'[]'), ($3,'[{"count":0}]'), ($4,'[{"count":0},{"count":0}]')`,
		null, empty, single, repeated); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		where document_group.WhereClause
		want  []string
	}{
		{"empty includes absence", document_group.WhereClause{ProfilesEmpty: documentListFilterValue(true)}, []string{missing, null, empty}},
		{"nonempty includes repeated documents", document_group.WhereClause{ProfilesEmpty: documentListFilterValue(false)}, []string{single, repeated}},
		{"root and empty", document_group.WhereClause{IdEq: documentListFilterValue(empty), ProfilesEmpty: documentListFilterValue(true)}, []string{empty}},
		{"contradictory root and empty", document_group.WhereClause{IdEq: documentListFilterValue(single), ProfilesEmpty: documentListFilterValue(true)}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter, args, err := preparePostgresSearchFilter(ctx, store, privileged, tc.where, 1)
			if err != nil {
				t.Fatal(err)
			}
			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::pg_catalog.bool AND "+filter+" ORDER BY id", append([]any{true}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v, err=%v", got, tc.want, err)
			}
			predicate, err := postgresSearchPredicate(tc.where)
			if err != nil {
				t.Fatal(err)
			}
			page, fields, total, err := record.ReadSearchPage(ctx, store, privileged, predicate, nil, nil, postgres_read.PageBounds{Limit: 2})
			if err != nil || total != int64(len(got)) || len(fields) != 0 || len(page) != min(len(got), 2) {
				t.Fatalf("page and filter disagreed: %+v, %v, %d, %v", page, fields, total, err)
			}
		})
	}

	for _, empty := range []bool{true, false} {
		where := document_group.WhereClause{ProfilesEmpty: documentListFilterValue(empty)}
		filter, args, err := preparePostgresSearchFilter(ctx, store, privileged, where, 1)
		if err != nil || len(args) != 0 {
			t.Fatalf("unexpected JSONB shape filter: %q, %v, %v", filter, args, err)
		}
		// Evaluate wrong root values without weakening the persisted list constraint.
		for _, malformed := range []string{`{"count":0}`, `null`} {
			var matched bool
			query := "SELECT " + filter + " FROM (SELECT '000000000000000000000001'::pg_catalog.text AS id, $1::pg_catalog.jsonb AS profiles) AS malformed"
			if err := store.Executor().QueryRow(ctx, query, malformed).Scan(&matched); err != nil || matched {
				t.Fatalf("malformed JSONB root matched empty=%t: %t, %v", empty, matched, err)
			}
		}
	}
	for _, tc := range []struct {
		selection []string
		sort      []postgres_read.SortTerm
	}{
		{selection: []string{"profiles"}},
		{sort: []postgres_read.SortTerm{{Field: "profiles"}}},
	} {
		rows, fields, total, err := record.ReadSearchPage(ctx, store, privileged, nil, tc.selection, tc.sort, postgres_read.PageBounds{Limit: 2})
		if rows != nil || fields != nil || total != 0 || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("document-list metadata widened projection or sort: %+v, %v, %d, %v", rows, fields, total, err)
		}
	}

	for _, tc := range []struct {
		name  string
		actor permissions.Actor
		where document_group.WhereClause
		want  error
	}{
		{"descendant role required for empty", actor, document_group.WhereClause{ProfilesEmpty: documentListFilterValue(true)}, core.ErrUnauthorized},
		{"descendant role required for nonempty", actor, document_group.WhereClause{ProfilesEmpty: documentListFilterValue(false)}, core.ErrUnauthorized},
		{"unsupported storage list", privileged, document_group.WhereClause{UnsupportedEmpty: documentListFilterValue(true)}, core.ErrUnsupported},
		{"nested list path", privileged, document_group.WhereClause{Profiles: &document.WhereClause{NullableTextEq: documentListFilterValue("value")}, ProfilesEmpty: documentListFilterValue(false)}, core.ErrUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sql, args, err := preparePostgresSearchFilter(ctx, store, tc.actor, tc.where, 0)
			if sql != "" || args != nil || !errors.Is(err, tc.want) {
				t.Fatalf("gated filter returned %q, %v, %v, want %v", sql, args, err, tc.want)
			}
		})
	}
}
