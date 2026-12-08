package bootstrap_test

import (
	"context"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/enum_state"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/collection_branch"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/collection_members"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_collection_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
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

func TestGeneratedEmbeddedScalarListProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "embedded_scalar_list_page", trace)[nested_collection_record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const omittedBranch = "000000000000000000000002"
	const nullBranch = "000000000000000000000003"
	const omittedList = "000000000000000000000004"
	const nullList = "000000000000000000000005"
	const empty = "000000000000000000000006"
	const populated = "000000000000000000000007"
	const malformed = "000000000000000000000008"
	const restricted = "restricted fixture value"
	const sizes = "body.sizes"
	const observedAt = "body.observedAt"
	const states = "body.states"
	const deepLabels = "body.deep.labels"
	const privateLabels = "body.privateBranch.labels"

	table := store.Table(nested_collection_record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),
        ($2,'{"states":[]}'),
        ($3,'{"states":[],"deep":null}'),
        ($4,'{"states":[],"deep":{}}'),
        ($5,'{"states":[],"deep":{"labels":null},"sizes":null}'),
        ($6,'{"states":[],"deep":{"labels":[]},"sizes":[]}'),
        ($7,'{"states":["ready","draft","ready"],"deep":{"labels":["first","first","second"]},"sizes":[9007199254740993,9223372036854775807,-1],"observedAt":["2026-12-08T20:43:00.123999999+02:00"],"privateBranch":{"labels":["restricted fixture value"]},"profiles":"restricted fixture value","numbers":{"invalid":"restricted fixture value"}}')`,
		absent, omittedBranch, nullBranch, omittedList, nullList, empty, populated)
	if err != nil {
		t.Fatal(err)
	}
	selection := []string{deepLabels, privateLabels, states, sizes, observedAt, deepLabels}
	bounds := postgres_read.PageBounds{Limit: 20}
	rows, fields, total, err := nested_collection_record.ReadSearchPage(ctx, store, worker, nil, selection, nil, bounds)
	wantArguments := []any{bounds.Limit, int64(bounds.Offset), []string{"deep", "labels"}, []string{"states"}, []string{"sizes"}, []string{"observedAt"}}
	if err != nil || total != 7 || len(rows) != 7 || !slices.Equal(fields, []string{deepLabels, states, sizes, observedAt}) ||
		strings.Contains(trace.Statement, `candidate."body"`) || !reflect.DeepEqual(trace.Arguments, wantArguments) {
		t.Fatalf("embedded scalar list page returned %+v, %v, %d, %v, SQL %q, args %v", rows, fields, total, err, trace.Statement, trace.Arguments)
	}
	branch := func(labels postgres_document.Field[[]string]) postgres_document.Field[postgres_embedded_collection_branch.Record] {
		return postgres_document.Present(&postgres_embedded_collection_branch.Record{Labels: labels})
	}
	emptyStates := postgres_document.Present[[]enum_state.Value](pointer([]enum_state.Value{}))
	timestamp := time.Date(2026, time.December, 8, 18, 43, 0, 123000000, time.UTC)
	want := []*postgres_embedded_collection_members.Record{
		nil,
		{States: emptyStates},
		{States: emptyStates, Deep: postgres_document.Present[postgres_embedded_collection_branch.Record](nil)},
		{States: emptyStates, Deep: branch(postgres_document.Field[[]string]{})},
		{States: emptyStates, Deep: branch(postgres_document.Present[[]string](nil)), Sizes: postgres_document.Present[[]int64](nil)},
		{States: emptyStates, Deep: branch(postgres_document.Present[[]string](pointer([]string{}))), Sizes: postgres_document.Present[[]int64](pointer([]int64{}))},
		{
			States:     postgres_document.Present[[]enum_state.Value](pointer([]enum_state.Value{enum_state.Ready, enum_state.Draft, enum_state.Ready})),
			Deep:       branch(postgres_document.Present[[]string](pointer([]string{"first", "first", "second"}))),
			Sizes:      postgres_document.Present[[]int64](pointer([]int64{9007199254740993, math.MaxInt64, -1})),
			ObservedAt: postgres_document.Present[[]time.Time](pointer([]time.Time{timestamp})),
		},
	}
	for i, row := range rows {
		if !reflect.DeepEqual(row.Body, want[i]) {
			t.Fatalf("row %d changed embedded list value: %+v, want %+v", i, row.Body, want[i])
		}
	}

	for _, tc := range []struct {
		name, body, field string
	}{
		{"invalid parent", `{"states":[],"deep":["restricted fixture value"]}`, deepLabels},
		{"invalid field type", `{"states":[],"deep":{"labels":{"value":"restricted fixture value"}}}`, deepLabels},
		{"invalid list element", `{"states":[],"deep":{"labels":[null]}}`, deepLabels},
		{"missing required list", `{}`, states},
		{"invalid enum element", `{"states":["restricted fixture value"]}`, states},
		{"out of range integer", `{"states":[],"sizes":[9223372036854775808]}`, sizes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+" (id,body) VALUES ($1,$2::pg_catalog.jsonb) ON CONFLICT (id) DO UPDATE SET body=excluded.body", malformed, tc.body)
			if err != nil {
				t.Fatal(err)
			}
			id := core.NewField[string](core.FieldSpec{Model: "NestedCollectionRecord", Name: "id"})
			predicate := core.Where(id.In(populated, malformed))
			rows, fields, total, err := nested_collection_record.ReadSearchPage(ctx, store, worker, predicate, []string{tc.field}, nil, bounds)
			if rows != nil || fields != nil || total != 0 || err == nil || strings.Contains(err.Error(), restricted) ||
				!strings.Contains(err.Error(), "invalid projected JSONB member") {
				t.Fatalf("malformed member returned %+v, %v, %d, %v", rows, fields, total, err)
			}
		})
	}
}

func TestGeneratedEmbeddedScalarMapProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "embedded_scalar_map_page", trace)[nested_collection_record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const omitted = "000000000000000000000002"
	const nullBranch = "000000000000000000000003"
	const nullMap = "000000000000000000000004"
	const empty = "000000000000000000000005"
	const populated = "000000000000000000000006"
	const malformed = "000000000000000000000007"
	const key = "key.$水'"
	const detail = "restricted fixture value"
	const numbers = "body.numbers"
	const values = "body.deep.values"
	const privateValues = "body.privateBranch.values"
	const secretValues = "body.secretValues"

	table := store.Table(nested_collection_record.TableName)
	numbersJSON := `{"key.$水'":9223372036854775807,"exact":9007199254740993,"null":null}`
	valuesJSON := `{"key.$水'":"text","empty":"","null":null}`
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL), ($2,'{"states":[],"deep":{}}'), ($3,'{"states":[],"deep":null}'),
        ($4,'{"states":[],"deep":{"values":null},"numbers":null}'),
        ($5,'{"states":[],"deep":{"values":{}},"numbers":{}}'),
        ($6,pg_catalog.jsonb_build_object('states','[]'::pg_catalog.jsonb,
             'numbers',$7::pg_catalog.jsonb, 'deep',pg_catalog.jsonb_build_object('values',$8::pg_catalog.jsonb),
             'privateBranch', '{"values":{"protected":"restricted fixture value"}}'::pg_catalog.jsonb,
             'secretValues', '{"protected":"restricted fixture value"}'::pg_catalog.jsonb,
             'documents','"restricted fixture value"'::pg_catalog.jsonb))`,
		absent, omitted, nullBranch, nullMap, empty, populated, numbersJSON, valuesJSON)
	if err != nil {
		t.Fatal(err)
	}

	bounds := postgres_read.PageBounds{Limit: 20}
	selection := []string{privateValues, numbers, secretValues, values}
	rows, fields, total, err := nested_collection_record.ReadSearchPage(ctx, store, worker, nil, selection, nil, bounds)
	wantArguments := []any{bounds.Limit, int64(bounds.Offset), []string{"numbers"}, []string{"deep", "values"}}
	if err != nil || total != 6 || len(rows) != 6 || !slices.Equal(fields, []string{numbers, values}) ||
		strings.Contains(trace.Statement, `candidate."body"`) || !reflect.DeepEqual(trace.Arguments, wantArguments) {
		t.Fatalf("embedded scalar map page returned %+v, %v, %d, %v, SQL %q, args %v", rows, fields, total, err, trace.Statement, trace.Arguments)
	}
	branch := func(mapField postgres_document.Field[map[string]*string]) postgres_document.Field[postgres_embedded_collection_branch.Record] {
		return postgres_document.Present(&postgres_embedded_collection_branch.Record{Values: mapField})
	}
	want := []*postgres_embedded_collection_members.Record{
		nil,
		{Deep: branch(postgres_document.Field[map[string]*string]{})},
		{Deep: postgres_document.Present[postgres_embedded_collection_branch.Record](nil)},
		{Deep: branch(postgres_document.Present[map[string]*string](nil)), Numbers: postgres_document.Present[map[string]*int64](nil)},
		{Deep: branch(postgres_document.Present(pointer(map[string]*string{}))), Numbers: postgres_document.Present(pointer(map[string]*int64{}))},
		{
			Deep:    branch(postgres_document.Present(pointer(map[string]*string{key: pointer("text"), "empty": pointer(""), "null": nil}))),
			Numbers: postgres_document.Present(pointer(map[string]*int64{key: pointer(int64(math.MaxInt64)), "exact": pointer(int64(9007199254740993)), "null": nil})),
		},
	}
	for i, row := range rows {
		if !reflect.DeepEqual(row.Body, want[i]) {
			t.Fatalf("row %d changed embedded map value: %+v, want %+v", i, row.Body, want[i])
		}
	}

	id := core.NewField[string](core.FieldSpec{Model: "NestedCollectionRecord", Name: "id"})
	predicate := core.Where(id.In(populated, malformed))
	for _, tc := range []struct {
		body, field string
	}{
		{`{"numbers":["restricted fixture value"]}`, numbers},
		{`{"numbers":{"restricted fixture value":9223372036854775808}}`, numbers},
		{`{"deep":{"values":{"hidden":{"secret":"restricted fixture value"}}}}`, values},
	} {
		_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+" (id,body) VALUES ($1,$2::pg_catalog.jsonb) ON CONFLICT (id) DO UPDATE SET body=excluded.body", malformed, tc.body)
		if err != nil {
			t.Fatal(err)
		}
		rows, fields, total, err := nested_collection_record.ReadSearchPage(ctx, store, worker, predicate, []string{tc.field}, nil, bounds)
		if rows != nil || fields != nil || total != 0 || err == nil || strings.Contains(err.Error(), detail) ||
			!strings.Contains(err.Error(), "invalid projected JSONB member") {
			t.Fatalf("malformed member returned %+v, %v, %d, %v", rows, fields, total, err)
		}
	}
}
