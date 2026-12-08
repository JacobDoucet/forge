package array_record_api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/array_record"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/array_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"github.com/jackc/pgx/v5"
)

func arrayFilterValue[T any](value T) *T { return &value }

func TestGeneratedNativeArrayEmptiness(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "array_where")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	table := store.Table(record.TableName)
	const literal = "O'Reilly $2"
	const maxCounter = int64(1<<63 - 1)
	for i, row := range []struct {
		bits     []bool
		texts    []string
		counters []int64
		ranks    []int32
	}{
		{[]bool{}, nil, nil, nil},
		{[]bool{false}, nil, nil, nil},
		{[]bool{false}, []string{}, []int64{}, []int32{}},
		{[]bool{}, []string{""}, []int64{0}, []int32{0}},
		{[]bool{false}, []string{"same", "same"}, []int64{maxCounter}, []int32{1}},
		{[]bool{true}, []string{literal, "zulu"}, []int64{-1}, []int32{1}},
	} {
		if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+
			" (id,bits,texts,counters,ranks) VALUES ($1,$2::pg_catalog.bool[],$3::pg_catalog.text[],$4::pg_catalog.int8[],$5::pg_catalog.int4[])",
			fmt.Sprintf("%024x", i+1), row.bits, row.texts, row.counters, row.ranks); err != nil {
			t.Fatal(err)
		}
	}

	var nilList []string
	for _, tc := range []struct {
		name  string
		where array_record.WhereClause
		want  []string
	}{
		{"optional empty", array_record.WhereClause{TextsEmpty: arrayFilterValue(true)}, []string{"000000000000000000000001", "000000000000000000000002", "000000000000000000000003"}},
		{"optional nonempty", array_record.WhereClause{TextsEmpty: arrayFilterValue(false)}, []string{"000000000000000000000004", "000000000000000000000005", "000000000000000000000006"}},
		{"required empty", array_record.WhereClause{BitsEmpty: arrayFilterValue(true)}, []string{"000000000000000000000001", "000000000000000000000004"}},
		{"required nonempty", array_record.WhereClause{BitsEmpty: arrayFilterValue(false)}, []string{"000000000000000000000002", "000000000000000000000003", "000000000000000000000005", "000000000000000000000006"}},
		{"combined", array_record.WhereClause{BitsEmpty: arrayFilterValue(false), TextsEmpty: arrayFilterValue(true)}, []string{"000000000000000000000002", "000000000000000000000003"}},

		{"literal text equality", array_record.WhereClause{TextsEq: arrayFilterValue(literal)}, []string{"000000000000000000000006"}},
		{"case differs", array_record.WhereClause{TextsEq: arrayFilterValue(strings.ToLower(literal))}, nil},
		{"empty string is an element", array_record.WhereClause{TextsEq: arrayFilterValue("")}, []string{"000000000000000000000004"}},
		{"duplicates still match once", array_record.WhereClause{TextsEq: arrayFilterValue("same")}, []string{"000000000000000000000005"}},
		{"negative includes absent and empty", array_record.WhereClause{TextsNe: arrayFilterValue("same")}, []string{"000000000000000000000001", "000000000000000000000002", "000000000000000000000003", "000000000000000000000004", "000000000000000000000006"}},
		{"same field equality and inequality", array_record.WhereClause{TextsEq: arrayFilterValue(literal), TextsNe: arrayFilterValue("same")}, []string{"000000000000000000000006"}},
		{"same field contradiction", array_record.WhereClause{TextsEq: arrayFilterValue("same"), TextsNe: arrayFilterValue("same")}, nil},
		{"boolean false element", array_record.WhereClause{BitsEq: arrayFilterValue(false)}, []string{"000000000000000000000002", "000000000000000000000003", "000000000000000000000005"}},
		{"int64 maximum element", array_record.WhereClause{CountersEq: arrayFilterValue(maxCounter)}, []string{"000000000000000000000005"}},
		{"int64 zero element", array_record.WhereClause{CountersEq: arrayFilterValue(int64(0))}, []string{"000000000000000000000004"}},

		{"array overlap", array_record.WhereClause{TextsIn: arrayFilterValue([]string{"same", literal})}, []string{"000000000000000000000005", "000000000000000000000006"}},
		{"negative array overlap", array_record.WhereClause{TextsNin: arrayFilterValue([]string{"same", literal})}, []string{"000000000000000000000001", "000000000000000000000002", "000000000000000000000003", "000000000000000000000004"}},
		{"duplicate membership operands", array_record.WhereClause{TextsIn: arrayFilterValue([]string{"same", "same"})}, []string{"000000000000000000000005"}},
		{"empty string membership", array_record.WhereClause{TextsIn: arrayFilterValue([]string{""})}, []string{"000000000000000000000004"}},
		{"membership remains case-sensitive", array_record.WhereClause{TextsIn: arrayFilterValue([]string{strings.ToLower(literal)})}, nil},
		{"empty membership", array_record.WhereClause{TextsIn: arrayFilterValue([]string{})}, nil},
		{"nil membership", array_record.WhereClause{TextsIn: &nilList}, nil},
		{"empty negative membership", array_record.WhereClause{TextsNin: arrayFilterValue([]string{})}, []string{"000000000000000000000001", "000000000000000000000002", "000000000000000000000003", "000000000000000000000004", "000000000000000000000005", "000000000000000000000006"}},
		{"nil negative membership", array_record.WhereClause{TextsNin: &nilList}, []string{"000000000000000000000001", "000000000000000000000002", "000000000000000000000003", "000000000000000000000004", "000000000000000000000005", "000000000000000000000006"}},
		{"negative membership with emptiness", array_record.WhereClause{TextsEmpty: arrayFilterValue(true), TextsNin: arrayFilterValue([]string{"same"})}, []string{"000000000000000000000001", "000000000000000000000002", "000000000000000000000003"}},
		{"contradictory membership", array_record.WhereClause{TextsIn: arrayFilterValue([]string{"same"}), TextsNin: arrayFilterValue([]string{"same"})}, nil},
		{"boolean membership", array_record.WhereClause{BitsIn: arrayFilterValue([]bool{false})}, []string{"000000000000000000000002", "000000000000000000000003", "000000000000000000000005"}},
		{"int64 membership", array_record.WhereClause{CountersIn: arrayFilterValue([]int64{0, maxCounter})}, []string{"000000000000000000000004", "000000000000000000000005"}},

		{"separate text bounds match different elements", array_record.WhereClause{TextsGt: arrayFilterValue("y"), TextsLt: arrayFilterValue("a")}, []string{"000000000000000000000006"}},
		{"inclusive text zero bounds", array_record.WhereClause{TextsGte: arrayFilterValue(""), TextsLte: arrayFilterValue("")}, []string{"000000000000000000000004"}},
		{"binary text order excludes lowercase", array_record.WhereClause{TextsGt: arrayFilterValue(""), TextsLt: arrayFilterValue("a")}, []string{"000000000000000000000006"}},
		{"array bound with equality", array_record.WhereClause{TextsGte: arrayFilterValue("zulu"), TextsEq: arrayFilterValue(literal)}, []string{"000000000000000000000006"}},
		{"boolean upper bound", array_record.WhereClause{BitsGt: arrayFilterValue(false)}, []string{"000000000000000000000006"}},
		{"boolean inclusive lower values", array_record.WhereClause{BitsLte: arrayFilterValue(false)}, []string{"000000000000000000000002", "000000000000000000000003", "000000000000000000000005"}},
		{"positive int64 element", array_record.WhereClause{CountersGt: arrayFilterValue(int64(0))}, []string{"000000000000000000000005"}},
		{"int64 zero range", array_record.WhereClause{CountersGte: arrayFilterValue(int64(0)), CountersLt: arrayFilterValue(int64(1))}, []string{"000000000000000000000004"}},
		{"ID outside list filter", array_record.WhereClause{IdEq: arrayFilterValue("000000000000000000000004"), TextsEmpty: arrayFilterValue(true)}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where, args, err := preparePostgresSearchFilter(ctx, store, actor, tc.where, 1)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(where, literal) {
				t.Fatalf("caller operand leaked into SQL: %q", where)
			}

			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::pg_catalog.bool AND "+where+" ORDER BY id", append([]any{true}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v, err=%v", got, tc.want, err)
			}

			predicate, err := postgresSearchPredicate(tc.where)
			if err != nil {
				t.Fatal(err)
			}
			page, fields, total, err := record.ReadSearchPage(ctx, store, actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 2})
			if err != nil || total != int64(len(got)) || len(fields) != 0 || len(page) != min(len(got), 2) {
				t.Fatalf("page and filter disagreed: %+v, %v, %d, %v", page, fields, total, err)
			}
		})
	}
	for _, tc := range []struct {
		where array_record.WhereClause
		want  error
	}{

		{array_record.WhereClause{RanksGt: arrayFilterValue(int32(0))}, core.ErrUnauthorized},
		{array_record.WhereClause{RanksIn: arrayFilterValue([]int32{})}, core.ErrUnauthorized},
		{array_record.WhereClause{RanksNin: arrayFilterValue([]int32{})}, core.ErrUnauthorized},
		{array_record.WhereClause{TextsIn: arrayFilterValue(make([]string, core.MaxPredicateOperands+1))}, core.ErrInvalid},
		{array_record.WhereClause{TextsNin: arrayFilterValue(make([]string, core.MaxPredicateOperands+1))}, core.ErrInvalid},
		{array_record.WhereClause{RanksEq: arrayFilterValue(int32(0))}, core.ErrUnauthorized},
		{array_record.WhereClause{RanksNe: arrayFilterValue(int32(0))}, core.ErrUnauthorized},
		{array_record.WhereClause{RanksEmpty: arrayFilterValue(true)}, core.ErrUnauthorized},
		{array_record.WhereClause{RanksEmpty: arrayFilterValue(false)}, core.ErrUnauthorized},
		{array_record.WhereClause{TextsEmpty: arrayFilterValue(true), TextsLike: arrayFilterValue("same")}, core.ErrUnsupported},
		{array_record.WhereClause{TextsExists: arrayFilterValue(true)}, core.ErrUnsupported},
	} {
		sql, args, err := preparePostgresSearchFilter(ctx, store, actor, tc.where, 0)
		if sql != "" || args != nil || !errors.Is(err, tc.want) {
			t.Fatalf("gated array predicate returned %q, %v, %v, want %v", sql, args, err, tc.want)
		}
	}

	privilegedWhere := array_record.WhereClause{RanksEq: arrayFilterValue(int32(0))}
	predicate, err := postgresSearchPredicate(privilegedWhere)
	if err != nil {
		t.Fatal(err)
	}
	privileged, _, count, err := record.ReadSearchPage(ctx, store, permissions.NewSuperActor(), predicate, nil, nil, postgres_read.PageBounds{Limit: 2})
	if err != nil || count != 1 || len(privileged) != 1 || privileged[0].Id != "000000000000000000000004" {
		t.Fatalf("typed privileged int32 element filter returned %+v, %v, %v", privileged, count, err)
	}

	texts := core.NewArrayField[string](core.FieldSpec{Model: "ArrayRecord", Name: "texts"})
	for _, guard := range []core.Predicate{texts.LengthEq(0), texts.Contains(""), core.NewField[string](core.FieldSpec{Model: "ArrayRecord", Name: "texts"}).In("")} {
		sql, args, err := record.CompilePredicate(guard, 0)
		if sql != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("array search widened mutation predicate support: %q, %v, %v", sql, args, err)
		}
	}
	spec := core.FieldSpec{Model: "ArrayRecord", Name: "texts", Path: "texts", Array: true, Ordered: true, Encode: core.EncodeScalar[string]}
	membership := core.NewField[string](spec).In("same")
	schema := core.Schema{"texts": spec}
	if err := schema.ValidateSearchPredicate(membership); err != nil {
		t.Fatalf("array membership must validate for search: %v", err)
	}
	if err := schema.ValidatePredicate(membership); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("array membership must remain gated for mutation: %v", err)
	}
	bound := core.NewField[string](spec).Lt("same")
	if err := schema.ValidateSearchPredicate(bound); err != nil {
		t.Fatalf("array range must validate for search: %v", err)
	}
	if err := schema.ValidatePredicate(bound); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("array range must remain gated for mutation: %v", err)
	}

	sort := []postgres_read.SortTerm{{Field: "texts"}}
	rows, fields, total, err := record.ReadSearchPage(ctx, store, actor, nil, nil, sort, postgres_read.PageBounds{Limit: 2})
	if rows != nil || fields != nil || total != 0 || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("array predicate metadata widened sort: %+v, %v, %d, %v", rows, fields, total, err)
	}
}

func TestGeneratedNativeArrayProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "array_projection", trace)[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const first = "000000000000000000000001"
	const second = "000000000000000000000002"
	const third = "000000000000000000000003"
	const bigCounter = int64(1<<63 - 1)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,bits,texts,counters,ranks,sizes)
        VALUES ($1,'{}',NULL,NULL,NULL,NULL),
               ($2,'{false}','{}','{}','{0}','{}'),
               ($3,'{true,false}','{"same","same",""}',$4,'{7,0,7}','{-3,0,9}')`, first, second, third, []int64{bigCounter, 0, bigCounter})
	if err != nil {
		t.Fatal(err)
	}
	demand := []string{"texts", "bits", "counters", "ranks", "sizes", "texts"}
	bounds := postgres_read.PageBounds{Limit: 3}
	rows, fields, total, err := record.ReadSearchPage(ctx, store, actor, nil, demand, nil, bounds)
	if err != nil || total != 3 || len(rows) != 3 ||
		!slices.Equal(fields, []string{"texts", "bits", "counters", "sizes"}) ||
		strings.Contains(trace.Statement, `"ranks"`) || !strings.Contains(trace.Statement, `candidate."sizes"`) {
		t.Fatalf("incorrect array projection: %+v, %v, %d, %v; SQL %q", rows, fields, total, err, trace.Statement)
	}
	if rows[0].Id != first || rows[0].Texts != nil || rows[0].Bits == nil || len(rows[0].Bits) != 0 || rows[0].Counters != nil || rows[0].Sizes != nil ||
		rows[1].Id != second || rows[1].Texts == nil || len(rows[1].Texts) != 0 || rows[1].Counters == nil || len(rows[1].Counters) != 0 || rows[1].Sizes == nil || len(rows[1].Sizes) != 0 ||
		rows[2].Id != third || rows[2].Ranks != nil || !slices.Equal(rows[2].Texts, []string{"same", "same", ""}) ||
		!slices.Equal(rows[2].Bits, []bool{true, false}) || !slices.Equal(rows[2].Counters, []int64{bigCounter, 0, bigCounter}) ||
		!slices.Equal(rows[2].Sizes, []int64{-3, 0, 9}) {
		t.Fatalf("array projection lost presence, element values or ordering: %+v", rows)
	}

	predicate, err := postgresSearchPredicate(array_record.WhereClause{SizesEq: arrayFilterValue(9)})
	if err != nil {
		t.Fatal(err)
	}
	rows, fields, total, err = record.ReadSearchPage(ctx, store, permissions.NewSuperActor(), predicate, []string{"ranks"}, nil, bounds)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Id != third || rows[0].Sizes != nil ||
		!slices.Equal(fields, []string{"ranks"}) || !slices.Equal(rows[0].Ranks, []int32{7, 0, 7}) {
		t.Fatalf("privileged array selection with predicate returned %+v, %v, %d, %v", rows, fields, total, err)
	}
	if _, _, err := record.ReadScalarByID(ctx, store, actor, first, []string{"texts"}); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("scalar ID lookup accepted an array projection: %v", err)
	}
}

func TestGeneratedNativeArrayProjectionRejectsMalformedRows(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// An isolated view exercises the decoder for values that normal DDL rejects.
	store := postgres_search_fixture.EmptyStores(t, ctx, "malformed_array")[record.StoreName]
	_, err := store.Executor().Exec(ctx, "CREATE VIEW "+store.Table(record.TableName)+` AS
        SELECT '000000000000000000000001'::pg_catalog.text AS id, ARRAY['ok']::pg_catalog.text[] AS texts,
               ARRAY[1]::pg_catalog.int4[] AS ranks
        UNION ALL
        SELECT '000000000000000000000002', ARRAY[NULL]::pg_catalog.text[], ARRAY[NULL]::pg_catalog.int4[]`)
	if err != nil {
		t.Fatal(err)
	}
	actor := &postgres_search_fixture.Worker{}
	bounds := postgres_read.PageBounds{Limit: 2}
	rows, fields, total, err := record.ReadSearchPage(ctx, store, actor, nil, []string{"ranks"}, nil, bounds)
	if err != nil || total != 2 || len(fields) != 0 || len(rows) != 2 || rows[1].Ranks != nil {
		t.Fatalf("unreadable malformed field affected an ID-only page: %+v, %v, %d, %v", rows, fields, total, err)
	}
	rows, fields, total, err = record.ReadSearchPage(ctx, store, actor, nil, []string{"texts"}, nil, bounds)
	if err == nil || !strings.Contains(err.Error(), "NULL PostgreSQL array element at index 0") || rows != nil || fields != nil || total != 0 {
		t.Fatalf("malformed second row exposed partial results: %+v, %v, %d, %v", rows, fields, total, err)
	}
}

type arraySearchActor struct {
	postgres_search_fixture.Worker
	id string
}

func (actor *arraySearchActor) GetActorId() string { return actor.id }

func TestGeneratedNativeArraySearchClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "array_search_client", trace)[record.StoreName]
	actor := &arraySearchActor{id: "worker:array-search"}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const present = "000000000000000000000003"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,bits,texts,counters,ranks,sizes)
        VALUES ($1,'{}',NULL,NULL,'{1}',NULL),
               ($2,'{false}','{}','{}','{1}','{}'),
               ($3,'{true,false}','{"match","match",""}','{0,500}', '{1}', '{-7,0,9}')`, absent, empty, present)
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	mode := ""
	client, err := newPostgresMutationClient(store, MutationHooks{},
		Hooks{
			OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where array_record.WhereClause, options QueryOptions) (array_record.WhereClause, QueryOptions, error) {
				calls = append(calls, "before")
				switch mode {
				case "rewrite":
					where.TextsEq = arrayFilterValue("match")
					selection := NewProjection(false)
					selection.Texts, selection.Sizes, selection.Ranks = true, true, true
					options.Projection = &selection
					options.Skip = -2
				case "actor changed":
					actor.id = "worker:changed"
				}
				return where, options, nil
			},
			OnSearch: func(_ context.Context, _ permissions.Actor, found QueryResult, visible Projection, err error) error {
				calls = append(calls, "after first")
				if err != nil || visible.Ranks || len(found.Data) == 0 {
					t.Fatalf("first hook saw the wrong response: %+v, %+v, %v", found, visible, err)
				}
				row := &found.Data[len(found.Data)-1]
				if row.Ranks != nil || len(row.Texts) != 3 || len(row.Sizes) != 3 {
					t.Fatalf("first hook got unexpected arrays: %+v", row)
				}
				row.Texts[0], row.Sizes[0] = "overwritten", 999
				if len(row.Bits) > 0 {
					row.Bits[0] = false
				}
				return nil
			},
		}, Hooks{
			OnSearch: func(_ context.Context, _ permissions.Actor, found QueryResult, _ Projection, _ error) error {
				calls = append(calls, "after second")
				row := found.Data[len(found.Data)-1]
				if !slices.Equal(row.Texts, []string{"match", "match", ""}) || !slices.Equal(row.Sizes, []int{-7, 0, 9}) ||
					len(row.Bits) > 0 && !row.Bits[0] {
					t.Fatalf("hooks shared mutable arrays: %+v", row)
				}
				return nil
			},
		})
	if err != nil {
		t.Fatal(err)
	}

	result, visible, err := client.Search(ctx, actor, array_record.WhereClause{}, QueryOptions{})
	if err != nil || result.Total != 3 || len(result.Data) != 3 || result.Skip != 0 || visible.Ranks || !visible.Texts ||
		!visible.Bits || !visible.Sizes || !visible.Counters || strings.Contains(trace.Statement, `"ranks"`) ||
		!slices.Equal(calls, []string{"before", "after first", "after second"}) {
		t.Fatalf("default projected Search returned %+v, %+v, %v, hooks %v, SQL %q", result, visible, err, calls, trace.Statement)
	}
	if result.Data[0].Id != absent || result.Data[0].Texts != nil || result.Data[0].Sizes != nil || result.Data[0].Bits == nil ||
		result.Data[1].Id != empty || result.Data[1].Texts == nil || len(result.Data[1].Texts) != 0 || result.Data[1].Sizes == nil || len(result.Data[1].Sizes) != 0 ||
		result.Data[2].Id != present || !slices.Equal(result.Data[2].Texts, []string{"match", "match", ""}) ||
		!slices.Equal(result.Data[2].Sizes, []int{-7, 0, 9}) || !slices.Equal(result.Data[2].Bits, []bool{true, false}) ||
		!slices.Equal(result.Data[2].Counters, []int64{0, 500}) {
		t.Fatalf("client lost an array state or shared arrays with hooks: %+v", result.Data)
	}
	mode, calls = "rewrite", nil
	result, visible, err = client.Search(ctx, actor, array_record.WhereClause{}, QueryOptions{})
	if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Id != present || result.Skip != -2 ||
		!visible.Texts || !visible.Sizes || visible.Ranks || visible.Bits || result.Data[0].Bits != nil ||
		!slices.Equal(result.Data[0].Texts, []string{"match", "match", ""}) || !slices.Equal(result.Data[0].Sizes, []int{-7, 0, 9}) ||
		!slices.Equal(calls, []string{"before", "after first", "after second"}) {
		t.Fatalf("rewritten Search returned %+v, %+v, %v, hooks %v", result, visible, err, calls)
	}

	for _, tc := range []struct {
		mode  string
		where array_record.WhereClause
		hooks []string
	}{
		{"preflight denied", array_record.WhereClause{RanksEq: arrayFilterValue(int32(1))}, nil},
		{"actor changed", array_record.WhereClause{}, []string{"before"}},
	} {
		mode, calls, trace.Statement = tc.mode, nil, ""
		result, visible, err = client.Search(ctx, actor, tc.where, QueryOptions{})
		if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Data != nil || result.Total != 0 ||
			visible != (Projection{}) || !slices.Equal(calls, tc.hooks) || trace.Statement != "" {
			t.Fatalf("denied Search returned %+v, %+v, %v, hooks %v, SQL %q", result, visible, err, calls, trace.Statement)
		}
	}
}
