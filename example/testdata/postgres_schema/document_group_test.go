package bootstrap_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/internal/postgres_document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/document_group"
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
