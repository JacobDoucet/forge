package nested_collection_record_api

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/collection_branch"
	"example.com/forge-bootstrap-fixture/generated/collection_members"
	"example.com/forge-bootstrap-fixture/generated/document"
	"example.com/forge-bootstrap-fixture/generated/enum_state"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_collection_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/nested_collection_record"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"github.com/jackc/pgx/v5"
)

func nestedListValue[T any](value T) *T { return &value }

func TestGeneratedNestedListEmptiness(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_list_empty")[record.StoreName]
	super := permissions.NewSuperActor()
	worker := &postgres_search_fixture.Worker{}
	const missingRoot = "000000000000000000000001"
	const missingParent = "000000000000000000000002"
	const nullParent = "000000000000000000000003"
	const missingList = "000000000000000000000004"
	const nullList = "000000000000000000000005"
	const emptyList = "000000000000000000000006"
	const populated = "000000000000000000000007"
	const malformedParent = "000000000000000000000008"
	const malformedList = "000000000000000000000009"
	table := store.Table(record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),
        ($2,'{"states":[]}'),
        ($3,'{"states":[],"deep":null}'),
        ($4,'{"states":[],"deep":{}}'),
        ($5,'{"states":[],"deep":{"labels":null},"profiles":null}'),
        ($6,'{"states":[],"deep":{"labels":[]},"profiles":[]}'),
        ($7,'{"states":["ready"],"deep":{"labels":["",""]},"profiles":[{"count":0},{"count":0}]}'),
        ($8,'{"states":[],"deep":[{"labels":[]}],"profiles":{}}'),
        ($9,'{"states":[],"deep":{"labels":"invalid"},"profiles":"invalid"}')`,
		missingRoot, missingParent, nullParent, missingList, nullList, emptyList, populated, malformedParent, malformedList)
	if err != nil {
		t.Fatal(err)
	}

	deep := func(empty bool) *collection_members.WhereClause {
		return &collection_members.WhereClause{Deep: &collection_branch.WhereClause{LabelsEmpty: nestedListValue(empty)}}
	}
	profiles := func(empty bool) *collection_members.WhereClause {
		return &collection_members.WhereClause{ProfilesEmpty: nestedListValue(empty)}
	}
	emptyRows := []string{missingRoot, missingParent, nullParent, missingList, nullList, emptyList}
	for _, tc := range []struct {
		name  string
		body  *collection_members.WhereClause
		actor permissions.Actor
		path  []string
		want  []string
	}{
		{"deep scalar empty", deep(true), worker, []string{"deep", "labels"}, emptyRows},
		{"deep scalar nonempty", deep(false), worker, []string{"deep", "labels"}, []string{populated}},
		{"document empty", profiles(true), super, []string{"profiles"}, emptyRows},
		{"document nonempty", profiles(false), super, []string{"profiles"}, []string{populated}},
		{"required scalar list", &collection_members.WhereClause{StatesEmpty: nestedListValue(false)}, worker, []string{"states"}, []string{populated}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := nested_collection_record.WhereClause{Body: tc.body}
			filter, args, err := preparePostgresSearchFilter(ctx, store, tc.actor, where, 1)
			if err != nil || len(args) != 2 || !strings.Contains(filter, "$2::pg_catalog.text[]") ||
				!strings.Contains(filter, "$3::pg_catalog.text[]") || strings.Contains(filter, tc.path[len(tc.path)-1]) {
				t.Fatalf("unexpected filter %q, %v, %v", filter, args, err)
			}
			for _, arg := range args {
				if path, ok := arg.([]string); !ok || !slices.Equal(path, tc.path) {
					t.Fatalf("wrong bound path: %v", arg)
				}
			}
			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::pg_catalog.bool AND "+filter+" ORDER BY id", append([]any{true}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v, err=%v", got, tc.want, err)
			}
			predicate, err := postgresSearchPredicate(where)
			if err != nil {
				t.Fatal(err)
			}
			page, selected, total, err := record.ReadSearchPage(ctx, store, tc.actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 2})
			if err != nil || total != int64(len(got)) || len(page) != min(len(got), 2) || len(selected) != 0 {
				t.Fatalf("page and filter disagreed: %+v, %v, %d, %v", page, selected, total, err)
			}
		})
	}

	filter, args, err := preparePostgresSearchFilter(ctx, store, worker, nested_collection_record.WhereClause{Body: deep(true)}, 65534)
	if filter != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("list filter exceeded parameter budget: %q, %v, %v", filter, args, err)
	}

	for _, tc := range []struct {
		name  string
		body  *collection_members.WhereClause
		actor permissions.Actor
		want  error
	}{
		{"protected descendants", profiles(true), worker, core.ErrUnauthorized},
		{"protected descendants nonempty", profiles(false), worker, core.ErrUnauthorized},
		{"protected ancestor", &collection_members.WhereClause{PrivateBranch: &collection_branch.WhereClause{LabelsEmpty: nestedListValue(true)}}, worker, core.ErrUnauthorized},
		{"document traversal", &collection_members.WhereClause{Profiles: &document.WhereClause{CountEq: nestedListValue(int64(0))}}, super, core.ErrUnsupported},
		{"text list regex", &collection_members.WhereClause{LabelsLike: nestedListValue("value")}, super, core.ErrUnsupported},
		{"map value predicate", &collection_members.WhereClause{NumbersEq: nestedListValue(int64(1))}, super, core.ErrUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter, args, err := preparePostgresSearchFilter(ctx, store, tc.actor, nested_collection_record.WhereClause{Body: tc.body}, 0)
			if filter != "" || args != nil || !errors.Is(err, tc.want) {
				t.Fatalf("unsupported filter returned %q, %v, %v, want %v", filter, args, err, tc.want)
			}
		})
	}
	for _, field := range []string{"body.profiles", "body.profiles.count", "body.documents", "body.deep.values.key"} {
		rows, selected, total, err := record.ReadSearchPage(ctx, store, super, nil, []string{field}, nil, postgres_read.PageBounds{Limit: 2})
		if rows != nil || selected != nil || total != 0 || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("filter metadata granted projection of %s: %+v, %v, %d, %v", field, rows, selected, total, err)
		}
	}
}

func TestGeneratedNestedTextListFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_text_list")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const null = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const zero = "000000000000000000000004"
	const present = "000000000000000000000005"
	const differentCase = "000000000000000000000006"
	const malformed = "000000000000000000000007"
	const malformedParent = "000000000000000000000008"
	const wide = "000000000000000000000009"
	const literal = "O'Reilly $3"
	table := store.Table(record.TableName)
	list := `{"deep":{"labels":["O'Reilly $3","O'Reilly $3"]}}`
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL), ($2,'{"deep":{"labels":null}}'), ($3,'{"deep":{"labels":[]}}'),
        ($4,'{"deep":{"labels":["",null,8]}}'), ($5,$10::pg_catalog.jsonb),
        ($6,'{"deep":{"labels":["o''reilly $3"]}}'), ($7,'{"deep":{"labels":{"0":""}}}'),
        ($8,'{"deep":[{"labels":[""]}]}'), ($9,'{"deep":{"labels":["A","z"]}}')`, absent, null, empty, zero, present, differentCase, malformed, malformedParent, wide, list)
	if err != nil {
		t.Fatal(err)
	}

	nested := func(branch collection_branch.WhereClause) nested_collection_record.WhereClause {
		return nested_collection_record.WhereClause{Body: &collection_members.WhereClause{Deep: &branch}}
	}
	var nilList []string
	all := []string{absent, null, empty, zero, present, differentCase, malformed, malformedParent, wide}
	for _, tc := range []struct {
		name     string
		branch   collection_branch.WhereClause
		operands []string
		want     []string
	}{
		{"equal duplicates", collection_branch.WhereClause{LabelsEq: nestedListValue(literal)}, []string{literal}, []string{present}},
		{"equal empty text", collection_branch.WhereClause{LabelsEq: nestedListValue("")}, []string{""}, []string{zero}},
		{"binary match", collection_branch.WhereClause{LabelsEq: nestedListValue(strings.ToLower(literal))}, []string{strings.ToLower(literal)}, []string{differentCase}},
		{"reject numeric coercion", collection_branch.WhereClause{LabelsEq: nestedListValue("8")}, []string{"8"}, nil},
		{"negative equality", collection_branch.WhereClause{LabelsNe: nestedListValue(literal)}, []string{literal}, []string{absent, null, empty, zero, differentCase, malformed, malformedParent, wide}},
		{"membership", collection_branch.WhereClause{LabelsIn: nestedListValue([]string{literal, ""})}, []string{literal, ""}, []string{zero, present}},
		{"negative membership", collection_branch.WhereClause{LabelsNin: nestedListValue([]string{literal, ""})}, []string{literal, ""}, []string{absent, null, empty, differentCase, malformed, malformedParent, wide}},
		{"empty membership", collection_branch.WhereClause{LabelsIn: nestedListValue([]string{})}, nil, nil},
		{"nil membership", collection_branch.WhereClause{LabelsIn: &nilList}, nil, nil},
		{"empty negative membership", collection_branch.WhereClause{LabelsNin: nestedListValue([]string{})}, nil, all},
		{"nil negative membership", collection_branch.WhereClause{LabelsNin: &nilList}, nil, all},
		{"exclusive lower bound", collection_branch.WhereClause{LabelsGt: nestedListValue(literal)}, []string{literal}, []string{differentCase, wide}},
		{"inclusive lower bound", collection_branch.WhereClause{LabelsGte: nestedListValue(literal)}, []string{literal}, []string{present, differentCase, wide}},
		{"exclusive upper bound", collection_branch.WhereClause{LabelsLt: nestedListValue(literal)}, []string{literal}, []string{zero, wide}},
		{"inclusive upper bound", collection_branch.WhereClause{LabelsLte: nestedListValue(literal)}, []string{literal}, []string{zero, present, wide}},
		{"separate elements satisfy exclusive bounds", collection_branch.WhereClause{LabelsGt: nestedListValue(literal), LabelsLt: nestedListValue(literal)}, []string{literal, literal}, []string{wide}},
		{"inclusive bounds also match one element", collection_branch.WhereClause{LabelsGte: nestedListValue(literal), LabelsLte: nestedListValue(literal)}, []string{literal, literal}, []string{present, wide}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := nested(tc.branch)
			filter, args, err := preparePostgresSearchFilter(ctx, store, actor, where, 1)
			var wantArgs []any
			membership := tc.branch.LabelsIn != nil || tc.branch.LabelsNin != nil
			for i, operand := range tc.operands {
				if i == 0 || !membership {
					wantArgs = append(wantArgs, []string{"deep", "labels"})
				}
				wantArgs = append(wantArgs, operand)
			}
			if err != nil || !slices.EqualFunc(args, wantArgs, reflect.DeepEqual) ||
				strings.Contains(filter, literal) || strings.Contains(filter, "labels") {
				t.Fatalf("filter bound the wrong operands: %q, %v, %v", filter, args, err)
			}
			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::pg_catalog.bool AND "+filter+" ORDER BY id", append([]any{true}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v, err=%v", got, tc.want, err)
			}
			predicate, err := postgresSearchPredicate(where)
			if err != nil {
				t.Fatal(err)
			}
			page, selected, total, err := record.ReadSearchPage(ctx, store, actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 2})
			if err != nil || total != int64(len(got)) || len(page) != min(len(got), 2) || len(selected) != 0 {
				t.Fatalf("page and standalone filter disagreed: %+v, %v, %d, %v", page, selected, total, err)
			}
		})
	}

	protected := nested_collection_record.WhereClause{Body: &collection_members.WhereClause{
		PrivateBranch: &collection_branch.WhereClause{LabelsIn: &nilList},
	}}
	filter, args, err := preparePostgresSearchFilter(ctx, store, actor, protected, 0)
	if filter != "" || args != nil || !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("empty membership bypassed path permission: %q, %v, %v", filter, args, err)
	}
	protected.Body.PrivateBranch = &collection_branch.WhereClause{LabelsLt: nestedListValue(literal)}
	filter, args, err = preparePostgresSearchFilter(ctx, store, actor, protected, 0)
	if filter != "" || args != nil || !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("ordered list filter bypassed path permission: %q, %v, %v", filter, args, err)
	}
	filter, args, err = preparePostgresSearchFilter(ctx, store, actor, nested(collection_branch.WhereClause{LabelsLt: nestedListValue(literal)}), 65534)
	if filter != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("list operand exceeded the binding budget: %q, %v, %v", filter, args, err)
	}
}

func TestGeneratedNestedIntegerListFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_integer_list")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const null = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const limits = "000000000000000000000004"
	const rounded = "000000000000000000000005"
	const malformed = "000000000000000000000006"
	const exact = int64(9007199254740993)
	table := store.Table(record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),($2,'{"sizes":null,"ranks":null,"deep":{"numbers":null}}'),
        ($3,'{"sizes":[],"ranks":[],"deep":{"numbers":[]}}'),
        ($4,'{"sizes":[-9223372036854775808,9007199254740993,9223372036854775807],"ranks":[-2147483648,0,2147483647],"deep":{"numbers":[1,-1,9]}}'),
        ($5,'{"sizes":[9007199254740992],"ranks":[2147483646],"deep":{"numbers":[0]}}'),
        ($6,'{"sizes":[9223372036854775808,-9223372036854775809,9007199254740993.0,"9007199254740993"],"ranks":[2147483648,-2147483649],"deep":{"numbers":[1.1,"1",null]}}')`,
		absent, null, empty, limits, rounded, malformed)
	if err != nil {
		t.Fatal(err)
	}

	sizes := []string{"sizes"}
	ranks := []string{"ranks"}
	numbers := []string{"deep", "numbers"}
	min64, max64 := int64(math.MinInt64), int64(math.MaxInt64)
	min32, max32 := int32(math.MinInt32), int32(math.MaxInt32)
	for _, tc := range []struct {
		name     string
		body     collection_members.WhereClause
		wantArgs []any
		want     []string
	}{
		{"exact int64", collection_members.WhereClause{SizesEq: nestedListValue(exact)}, []any{sizes, exact}, []string{limits}},
		{"adjacent int64", collection_members.WhereClause{SizesEq: nestedListValue(exact - 1)}, []any{sizes, exact - 1}, []string{rounded}},
		{"int64 minimum", collection_members.WhereClause{SizesEq: &min64}, []any{sizes, min64}, []string{limits}},
		{"int64 maximum", collection_members.WhereClause{SizesEq: &max64}, []any{sizes, max64}, []string{limits}},
		{"int64 inequality", collection_members.WhereClause{SizesNe: nestedListValue(exact)}, []any{sizes, exact}, []string{absent, null, empty, rounded, malformed}},
		{"int64 membership", collection_members.WhereClause{SizesIn: nestedListValue([]int64{min64, exact - 1})}, []any{sizes, min64, exact - 1}, []string{limits, rounded}},
		{"int64 negative membership", collection_members.WhereClause{SizesNin: nestedListValue([]int64{exact})}, []any{sizes, exact}, []string{absent, null, empty, rounded, malformed}},
		{"int64 separate bounds", collection_members.WhereClause{SizesGt: nestedListValue(exact), SizesLt: nestedListValue(exact)}, []any{sizes, exact, sizes, exact}, []string{limits}},
		{"empty int64 membership", collection_members.WhereClause{SizesIn: nestedListValue([]int64{})}, nil, nil},
		{"empty int64 negative membership", collection_members.WhereClause{SizesNin: nestedListValue([]int64{})}, nil, []string{absent, null, empty, limits, rounded, malformed}},
		{"int32 minimum", collection_members.WhereClause{RanksEq: &min32}, []any{ranks, min32}, []string{limits}},
		{"int32 maximum inclusive", collection_members.WhereClause{RanksGte: &max32}, []any{ranks, max32}, []string{limits}},
		{"int32 membership", collection_members.WhereClause{RanksIn: nestedListValue([]int32{min32, max32 - 1})}, []any{ranks, min32, max32 - 1}, []string{limits, rounded}},
		{"platform integer", collection_members.WhereClause{Deep: &collection_branch.WhereClause{NumbersEq: nestedListValue(1)}}, []any{numbers, int64(1)}, []string{limits}},
		{"platform integer membership", collection_members.WhereClause{Deep: &collection_branch.WhereClause{NumbersIn: nestedListValue([]int{0, 9})}}, []any{numbers, int64(0), int64(9)}, []string{limits, rounded}},
		{"platform integer separate bounds", collection_members.WhereClause{Deep: &collection_branch.WhereClause{NumbersGt: nestedListValue(0), NumbersLt: nestedListValue(0)}}, []any{numbers, int64(0), numbers, int64(0)}, []string{limits}},
		{"platform integer negative membership", collection_members.WhereClause{Deep: &collection_branch.WhereClause{NumbersNin: nestedListValue([]int{1})}}, []any{numbers, int64(1)}, []string{absent, null, empty, rounded, malformed}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := nested_collection_record.WhereClause{Body: &tc.body}
			filter, args, err := preparePostgresSearchFilter(ctx, store, actor, where, 1)
			if err != nil || !reflect.DeepEqual(args, tc.wantArgs) || strings.Contains(filter, "9007199254740993") {
				t.Fatalf("unexpected filter bindings: %q, %v, %v", filter, args, err)
			}
			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::pg_catalog.bool AND "+filter+" ORDER BY id", append([]any{true}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v, err=%v", got, tc.want, err)
			}
			predicate, err := postgresSearchPredicate(where)
			if err != nil {
				t.Fatal(err)
			}
			page, selected, total, err := record.ReadSearchPage(ctx, store, actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 2})
			if err != nil || total != int64(len(got)) || len(page) != min(len(got), 2) || len(selected) != 0 {
				t.Fatalf("generated page disagreed with filter: %+v, %v, %d, %v", page, selected, total, err)
			}
		})
	}

	var emptyOperands []int
	protected := nested_collection_record.WhereClause{Body: &collection_members.WhereClause{
		PrivateBranch: &collection_branch.WhereClause{NumbersIn: &emptyOperands},
	}}
	filter, args, err := preparePostgresSearchFilter(ctx, store, actor, protected, 0)
	if filter != "" || args != nil || !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("protected list released a filter: %q, %v, %v", filter, args, err)
	}
	where := nested_collection_record.WhereClause{Body: &collection_members.WhereClause{SizesEq: nestedListValue(exact)}}
	filter, args, err = preparePostgresSearchFilter(ctx, store, actor, where, 65534)
	if filter != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("integer list exceeded binding budget: %q, %v, %v", filter, args, err)
	}
}

func TestGeneratedNestedBooleanAndTimestampListFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_bool_time_lists")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const null = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const first = "000000000000000000000004"
	const second = "000000000000000000000005"
	const wide = "000000000000000000000006"
	const malformed = "000000000000000000000007"
	table := store.Table(record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),($2,'{"flags":null,"observedAt":null}'),($3,'{"flags":[],"observedAt":[]}'),
        ($4,'{"flags":[false,false],"observedAt":["2026-12-08T19:00:00.123999999+02:00","2026-12-08T17:00:00.123Z"]}'),
        ($5,'{"flags":[true],"observedAt":["2026-12-08T17:00:00.124000000Z"]}'),
        ($6,'{"flags":[false,true],"observedAt":["2026-12-08T16:59:59.999999999Z","2026-12-08T17:00:00.124Z"]}'),
        ($7,'{"flags":["false",0,null],"observedAt":["2026-02-30T17:00:00Z","2026-12-08T17:00:00-24:00",false,null]}')`,
		absent, null, empty, first, second, wide, malformed)
	if err != nil {
		t.Fatal(err)
	}
	middle := time.Date(2026, time.December, 8, 17, 0, 0, 123000000, time.UTC)
	later := middle.Add(time.Millisecond)
	offsetOperand := middle.Add(700 * time.Microsecond).In(time.FixedZone("offset fixture", 2*60*60))
	flags := []string{"flags"}
	observed := []string{"observedAt"}
	for _, tc := range []struct {
		name string
		body collection_members.WhereClause
		args []any
		want []string
	}{
		{"false is a value", collection_members.WhereClause{FlagsEq: nestedListValue(false)}, []any{flags, false}, []string{first, wide}},
		{"true is a value", collection_members.WhereClause{FlagsEq: nestedListValue(true)}, []any{flags, true}, []string{second, wide}},
		{"boolean inequality", collection_members.WhereClause{FlagsNe: nestedListValue(true)}, []any{flags, true}, []string{absent, null, empty, first, malformed}},
		{"boolean membership", collection_members.WhereClause{FlagsIn: nestedListValue([]bool{true, false})}, []any{flags, true, false}, []string{first, second, wide}},
		{"boolean negative membership", collection_members.WhereClause{FlagsNin: nestedListValue([]bool{false})}, []any{flags, false}, []string{absent, null, empty, second, malformed}},
		{"boolean separate bounds", collection_members.WhereClause{FlagsGt: nestedListValue(false), FlagsLt: nestedListValue(true)}, []any{flags, false, flags, true}, []string{wide}},
		{"timestamp millisecond equality", collection_members.WhereClause{ObservedAtEq: &offsetOperand}, []any{observed, middle}, []string{first}},
		{"timestamp inequality", collection_members.WhereClause{ObservedAtNe: &middle}, []any{observed, middle}, []string{absent, null, empty, second, wide, malformed}},
		{"timestamp membership", collection_members.WhereClause{ObservedAtIn: nestedListValue([]time.Time{offsetOperand, later})}, []any{observed, middle, later}, []string{first, second, wide}},
		{"timestamp negative membership", collection_members.WhereClause{ObservedAtNin: nestedListValue([]time.Time{later})}, []any{observed, later}, []string{absent, null, empty, first, malformed}},
		{"timestamp separate bounds", collection_members.WhereClause{ObservedAtGt: &middle, ObservedAtLt: &middle}, []any{observed, middle, observed, middle}, []string{wide}},
		{"timestamp inclusive bounds", collection_members.WhereClause{ObservedAtGte: &middle, ObservedAtLte: &middle}, []any{observed, middle, observed, middle}, []string{first, wide}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := nested_collection_record.WhereClause{Body: &tc.body}
			filter, args, err := preparePostgresSearchFilter(ctx, store, actor, where, 1)
			if err != nil || !reflect.DeepEqual(args, tc.args) || strings.Contains(filter, "observedAt") || strings.Contains(filter, "flags") {
				t.Fatalf("unexpected bound path or operand: %q, %v, %v", filter, args, err)
			}
			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::pg_catalog.bool AND "+filter+" ORDER BY id", append([]any{true}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v, err=%v", got, tc.want, err)
			}
			predicate, err := postgresSearchPredicate(where)
			if err != nil {
				t.Fatal(err)
			}
			page, selected, total, err := record.ReadSearchPage(ctx, store, actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 2})
			if err != nil || total != int64(len(got)) || len(page) != min(len(got), 2) || len(selected) != 0 {
				t.Fatalf("page and filter disagreed: %+v, %v, %d, %v", page, selected, total, err)
			}
		})
	}

	protected := nested_collection_record.WhereClause{Body: &collection_members.WhereClause{PrivateTimesEq: &middle}}
	filter, args, err := preparePostgresSearchFilter(ctx, store, actor, protected, 0)
	if filter != "" || args != nil || !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("protected timestamp list released a predicate: %q, %v, %v", filter, args, err)
	}
}

func TestGeneratedNestedEnumListFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_enum_list")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const null = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const lower = "000000000000000000000004"
	const upper = "000000000000000000000005"
	const both = "000000000000000000000006"
	const malformed = "000000000000000000000007"
	table := store.Table(record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),($2,'{"states":null}'),($3,'{"states":[]}'),
        ($4,'{"states":["draft","draft"]}'),($5,'{"states":["ready"]}'),
        ($6,'{"states":["draft","ready"]}'),($7,'{"states":["zzz","",5,null]}')`, absent, null, empty, lower, upper, both, malformed)
	if err != nil {
		t.Fatal(err)
	}
	draft, ready := enum_state.Draft, enum_state.Ready
	path := []string{"states"}
	domain := []string{"draft", "ready"}
	all := []string{absent, null, empty, lower, upper, both, malformed}
	var nilList []enum_state.Value
	for _, tc := range []struct {
		name string
		body collection_members.WhereClause
		args []any
		want []string
	}{
		{"equality", collection_members.WhereClause{StatesEq: &draft}, []any{path, domain, draft}, []string{lower, both}},
		{"inequality", collection_members.WhereClause{StatesNe: &draft}, []any{path, domain, draft}, []string{absent, null, empty, upper, malformed}},
		{"membership", collection_members.WhereClause{StatesIn: nestedListValue([]enum_state.Value{ready, draft})}, []any{path, domain, ready, draft}, []string{lower, upper, both}},
		{"negative membership", collection_members.WhereClause{StatesNin: nestedListValue([]enum_state.Value{ready})}, []any{path, domain, ready}, []string{absent, null, empty, lower, malformed}},
		{"exclude out-of-domain high strings", collection_members.WhereClause{StatesGt: &ready}, []any{path, domain, ready}, nil},
		{"exclude out-of-domain low strings", collection_members.WhereClause{StatesLt: &draft}, []any{path, domain, draft}, nil},
		{"different elements satisfy separate bounds", collection_members.WhereClause{StatesGt: &draft, StatesLt: &ready}, []any{path, domain, draft, path, domain, ready}, []string{both}},
		{"inclusive bounds", collection_members.WhereClause{StatesGte: &draft, StatesLte: &draft}, []any{path, domain, draft, path, domain, draft}, []string{lower, both}},
		{"empty membership", collection_members.WhereClause{StatesIn: &nilList}, nil, nil},
		{"empty negative membership", collection_members.WhereClause{StatesNin: &nilList}, nil, all},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := nested_collection_record.WhereClause{Body: &tc.body}
			filter, args, err := preparePostgresSearchFilter(ctx, store, actor, where, 1)
			if err != nil || !reflect.DeepEqual(args, tc.args) || strings.Contains(filter, "states") ||
				strings.Contains(filter, "draft") || strings.Contains(filter, "ready") {
				t.Fatalf("unexpected bound path, domain or operand: %q, %v, %v", filter, args, err)
			}
			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::pg_catalog.bool AND "+filter+" ORDER BY id", append([]any{true}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v, err=%v", got, tc.want, err)
			}
			predicate, err := postgresSearchPredicate(where)
			if err != nil {
				t.Fatal(err)
			}
			page, selected, total, err := record.ReadSearchPage(ctx, store, actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 2})
			if err != nil || total != int64(len(got)) || len(page) != min(len(got), 2) || len(selected) != 0 {
				t.Fatalf("page and filter disagreed: %+v, %v, %d, %v", page, selected, total, err)
			}
		})
	}

	where := nested_collection_record.WhereClause{Body: &collection_members.WhereClause{StatesEq: &draft}}
	filter, args, err := preparePostgresSearchFilter(ctx, store, actor, where, 0)
	if err != nil || len(args) != 3 {
		t.Fatalf("failed to prepare enum list filter: %q, %v, %v", filter, args, err)
	}
	args[1].([]string)[0] = "zzz"
	_, args, err = preparePostgresSearchFilter(ctx, store, actor, where, 0)
	if err != nil || len(args) != 3 || !reflect.DeepEqual(args[1], domain) {
		t.Fatalf("a caller changed the next enum domain: %v, %v", args, err)
	}

	for _, tc := range []struct {
		body   collection_members.WhereClause
		offset int
		want   error
	}{
		{collection_members.WhereClause{StatesEq: nestedListValue(enum_state.Value("unknown"))}, 0, core.ErrInvalid},
		{collection_members.WhereClause{StatesEq: &draft}, 65533, core.ErrInvalid},
		{collection_members.WhereClause{PrivateStatesIn: &nilList}, 0, core.ErrUnauthorized},
	} {
		filter, args, err := preparePostgresSearchFilter(ctx, store, actor, nested_collection_record.WhereClause{Body: &tc.body}, tc.offset)
		if filter != "" || args != nil || !errors.Is(err, tc.want) {
			t.Fatalf("invalid enum list filter returned %q, %v, %v, want %v", filter, args, err, tc.want)
		}
	}
}

func TestGeneratedNestedScalarListPresence(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_list_presence")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const omittedParent = "000000000000000000000002"
	const nullParent = "000000000000000000000003"
	const omittedLeaf = "000000000000000000000004"
	const explicitNull = "000000000000000000000005"
	const empty = "000000000000000000000006"
	const populated = "000000000000000000000007"
	const malformedLeaf = "000000000000000000000008"
	const malformedParent = "000000000000000000000009"
	table := store.Table(record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),($2,'{}'),($3,'{"deep":null}'),($4,'{"deep":{}}'),
        ($5,'{"deep":{"labels":null},"states":null}'),
        ($6,'{"deep":{"labels":[]},"states":[]}'),
        ($7,'{"deep":{"labels":["match"],"numbers":[1]},"states":["ready"],"flags":[false],"observedAt":["2026-12-08T17:00:00Z"]}'),
        ($8,'{"deep":{"labels":{}},"states":["unlisted"]}'),($9,'{"deep":[{"labels":[]}]}')`,
		absent, omittedParent, nullParent, omittedLeaf, explicitNull, empty, populated, malformedLeaf, malformedParent)
	if err != nil {
		t.Fatal(err)
	}
	labels := []string{"deep", "labels"}
	for _, tc := range []struct {
		name string
		body collection_members.WhereClause
		args []any
		want []string
	}{
		{"raw list presence", collection_members.WhereClause{Deep: &collection_branch.WhereClause{LabelsExists: nestedListValue(true)}}, []any{labels}, []string{explicitNull, empty, populated, malformedLeaf}},
		{"missing excludes explicit null", collection_members.WhereClause{Deep: &collection_branch.WhereClause{LabelsExists: nestedListValue(false)}}, []any{labels}, []string{absent, omittedParent, nullParent, omittedLeaf, malformedParent}},
		{"present and empty", collection_members.WhereClause{Deep: &collection_branch.WhereClause{LabelsExists: nestedListValue(true), LabelsEmpty: nestedListValue(true)}}, []any{labels, labels, labels}, []string{explicitNull, empty}},
		{"missing and empty excludes a malformed parent", collection_members.WhereClause{Deep: &collection_branch.WhereClause{LabelsExists: nestedListValue(false), LabelsEmpty: nestedListValue(true)}}, []any{labels, labels, labels}, []string{absent, omittedParent, nullParent, omittedLeaf}},
		{"membership and presence", collection_members.WhereClause{Deep: &collection_branch.WhereClause{LabelsIn: nestedListValue([]string{"match"}), LabelsExists: nestedListValue(true)}}, []any{labels, "match", labels}, []string{populated}},
		{"enum presence has no domain argument", collection_members.WhereClause{StatesExists: nestedListValue(true)}, []any{[]string{"states"}}, []string{explicitNull, empty, populated, malformedLeaf}},
		{"integer presence", collection_members.WhereClause{Deep: &collection_branch.WhereClause{NumbersExists: nestedListValue(true)}}, []any{[]string{"deep", "numbers"}}, []string{populated}},
		{"boolean presence", collection_members.WhereClause{FlagsExists: nestedListValue(true)}, []any{[]string{"flags"}}, []string{populated}},
		{"timestamp presence", collection_members.WhereClause{ObservedAtExists: nestedListValue(true)}, []any{[]string{"observedAt"}}, []string{populated}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := nested_collection_record.WhereClause{Body: &tc.body}
			filter, args, err := preparePostgresSearchFilter(ctx, store, actor, where, 1)
			if err != nil || !reflect.DeepEqual(args, tc.args) || strings.Contains(filter, "match") || strings.Contains(filter, "labels") {
				t.Fatalf("unexpected bound presence filter: %q, %v, %v", filter, args, err)
			}
			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::pg_catalog.bool AND "+filter+" ORDER BY id", append([]any{true}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v, err=%v", got, tc.want, err)
			}
			predicate, err := postgresSearchPredicate(where)
			if err != nil {
				t.Fatal(err)
			}
			page, selected, total, err := record.ReadSearchPage(ctx, store, actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 2})
			if err != nil || total != int64(len(got)) || len(page) != min(len(got), 2) || len(selected) != 0 {
				t.Fatalf("page and filter disagreed: %+v, %v, %d, %v", page, selected, total, err)
			}
		})
	}

	for _, present := range []bool{true, false} {
		protected := nested_collection_record.WhereClause{Body: &collection_members.WhereClause{
			PrivateBranch: &collection_branch.WhereClause{LabelsExists: nestedListValue(present)},
		}}
		filter, args, err := preparePostgresSearchFilter(ctx, store, actor, protected, 0)
		if filter != "" || args != nil || !errors.Is(err, core.ErrUnauthorized) {
			t.Fatalf("protected presence reached a predicate: %q, %v, %v", filter, args, err)
		}
	}
	where := nested_collection_record.WhereClause{Body: &collection_members.WhereClause{StatesExists: nestedListValue(true)}}
	filter, args, err := preparePostgresSearchFilter(ctx, store, actor, where, 65534)
	if err != nil || !strings.Contains(filter, "$65535::pg_catalog.text[]") || !reflect.DeepEqual(args, []any{[]string{"states"}}) {
		t.Fatalf("presence allocated more than one parameter: %q, %v, %v", filter, args, err)
	}
	filter, args, err = preparePostgresSearchFilter(ctx, store, actor, where, 65535)
	if filter != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("presence exceeded the parameter budget: %q, %v, %v", filter, args, err)
	}
}
