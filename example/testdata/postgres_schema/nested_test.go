package bootstrap_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/internal/postgres_document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/document_link"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/empty_details"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/envelope"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_record"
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
	const insert = `INSERT INTO ` + nested_record.Table + ` (` + nested_record.Columns + `) VALUES ($1,$2)`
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
		got, err := nested_record.Scan(work.Pool.QueryRow(ctx, `SELECT $1::text, $2::jsonb`, presentID, tc.value))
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
