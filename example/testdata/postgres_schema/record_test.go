package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/enum_state"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/note"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_value"
	"github.com/jackc/pgx/v5"
)

func TestGeneratedScalarRecordValidation(t *testing.T) {
	valid := note.Row{Id: "0123456789abcdef01234567", Label: pointer("")}
	for _, tc := range []struct {
		field string
		edit  func(*note.Row)
	}{
		{"id", func(row *note.Row) { row.Id = "bad" }},
		{"label", func(row *note.Row) { row.Label = nil }},
		{"details", func(row *note.Row) { row.Details = pointer("\x00") }},
		{"observedAt", func(row *note.Row) { row.ObservedAt = pointer(time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)) }},
		{"state", func(row *note.Row) { row.State = pointer(enum_state.Value("unknown")) }},
	} {
		t.Run(tc.field, func(t *testing.T) {
			row := valid
			tc.edit(&row)
			args, err := note.Args(row)
			if args != nil || err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("invalid column %s produced args=%v err=%v", tc.field, args, err)
			}
		})
	}
	forged := valid
	forged.Id = "bad"
	if _, err := note.Args(forged); !errors.Is(err, postgres_value.ErrInvalidID) {
		t.Fatalf("ID validation did not retain the original error: %v", err)
	}
}

func TestGeneratedScalarRecordRoundTripOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, "scalar_records")
	audit := createStore(t, ctx, admin, dsn, "scalar_record_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"work": work, "audit": audit}); err != nil {
		t.Fatal(err)
	}
	const wantColumns = `"id", "counter", "details", "enabled", "label", "observedAt", "profile", "rank", "state", "tags"`
	if note.Columns != wantColumns || note.Table != `"notes"` {
		t.Fatalf("table=%s, columns=%s", note.Table, note.Columns)
	}

	absent := note.Row{Id: "0123456789abcdef01234567", Label: pointer("étiquette 水")}
	present := note.Row{
		Id:         "0123456789ABCDEF01234568",
		Label:      pointer(""),
		Details:    pointer(""),
		ObservedAt: pointer(time.Date(1969, time.December, 31, 18, 59, 59, 999999999, time.FixedZone("west", -5*3600))),
		Enabled:    pointer(false),
		Counter:    pointer(int64(0)),
		Rank:       pointer(int32(0)),
		State:      pointer(enum_state.Draft),
	}
	wantPresent := present
	wantPresent.Id = strings.ToLower(present.Id)
	wantPresent.ObservedAt = pointer(time.UnixMilli(-1).UTC())
	wantPresent.Counter = pointer(int64(0))
	const insert = `INSERT INTO ` + note.Table + ` (` + note.Columns + `) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`
	const query = `SELECT ` + note.Columns + ` FROM ` + note.Table + ` WHERE id = $1`
	for _, tc := range []struct{ input, want note.Row }{{absent, absent}, {present, wantPresent}} {
		args, err := note.Args(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		if tc.input.Counter != nil {
			*tc.input.Counter = 9
		}
		if _, err := work.Pool.Exec(ctx, insert, args...); err != nil {
			t.Fatal(err)
		}
		got, err := note.Scan(work.Pool.QueryRow(ctx, query, tc.want.Id))
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("scalar row mismatch for %q: got %+v, want %+v, err=%v", tc.want.Id, got, tc.want, err)
		}
	}
	missing := work.Pool.QueryRow(ctx, query, "ffffffffffffffffffffffff")
	if got, err := note.Scan(missing); !reflect.DeepEqual(got, note.Row{}) || !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("missing row produced %+v and %v", got, err)
	}
	const invalidProjection = `SELECT "id", "counter", "details", "enabled", NULL::text, "observedAt", "profile", "rank", "state", "tags" FROM ` + note.Table + ` WHERE id = $1`
	got, err := note.Scan(work.Pool.QueryRow(ctx, invalidProjection, absent.Id))
	if !reflect.DeepEqual(got, note.Row{}) || err == nil || !strings.Contains(err.Error(), `field "label" is required`) {
		t.Fatalf("invalid projection produced %+v and %v", got, err)
	}
}
