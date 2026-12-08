package nested_record_api

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/document"
	"example.com/forge-bootstrap-fixture/generated/document_link"
	"example.com/forge-bootstrap-fixture/generated/enum_state"
	"example.com/forge-bootstrap-fixture/generated/envelope"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/nested_record"
	"github.com/jackc/pgx/v5"
)

func nestedValue[T any](value T) *T { return &value }

func nestedWhere(leaf document.WhereClause) nested_record.WhereClause {
	return nested_record.WhereClause{Body: &envelope.WhereClause{Attached: &document_link.WhereClause{Document: &leaf}}}
}

func TestGeneratedLegacyNestedTextFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_where")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}

	const missingDocument = "000000000000000000000001"
	const missingLeaf = "000000000000000000000002"
	const explicitNull = "000000000000000000000003"
	const emptyText = "000000000000000000000004"
	const match = "000000000000000000000005"
	const other = "000000000000000000000006"
	const nullAncestor = "000000000000000000000007"
	const literal = "O'Reilly $3"
	table := store.Table(record.TableName)
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),
        ($2,'{"empty":{},"attached":{"document":{"count":0}}}'),
        ($3,'{"empty":{},"attached":{"document":{"count":0,"nullableText":null}}}'),
        ($4,'{"empty":{},"attached":{"document":{"count":0,"nullableText":""}}}'),
        ($5,'{"empty":{},"attached":{"document":{"count":0,"nullableText":"O''Reilly $3","privateText":"hidden"}}}'),
        ($6,'{"empty":{},"attached":{"document":{"count":0,"nullableText":"o''reilly $3"}}}'),
        ($7,'{"empty":{},"attached":null}')`,
		missingDocument, missingLeaf, explicitNull, emptyText, match, other, nullAncestor); err != nil {
		t.Fatal(err)
	}

	var nilList []string
	rootAndNested := nestedWhere(document.WhereClause{NullableTextIn: nestedValue([]string{literal, ""})})
	rootAndNested.IdEq = nestedValue(emptyText)
	for _, tc := range []struct {
		name  string
		where nested_record.WhereClause
		want  []string
	}{
		{"empty embedded clause", nested_record.WhereClause{Body: &envelope.WhereClause{}}, []string{missingDocument, missingLeaf, explicitNull, emptyText, match, other, nullAncestor}},
		{"equality", nestedWhere(document.WhereClause{NullableTextEq: nestedValue(literal)}), []string{match}},
		{"membership", nestedWhere(document.WhereClause{NullableTextIn: nestedValue([]string{literal, ""})}), []string{emptyText, match}},
		{"same-leaf conjunction", nestedWhere(document.WhereClause{NullableTextEq: nestedValue(literal), NullableTextIn: nestedValue([]string{literal, ""})}), []string{match}},
		{"contradictory same-leaf conjunction", nestedWhere(document.WhereClause{NullableTextEq: nestedValue(literal), NullableTextIn: nestedValue([]string{""})}), nil},
		{"empty list", nestedWhere(document.WhereClause{NullableTextIn: nestedValue([]string{})}), nil},
		{"nil list", nestedWhere(document.WhereClause{NullableTextIn: &nilList}), nil},

		{"inequality includes absent and null", nestedWhere(document.WhereClause{NullableTextNe: nestedValue(literal)}), []string{missingDocument, missingLeaf, explicitNull, emptyText, other, nullAncestor}},
		{"negative membership", nestedWhere(document.WhereClause{NullableTextNin: nestedValue([]string{literal, ""})}), []string{missingDocument, missingLeaf, explicitNull, other, nullAncestor}},
		{"nil negative membership", nestedWhere(document.WhereClause{NullableTextNin: &nilList}), []string{missingDocument, missingLeaf, explicitNull, emptyText, match, other, nullAncestor}},
		{"empty negative membership", nestedWhere(document.WhereClause{NullableTextNin: nestedValue([]string{})}), []string{missingDocument, missingLeaf, explicitNull, emptyText, match, other, nullAncestor}},
		{"binary lower bound", nestedWhere(document.WhereClause{NullableTextGt: nestedValue(literal)}), []string{other}},
		{"inclusive lower bound", nestedWhere(document.WhereClause{NullableTextGte: nestedValue(literal)}), []string{match, other}},
		{"binary upper bound includes empty text", nestedWhere(document.WhereClause{NullableTextLt: nestedValue(literal)}), []string{emptyText}},
		{"inclusive upper bound", nestedWhere(document.WhereClause{NullableTextLte: nestedValue(literal)}), []string{emptyText, match}},
		{"conjunctive range", nestedWhere(document.WhereClause{NullableTextGt: nestedValue(""), NullableTextLte: nestedValue(literal)}), []string{match}},
		{"range and negative membership", nestedWhere(document.WhereClause{NullableTextGte: nestedValue(literal), NullableTextNin: nestedValue([]string{literal})}), []string{other}},
		{"contradictory range", nestedWhere(document.WhereClause{NullableTextGt: nestedValue(literal), NullableTextLte: nestedValue(literal)}), nil},

		{"present includes explicit null", nestedWhere(document.WhereClause{NullableTextExists: nestedValue(true)}), []string{explicitNull, emptyText, match, other}},
		{"missing excludes explicit null", nestedWhere(document.WhereClause{NullableTextExists: nestedValue(false)}), []string{missingDocument, missingLeaf, nullAncestor}},
		{"present and equal", nestedWhere(document.WhereClause{NullableTextExists: nestedValue(true), NullableTextEq: nestedValue(literal)}), []string{match}},
		{"missing and equal", nestedWhere(document.WhereClause{NullableTextExists: nestedValue(false), NullableTextEq: nestedValue(literal)}), nil},
		{"root and nested conjunction", rootAndNested, []string{emptyText}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter, args, err := preparePostgresSearchFilter(ctx, store, actor, tc.where, 1)
			if err != nil || strings.Contains(filter, literal) || strings.Contains(filter, "nullableText") {
				t.Fatalf("unsafe or invalid filter %q: %v", filter, err)
			}
			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::pg_catalog.bool AND "+filter+" ORDER BY id", append([]any{true}, args...)...)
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
			page, _, total, err := record.ReadSearchPage(ctx, store, actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 2})
			if err != nil || total != int64(len(got)) || len(page) != min(len(got), 2) {
				t.Fatalf("page and filter disagreed: %+v, %d, %v", page, total, err)
			}
		})
	}
	filter, args, err := preparePostgresSearchFilter(ctx, store, actor, nestedWhere(document.WhereClause{NullableTextExists: nestedValue(true)}), 1)
	if err != nil || len(args) != 1 || !strings.Contains(filter, "$2::pg_catalog.text[]") {
		t.Fatalf("nested presence must bind its path without a scalar operand: %q, %v, %v", filter, args, err)
	}

	filter, args, err = preparePostgresSearchFilter(ctx, store, actor, nestedWhere(document.WhereClause{NullableTextNin: nestedValue([]string{literal})}), 65534)
	if filter != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("negative nested predicate exceeded its binding budget: %q, %v, %v", filter, args, err)
	}

	for _, tc := range []struct {
		name  string
		where nested_record.WhereClause
		err   error
	}{
		{"hidden leaf", nestedWhere(document.WhereClause{PrivateTextEq: nestedValue("hidden")}), core.ErrUnauthorized},
		{"hidden leaf exists", nestedWhere(document.WhereClause{PrivateTextExists: nestedValue(true)}), core.ErrUnauthorized},
		{"hidden leaf missing", nestedWhere(document.WhereClause{PrivateTextExists: nestedValue(false)}), core.ErrUnauthorized},
		{"hidden leaf with empty membership", nestedWhere(document.WhereClause{PrivateTextIn: nestedValue([]string{})}), core.ErrUnauthorized},
		{"unsupported sibling", nestedWhere(document.WhereClause{NullableTextIn: nestedValue([]string{}), EmptyTextLike: nestedValue("other")}), core.ErrUnsupported},
		{"hidden inequality", nestedWhere(document.WhereClause{PrivateTextNe: nestedValue("hidden")}), core.ErrUnauthorized},
		{"hidden empty negative membership", nestedWhere(document.WhereClause{PrivateTextNin: nestedValue([]string{})}), core.ErrUnauthorized},
		{"hidden ordered comparison", nestedWhere(document.WhereClause{PrivateTextLte: nestedValue(literal)}), core.ErrUnauthorized},
		{"unsupported operator", nestedWhere(document.WhereClause{NullableTextLike: nestedValue("other")}), core.ErrUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter, args, err := preparePostgresSearchFilter(ctx, store, actor, tc.where, 0)
			if filter != "" || args != nil || !errors.Is(err, tc.err) {
				t.Fatalf("invalid nested WhereClause returned %q, %v, %v", filter, args, err)
			}
		})
	}
}

func TestGeneratedLegacyNestedBooleanFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_boolean")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const missing = "000000000000000000000002"
	const explicitNull = "000000000000000000000003"
	const falseValue = "000000000000000000000004"
	const trueValue = "000000000000000000000005"
	const wrongType = "000000000000000000000006"
	const nullAncestor = "000000000000000000000007"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+` (id,body) VALUES
        ($1,NULL),
        ($2,'{"empty":{},"attached":{"document":{"count":0}}}'),
        ($3,'{"empty":{},"attached":{"document":{"count":0,"active":null}}}'),
        ($4,'{"empty":{},"attached":{"document":{"count":0,"active":false}}}'),
        ($5,'{"empty":{},"attached":{"document":{"count":0,"active":true}},"omitted":{"count":0,"active":true}}'),
        ($6,'{"empty":{},"attached":{"document":{"count":0,"active":"true"}}}'),
        ($7,'{"empty":{},"attached":null}')`, absent, missing, explicitNull, falseValue, trueValue, wrongType, nullAncestor)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		leaf document.WhereClause
		want []string
	}{
		{"equal false", document.WhereClause{ActiveEq: nestedValue(false)}, []string{falseValue}},
		{"equal true", document.WhereClause{ActiveEq: nestedValue(true)}, []string{trueValue}},
		{"not equal true", document.WhereClause{ActiveNe: nestedValue(true)}, []string{absent, missing, explicitNull, falseValue, wrongType, nullAncestor}},
		{"membership", document.WhereClause{ActiveIn: nestedValue([]bool{false, true})}, []string{falseValue, trueValue}},
		{"negative membership", document.WhereClause{ActiveNin: nestedValue([]bool{false, true})}, []string{absent, missing, explicitNull, wrongType, nullAncestor}},
		{"empty membership", document.WhereClause{ActiveIn: nestedValue([]bool{})}, nil},
		{"empty negative membership", document.WhereClause{ActiveNin: nestedValue([]bool{})}, []string{absent, missing, explicitNull, falseValue, trueValue, wrongType, nullAncestor}},
		{"greater", document.WhereClause{ActiveGt: nestedValue(false)}, []string{trueValue}},
		{"less", document.WhereClause{ActiveLt: nestedValue(true)}, []string{falseValue}},
		{"combined inclusive bounds", document.WhereClause{ActiveGte: nestedValue(false), ActiveLte: nestedValue(false)}, []string{falseValue}},
		{"presence includes null and wrong type", document.WhereClause{ActiveExists: nestedValue(true)}, []string{explicitNull, falseValue, trueValue, wrongType}},
		{"missing excludes null and wrong type", document.WhereClause{ActiveExists: nestedValue(false)}, []string{absent, missing, nullAncestor}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			predicate, err := postgresSearchPredicate(nestedWhere(tc.leaf))
			if err != nil {
				t.Fatal(err)
			}
			rows, fields, total, err := record.ReadSearchPage(ctx, store, actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 10})
			var ids []string
			for _, row := range rows {
				ids = append(ids, row.Id)
			}
			if err != nil || !slices.Equal(ids, tc.want) || total != int64(len(tc.want)) || len(fields) != 0 {
				t.Fatalf("matched %v, want %v, total %d, fields %v, err %v", ids, tc.want, total, fields, err)
			}
		})
	}

	for _, leaf := range []document.WhereClause{
		{ActiveEq: nestedValue(true)},
		{ActiveNin: nestedValue([]bool{})},
		{ActiveExists: nestedValue(true)},
	} {
		where := nested_record.WhereClause{Body: &envelope.WhereClause{Omitted: &leaf}}
		filter, args, err := preparePostgresSearchFilter(ctx, store, actor, where, 2)
		if filter != "" || args != nil || !errors.Is(err, core.ErrUnauthorized) {
			t.Fatalf("protected boolean ancestor returned %q, %v, %v", filter, args, err)
		}
	}
}

func TestGeneratedLegacyNestedIntegerFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_integer")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const missing = "000000000000000000000002"
	const explicitNull = "000000000000000000000003"
	const zero = "000000000000000000000004"
	const precise = "000000000000000000000005"
	const adjacent = "000000000000000000000006"
	const wrongType = "000000000000000000000007"
	const maximum = "000000000000000000000008"
	const minimum = "000000000000000000000009"
	const exact = int64(9007199254740993)
	table := store.Table(record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),
        ($2,'{"empty":{},"attached":{"document":{}}}'),
        ($3,'{"empty":{},"attached":{"document":{"count":null,"signedRank":null}}}'),
        ($4,'{"empty":{},"attached":{"document":{"count":0,"signedRank":-2147483648,"size":-1}}}'),
        ($5,'{"empty":{},"attached":{"document":{"count":9007199254740993,"signedRank":2147483647,"size":7}},"omitted":{"count":9007199254740993}}'),
        ($6,'{"empty":{},"attached":{"document":{"count":9007199254740992,"signedRank":0,"size":0}}}'),
        ($7,'{"empty":{},"attached":{"document":{"count":"0","signedRank":"0","size":"0"}}}'),
        ($8,'{"empty":{},"attached":{"document":{"count":9223372036854775807}}}'),
        ($9,'{"empty":{},"attached":{"document":{"count":-9223372036854775808}}}')`,
		absent, missing, explicitNull, zero, precise, adjacent, wrongType, maximum, minimum)
	if err != nil {
		t.Fatal(err)
	}

	check := func(t *testing.T, where nested_record.WhereClause, want []string) {
		t.Helper()
		predicate, err := postgresSearchPredicate(where)
		if err != nil {
			t.Fatal(err)
		}
		rows, fields, total, err := record.ReadSearchPage(ctx, store, actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 20})
		var ids []string
		for _, row := range rows {
			ids = append(ids, row.Id)
		}
		if err != nil || !slices.Equal(ids, want) || total != int64(len(want)) || len(fields) != 0 {
			t.Fatalf("matched %v, want %v, total %d, fields %v, err %v", ids, want, total, fields, err)
		}
	}

	for _, tc := range []struct {
		name string
		leaf document.WhereClause
		want []string
	}{
		{"exact above float precision", document.WhereClause{CountEq: nestedValue(exact)}, []string{precise}},
		{"zero rejects a string", document.WhereClause{CountEq: nestedValue(int64(0))}, []string{zero}},
		{"signed int64 minimum", document.WhereClause{CountEq: nestedValue(int64(-1 << 63))}, []string{minimum}},
		{"signed int64 maximum", document.WhereClause{CountEq: nestedValue(int64(1<<63 - 1))}, []string{maximum}},
		{"exclusive comparison preserves precision", document.WhereClause{CountGt: nestedValue(exact - 1), CountLte: nestedValue(exact)}, []string{precise}},
		{"negative membership includes absences", document.WhereClause{CountNin: nestedValue([]int64{0, exact})}, []string{absent, missing, explicitNull, adjacent, wrongType, maximum, minimum}},
		{"int32 signed bounds", document.WhereClause{SignedRankIn: nestedValue([]int32{-1 << 31, 1<<31 - 1})}, []string{zero, precise}},
		{"int32 upper bound excludes missing", document.WhereClause{SignedRankLt: nestedValue(int32(1))}, []string{zero, adjacent}},
		{"Go int operand", document.WhereClause{SizeGte: nestedValue(0), SizeLt: nestedValue(8)}, []string{precise, adjacent}},
		{"raw presence includes null and wrong type", document.WhereClause{CountExists: nestedValue(true)}, []string{explicitNull, zero, precise, adjacent, wrongType, maximum, minimum}},
	} {
		t.Run(tc.name, func(t *testing.T) { check(t, nestedWhere(tc.leaf), tc.want) })
	}

	const invalid = "00000000000000000000000a"
	_, err = store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,'{"empty":{},"attached":{"document":{"count":9223372036854775808,"signedRank":2147483648,"size":0.5}}}')`, invalid)
	if err != nil {
		t.Fatal(err)
	}
	for _, leaf := range []document.WhereClause{
		{CountGt: nestedValue(int64(0))},
		{SignedRankGt: nestedValue(int32(0))},
		{SizeGte: nestedValue(0)},
	} {
		where := nestedWhere(leaf)
		where.IdEq = nestedValue(invalid)
		check(t, where, nil)
	}
	where := nestedWhere(document.WhereClause{CountNin: nestedValue([]int64{0})})
	where.IdEq = nestedValue(invalid)
	check(t, where, []string{invalid})

	protected := nested_record.WhereClause{Body: &envelope.WhereClause{Omitted: &document.WhereClause{CountNin: nestedValue([]int64{})}}}
	if filter, args, err := preparePostgresSearchFilter(ctx, store, actor, protected, 2); filter != "" || args != nil || !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("protected integer ancestor returned %q, %v, %v", filter, args, err)
	}
}

func TestGeneratedLegacyNestedEnumFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_enum")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const noRoot = "000000000000000000000001"
	const noLeaf = "000000000000000000000002"
	const null = "000000000000000000000003"
	const lower = "000000000000000000000004"
	const higher = "000000000000000000000005"
	const wrongType = "000000000000000000000006"
	const invalidValue = "000000000000000000000007"
	table := store.Table(record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),
        ($2,'{"empty":{},"attached":{"document":{"count":0}}}'),
        ($3,'{"empty":{},"attached":{"document":{"count":0,"state":null}}}'),
        ($4,'{"empty":{},"attached":{"document":{"count":0,"state":"draft"}}}'),
        ($5,'{"empty":{},"attached":{"document":{"count":0,"state":"ready"}},"omitted":{"count":0,"state":"ready"}}'),
        ($6,'{"empty":{},"attached":{"document":{"count":0,"state":42}}}')`, noRoot, noLeaf, null, lower, higher, wrongType)
	if err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, leaf document.WhereClause, want []string) {
		t.Helper()
		predicate, err := postgresSearchPredicate(nestedWhere(leaf))
		if err != nil {
			t.Fatal(err)
		}
		rows, _, total, err := record.ReadSearchPage(ctx, store, actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 10})
		var ids []string
		for _, row := range rows {
			ids = append(ids, row.Id)
		}
		if err != nil || !slices.Equal(ids, want) || total != int64(len(want)) {
			t.Fatalf("matched %v, want %v, total %d, err %v", ids, want, total, err)
		}
	}
	for _, tc := range []struct {
		name string
		leaf document.WhereClause
		want []string
	}{
		{"equality", document.WhereClause{StateEq: nestedValue(enum_state.Draft)}, []string{lower}},
		{"inequality", document.WhereClause{StateNe: nestedValue(enum_state.Draft)}, []string{noRoot, noLeaf, null, higher, wrongType}},
		{"membership", document.WhereClause{StateIn: nestedValue([]enum_state.Value{enum_state.Ready, enum_state.Draft})}, []string{lower, higher}},
		{"negative membership", document.WhereClause{StateNin: nestedValue([]enum_state.Value{enum_state.Ready, enum_state.Draft})}, []string{noRoot, noLeaf, null, wrongType}},
		{"empty negative membership", document.WhereClause{StateNin: nestedValue([]enum_state.Value{})}, []string{noRoot, noLeaf, null, lower, higher, wrongType}},
		{"ordered greater", document.WhereClause{StateGt: nestedValue(enum_state.Draft)}, []string{higher}},
		{"ordered less", document.WhereClause{StateLt: nestedValue(enum_state.Ready)}, []string{lower}},
		{"inclusive bounds", document.WhereClause{StateGte: nestedValue(enum_state.Draft), StateLte: nestedValue(enum_state.Draft)}, []string{lower}},
		{"raw presence", document.WhereClause{StateExists: nestedValue(true)}, []string{null, lower, higher, wrongType}},
	} {
		t.Run(tc.name, func(t *testing.T) { check(t, tc.leaf, tc.want) })
	}

	_, err = store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,'{"empty":{},"attached":{"document":{"count":0,"state":"zzz"}}}')`, invalidValue)
	if err != nil {
		t.Fatal(err)
	}
	check(t, document.WhereClause{StateGt: nestedValue(enum_state.Draft)}, []string{higher})
	check(t, document.WhereClause{StateNe: nestedValue(enum_state.Draft)}, []string{noRoot, noLeaf, null, higher, wrongType, invalidValue})
	check(t, document.WhereClause{StateExists: nestedValue(true)}, []string{null, lower, higher, wrongType, invalidValue})

	where := nestedWhere(document.WhereClause{StateEq: nestedValue(enum_state.Draft)})
	filter, args, err := preparePostgresSearchFilter(ctx, store, actor, where, 1)
	if err != nil || len(args) != 3 || strings.Contains(filter, "draft") || strings.Contains(filter, "ready") ||
		!strings.Contains(filter, "$2::pg_catalog.text[]") || !strings.Contains(filter, "$3::pg_catalog.text[]") {
		t.Fatalf("enum path and domain were not separately bound: %q, %v, %v", filter, args, err)
	}
	args[0].([]string)[0] = "spoof"
	args[1].([]string)[0] = "spoof"
	_, args, err = preparePostgresSearchFilter(ctx, store, actor, where, 1)
	if err != nil || len(args) != 3 || !slices.Equal(args[0].([]string), []string{"attached", "document", "state"}) ||
		!slices.Equal(args[1].([]string), []string{"draft", "ready"}) {
		t.Fatalf("bound arguments aliased generated metadata: %v, %v", args, err)
	}
	for _, tc := range []struct {
		where  nested_record.WhereClause
		offset int
		cause  error
	}{
		{where, 65533, core.ErrInvalid},
		{nestedWhere(document.WhereClause{StateEq: nestedValue(enum_state.Value("zzz"))}), 0, core.ErrInvalid},
		{nested_record.WhereClause{Body: &envelope.WhereClause{Omitted: &document.WhereClause{StateNin: nestedValue([]enum_state.Value{})}}}, 0, core.ErrUnauthorized},
	} {
		filter, args, err := preparePostgresSearchFilter(ctx, store, actor, tc.where, tc.offset)
		if filter != "" || args != nil || !errors.Is(err, tc.cause) {
			t.Fatalf("invalid enum request returned %q, %v, %v, want %v", filter, args, err, tc.cause)
		}
	}
	filter, args, err = preparePostgresSearchFilter(ctx, store, actor, nestedWhere(document.WhereClause{StateExists: nestedValue(true)}), 65534)
	if err != nil || len(args) != 1 || !strings.Contains(filter, "$65535::pg_catalog.text[]") {
		t.Fatalf("enum presence must bind only its path: %q, %v, %v", filter, args, err)
	}
}

func TestGeneratedLegacyNestedTimestampFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_timestamp")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const missing = "000000000000000000000002"
	const explicitNull = "000000000000000000000003"
	const before = "000000000000000000000004"
	const epoch = "000000000000000000000005"
	const after = "000000000000000000000006"
	const wrongType = "000000000000000000000007"
	const leap = "000000000000000000000008"
	beforeTime := time.Unix(-1, 999999999).In(time.FixedZone("west", -5*3600))
	epochTime := time.UnixMilli(0).UTC()
	afterTime := time.UnixMilli(1).UTC()
	leapTime := time.Date(2000, 2, 29, 0, 0, 0, 0, time.UTC)
	table := store.Table(record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),
        ($2,'{"empty":{},"attached":{"document":{"count":0}}}'),
        ($3,'{"empty":{},"attached":{"document":{"count":0,"observedAt":null}}}'),
        ($4,'{"empty":{},"attached":{"document":{"count":0,"observedAt":"1969-12-31T18:59:59.999999999-05:00"}}}'),
        ($5,'{"empty":{},"attached":{"document":{"count":0,"observedAt":"1970-01-01T00:00:00Z"}},"omitted":{"count":0,"observedAt":"1970-01-01T00:00:00Z"}}'),
        ($6,'{"empty":{},"attached":{"document":{"count":0,"observedAt":"1970-01-01T00:00:00.001Z"}}}'),
        ($7,'{"empty":{},"attached":{"document":{"count":0,"observedAt":0}}}'),
        ($8,'{"empty":{},"attached":{"document":{"count":0,"observedAt":"2000-02-29T00:00:00Z"}}}')`,
		absent, missing, explicitNull, before, epoch, after, wrongType, leap)
	if err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, where nested_record.WhereClause, want []string) {
		t.Helper()
		predicate, err := postgresSearchPredicate(where)
		if err != nil {
			t.Fatal(err)
		}
		rows, fields, total, err := record.ReadSearchPage(ctx, store, actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 20})
		var ids []string
		for _, row := range rows {
			ids = append(ids, row.Id)
		}
		if err != nil || !slices.Equal(ids, want) || total != int64(len(want)) || len(fields) != 0 {
			t.Fatalf("matched %v, want %v, total %d, fields %v, err %v", ids, want, total, fields, err)
		}
	}
	for _, tc := range []struct {
		name string
		leaf document.WhereClause
		want []string
	}{
		{"offset and truncation before epoch", document.WhereClause{ObservedAtEq: nestedValue(beforeTime)}, []string{before}},
		{"numeric value does not match epoch", document.WhereClause{ObservedAtEq: nestedValue(epochTime)}, []string{epoch}},
		{"leap date", document.WhereClause{ObservedAtEq: nestedValue(leapTime)}, []string{leap}},
		{"exclusive upper limit", document.WhereClause{ObservedAtLt: nestedValue(epochTime)}, []string{before}},
		{"conjunctive bounds", document.WhereClause{ObservedAtGte: nestedValue(epochTime), ObservedAtLt: nestedValue(afterTime)}, []string{epoch}},
		{"membership", document.WhereClause{ObservedAtIn: nestedValue([]time.Time{beforeTime, afterTime})}, []string{before, after}},
		{"negative membership", document.WhereClause{ObservedAtNin: nestedValue([]time.Time{beforeTime, afterTime})}, []string{absent, missing, explicitNull, epoch, wrongType, leap}},
		{"raw presence", document.WhereClause{ObservedAtExists: nestedValue(true)}, []string{explicitNull, before, epoch, after, wrongType, leap}},
	} {
		t.Run(tc.name, func(t *testing.T) { check(t, nestedWhere(tc.leaf), tc.want) })
	}

	const firstYear = "00000000000000000000000a"
	const lastYear = "00000000000000000000000b"
	const badLeap = "00000000000000000000000c"
	const badClock = "00000000000000000000000d"
	const beyondYear = "00000000000000000000000e"
	const badDay = "00000000000000000000000f"
	const badSyntax = "000000000000000000000010"
	_, err = store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,'{"empty":{},"attached":{"document":{"count":0,"observedAt":"0000-02-29T01:02:03.004Z"}}}'),
        ($2,'{"empty":{},"attached":{"document":{"count":0,"observedAt":"9999-12-31T23:59:59.999999999Z"}}}'),
        ($3,'{"empty":{},"attached":{"document":{"count":0,"observedAt":"1900-02-29T00:00:00Z"}}}'),
        ($4,'{"empty":{},"attached":{"document":{"count":0,"observedAt":"2026-01-01T24:00:00Z"}}}'),
        ($5,'{"empty":{},"attached":{"document":{"count":0,"observedAt":"9999-12-31T23:59:59.999-01:00"}}}'),
        ($6,'{"empty":{},"attached":{"document":{"count":0,"observedAt":"2026-04-31T00:00:00Z"}}}'),
        ($7,'{"empty":{},"attached":{"document":{"count":0,"observedAt":"infinity"}}}')`,
		firstYear, lastYear, badLeap, badClock, beyondYear, badDay, badSyntax)
	if err != nil {
		t.Fatal(err)
	}
	check(t, nestedWhere(document.WhereClause{ObservedAtEq: nestedValue(time.Date(0, 2, 29, 1, 2, 3, 4_000_000, time.UTC))}), []string{firstYear})
	check(t, nestedWhere(document.WhereClause{ObservedAtEq: nestedValue(time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC))}), []string{lastYear})
	badIDs := []string{badLeap, badClock, beyondYear, badDay, badSyntax}
	where := nestedWhere(document.WhereClause{ObservedAtGte: nestedValue(time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC))})
	where.IdIn = nestedValue(badIDs)
	check(t, where, nil)
	where = nestedWhere(document.WhereClause{ObservedAtNe: nestedValue(epochTime)})
	where.IdIn = nestedValue(badIDs)
	check(t, where, badIDs)

	protected := nested_record.WhereClause{Body: &envelope.WhereClause{Omitted: &document.WhereClause{ObservedAtNin: nestedValue([]time.Time{})}}}
	if filter, args, err := preparePostgresSearchFilter(ctx, store, actor, protected, 2); filter != "" || args != nil || !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("protected timestamp ancestor returned %q, %v, %v", filter, args, err)
	}
}
