package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/enum_state"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/document_link"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/empty_details"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/envelope"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
)

func TestGeneratedRecursiveDocumentsOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, "nested_docs")
	audit := createStore(t, ctx, admin, dsn, "nested_doc_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"work": work, "audit": audit}); err != nil {
		t.Fatal(err)
	}

	const absentID = "000000000000000000000001"
	const presentID = "000000000000000000000002"
	leaf := postgres_embedded_document.Record{
		Count:        postgres_document.Present(pointer(int64(0))),
		NullableText: postgres_document.Present[string](nil),
	}
	outer := postgres_embedded_envelope.Record{
		Attached: postgres_document.Present(&postgres_embedded_document_link.Record{
			Document: postgres_document.Present(&leaf),
		}),
		Empty:        postgres_document.Present(&postgres_embedded_empty_details.Record{}),
		ExplicitNull: postgres_document.Present[postgres_embedded_document.Record](nil),
	}
	const insert = `INSERT INTO ` + nested_record.Table + ` (` + nested_record.Columns + `) VALUES ($1,$2,$3)`
	const selectRow = `SELECT ` + nested_record.Columns + ` FROM ` + nested_record.Table + ` WHERE id = $1`
	for _, row := range []nested_record.Row{{Id: absentID}, {Id: presentID, Body: &outer}} {
		args, err := nested_record.Args(row)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := work.Pool.Exec(ctx, insert, append([]any{pgx.QueryExecModeSimpleProtocol}, args...)...); err != nil {
			t.Fatal(err)
		}
		got, err := nested_record.Scan(work.Pool.QueryRow(ctx, selectRow, row.Id))
		if err != nil || !reflect.DeepEqual(got, row) {
			t.Fatalf("nested row=%+v, want=%+v, err=%v", got, row, err)
		}
	}
	const presence = `SELECT body ? 'omitted', jsonb_typeof(body -> 'explicitNull'), body -> 'empty' = '{}'::jsonb,
        jsonb_typeof(body #> '{attached,document,nullableText}'), (body #>> '{attached,document,count}')::int8
        FROM nested_records WHERE id = $1`
	var omitted, empty bool
	var nullType, deepNullType string
	var count int64
	if err := work.Pool.QueryRow(ctx, presence, presentID).Scan(&omitted, &nullType, &empty, &deepNullType, &count); err != nil ||
		omitted || nullType != "null" || !empty || deepNullType != "null" || count != 0 {
		t.Fatalf("nested presence changed: omitted=%v null=%q empty=%v deepNull=%q count=%d err=%v", omitted, nullType, empty, deepNullType, count, err)
	}
	for _, tc := range []struct{ value, wantError string }{
		{`{"empty":null}`, `field "body": field "empty"`},
		{`{"empty":{},"attached":[]}`, `field "body": field "attached"`},
		{`{"empty":{},"attached":{"document":null}}`, `field "body": field "attached": field "document"`},
		{`{"empty":{},"attached":{"document":{"count":"invalid"}}}`, `field "body": field "attached": field "document": field "count"`},
		{`{"empty":{},"attached":{"document":{"count":0,"NullableText":null}}}`, `unexpected JSONB object keys`},
	} {
		got, err := nested_record.Scan(work.Pool.QueryRow(ctx, `SELECT $1::text, $2::jsonb, NULL::jsonb`, presentID, tc.value))
		if !reflect.DeepEqual(got, nested_record.Row{}) || err == nil || !strings.Contains(err.Error(), tc.wantError) {
			t.Errorf("malformed embedded document %s produced row=%+v err=%v", tc.value, got, err)
		}
	}
	invalid := outer
	invalid.Attached = postgres_document.Present(&postgres_embedded_document_link.Record{})
	if args, err := nested_record.Args(nested_record.Row{Id: presentID, Body: &invalid}); args != nil || err == nil ||
		!strings.Contains(err.Error(), `field "body": field "attached": field "document"`) {
		t.Errorf("invalid nested value produced args=%v err=%v", args, err)
	}
}

func TestGeneratedWholeDocumentSearchProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_projection", trace)[nested_record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	super := permissions.NewSuperActor()
	const first = "000000000000000000000001"
	const second = "000000000000000000000002"
	const value = "visible text"
	const hidden = "restricted text"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(nested_record.TableName)+`
        (id,body,details)
        VALUES ($1,NULL,NULL),
               ($2,'{"empty":{},"explicitNull":null,"attached":{"document":{"count":0,"emptyText":"visible text","nullableText":null,"privateText":"restricted text"}}}','{}')`, first, second)
	if err != nil {
		t.Fatal(err)
	}

	bounds := postgres_read.PageBounds{Limit: 2}
	selection := []string{"body", "details"}
	rows, fields, count, err := nested_record.ReadSearchPage(ctx, store, worker, nil, selection, nil, bounds)
	if err != nil || count != 2 || len(rows) != 2 || !slices.Equal(fields, []string{"details"}) ||
		rows[0].Id != first || rows[0].Details != nil || rows[1].Id != second || rows[1].Details == nil ||
		rows[0].Body != nil || rows[1].Body != nil || strings.Contains(trace.Statement, `"body"`) {
		t.Fatalf("wrong projected presence or permission for worker: %+v, %v, %d, %v, SQL %q", rows, fields, count, err, trace.Statement)
	}
	predicate := core.Where(core.NewField[string](core.FieldSpec{Model: "NestedRecord", Name: "body.attached.document.emptyText"}).Eq(value))
	rows, fields, count, err = nested_record.ReadSearchPage(ctx, store, worker, predicate, selection, nil, bounds)
	if err != nil || count != 1 || len(rows) != 1 || rows[0].Id != second || rows[0].Body != nil ||
		!slices.Equal(fields, []string{"details"}) || strings.Contains(trace.Statement, `candidate."body"`) {
		t.Fatalf("readable nested predicate widened parent projection: %+v, %v, %d, %v, SQL %q", rows, fields, count, err, trace.Statement)
	}
	rows, fields, count, err = nested_record.ReadSearchPage(ctx, store, super, nil, selection, nil, bounds)
	want := postgres_embedded_envelope.Record{
		Empty:        postgres_document.Present(&postgres_embedded_empty_details.Record{}),
		ExplicitNull: postgres_document.Present[postgres_embedded_document.Record](nil),
		Attached: postgres_document.Present(&postgres_embedded_document_link.Record{
			Document: postgres_document.Present(&postgres_embedded_document.Record{
				Count:        postgres_document.Present(pointer(int64(0))),
				EmptyText:    postgres_document.Present(pointer(value)),
				NullableText: postgres_document.Present[string](nil),
				PrivateText:  postgres_document.Present(pointer(hidden)),
			}),
		}),
	}
	if err != nil || count != 2 || len(rows) != 2 || rows[0].Body != nil || !slices.Equal(fields, selection) ||
		!reflect.DeepEqual(rows[1].Body, &want) {
		t.Fatalf("privileged document projection returned %+v, %v, %d, %v", rows, fields, count, err)
	}
	if _, _, err := nested_record.ReadScalarByID(ctx, store, super, second, []string{"body"}); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("scalar ID lookup accepted a document projection: %v", err)
	}

	if _, err := store.Executor().Exec(ctx, "UPDATE "+store.Table(nested_record.TableName)+" SET details = $1::pg_catalog.jsonb WHERE id = $2", `{"summary":false}`, second); err != nil {
		t.Fatal(err)
	}
	rows, fields, count, err = nested_record.ReadSearchPage(ctx, store, worker, nil, selection, nil, bounds)
	if err == nil || !strings.Contains(err.Error(), `field "details": field "summary"`) || rows != nil || fields != nil || count != 0 {
		t.Fatalf("malformed second document exposed a partial page: %+v, %v, %d, %v", rows, fields, count, err)
	}
}

func TestGeneratedDirectDocumentTextProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_members", trace)[nested_record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	super := permissions.NewSuperActor()
	const absent = "000000000000000000000001"
	const omitted = "000000000000000000000002"
	const nullMember = "000000000000000000000003"
	const emptyText = "000000000000000000000004"
	const secret = "private text"
	table := store.Table(nested_record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),($2,'{"empty":{}}'),
        ($3,'{"empty":{},"summary":null}'),
        ($4,'{"empty":{},"summary":"","privateLabel":"private text","attached":{"document":{"count":0,"privateText":"private text"}}}')`,
		absent, omitted, nullMember, emptyText)
	if err != nil {
		t.Fatal(err)
	}
	bounds := postgres_read.PageBounds{Limit: 4}
	const summary = "body.summary"
	const private = "body.privateLabel"
	id := core.NewField[string](core.FieldSpec{Model: "NestedRecord", Name: "id"})
	predicate := core.Where(id.In(absent, omitted, nullMember, emptyText))
	rows, fields, total, err := nested_record.ReadSearchPage(ctx, store, worker, predicate, []string{summary, private, summary}, nil, bounds)
	if err != nil || total != 4 || len(rows) != 4 || !slices.Equal(fields, []string{summary}) ||
		strings.Contains(trace.Statement, `candidate."body"`) ||
		strings.Contains(trace.Statement, "summary") || strings.Contains(trace.Statement, "privateLabel") ||
		!strings.Contains(trace.Statement, "$3::pg_catalog.text[]") {
		t.Fatalf("unsafe or incorrect projected page: %+v, %v, %d, %v, SQL %q", rows, fields, total, err, trace.Statement)
	}
	if rows[0].Id != absent || rows[0].Body != nil || rows[1].Body == nil || rows[2].Body == nil || rows[3].Body == nil {
		t.Fatalf("parent presence changed: %+v", rows)
	}
	for _, row := range rows[1:] {
		if _, present := row.Body.PrivateLabel.Value(); present {
			t.Fatalf("protected leaf entered the result: %+v", row.Body)
		}
		if _, present := row.Body.Attached.Value(); present {
			t.Fatalf("unselected descendant entered the result: %+v", row.Body)
		}
		if _, present := row.Body.Empty.Value(); present {
			t.Fatalf("unselected required member entered the result: %+v", row.Body)
		}
	}
	omittedValue, omittedPresent := rows[1].Body.Summary.Value()
	nullValue, nullPresent := rows[2].Body.Summary.Value()
	emptyValue, emptyPresent := rows[3].Body.Summary.Value()
	if omittedValue != nil || omittedPresent || nullValue != nil || !nullPresent || emptyValue == nil || *emptyValue != "" || !emptyPresent {
		t.Fatalf("member presence changed: omitted %v/%t, null %v/%t, empty %v/%t",
			omittedValue, omittedPresent, nullValue, nullPresent, emptyValue, emptyPresent)
	}

	rows, fields, total, err = nested_record.ReadSearchPage(ctx, store, super, core.Where(id.Eq(emptyText)), []string{private, summary}, nil, bounds)
	if err != nil || total != 1 || len(rows) != 1 || !slices.Equal(fields, []string{private, summary}) || rows[0].Body == nil {
		t.Fatalf("privileged member page returned %+v, %v, %d, %v", rows, fields, total, err)
	}
	if value, present := rows[0].Body.PrivateLabel.Value(); !present || value == nil || *value != secret {
		t.Fatalf("expected privileged leaf, got %v, present %t", value, present)
	}

	for _, selection := range [][]string{{"body", summary}, {"body.attached.document.unknown"}, {"body.empty"}} {
		rows, fields, total, err := nested_record.ReadSearchPage(ctx, store, super, nil, selection, nil, bounds)
		if rows != nil || fields != nil || total != 0 || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("unsupported projection %v returned %+v, %v, %d, %v", selection, rows, fields, total, err)
		}
	}
	if _, _, err := nested_record.ReadScalarByID(ctx, store, super, emptyText, []string{summary}); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("scalar ID lookup accepted a projected document member: %v", err)
	}

	if _, err := store.Executor().Exec(ctx, "UPDATE "+table+" SET body = $1::pg_catalog.jsonb WHERE id = $2",
		`{"empty":{},"summary":{"secret":"private text"}}`, emptyText); err != nil {
		t.Fatal(err)
	}
	rows, fields, total, err = nested_record.ReadSearchPage(ctx, store, worker, nil, []string{summary}, nil, bounds)
	if err == nil || !strings.Contains(err.Error(), summary) || strings.Contains(err.Error(), secret) ||
		rows != nil || fields != nil || total != 0 {
		t.Fatalf("malformed structured value exposed contents or a partial page: %+v, %v, %d, %v", rows, fields, total, err)
	}
}

func TestGeneratedDirectDocumentTypedProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "typed_document_members", trace)[nested_record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	super := permissions.NewSuperActor()
	const absent = "000000000000000000000001"
	const partial = "000000000000000000000002"
	const present = "000000000000000000000003"
	const exact = int64(9007199254740993)
	table := store.Table(nested_record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),($2,'{"empty":{},"accepted":null,"reviewedAt":null}'),
        ($3,'{"empty":{},"accepted":false,"version":9007199254740993,"size":0,"reviewedAt":"1969-12-31T18:59:59.999999999-05:00","reviewState":"ready","privateRank":2147483647}')`,
		absent, partial, present)
	if err != nil {
		t.Fatal(err)
	}
	bounds := postgres_read.PageBounds{Limit: 3}
	selection := []string{"body.privateRank", "body.accepted", "body.version", "body.size", "body.reviewedAt", "body.reviewState"}
	rows, fields, total, err := nested_record.ReadSearchPage(ctx, store, worker, nil, selection, nil, bounds)
	if err != nil || total != 3 || len(rows) != 3 || !slices.Equal(fields, selection[1:]) ||
		strings.Contains(trace.Statement, `candidate."body"`) || strings.Contains(trace.Statement, "privateRank") {
		t.Fatalf("wrong scalar member selection: %+v, %v, %d, %v, SQL %q", rows, fields, total, err, trace.Statement)
	}
	missingMembers := &postgres_embedded_envelope.Record{
		Accepted:   postgres_document.Present[bool](nil),
		ReviewedAt: postgres_document.Present[time.Time](nil),
	}
	allMembers := &postgres_embedded_envelope.Record{
		Accepted:    postgres_document.Present(pointer(false)),
		Version:     postgres_document.Present(pointer(exact)),
		Size:        postgres_document.Present(pointer(int64(0))),
		ReviewedAt:  postgres_document.Present(pointer(time.UnixMilli(-1).UTC())),
		ReviewState: postgres_document.Present(pointer(enum_state.Ready)),
	}
	if rows[0].Id != absent || rows[0].Body != nil || rows[1].Id != partial || rows[2].Id != present ||
		!reflect.DeepEqual(rows[1].Body, missingMembers) || !reflect.DeepEqual(rows[2].Body, allMembers) {
		t.Fatalf("typed member values or presence changed: %+v", rows)
	}
	id := core.NewField[string](core.FieldSpec{Model: "NestedRecord", Name: "id"})
	rows, fields, total, err = nested_record.ReadSearchPage(ctx, store, super, core.Where(id.Eq(present)), []string{selection[0]}, nil, bounds)
	if err != nil || total != 1 || len(rows) != 1 || !slices.Equal(fields, selection[:1]) || rows[0].Body == nil {
		t.Fatalf("privileged int32 member returned %+v, %v, %d, %v", rows, fields, total, err)
	}
	if value, ok := rows[0].Body.PrivateRank.Value(); !ok || value == nil || *value != 2147483647 {
		t.Fatalf("privileged int32 value changed: %v, %t", value, ok)
	}
	for _, tc := range []struct {
		member, invalid, restricted string
	}{
		{"accepted", `"sentinel"`, "sentinel"},
		{"version", `9223372036854775808`, "9223372036854775808"},
		{"reviewState", `"invalid-enum-token"`, "invalid-enum-token"},
		{"reviewedAt", `"invalid-timestamp-token"`, "invalid-timestamp-token"},
	} {
		t.Run(tc.member, func(t *testing.T) {
			value := fmt.Sprintf(`{"empty":{},"%s":%s}`, tc.member, tc.invalid)
			if _, err := store.Executor().Exec(ctx, "UPDATE "+table+" SET body=$1::pg_catalog.jsonb WHERE id=$2", value, present); err != nil {
				t.Fatal(err)
			}
			field := "body." + tc.member
			rows, fields, total, err := nested_record.ReadSearchPage(ctx, store, worker, nil, []string{field}, nil, bounds)
			if err == nil || !strings.Contains(err.Error(), field) || strings.Contains(err.Error(), tc.restricted) ||
				rows != nil || fields != nil || total != 0 {
				t.Fatalf("malformed typed member exposed contents or a partial page: %+v, %v, %d, %v", rows, fields, total, err)
			}
		})
	}
}

func TestGeneratedNestedDocumentMemberProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "nested_document_members", trace)[nested_record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const missingParent = "000000000000000000000002"
	const nullParent = "000000000000000000000003"
	const missingLeaf = "000000000000000000000004"
	const nullLeaf = "000000000000000000000005"
	const present = "000000000000000000000006"
	const secret = "protected content"
	const precise = int64(9007199254740993)
	table := store.Table(nested_record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),
        ($2,'{"empty":{},"summary":"present root"}'),
        ($3,'{"empty":{},"attached":null}'),
        ($4,'{"empty":{},"attached":{"document":{"count":0}}}'),
        ($5,'{"empty":{},"attached":{"document":{"count":1,"nullableText":null}}}'),
        ($6,'{"empty":{},"attached":{"document":{"count":9007199254740993,"nullableText":"","privateText":"protected content"}},"omitted":{"count":9,"emptyText":"protected content"}}')`,
		absent, missingParent, nullParent, missingLeaf, nullLeaf, present)
	if err != nil {
		t.Fatal(err)
	}
	bounds := postgres_read.PageBounds{Limit: 6}
	const summary = "body.summary"
	const text = "body.attached.document.nullableText"
	const count = "body.attached.document.count"
	const private = "body.attached.document.privateText"
	const protectedParent = "body.omitted.emptyText"
	selection := []string{text, private, count, protectedParent, summary}
	id := core.NewField[string](core.FieldSpec{Model: "NestedRecord", Name: "id"})
	predicate := core.Where(id.In(absent, missingParent, nullParent, missingLeaf, nullLeaf, present))
	rows, fields, total, err := nested_record.ReadSearchPage(ctx, store, worker, predicate, selection, nil, bounds)
	if err != nil || total != 6 || len(rows) != 6 || !slices.Equal(fields, []string{text, count, summary}) ||
		strings.Contains(trace.Statement, `candidate."body"`) || strings.Contains(trace.Statement, "privateText") ||
		strings.Contains(trace.Statement, "omitted") || strings.Contains(trace.Statement, secret) {
		t.Fatalf("wrong deep projection: %+v, %v, %d, %v, SQL %q", rows, fields, total, err, trace.Statement)
	}
	doc := func(countValue int64, textValue postgres_document.Field[string]) postgres_document.Field[postgres_embedded_document_link.Record] {
		return postgres_document.Present(&postgres_embedded_document_link.Record{
			Document: postgres_document.Present(&postgres_embedded_document.Record{
				Count:        postgres_document.Present(pointer(countValue)),
				NullableText: textValue,
			}),
		})
	}
	want := []*postgres_embedded_envelope.Record{
		nil,
		{Summary: postgres_document.Present(pointer("present root"))},
		{Attached: postgres_document.Present[postgres_embedded_document_link.Record](nil)},
		{Attached: doc(0, postgres_document.Field[string]{})},
		{Attached: doc(1, postgres_document.Present[string](nil))},
		{Attached: doc(precise, postgres_document.Present(pointer("")))},
	}
	for index, row := range rows {
		if !reflect.DeepEqual(row.Body, want[index]) {
			t.Fatalf("row %d has body %+v, want %+v", index, row.Body, want[index])
		}
	}

	for _, tc := range []struct{ name, value string }{
		{"missing required object", `{"empty":{},"attached":{}}`},
		{"null required object", `{"empty":{},"attached":{"document":null}}`},
		{"malformed ancestor", `{"empty":{},"attached":[{"secret":"protected content"}]}`},
		{"malformed leaf", `{"empty":{},"attached":{"document":{"count":0,"nullableText":{"secret":"protected content"}}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := store.Executor().Exec(ctx, "UPDATE "+table+" SET body=$1::pg_catalog.jsonb WHERE id=$2", tc.value, present); err != nil {
				t.Fatal(err)
			}
			rows, fields, total, err := nested_record.ReadSearchPage(ctx, store, worker, nil, []string{text}, nil, bounds)
			if err == nil || !strings.Contains(err.Error(), text) || strings.Contains(err.Error(), secret) ||
				rows != nil || fields != nil || total != 0 {
				t.Fatalf("malformed nested branch exposed contents or a partial page: %+v, %v, %d, %v", rows, fields, total, err)
			}
		})
	}
}
