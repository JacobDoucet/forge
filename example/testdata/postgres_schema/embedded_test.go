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
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/note"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
)

func TestGeneratedDocumentValidation(t *testing.T) {
	valid := postgres_embedded_document.Record{Count: postgres_document.Present(pointer(int64(0)))}
	for _, tc := range []struct {
		field string
		edit  func(*postgres_embedded_document.Record)
	}{
		{"count", func(row *postgres_embedded_document.Record) { row.Count = postgres_document.Present[int64](nil) }},
		{"emptyText", func(row *postgres_embedded_document.Record) {
			row.EmptyText = postgres_document.Present(pointer("\x00"))
		}},
		{"state", func(row *postgres_embedded_document.Record) {
			row.State = postgres_document.Present(pointer(enum_state.Value("unknown")))
		}},
	} {
		row := valid
		tc.edit(&row)
		if data, err := postgres_embedded_document.Encode(&row); data != nil || err == nil || !strings.Contains(err.Error(), tc.field) {
			t.Errorf("invalid %s produced data=%q, err=%v", tc.field, data, err)
		}
	}
}

func TestGeneratedEmbeddedDocumentOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, "embedded_docs")
	audit := createStore(t, ctx, admin, dsn, "embedded_doc_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"work": work, "audit": audit}); err != nil {
		t.Fatal(err)
	}

	const absentID = "000000000000000000000001"
	const presentID = "000000000000000000000002"
	inputTime := time.Date(1969, 12, 31, 18, 59, 59, 999999999, time.FixedZone("west", -5*3600))
	input := postgres_embedded_document.Record{
		Count:        postgres_document.Present(pointer(int64(math.MaxInt64))),
		Active:       postgres_document.Present(pointer(false)),
		EmptyText:    postgres_document.Present(pointer("")),
		NullableText: postgres_document.Present[string](nil),
		ObservedAt:   postgres_document.Present(&inputTime),
		State:        postgres_document.Present(pointer(enum_state.Ready)),
	}
	expected := input
	expected.ObservedAt = postgres_document.Present(pointer(time.UnixMilli(-1).UTC()))
	const insert = `INSERT INTO ` + note.Table + ` (` + note.Columns + `) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`
	const selectRow = `SELECT ` + note.Columns + ` FROM ` + note.Table + ` WHERE id = $1`
	for _, tc := range []struct {
		row  note.Row
		mode pgx.QueryExecMode
	}{
		{note.Row{Id: absentID, Label: pointer("absent")}, pgx.QueryExecModeSimpleProtocol},
		{note.Row{Id: presentID, Label: pointer("present"), Profile: &input}, pgx.QueryExecModeCacheStatement},
		{note.Row{Id: "000000000000000000000003", Label: pointer("extended"), Profile: &input}, pgx.QueryExecModeExec},
		{note.Row{Id: "000000000000000000000004", Label: pointer("simple"), Profile: &input}, pgx.QueryExecModeSimpleProtocol},
	} {
		row := tc.row
		args, err := note.Args(row)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := work.Pool.Exec(ctx, insert, append([]any{tc.mode}, args...)...); err != nil {
			t.Fatalf("insert using %v: %v", tc.mode, err)
		}
		want := row
		if row.Profile != nil {
			want.Profile = &expected
		}
		got, err := note.Scan(work.Pool.QueryRow(ctx, selectRow, row.Id))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("document row=%+v, want=%+v, err=%v", got, want, err)
		}
		if got.Profile != nil {
			if value, present := got.Profile.NullableText.Value(); value != nil || !present {
				t.Fatal("explicit JSON null was not present in the decoded document")
			}
			if value, present := got.Profile.OmittedText.Value(); value != nil || present {
				t.Fatal("omitted key was present in the decoded document")
			}
		}
	}
	const presence = `SELECT profile ? 'omittedText', profile ? 'nullableText', jsonb_typeof(profile -> 'nullableText'), profile ->> 'emptyText' FROM notes WHERE id = $1`
	var omitted, nullable bool
	var nullType, emptyText string
	if err := work.Pool.QueryRow(ctx, presence, presentID).Scan(&omitted, &nullable, &nullType, &emptyText); err != nil || omitted || !nullable || nullType != "null" || emptyText != "" {
		t.Fatalf("document presence changed: omitted=%v nullable=%v type=%q text=%q err=%v", omitted, nullable, nullType, emptyText, err)
	}

	for _, tc := range []struct{ document, field string }{
		{`{}`, "count"},
		{`{"count":null}`, "count"},
		{`{"count":9223372036854775808}`, "count"},
		{`{"count":0,"state":"unknown"}`, "state"},
		{`{"count":0,"NullableText":null}`, "NullableText"},
		{`{"count":0,"extra":"new field"}`, "extra"},
		{`null`, "JSONB object"},
	} {
		const malformedProjection = `SELECT id, counter, details, enabled, label, "observedAt", $2::jsonb, rank, state, tags FROM notes WHERE id = $1`
		row, err := note.Scan(work.Pool.QueryRow(ctx, malformedProjection, presentID, tc.document))
		if !reflect.DeepEqual(row, note.Row{}) || err == nil || !strings.Contains(err.Error(), "profile") || !strings.Contains(err.Error(), tc.field) {
			t.Errorf("malformed profile %s returned row=%+v err=%v", tc.document, row, err)
		}
	}
}
