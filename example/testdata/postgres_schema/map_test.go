package bootstrap_test

import (
	"context"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/enum_state"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/map_record"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
)

func TestGeneratedJSONBMapValidation(t *testing.T) {
	valid := map_record.Row{Id: "000000000000000000000001", Flags: map[string]*bool{}}
	for _, tc := range []struct {
		field string
		edit  func(*map_record.Row)
	}{
		{"flags", func(row *map_record.Row) { row.Flags = nil }},
		{"texts", func(row *map_record.Row) { row.Texts = map[string]*string{"\x00": nil} }},
		{"texts", func(row *map_record.Row) { row.Texts = map[string]*string{"value": pointer("\xff")} }},
		{"states", func(row *map_record.Row) {
			row.States = map[string]*enum_state.Value{"value": pointer(enum_state.Value("unknown"))}
		}},
		{"times", func(row *map_record.Row) {
			row.Times = map[string]*time.Time{"value": pointer(time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC))}
		}},
	} {
		row := valid
		tc.edit(&row)
		if args, err := map_record.Args(row); args != nil || err == nil || !strings.Contains(err.Error(), tc.field) {
			t.Errorf("invalid %s produced args=%v, err=%v", tc.field, args, err)
		}
	}
}

func TestGeneratedJSONBMapsOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, "jsonb_maps")
	audit := createStore(t, ctx, admin, dsn, "jsonb_map_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"work": work, "audit": audit}); err != nil {
		t.Fatal(err)
	}

	const absentID = "000000000000000000000001"
	const presentID = "000000000000000000000002"
	const key = "dot.key'水"
	const columns = `"id", "flags", "large", "ranks", "states", "texts", "times"`
	if map_record.Columns != columns {
		t.Fatalf("columns=%s, want %s", map_record.Columns, columns)
	}
	const insert = `INSERT INTO ` + map_record.Table + ` (` + map_record.Columns + `) VALUES ($1,$2,$3,$4,$5,$6,$7)`
	const selectRow = `SELECT ` + map_record.Columns + ` FROM ` + map_record.Table + ` WHERE id = $1`
	inputTime := time.Date(1969, 12, 31, 18, 59, 59, 999999999, time.FixedZone("west", -5*3600))
	originalTime := inputTime
	for _, input := range []map_record.Row{
		{Id: absentID, Flags: map[string]*bool{}},
		{
			Id:     presentID,
			Flags:  map[string]*bool{"null": nil, "disabled": pointer(false)},
			Large:  map[string]*int64{"min": pointer(int64(math.MinInt64)), "max": pointer(int64(math.MaxInt64))},
			Ranks:  map[string]*int32{"min": pointer(int32(math.MinInt32)), "max": pointer(int32(math.MaxInt32))},
			States: map[string]*enum_state.Value{"value": pointer(enum_state.Draft)},
			Texts:  map[string]*string{"null": nil, key: pointer("")},
			Times:  map[string]*time.Time{"value": &inputTime},
		},
	} {
		want := input
		if input.Id == presentID {
			want.Texts = map[string]*string{"null": nil, key: pointer("")}
			want.Times = map[string]*time.Time{"value": pointer(time.UnixMilli(-1).UTC())}
		}
		args, err := map_record.Args(input)
		if err != nil {
			t.Fatal(err)
		}
		if input.Id == presentID {
			if input.Times["value"] != &inputTime || inputTime != originalTime {
				t.Fatal("encoding changed the source map")
			}
			*input.Texts[key] = "changed after encoding"
		}
		if _, err := work.Pool.Exec(ctx, insert, append([]any{pgx.QueryExecModeSimpleProtocol}, args...)...); err != nil {
			t.Fatal(err)
		}
		got, err := map_record.Scan(work.Pool.QueryRow(ctx, selectRow, input.Id))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("map row=%+v, want=%+v, err=%v", got, want, err)
		}
	}
	const selectPresence = `SELECT texts ? 'null', jsonb_typeof(texts -> 'null'), texts ? 'missing', texts ->> $2 FROM map_records WHERE id = $1`
	var explicit, missing bool
	var jsonType, val string
	if err := work.Pool.QueryRow(ctx, selectPresence, presentID, key).Scan(&explicit, &jsonType, &missing, &val); err != nil || !explicit || jsonType != "null" || missing || val != "" {
		t.Fatalf("JSONB presence changed: explicit=%v type=%q missing=%v value=%q err=%v", explicit, jsonType, missing, val, err)
	}

	for _, tc := range []struct{ field, value string }{
		{"large", `'{"x":9223372036854775808}'::jsonb`},
		{"large", `'null'::jsonb`},
		{"states", `'{"x":"unknown"}'::jsonb`},
		{"ranks", `'{"x":1.5}'::jsonb`},
		{"texts", `'[]'::jsonb`},
		{"times", `'{"x":"9999-12-31T23:59:59-01:00"}'::jsonb`},
	} {
		expressions := make([]string, 0, 7)
		expressions = append(expressions, "$1::text", "'{}'::jsonb")
		for _, field := range []string{"large", "ranks", "states", "texts", "times"} {
			if field == tc.field {
				expressions = append(expressions, tc.value)
			} else {
				expressions = append(expressions, "NULL::jsonb")
			}
		}
		got, err := map_record.Scan(work.Pool.QueryRow(ctx, "SELECT "+strings.Join(expressions, ", "), absentID))
		if !reflect.DeepEqual(got, map_record.Row{}) || err == nil || !strings.Contains(err.Error(), tc.field) {
			t.Errorf("invalid projection for %s produced row=%+v, err=%v", tc.field, got, err)
		}
	}
}
