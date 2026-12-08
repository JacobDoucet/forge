package array_record_api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/array_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/array_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"github.com/jackc/pgx/v5"
)

func arrayFilterValue[T any](value T) *T { return &value }

func TestGeneratedNativeArrayEmptiness(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "array_where")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	table := store.Table(record.TableName)
	for i, row := range []struct {
		bits  []bool
		texts []string
	}{
		{[]bool{}, nil},
		{[]bool{false}, nil},
		{[]bool{false}, []string{}},
		{[]bool{}, []string{""}},
		{[]bool{false}, []string{"same", "same"}},
		{[]bool{true}, []string{"value"}},
	} {
		if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+
			" (id,bits,texts) VALUES ($1,$2::pg_catalog.bool[],$3::pg_catalog.text[])",
			fmt.Sprintf("%024x", i+1), row.bits, row.texts); err != nil {
			t.Fatal(err)
		}
	}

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
		{"ID outside list filter", array_record.WhereClause{IdEq: arrayFilterValue("000000000000000000000004"), TextsEmpty: arrayFilterValue(true)}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where, args, err := preparePostgresSearchFilter(ctx, store, actor, tc.where, 1)
			if err != nil {
				t.Fatal(err)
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
		{array_record.WhereClause{RanksEmpty: arrayFilterValue(true)}, core.ErrUnauthorized},
		{array_record.WhereClause{RanksEmpty: arrayFilterValue(false)}, core.ErrUnauthorized},
		{array_record.WhereClause{TextsEmpty: arrayFilterValue(true), TextsIn: arrayFilterValue([]string{"same"})}, core.ErrUnsupported},
		{array_record.WhereClause{TextsExists: arrayFilterValue(true)}, core.ErrUnsupported},
	} {
		sql, args, err := preparePostgresSearchFilter(ctx, store, actor, tc.where, 0)
		if sql != "" || args != nil || !errors.Is(err, tc.want) {
			t.Fatalf("gated array predicate returned %q, %v, %v, want %v", sql, args, err, tc.want)
		}
	}

	texts := core.NewArrayField[string](core.FieldSpec{Model: "ArrayRecord", Name: "texts"})
	sql, args, err := record.CompilePredicate(texts.LengthEq(0), 0)
	if sql != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("array search widened mutation predicate support: %q, %v, %v", sql, args, err)
	}
}
