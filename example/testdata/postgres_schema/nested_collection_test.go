package bootstrap_test

import (
	"context"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/enum_state"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/collection_members"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_collection_record"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
)

func TestGeneratedNestedCollectionsOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, "nested_collections")
	audit := createStore(t, ctx, admin, dsn, "nested_collection_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"work": work, "audit": audit}); err != nil {
		t.Fatal(err)
	}

	emptyStates := postgres_document.Present(pointer([]enum_state.Value{}))
	empty := postgres_embedded_collection_members.Record{
		States:    emptyStates,
		Labels:    postgres_document.Present(pointer([]string{})),
		Documents: postgres_document.Present(pointer(map[string]*postgres_embedded_document.Record{})),
	}
	null := postgres_embedded_collection_members.Record{
		States:    emptyStates,
		Labels:    postgres_document.Present[[]string](nil),
		Documents: postgres_document.Present[map[string]*postgres_embedded_document.Record](nil),
	}
	const presentID = "000000000000000000000004"
	const key = "key.水'"
	docA := postgres_embedded_document.Record{Count: postgres_document.Present(pointer(int64(3))), NullableText: postgres_document.Present[string](nil)}
	docB := postgres_embedded_document.Record{Count: postgres_document.Present(pointer(int64(1)))}
	populated := postgres_embedded_collection_members.Record{
		States:    postgres_document.Present(pointer([]enum_state.Value{enum_state.Ready, enum_state.Draft, enum_state.Ready})),
		Numbers:   postgres_document.Present(pointer(map[string]*int64{"max": pointer(int64(math.MaxInt64)), "null": nil})),
		Documents: postgres_document.Present(pointer(map[string]*postgres_embedded_document.Record{"null": nil, key: &docA})),
		Profiles:  postgres_document.Present(pointer([]postgres_embedded_document.Record{docA, docB, docA})),
	}
	const insert = `INSERT INTO ` + nested_collection_record.Table + ` (` + nested_collection_record.Columns + `) VALUES ($1,$2)`
	const selectRow = `SELECT ` + nested_collection_record.Columns + ` FROM ` + nested_collection_record.Table + ` WHERE id = $1`
	for _, tc := range []struct {
		row  nested_collection_record.Row
		mode pgx.QueryExecMode
	}{
		{nested_collection_record.Row{Id: "000000000000000000000001"}, pgx.QueryExecModeCacheStatement},
		{nested_collection_record.Row{Id: "000000000000000000000002", Body: &empty}, pgx.QueryExecModeExec},
		{nested_collection_record.Row{Id: "000000000000000000000003", Body: &null}, pgx.QueryExecModeSimpleProtocol},
		{nested_collection_record.Row{Id: presentID, Body: &populated}, pgx.QueryExecModeSimpleProtocol},
	} {
		args, err := nested_collection_record.Args(tc.row)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := work.Pool.Exec(ctx, insert, append([]any{tc.mode}, args...)...); err != nil {
			t.Fatalf("insert using %v: %v", tc.mode, err)
		}
		got, err := nested_collection_record.Scan(work.Pool.QueryRow(ctx, selectRow, tc.mode, tc.row.Id))
		if err != nil || !reflect.DeepEqual(got, tc.row) {
			t.Fatalf("nested collection row=%+v, want=%+v, mode=%v, err=%v", got, tc.row, tc.mode, err)
		}
	}
	const presence = `SELECT body ? 'labels', jsonb_typeof(body -> 'numbers' -> 'null'),
        jsonb_typeof(body -> 'documents' -> $2 -> 'nullableText'), body #>> '{states,1}',
        (body #>> '{profiles,2,count}')::int8 FROM nested_collection_records WHERE id = $1`
	var labelsPresent bool
	var nullNumber, nullText, state string
	var lastCount int64
	if err := work.Pool.QueryRow(ctx, presence, presentID, key).Scan(&labelsPresent, &nullNumber, &nullText, &state, &lastCount); err != nil ||
		labelsPresent || nullNumber != "null" || nullText != "null" || state != string(enum_state.Draft) || lastCount != 3 {
		t.Fatalf("nested presence changed: labels=%v nullNumber=%q nullText=%q state=%q count=%d err=%v", labelsPresent, nullNumber, nullText, state, lastCount, err)
	}
	for _, tc := range []struct{ value, wantError string }{
		{`{"states":null}`, `field "states"`},
		{`{"states":["unknown"]}`, `field "states": decode JSONB list element 0`},
		{`{"states":[],"labels":[null]}`, `field "labels": decode JSONB list element 0`},
		{`{"states":[],"labels":{}}`, `field "labels"`},
		{`{"states":[],"numbers":{"x":1.5}}`, `field "numbers": map key "x"`},
		{`{"states":[],"profiles":[null]}`, `field "profiles": decode JSONB list element 0`},
		{`{"states":[],"documents":{"x":{"count":"invalid"}}}`, `field "documents": map key "x": field "count"`},
	} {
		got, err := nested_collection_record.Scan(work.Pool.QueryRow(ctx, `SELECT $1::text, $2::jsonb`, presentID, tc.value))
		if !reflect.DeepEqual(got, nested_collection_record.Row{}) || err == nil || !strings.Contains(err.Error(), tc.wantError) {
			t.Errorf("malformed body %s produced row=%+v err=%v", tc.value, got, err)
		}
	}
	invalid := populated
	invalid.Labels = postgres_document.Present(pointer([]string(nil)))
	if args, err := nested_collection_record.Args(nested_collection_record.Row{Id: presentID, Body: &invalid}); args != nil || err == nil || !strings.Contains(err.Error(), `field "labels" did not encode a present value`) {
		t.Errorf("present nil collection produced args=%v err=%v", args, err)
	}
}
