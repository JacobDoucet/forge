package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/internal/postgres_document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/document_group"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
)

func TestGeneratedEmbeddedCollectionsOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, "embedded_collections")
	audit := createStore(t, ctx, admin, dsn, "embedded_collection_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"work": work, "audit": audit}); err != nil {
		t.Fatal(err)
	}

	const absentID = "000000000000000000000001"
	const emptyID = "000000000000000000000002"
	const presentID = "000000000000000000000003"
	const key = "label.水'"
	const wantColumns = `"id", "entries", "profiles"`
	if document_group.Columns != wantColumns {
		t.Fatalf("columns=%s, want %s", document_group.Columns, wantColumns)
	}
	first := postgres_embedded_document.Record{
		Count:        postgres_document.Present(pointer(int64(0))),
		NullableText: postgres_document.Present[string](nil),
	}
	second := postgres_embedded_document.Record{
		Count:     postgres_document.Present(pointer(int64(1))),
		EmptyText: postgres_document.Present(pointer("")),
	}
	const insert = `INSERT INTO ` + document_group.Table + ` (` + document_group.Columns + `) VALUES ($1,$2,$3)`
	const selectRow = `SELECT ` + document_group.Columns + ` FROM ` + document_group.Table + ` WHERE id = $1`
	for _, tc := range []struct {
		row  document_group.Row
		mode pgx.QueryExecMode
	}{
		{document_group.Row{Id: absentID}, pgx.QueryExecModeCacheStatement},
		{document_group.Row{Id: emptyID, Entries: map[string]*postgres_embedded_document.Record{}, Profiles: []postgres_embedded_document.Record{}}, pgx.QueryExecModeExec},
		{
			document_group.Row{Id: presentID, Entries: map[string]*postgres_embedded_document.Record{"null": nil, key: &second}, Profiles: []postgres_embedded_document.Record{first, second, first}},
			pgx.QueryExecModeSimpleProtocol,
		},
	} {
		args, err := document_group.Args(tc.row)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := work.Pool.Exec(ctx, insert, append([]any{tc.mode}, args...)...); err != nil {
			t.Fatalf("insert in %v mode: %v", tc.mode, err)
		}
		got, err := document_group.Scan(work.Pool.QueryRow(ctx, selectRow, tc.mode, tc.row.Id))
		if err != nil || !reflect.DeepEqual(got, tc.row) {
			t.Fatalf("collection row=%+v, want=%+v, mode=%v, err=%v", got, tc.row, tc.mode, err)
		}
	}
	const presence = `SELECT jsonb_array_length(profiles), jsonb_typeof(entries -> 'null'),
        (entries -> $2 ->> 'count')::int8, (profiles -> 1 ->> 'count')::int8,
        jsonb_typeof(profiles -> 2 -> 'nullableText')
        FROM document_groups WHERE id = $1`
	var length int
	var nullType, nestedNullType string
	var entryCount, middleCount int64
	if err := work.Pool.QueryRow(ctx, presence, presentID, key).Scan(&length, &nullType, &entryCount, &middleCount, &nestedNullType); err != nil ||
		length != 3 || nullType != "null" || entryCount != 1 || middleCount != 1 || nestedNullType != "null" {
		t.Fatalf("collection presence or order changed: length=%d null=%q entry=%d middle=%d nested=%q err=%v", length, nullType, entryCount, middleCount, nestedNullType, err)
	}

	for _, tc := range []struct{ entries, profiles, wantError string }{
		{`{"key":{}}`, `[]`, `field "entries": map key "key"`},
		{`{"key":1}`, `[]`, `field "entries": map key "key"`},
		{`[]`, `[]`, `field "entries"`},
		{`null`, `[]`, `field "entries"`},
		{`{}`, `[null]`, `field "profiles": decode JSONB list element 0`},
		{`{}`, `[1]`, `field "profiles": decode JSONB list element 0`},
		{`{}`, `[{"count":0},{"extra":1}]`, `field "profiles": decode JSONB list element 1`},
		{`{}`, `null`, `field "profiles"`},
		{`{}`, `{}`, `field "profiles"`},
	} {
		got, err := document_group.Scan(work.Pool.QueryRow(ctx, `SELECT $1::text, $2::jsonb, $3::jsonb`, presentID, tc.entries, tc.profiles))
		if !reflect.DeepEqual(got, document_group.Row{}) || err == nil || !strings.Contains(err.Error(), tc.wantError) {
			t.Errorf("malformed entries=%s profiles=%s produced row=%+v err=%v", tc.entries, tc.profiles, got, err)
		}
	}
	for _, tc := range []struct {
		row       document_group.Row
		wantError string
	}{
		{document_group.Row{Id: presentID, Entries: map[string]*postgres_embedded_document.Record{"invalid": {}}}, `field "entries": map key "invalid"`},
		{document_group.Row{Id: presentID, Profiles: []postgres_embedded_document.Record{first, {}}}, `field "profiles": encode JSONB list element 1`},
	} {
		if args, err := document_group.Args(tc.row); args != nil || err == nil || !strings.Contains(err.Error(), tc.wantError) {
			t.Errorf("invalid document collection produced args=%v err=%v", args, err)
		}
	}
}

func TestGeneratedDocumentMapMemberProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_map_members", trace)[document_group.StoreName]
	worker := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const present = "000000000000000000000003"
	const malformed = "000000000000000000000004"
	const key = "key.$水'"
	const count = "entries.count"
	const text = "entries.nullableText"
	const restricted = "entries.privateText"
	const secret = "protected fixture content"
	const exact = int64(9007199254740993)
	table := store.Table(document_group.TableName)
	payload := `{"key.$水'":{"count":9007199254740993,"nullableText":null,"privateText":"protected fixture content","size":"unselected malformed"},
        "omitted":{"count":-1},"null entry":null}`
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,entries) VALUES ($1,NULL),($2,'{}'),($3,$4::pg_catalog.jsonb)`, absent, empty, present, payload)
	if err != nil {
		t.Fatal(err)
	}

	bounds := postgres_read.PageBounds{Limit: 3}
	rows, fields, total, err := document_group.ReadSearchPage(ctx, store, worker, nil, []string{text, restricted, count, text}, nil, bounds)
	args := []any{bounds.Limit, int64(bounds.Offset), []string{"nullableText"}, []string{"count"}}
	if err != nil || total != 3 || len(rows) != 3 || !slices.Equal(fields, []string{text, count}) ||
		!reflect.DeepEqual(trace.Arguments, args) || strings.Contains(trace.Statement, `candidate."entries"`) ||
		strings.Contains(trace.Statement, secret) {
		t.Fatalf("authorized map member page returned %+v, %v, %d, %v, SQL %q, args %v", rows, fields, total, err, trace.Statement, trace.Arguments)
	}
	want := map[string]*postgres_embedded_document.Record{
		key:          {Count: postgres_document.Present(pointer(exact)), NullableText: postgres_document.Present[string](nil)},
		"omitted":    {Count: postgres_document.Present(pointer(int64(-1)))},
		"null entry": nil,
	}
	if rows[0].Id != absent || rows[0].Entries != nil || rows[1].Id != empty || rows[1].Entries == nil ||
		len(rows[1].Entries) != 0 || rows[2].Id != present || !reflect.DeepEqual(rows[2].Entries, want) {
		t.Fatalf("map selection changed entry keys, values, or presence: %+v", rows)
	}

	for _, field := range []string{"entries", restricted} {
		rows, fields, total, err := document_group.ReadSearchPage(ctx, store, worker, nil, []string{field}, nil, bounds)
		if err != nil || total != 3 || len(rows) != 3 || len(fields) != 0 || rows[2].Entries != nil || len(trace.Arguments) != 2 {
			t.Fatalf("protected selection returned %+v, %v, %d, %v, args %v", rows, fields, total, err, trace.Arguments)
		}
	}
	super := permissions.NewSuperActor()
	rows, fields, total, err = document_group.ReadSearchPage(ctx, store, super, nil, []string{restricted}, nil, bounds)
	if err != nil || total != 3 || len(rows) != 3 || !slices.Equal(fields, []string{restricted}) || rows[2].Entries[key] == nil {
		t.Fatalf("privileged map projection returned %+v, %v, %d, %v", rows, fields, total, err)
	}
	value, _ := rows[2].Entries[key].PrivateText.Value()
	if value == nil || *value != secret {
		t.Fatalf("privileged map member value changed: %+v", value)
	}

	for _, selection := range [][]string{{"entries", count}, {"entries.dynamic.count"}, {"entries.unknown"}} {
		rows, fields, total, err := document_group.ReadSearchPage(ctx, store, super, nil, selection, nil, bounds)
		if rows != nil || fields != nil || total != 0 || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("unsupported selection %v returned %+v, %v, %d, %v", selection, rows, fields, total, err)
		}
	}

	id := core.NewField[string](core.FieldSpec{Model: "DocumentGroup", Name: "id"})
	predicate := core.Where(id.In(present, malformed))
	for _, bad := range []string{
		`{"protected fixture content":["protected fixture content"]}`,
		`{"protected fixture content":{"privateText":"protected fixture content"}}`,
		`{"protected fixture content":{"count":9223372036854775808}}`,
	} {
		_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+" (id,entries) VALUES ($1,$2::pg_catalog.jsonb) ON CONFLICT (id) DO UPDATE SET entries=excluded.entries", malformed, bad)
		if err != nil {
			t.Fatal(err)
		}
		rows, fields, total, err := document_group.ReadSearchPage(ctx, store, worker, predicate, []string{count}, nil, bounds)
		if rows != nil || fields != nil || total != 0 || err == nil ||
			!strings.Contains(err.Error(), "invalid projected JSONB map member") || strings.Contains(err.Error(), secret) {
			t.Fatalf("malformed map selection returned %+v, %v, %d, %v", rows, fields, total, err)
		}
	}
}
