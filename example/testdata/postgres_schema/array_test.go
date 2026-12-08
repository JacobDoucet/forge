package bootstrap_test

import (
	"context"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/array_record"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
)

func TestGeneratedNativeArraysOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, "native_arrays")
	audit := createStore(t, ctx, admin, dsn, "native_array_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"work": work, "audit": audit}); err != nil {
		t.Fatal(err)
	}

	const id = "000000000000000000000001"
	if args, err := array_record.Args(array_record.Row{Id: id}); args != nil || err == nil || !strings.Contains(err.Error(), `field "bits" is required`) {
		t.Fatalf("absent required array produced args=%v err=%v", args, err)
	}
	if args, err := array_record.Args(array_record.Row{Id: id, Bits: []bool{}, Texts: []string{"valid", "\xff"}}); args != nil || err == nil || !strings.Contains(err.Error(), `field "texts" element 1`) {
		t.Fatalf("invalid text array produced args=%v err=%v", args, err)
	}

	const insert = `INSERT INTO ` + array_record.Table + ` (` + array_record.Columns + `) VALUES ($1,$2,$3,$4,$5,$6)`
	const query = `SELECT ` + array_record.Columns + ` FROM ` + array_record.Table + ` WHERE id = $1`
	modes := []pgx.QueryExecMode{pgx.QueryExecModeCacheStatement, pgx.QueryExecModeSimpleProtocol}
	for _, input := range []array_record.Row{
		{Id: id, Bits: []bool{}},
		{Id: "000000000000000000000002", Bits: []bool{false}, Counters: []int64{}, Ranks: []int32{}, Sizes: []int64{}, Texts: []string{}},
		{
			Id:       "000000000000000000000003",
			Bits:     []bool{false, false, true},
			Counters: []int64{math.MinInt64, 0, math.MaxInt64},
			Ranks:    []int32{math.MaxInt32, math.MinInt32},
			Sizes:    []int64{-3, 0, 9},
			Texts:    []string{"β", "", "β"},
		},
	} {
		want := input
		want.Bits = slices.Clone(want.Bits)
		want.Texts = slices.Clone(want.Texts)
		args, err := array_record.Args(input)
		if err != nil {
			t.Fatal(err)
		}
		if len(input.Bits) != 0 {
			input.Bits[0] = true
		}
		if len(input.Texts) != 0 {
			input.Texts[0] = "mutated after binding"
		}
		if _, err := work.Pool.Exec(ctx, insert, args...); err != nil {
			t.Fatal(err)
		}
		for _, mode := range modes {
			got, err := array_record.Scan(work.Pool.QueryRow(ctx, query, mode, input.Id))
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("array row=%+v, want=%+v, mode=%v, err=%v", got, want, mode, err)
			}
		}
	}

	for _, tc := range []struct{ expression, wantError string }{
		{`ARRAY['ok', NULL]::text[]`, "NULL PostgreSQL array element at index 1"},
		{`ARRAY[['x','y'],['y','x']]::text[]`, "one-dimensional PostgreSQL array"},
		{`'[0:1]={x,y}'::text[]`, "lower bound 1"},
	} {
		const projection = `SELECT $1::text, ARRAY[true], NULL::bigint[], NULL::bigint[], NULL::int4[], `
		for _, mode := range modes {
			got, err := array_record.Scan(work.Pool.QueryRow(ctx, projection+tc.expression, mode, id))
			if !reflect.DeepEqual(got, array_record.Row{}) || err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Errorf("invalid projection %s produced row=%+v, mode=%v, err=%v", tc.expression, got, mode, err)
			}
		}
	}
}
