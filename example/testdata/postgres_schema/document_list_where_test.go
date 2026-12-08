package document_group_api

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/document"
	"example.com/forge-bootstrap-fixture/generated/document_group"
	"example.com/forge-bootstrap-fixture/generated/enum_state"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_document"
	embedded "example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/document"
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
		{selection: []string{"unsupported"}},
		{selection: []string{"profiles.unknown"}},
		{sort: []postgres_read.SortTerm{{Field: "profiles"}}},
	} {
		rows, fields, total, err := record.ReadSearchPage(ctx, store, privileged, nil, tc.selection, tc.sort, postgres_read.PageBounds{Limit: 2})
		if rows != nil || fields != nil || total != 0 || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("document-list metadata widened unsupported projection or sort: %+v, %v, %d, %v", rows, fields, total, err)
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
		{"unsupported enum list member", privileged, document_group.WhereClause{Profiles: &document.WhereClause{StateEq: documentListFilterValue(enum_state.Value("ready"))}, ProfilesEmpty: documentListFilterValue(false)}, core.ErrUnsupported},
		{"unsupported enum list member bound", privileged, document_group.WhereClause{Profiles: &document.WhereClause{StateGt: documentListFilterValue(enum_state.Value("draft"))}}, core.ErrUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sql, args, err := preparePostgresSearchFilter(ctx, store, tc.actor, tc.where, 0)
			if sql != "" || args != nil || !errors.Is(err, tc.want) {
				t.Fatalf("gated filter returned %q, %v, %v, want %v", sql, args, err, tc.want)
			}
		})
	}
}

func TestGeneratedWholeDocumentCollectionProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_collection_projection", trace)[record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	super := permissions.NewSuperActor()
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const present = "000000000000000000000003"
	const protected = "private"
	table := store.Table(record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+`
        (id,entries,profiles)
        VALUES ($1,NULL,NULL),($2,'{}','[]'),
              ($3,'{"null":null,"key":{"count":0,"privateText":"private"}}',
               '[{"count":0,"nullableText":null},{"count":1,"privateText":"private"},{"count":0,"nullableText":null}]')`, absent, empty, present)
	if err != nil {
		t.Fatal(err)
	}
	selection := []string{"entries", "profiles"}
	bounds := postgres_read.PageBounds{Limit: 3}
	rows, fields, total, err := record.ReadSearchPage(ctx, store, worker, nil, selection, nil, bounds)
	if err != nil || total != 3 || len(rows) != 3 || len(fields) != 0 ||
		rows[2].Entries != nil || rows[2].Profiles != nil || strings.Contains(trace.Statement, `"entries"`) || strings.Contains(trace.Statement, `"profiles"`) {
		t.Fatalf("descendant permissions leaked collections: %+v, %v, %d, %v, SQL %q", rows, fields, total, err, trace.Statement)
	}
	rows, fields, total, err = record.ReadSearchPage(ctx, store, super, nil, selection, nil, bounds)
	if err != nil || total != 3 || len(rows) != 3 || !slices.Equal(fields, selection) ||
		rows[0].Id != absent || rows[0].Entries != nil || rows[0].Profiles != nil ||
		rows[1].Id != empty || rows[1].Entries == nil || len(rows[1].Entries) != 0 || rows[1].Profiles == nil || len(rows[1].Profiles) != 0 {
		t.Fatalf("collection absence or emptiness changed: %+v, %v, %d, %v", rows, fields, total, err)
	}
	zero := embedded.Record{
		Count:        postgres_document.Present(documentListFilterValue(int64(0))),
		NullableText: postgres_document.Present[string](nil),
	}
	withPrivate := embedded.Record{
		Count:       postgres_document.Present(documentListFilterValue(int64(1))),
		PrivateText: postgres_document.Present(documentListFilterValue(protected)),
	}
	mapped := withPrivate
	mapped.Count = zero.Count
	if rows[2].Id != present || !reflect.DeepEqual(rows[2].Profiles, []embedded.Record{zero, withPrivate, zero}) ||
		!reflect.DeepEqual(rows[2].Entries, map[string]*embedded.Record{"null": nil, "key": &mapped}) {
		t.Fatalf("collection values or ordering changed: %+v", rows[2])
	}

	predicate, err := postgresSearchPredicate(document_group.WhereClause{ProfilesEmpty: documentListFilterValue(false)})
	if err != nil {
		t.Fatal(err)
	}
	rows, fields, total, err = record.ReadSearchPage(ctx, store, super, predicate, selection, nil, bounds)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Id != present || !slices.Equal(fields, selection) || len(rows[0].Profiles) != 3 {
		t.Fatalf("emptiness filter disagreed with the projection: %+v, %v, %d, %v", rows, fields, total, err)
	}
	for _, tc := range []struct{ field, invalid string }{
		{"entries", `{"key":{"count":false}}`},
		{"profiles", `[{"count":false}]`},
	} {
		t.Run(tc.field, func(t *testing.T) {
			column := pgx.Identifier{tc.field}.Sanitize()
			if _, err := store.Executor().Exec(ctx, "UPDATE "+table+" SET "+column+"=$1::pg_catalog.jsonb WHERE id=$2", tc.invalid, present); err != nil {
				t.Fatal(err)
			}
			rows, fields, total, err := record.ReadSearchPage(ctx, store, super, nil, []string{tc.field}, nil, bounds)
			if err == nil || !strings.Contains(err.Error(), tc.field) || rows != nil || fields != nil || total != 0 {
				t.Fatalf("malformed collection exposed a partial page: %+v, %v, %d, %v", rows, fields, total, err)
			}
		})
	}
}

func TestGeneratedDocumentListMemberProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_list_members", trace)[record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	const missing = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const present = "000000000000000000000003"
	const malformed = "000000000000000000000004"
	const count = "profiles.count"
	const text = "profiles.nullableText"
	const restricted = "profiles.privateText"
	const secret = "private fixture value"
	const precise = int64(9007199254740993)
	table := store.Table(record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,profiles) VALUES
        ($1,NULL), ($2,'[]'),
        ($3,'[{"count":9007199254740993,"nullableText":"first","privateText":"private fixture value","size":"unselected malformed value"},
              {"count":-2,"nullableText":null},
              {"count":0},
              {"count":9007199254740993,"nullableText":"first","privateText":"private fixture value"}]')`,
		missing, empty, present)
	if err != nil {
		t.Fatal(err)
	}

	bounds := postgres_read.PageBounds{Limit: 3}
	selection := []string{text, restricted, count, text}
	rows, fields, total, err := record.ReadSearchPage(ctx, store, worker, nil, selection, nil, bounds)
	args := []any{bounds.Limit, int64(bounds.Offset), []string{"nullableText"}, []string{"count"}}
	if err != nil || total != 3 || len(rows) != 3 || !slices.Equal(fields, []string{text, count}) ||
		!reflect.DeepEqual(trace.Arguments, args) || strings.Contains(trace.Statement, `candidate."profiles"`) ||
		strings.Contains(trace.Statement, secret) {
		t.Fatalf("partial list projection returned %+v, %v, %d, %v, SQL %q, args %v", rows, fields, total, err, trace.Statement, trace.Arguments)
	}
	first := embedded.Record{
		Count:        postgres_document.Present(documentListFilterValue(precise)),
		NullableText: postgres_document.Present(documentListFilterValue("first")),
	}
	want := []embedded.Record{
		first,
		{Count: postgres_document.Present(documentListFilterValue(int64(-2))), NullableText: postgres_document.Present[string](nil)},
		{Count: postgres_document.Present(documentListFilterValue(int64(0)))},
		first,
	}
	if rows[0].Id != missing || rows[0].Profiles != nil || rows[1].Id != empty || rows[1].Profiles == nil ||
		len(rows[1].Profiles) != 0 || rows[2].Id != present || !reflect.DeepEqual(rows[2].Profiles, want) {
		t.Fatalf("returned list lost order, duplicates or nullability: %+v", rows)
	}

	for _, field := range []string{"profiles", restricted} {
		rows, fields, total, err := record.ReadSearchPage(ctx, store, worker, nil, []string{field}, nil, bounds)
		if err != nil || total != 3 || len(rows) != 3 || len(fields) != 0 || rows[2].Profiles != nil || len(trace.Arguments) != 2 {
			t.Fatalf("protected projection returned %+v, %v, %d, %v, args %v", rows, fields, total, err, trace.Arguments)
		}
	}
	super := permissions.NewSuperActor()
	rows, fields, total, err = record.ReadSearchPage(ctx, store, super, nil, []string{restricted}, nil, bounds)
	if err != nil || total != 3 || len(rows) != 3 || !slices.Equal(fields, []string{restricted}) || len(rows[2].Profiles) != 4 {
		t.Fatalf("privileged projection returned %+v, %v, %d, %v", rows, fields, total, err)
	}
	privateValue, _ := rows[2].Profiles[0].PrivateText.Value()
	if privateValue == nil || *privateValue != secret {
		t.Fatalf("privileged reader lost selected list member: %+v", rows[2].Profiles[0])
	}

	for _, request := range [][]string{{"profiles", count}, {"entries.unknown"}, {"profiles.unknown"}} {
		rows, fields, total, err := record.ReadSearchPage(ctx, store, super, nil, request, nil, bounds)
		if rows != nil || fields != nil || total != 0 || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("unsupported projection %v returned %+v, %v, %d, %v", request, rows, fields, total, err)
		}
	}

	id := core.NewField[string](core.FieldSpec{Model: "DocumentGroup", Name: "id"})
	predicate := core.Where(id.In(present, malformed))
	for _, tc := range []struct{ payload, field string }{
		{`[{"count":1},{"privateText":"private fixture value"}]`, count},
		{`[{"count":1},{"count":9223372036854775808}]`, count},
		{`[{"count":1,"nullableText":{"value":"private fixture value"}}]`, text},
	} {
		_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+" (id,profiles) VALUES ($1,$2::pg_catalog.jsonb) ON CONFLICT (id) DO UPDATE SET profiles=excluded.profiles", malformed, tc.payload)
		if err != nil {
			t.Fatal(err)
		}
		rows, fields, total, err := record.ReadSearchPage(ctx, store, worker, predicate, []string{tc.field}, nil, bounds)
		if rows != nil || fields != nil || total != 0 || err == nil ||
			!strings.Contains(err.Error(), "invalid projected JSONB list member") || strings.Contains(err.Error(), secret) {
			t.Fatalf("malformed list returned %+v, %v, %d, %v", rows, fields, total, err)
		}
	}
}
