package document_list_search_record_api

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/document"
	"example.com/forge-bootstrap-fixture/generated/document_list_search_record"
	"example.com/forge-bootstrap-fixture/generated/enum_state"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/document_list_search_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestGeneratedDocumentListSearchClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_list_search_client", trace)[record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const present = "000000000000000000000003"
	const exact = int64(9007199254740993)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+` (id,label,profiles) VALUES
        ($1,'absent',NULL),($2,'empty','[]'),
        ($3,'present','[{"count":9007199254740993,"size":-4,"nullableText":"first","privateText":"hidden"},
                        {"count":-2,"nullableText":null},{"count":0},
                        {"count":9007199254740993,"size":-4,"nullableText":"first","privateText":"hidden"}]')`,
		absent, empty, present)
	if err != nil {
		t.Fatal(err)
	}

	first := document.Model{Count: exact, Size: -4, NullableText: "first"}
	want := []document.Model{first, {Count: -2}, {}, first}
	var calls []string
	check := func(result QueryResult, visible Projection, err error) bool {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if !visible.Profiles {
			return false
		}
		if len(result.Data) != 3 || visible.ProfilesFields.PrivateText ||
			!reflect.DeepEqual(result.Data[2].Profiles, want) {
			t.Fatalf("unexpected hook view: %+v, %+v", result, visible)
		}
		return true
	}
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, err error) error {
			calls = append(calls, "first")
			if check(result, visible, err) {
				result.Data[2].Profiles[0].NullableText = "changed by callback"
			}
			return nil
		},
	}, Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, err error) error {
			calls = append(calls, "second")
			check(result, visible, err)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Id, selection.Profiles = true, true
	selection.ProfilesFields.Count, selection.ProfilesFields.Size = true, true
	selection.ProfilesFields.NullableText, selection.ProfilesFields.PrivateText = true, true
	wantVisible := selection
	wantVisible.ProfilesFields.PrivateText = false
	result, visible, err := client.Search(ctx, worker, document_list_search_record.WhereClause{}, QueryOptions{Projection: &selection})
	args := []any{defaultPostgresSearchPageSize, int64(0), []string{"count"}, []string{"nullableText"}, []string{"size"}}
	if err != nil || result.Total != 3 || len(result.Data) != 3 || visible != wantVisible ||
		!slices.Equal(calls, []string{"first", "second"}) || !reflect.DeepEqual(trace.Arguments, args) ||
		strings.Contains(trace.Statement, `candidate."profiles"`) {
		t.Fatalf("projected list Search returned %+v, %+v, %v, hooks %v, SQL %q, args %v", result, visible, err, calls, trace.Statement, trace.Arguments)
	}
	if result.Data[0].Id != absent || result.Data[0].Profiles != nil || result.Data[1].Id != empty ||
		result.Data[1].Profiles == nil || len(result.Data[1].Profiles) != 0 || result.Data[2].Id != present ||
		result.Data[2].Label != "" || !reflect.DeepEqual(result.Data[2].Profiles, want) {
		t.Fatalf("projection or callback changed returned document lists: %+v", result.Data)
	}

	result, visible, err = client.Search(ctx, worker, document_list_search_record.WhereClause{}, QueryOptions{})
	if err != nil || len(result.Data) != 3 || !visible.ProfilesFields.Active || visible.ProfilesFields.PrivateText ||
		result.Data[2].Label != "present" || !reflect.DeepEqual(result.Data[2].Profiles, want) {
		t.Fatalf("default document list Search returned %+v, %+v, %v", result, visible, err)
	}

	selection.Profiles = false
	result, visible, err = client.Search(ctx, worker, document_list_search_record.WhereClause{}, QueryOptions{Projection: &selection})
	if err != nil || len(result.Data) != 3 || visible.Profiles || result.Data[2].Profiles != nil ||
		strings.Contains(trace.Statement, `"profiles"`) {
		t.Fatalf("disabled list root reached SQL or results: %+v, %+v, %v, SQL %q", result, visible, err, trace.Statement)
	}

	wantEmpty := true
	where := document_list_search_record.WhereClause{ProfilesEmpty: &wantEmpty}
	calls, trace.Statement = nil, ""
	result, visible, err = client.Search(ctx, worker, where, QueryOptions{Projection: &selection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Data != nil || visible != (Projection{}) ||
		len(calls) != 0 || trace.Statement != "" {
		t.Fatalf("protected whole-list predicate reached SQL or hooks: %+v, %+v, %v, SQL %q", result, visible, err, trace.Statement)
	}
	result, _, err = client.Search(ctx, permissions.NewSuperActor(), where, QueryOptions{Projection: &selection})
	if err != nil || result.Total != 2 || len(result.Data) != 2 || result.Data[0].Id != absent || result.Data[1].Id != empty {
		t.Fatalf("authorized list Empty filter changed: %+v, %v", result, err)
	}
}

func TestGeneratedDocumentListMemberTextFilter(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_list_text_filter", trace)[record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	const literal = "Quoted ' $3"
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const nullOrOmitted = "000000000000000000000003"
	const emptyText = "000000000000000000000004"
	const repeated = "000000000000000000000005"
	const oneMatch = "000000000000000000000006"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+` (id,label,profiles) VALUES
        ($6,'absent',NULL),
        ($7,'empty','[]'),
        ($8,'null or omitted','[{"count":1,"nullableText":null},{"count":2}]'),
        ($1,'empty text','[{"count":1,"nullableText":""}]'),
        ($2,'repeated',pg_catalog.jsonb_build_array(
            pg_catalog.jsonb_build_object('count',1,'nullableText',$4::pg_catalog.text,'privateText','hidden'),
            pg_catalog.jsonb_build_object('count',2,'nullableText',$4::pg_catalog.text))),
        ($3,'one match',pg_catalog.jsonb_build_array(
            pg_catalog.jsonb_build_object('count',3,'nullableText',$5::pg_catalog.text),
            pg_catalog.jsonb_build_object('count',4,'nullableText',$4::pg_catalog.text)))`,
		emptyText, repeated, oneMatch, literal, strings.ToLower(literal), absent, empty, nullOrOmitted)
	if err != nil {
		t.Fatal(err)
	}
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	projection := NewProjection(false)
	projection.Id = true
	path := []string{"nullableText"}
	for _, tc := range []struct {
		value string
		want  []string
	}{
		{literal, []string{repeated, oneMatch}},
		{strings.ToLower(literal), []string{oneMatch}},
		{"", []string{emptyText}},
		{"never inserted", nil},
	} {
		where := document_list_search_record.WhereClause{Profiles: &document.WhereClause{NullableTextEq: &tc.value}}
		filter, args, err := preparePostgresSearchFilter(ctx, store, worker, where, 1)
		if err != nil || !reflect.DeepEqual(args, []any{path, tc.value}) ||
			!strings.Contains(filter, "$2::pg_catalog.text[]") || !strings.Contains(filter, "$3::pg_catalog.text") ||
			strings.Contains(filter, literal) || strings.Contains(filter, "nullableText") {
			t.Fatalf("unexpected bound text member predicate %q, %v, %v", filter, args, err)
		}
		result, visible, err := client.Search(ctx, worker, where, QueryOptions{Projection: &projection, Limit: 2})
		if err != nil || result.Total != len(tc.want) || visible != projection {
			t.Fatalf("member filter %q returned %+v, %+v, %v", tc.value, result, visible, err)
		}
		var ids []string
		for _, row := range result.Data {
			ids = append(ids, row.Id)
		}
		if !slices.Equal(ids, tc.want) {
			t.Fatalf("member filter %q returned %v, want %v", tc.value, ids, tc.want)
		}
		if len(tc.want) > 1 {
			page, _, err := client.Search(ctx, worker, where, QueryOptions{Projection: &projection, Limit: 1})
			if err != nil || page.Total != len(tc.want) || len(page.Data) != 1 || page.Data[0].Id != tc.want[0] {
				t.Fatalf("limited member filter returned %+v, %v", page, err)
			}
		}
	}

	different, middle := literal, "middle"
	operands := []string{"", literal}
	var noOperands []string
	for _, tc := range []struct {
		name  string
		where document.WhereClause
		args  []any
		want  []string
	}{
		{"membership", document.WhereClause{NullableTextIn: &operands}, []any{path, "", literal}, []string{emptyText, repeated, oneMatch}},
		{"inequality", document.WhereClause{NullableTextNe: &different}, []any{path, literal}, []string{absent, empty, nullOrOmitted, emptyText}},
		{"negative membership", document.WhereClause{NullableTextNin: &operands}, []any{path, "", literal}, []string{absent, empty, nullOrOmitted}},
		{"empty positive membership", document.WhereClause{NullableTextIn: &noOperands}, nil, nil},
		{"empty negative membership", document.WhereClause{NullableTextNin: &noOperands}, nil, []string{absent, empty, nullOrOmitted, emptyText, repeated, oneMatch}},
		{"exclusive lower bound", document.WhereClause{NullableTextGt: &different}, []any{path, literal}, []string{oneMatch}},
		{"inclusive lower bound", document.WhereClause{NullableTextGte: &different}, []any{path, literal}, []string{repeated, oneMatch}},
		{"exclusive upper bound", document.WhereClause{NullableTextLt: &different}, []any{path, literal}, []string{emptyText}},
		{"inclusive upper bound", document.WhereClause{NullableTextLte: &different}, []any{path, literal}, []string{emptyText, repeated, oneMatch}},
		{"different elements satisfy the bounds", document.WhereClause{NullableTextGt: &middle, NullableTextLt: &middle}, []any{path, middle, path, middle}, []string{oneMatch}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := document_list_search_record.WhereClause{Profiles: &tc.where}
			filter, args, err := preparePostgresSearchFilter(ctx, store, worker, where, 1)
			if err != nil || !reflect.DeepEqual(args, tc.args) || strings.Contains(filter, literal) ||
				strings.Contains(filter, "jsonb_array_elements") != (len(tc.args) > 0) {
				t.Fatalf("unexpected bound member predicate %q, %v, %v", filter, args, err)
			}
			result, visible, err := client.Search(ctx, worker, where, QueryOptions{Projection: &projection, Limit: len(tc.want) + 1})
			if err != nil || result.Total != len(tc.want) || visible != projection {
				t.Fatalf("member filter returned %+v, %+v, %v", result, visible, err)
			}
			var ids []string
			for _, row := range result.Data {
				ids = append(ids, row.Id)
			}
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("member filter returned %v, want %v", ids, tc.want)
			}
		})
	}

	tooManyParameters := document_list_search_record.WhereClause{Profiles: &document.WhereClause{NullableTextIn: &operands}}
	filter, args, err := preparePostgresSearchFilter(ctx, store, worker, tooManyParameters, 65533)
	if filter != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("member filter exceeded its parameter budget: %q, %v, %v", filter, args, err)
	}

	_, err = store.Executor().Exec(ctx, "UPDATE "+store.Table(record.TableName)+` SET "privateProfiles"='[{"count":1,"nullableText":"hidden"}]' WHERE id=$1`, repeated)
	if err != nil {
		t.Fatal(err)
	}
	hidden := "hidden"
	for _, protected := range []document_list_search_record.WhereClause{
		{Profiles: &document.WhereClause{PrivateTextEq: &hidden}},
		{PrivateProfiles: &document.WhereClause{NullableTextEq: &hidden}},
	} {
		result, _, err := client.Search(ctx, permissions.NewSuperActor(), protected, QueryOptions{Projection: &projection})
		if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Id != repeated {
			t.Fatalf("authorized member filter returned %+v, %v", result, err)
		}
		trace.Statement = ""
		filter, args, err := preparePostgresSearchFilter(ctx, store, worker, protected, 0)
		if filter != "" || args != nil || !errors.Is(err, core.ErrUnauthorized) {
			t.Fatalf("denied member reached the compiler: %q, %v, %v", filter, args, err)
		}
		result, visible, err := client.Search(ctx, worker, protected, QueryOptions{Projection: &projection})
		if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Data != nil || result.Total != 0 ||
			visible != (Projection{}) || trace.Statement != "" {
			t.Fatalf("denied member reached Search or count: %+v, %+v, %v, query %q", result, visible, err, trace.Statement)
		}
	}

	for _, protected := range []document_list_search_record.WhereClause{
		{Profiles: &document.WhereClause{PrivateTextNin: &noOperands}},
		{PrivateProfiles: &document.WhereClause{NullableTextIn: &noOperands}},
		{Profiles: &document.WhereClause{PrivateTextGte: &different}},
		{PrivateProfiles: &document.WhereClause{NullableTextLt: &different}},
	} {
		trace.Statement = ""
		result, visible, err := client.Search(ctx, worker, protected, QueryOptions{Projection: &projection})
		if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Data != nil ||
			result.Total != 0 || visible != (Projection{}) || trace.Statement != "" {
			t.Fatalf("member predicate skipped authorization: %+v, %+v, %v, query %q", result, visible, err, trace.Statement)
		}
	}

	field := core.NewField[string](core.FieldSpec{Model: "DocumentListSearchRecord", Name: "profiles.nullableText"})
	unsupported := field.IsNull()
	filter, args, err = record.AuthorizeSearchFilter(ctx, store, worker, &unsupported, 0)
	if filter != "" || args != nil || !errors.Is(err, core.ErrUnsupported) {
		t.Fatalf("unsupported internal member predicate reached SQL: %q, %v, %v", filter, args, err)
	}

	schema := core.Schema{
		"profiles":              {Model: "DocumentListSearchRecord", Name: "profiles", Path: "profiles", Array: true, Object: true},
		"profiles.nullableText": {Model: "DocumentListSearchRecord", Name: "profiles.nullableText", Path: "profiles.nullableText", Encode: core.EncodeScalar[string]},
	}
	if err := schema.ValidatePredicate(field.Eq(literal)); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("document-list traversal entered mutation validation: %v", err)
	}
	if err := schema.ValidateSearchPredicate(field.Eq(literal)); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("unlisted document-list member entered Search validation: %v", err)
	}
}

func TestGeneratedDocumentListIntegerMemberFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_list_integer_filter", trace)[record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const nullOrOmitted = "000000000000000000000003"
	const exact = "000000000000000000000004"
	const adjacent = "000000000000000000000005"
	const mixed = "000000000000000000000006"
	const outOfRange = "000000000000000000000007"
	const fractional = "000000000000000000000008"
	const wide int64 = 9007199254740993
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+` (id,label,profiles) VALUES
        ($1,'absent',NULL),($2,'empty','[]'),
        ($3,'null or omitted','[{"count":null,"signedRank":null},{}]'),
        ($4,'exact','[{"count":9007199254740993,"signedRank":-2147483648,"size":-4,"privateCount":11},{"count":9007199254740993}]'),
        ($5,'adjacent','[{"count":9007199254740992,"signedRank":2147483647,"size":0}]'),
        ($6,'mixed','[{"count":0},{"count":9007199254740994}]'),
        ($7,'out of range','[{"count":9223372036854775808,"signedRank":2147483648,"size":-9223372036854775809}]'),
        ($8,'fractional','[{"count":1.25,"signedRank":1.0,"size":-1.5}]')`,
		absent, empty, nullOrOmitted, exact, adjacent, mixed, outOfRange, fractional)
	if err != nil {
		t.Fatal(err)
	}
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	projection := NewProjection(false)
	projection.Id = true
	countPath, rankPath, sizePath := []string{"count"}, []string{"signedRank"}, []string{"size"}
	precise, zero64, zero32, zeroInt, minimumRank := wide, int64(0), int32(0), int(0), int32(-2147483648)
	operands := []int64{0, precise}
	var noOperands []int64
	for _, tc := range []struct {
		name  string
		where document.WhereClause
		args  []any
		want  []string
	}{
		{"exact int64", document.WhereClause{CountEq: &precise}, []any{countPath, precise}, []string{exact}},
		{"int64 membership", document.WhereClause{CountIn: &operands}, []any{countPath, int64(0), precise}, []string{exact, mixed}},
		{"int64 inequality", document.WhereClause{CountNe: &precise}, []any{countPath, precise}, []string{absent, empty, nullOrOmitted, adjacent, mixed, outOfRange, fractional}},
		{"negative membership", document.WhereClause{CountNin: &operands}, []any{countPath, int64(0), precise}, []string{absent, empty, nullOrOmitted, adjacent, outOfRange, fractional}},
		{"int64 bound excludes malformed numbers", document.WhereClause{CountGt: &zero64}, []any{countPath, int64(0)}, []string{exact, adjacent, mixed}},
		{"bounds across elements", document.WhereClause{CountGt: &precise, CountLt: &precise}, []any{countPath, precise, countPath, precise}, []string{mixed}},
		{"int32 width", document.WhereClause{SignedRankGt: &zero32}, []any{rankPath, int32(0)}, []string{adjacent}},
		{"int32 minimum", document.WhereClause{SignedRankEq: &minimumRank}, []any{rankPath, minimumRank}, []string{exact}},
		{"Go int encoding", document.WhereClause{SizeLt: &zeroInt}, []any{sizePath, int64(0)}, []string{exact}},
		{"empty membership", document.WhereClause{CountIn: &noOperands}, nil, nil},
		{"empty negative membership", document.WhereClause{CountNin: &noOperands}, nil, []string{absent, empty, nullOrOmitted, exact, adjacent, mixed, outOfRange, fractional}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := document_list_search_record.WhereClause{Profiles: &tc.where}
			filter, args, err := preparePostgresSearchFilter(ctx, store, worker, where, 1)
			if err != nil || !reflect.DeepEqual(args, tc.args) || strings.Contains(filter, "9007199254740993") {
				t.Fatalf("unexpected integer predicate %q, %v, %v", filter, args, err)
			}
			result, visible, err := client.Search(ctx, worker, where, QueryOptions{Projection: &projection, Limit: len(tc.want) + 1})
			if err != nil || result.Total != len(tc.want) || visible != projection {
				t.Fatalf("integer member filter returned %+v, %+v, %v", result, visible, err)
			}
			var ids []string
			for _, row := range result.Data {
				ids = append(ids, row.Id)
			}
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("integer member filter returned %v, want %v", ids, tc.want)
			}
		})
	}

	protected := document_list_search_record.WhereClause{Profiles: &document.WhereClause{PrivateCountGt: &zero64}}
	result, _, err := client.Search(ctx, permissions.NewSuperActor(), protected, QueryOptions{Projection: &projection})
	if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Id != exact {
		t.Fatalf("readable protected integer filter returned %+v, %v", result, err)
	}
	for _, where := range []document_list_search_record.WhereClause{
		protected,
		{Profiles: &document.WhereClause{PrivateCountNin: &noOperands}},
		{PrivateProfiles: &document.WhereClause{CountIn: &noOperands}},
	} {
		trace.Statement = ""
		result, visible, err := client.Search(ctx, worker, where, QueryOptions{Projection: &projection})
		if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Total != 0 || result.Data != nil ||
			visible != (Projection{}) || trace.Statement != "" {
			t.Fatalf("protected integer filter reached PostgreSQL: %+v, %+v, %v", result, visible, err)
		}
	}
}

func TestGeneratedDocumentListBooleanMemberFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_list_boolean_filter", trace)[record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const nullOrOmitted = "000000000000000000000003"
	const falseOnly = "000000000000000000000004"
	const trueOnly = "000000000000000000000005"
	const mixed = "000000000000000000000006"
	const wrongType = "000000000000000000000007"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+` (id,label,profiles) VALUES
        ($1,'absent',NULL),($2,'empty','[]'),
        ($3,'null or omitted','[{"count":1,"active":null},{"count":2}]'),
        ($4,'false','[{"count":1,"active":false,"privateActive":false},{"count":2,"active":false}]'),
        ($5,'true','[{"count":1,"active":true}]'),
        ($6,'mixed','[{"count":1,"active":false},{"count":2,"active":true}]'),
        ($7,'wrong type','[{"count":1,"active":"true"},{"count":2,"active":0}]')`,
		absent, empty, nullOrOmitted, falseOnly, trueOnly, mixed, wrongType)
	if err != nil {
		t.Fatal(err)
	}
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	projection := NewProjection(false)
	projection.Id = true
	path := []string{"active"}
	yes, no := true, false
	both, onlyFalse := []bool{false, true}, []bool{false}
	var noOperands []bool
	for _, tc := range []struct {
		name  string
		where document.WhereClause
		args  []any
		want  []string
	}{
		{"false equals", document.WhereClause{ActiveEq: &no}, []any{path, false}, []string{falseOnly, mixed}},
		{"true equals", document.WhereClause{ActiveEq: &yes}, []any{path, true}, []string{trueOnly, mixed}},
		{"membership", document.WhereClause{ActiveIn: &both}, []any{path, false, true}, []string{falseOnly, trueOnly, mixed}},
		{"inequality", document.WhereClause{ActiveNe: &yes}, []any{path, true}, []string{absent, empty, nullOrOmitted, falseOnly, wrongType}},
		{"negative membership", document.WhereClause{ActiveNin: &onlyFalse}, []any{path, false}, []string{absent, empty, nullOrOmitted, trueOnly, wrongType}},
		{"lower bound", document.WhereClause{ActiveGt: &no}, []any{path, false}, []string{trueOnly, mixed}},
		{"upper bound", document.WhereClause{ActiveLt: &yes}, []any{path, true}, []string{falseOnly, mixed}},
		{"inclusive bound", document.WhereClause{ActiveLte: &no}, []any{path, false}, []string{falseOnly, mixed}},
		{"separate elements satisfy bounds", document.WhereClause{ActiveGt: &no, ActiveLt: &yes}, []any{path, false, path, true}, []string{mixed}},
		{"empty membership", document.WhereClause{ActiveIn: &noOperands}, nil, nil},
		{"empty negative membership", document.WhereClause{ActiveNin: &noOperands}, nil, []string{absent, empty, nullOrOmitted, falseOnly, trueOnly, mixed, wrongType}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := document_list_search_record.WhereClause{Profiles: &tc.where}
			filter, args, err := preparePostgresSearchFilter(ctx, store, worker, where, 1)
			if err != nil || !reflect.DeepEqual(args, tc.args) ||
				strings.Contains(filter, "jsonb_array_elements") != (len(tc.args) > 0) {
				t.Fatalf("unexpected Boolean predicate %q, %v, %v", filter, args, err)
			}
			result, visible, err := client.Search(ctx, worker, where, QueryOptions{Projection: &projection, Limit: len(tc.want) + 1})
			if err != nil || result.Total != len(tc.want) || visible != projection {
				t.Fatalf("Boolean member filter returned %+v, %+v, %v", result, visible, err)
			}
			var ids []string
			for _, row := range result.Data {
				ids = append(ids, row.Id)
			}
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("Boolean member filter returned %v, want %v", ids, tc.want)
			}
		})
	}

	protected := document_list_search_record.WhereClause{Profiles: &document.WhereClause{PrivateActiveEq: &no}}
	result, _, err := client.Search(ctx, permissions.NewSuperActor(), protected, QueryOptions{Projection: &projection})
	if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Id != falseOnly {
		t.Fatalf("readable protected Boolean filter returned %+v, %v", result, err)
	}
	for _, where := range []document_list_search_record.WhereClause{
		protected,
		{Profiles: &document.WhereClause{PrivateActiveNin: &noOperands}},
		{PrivateProfiles: &document.WhereClause{ActiveGt: &no}},
	} {
		trace.Statement = ""
		result, visible, err := client.Search(ctx, worker, where, QueryOptions{Projection: &projection})
		if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Total != 0 || result.Data != nil ||
			visible != (Projection{}) || trace.Statement != "" {
			t.Fatalf("protected Boolean filter reached PostgreSQL: %+v, %+v, %v", result, visible, err)
		}
	}
}

func TestGeneratedDocumentListTimestampMemberFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_list_timestamp_filter", trace)[record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const nullOrOmitted = "000000000000000000000003"
	const exact = "000000000000000000000004"
	const adjacent = "000000000000000000000005"
	const mixed = "000000000000000000000006"
	const invalid = "000000000000000000000007"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+` (id,label,profiles) VALUES
        ($1,'absent',NULL),($2,'empty','[]'),
        ($3,'null or omitted','[{"count":1,"observedAt":null},{"count":2}]'),
        ($4,'exact','[{"count":1,"observedAt":"2026-12-08T10:14:02.123901+01:00","privateObservedAt":"2026-12-08T09:14:02.123Z"},
                       {"count":2,"observedAt":"2026-12-08T09:14:02.123Z"}]'),
        ($5,'adjacent','[{"count":1,"observedAt":"2026-12-08T09:14:02.124Z"}]'),
        ($6,'mixed','[{"count":1,"observedAt":"2026-12-08T09:14:02.122Z"},{"count":2,"observedAt":"2026-12-08T09:14:02.125Z"}]'),
        ($7,'invalid','[{"count":1,"observedAt":"2026-02-30T09:14:02Z"},{"count":2,"observedAt":"2026-12-08T09:14:02+24:00"},
                         {"count":3,"observedAt":"not a timestamp"},{"count":4,"observedAt":0}]')`,
		absent, empty, nullOrOmitted, exact, adjacent, mixed, invalid)
	if err != nil {
		t.Fatal(err)
	}
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	projection := NewProjection(false)
	projection.Id = true
	path := []string{"observedAt"}
	base := time.Date(2026, time.December, 8, 4, 14, 2, 123999999, time.FixedZone("fixture", -5*60*60))
	normalized := base.UTC().Truncate(time.Millisecond)
	later := normalized.Add(time.Millisecond)
	operands := []time.Time{base, base.Add(time.Millisecond)}
	var noOperands []time.Time
	for _, tc := range []struct {
		name  string
		where document.WhereClause
		args  []any
		want  []string
	}{
		{"equivalent offsets and truncated fractions", document.WhereClause{ObservedAtEq: &base}, []any{path, normalized}, []string{exact}},
		{"normalized membership", document.WhereClause{ObservedAtIn: &operands}, []any{path, normalized, later}, []string{exact, adjacent}},
		{"inequality", document.WhereClause{ObservedAtNe: &base}, []any{path, normalized}, []string{absent, empty, nullOrOmitted, adjacent, mixed, invalid}},
		{"negative membership", document.WhereClause{ObservedAtNin: &operands}, []any{path, normalized, later}, []string{absent, empty, nullOrOmitted, mixed, invalid}},
		{"exclusive lower bound", document.WhereClause{ObservedAtGt: &base}, []any{path, normalized}, []string{adjacent, mixed}},
		{"inclusive lower bound", document.WhereClause{ObservedAtGte: &base}, []any{path, normalized}, []string{exact, adjacent, mixed}},
		{"exclusive upper bound", document.WhereClause{ObservedAtLt: &base}, []any{path, normalized}, []string{mixed}},
		{"separate elements satisfy bounds", document.WhereClause{ObservedAtGt: &base, ObservedAtLt: &base}, []any{path, normalized, path, normalized}, []string{mixed}},
		{"empty membership", document.WhereClause{ObservedAtIn: &noOperands}, nil, nil},
		{"empty negative membership", document.WhereClause{ObservedAtNin: &noOperands}, nil, []string{absent, empty, nullOrOmitted, exact, adjacent, mixed, invalid}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := document_list_search_record.WhereClause{Profiles: &tc.where}
			filter, args, err := preparePostgresSearchFilter(ctx, store, worker, where, 1)
			if err != nil || !reflect.DeepEqual(args, tc.args) || strings.Contains(filter, "2026-12-08") {
				t.Fatalf("unexpected timestamp predicate %q, %v, %v", filter, args, err)
			}
			result, visible, err := client.Search(ctx, worker, where, QueryOptions{Projection: &projection, Limit: len(tc.want) + 1})
			if err != nil || result.Total != len(tc.want) || visible != projection {
				t.Fatalf("timestamp member filter returned %+v, %+v, %v", result, visible, err)
			}
			var ids []string
			for _, row := range result.Data {
				ids = append(ids, row.Id)
			}
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("timestamp member filter returned %v, want %v", ids, tc.want)
			}
		})
	}

	protected := document_list_search_record.WhereClause{Profiles: &document.WhereClause{PrivateObservedAtEq: &base}}
	result, _, err := client.Search(ctx, permissions.NewSuperActor(), protected, QueryOptions{Projection: &projection})
	if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Id != exact {
		t.Fatalf("readable protected timestamp filter returned %+v, %v", result, err)
	}
	for _, where := range []document_list_search_record.WhereClause{
		protected,
		{Profiles: &document.WhereClause{PrivateObservedAtNin: &noOperands}},
		{PrivateProfiles: &document.WhereClause{ObservedAtLt: &base}},
	} {
		trace.Statement = ""
		result, visible, err := client.Search(ctx, worker, where, QueryOptions{Projection: &projection})
		if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Total != 0 || result.Data != nil ||
			visible != (Projection{}) || trace.Statement != "" {
			t.Fatalf("protected timestamp filter reached PostgreSQL: %+v, %+v, %v", result, visible, err)
		}
	}
}

func TestGeneratedDocumentListEnumMemberFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_list_enum_filter", trace)[record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const nullOrOmitted = "000000000000000000000003"
	const draftOnly = "000000000000000000000004"
	const readyOnly = "000000000000000000000005"
	const mixed = "000000000000000000000006"
	const invalid = "000000000000000000000007"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+` (id,label,profiles) VALUES
        ($1,'absent',NULL),($2,'empty','[]'),
        ($3,'null or omitted','[{"count":1,"state":null},{"count":2}]'),
        ($4,'draft','[{"count":1,"state":"draft","privateState":"draft"},{"count":2,"state":"draft"}]'),
        ($5,'ready','[{"count":1,"state":"ready"}]'),
        ($6,'mixed','[{"count":1,"state":"draft"},{"count":2,"state":"ready"}]'),
        ($7,'invalid','[{"count":1,"state":"zz"},{"count":2,"state":""},{"count":3,"state":false}]')`,
		absent, empty, nullOrOmitted, draftOnly, readyOnly, mixed, invalid)
	if err != nil {
		t.Fatal(err)
	}
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	projection := NewProjection(false)
	projection.Id = true
	path, domain := []string{"state"}, []string{"draft", "ready"}
	draft, ready := enum_state.Draft, enum_state.Ready
	both, onlyReady := []enum_state.Value{draft, ready}, []enum_state.Value{ready}
	var noOperands []enum_state.Value
	for _, tc := range []struct {
		name  string
		where document.WhereClause
		args  []any
		want  []string
	}{
		{"draft equality", document.WhereClause{StateEq: &draft}, []any{path, domain, draft}, []string{draftOnly, mixed}},
		{"ready equality", document.WhereClause{StateEq: &ready}, []any{path, domain, ready}, []string{readyOnly, mixed}},
		{"membership", document.WhereClause{StateIn: &both}, []any{path, domain, draft, ready}, []string{draftOnly, readyOnly, mixed}},
		{"inequality", document.WhereClause{StateNe: &draft}, []any{path, domain, draft}, []string{absent, empty, nullOrOmitted, readyOnly, invalid}},
		{"negative membership", document.WhereClause{StateNin: &onlyReady}, []any{path, domain, ready}, []string{absent, empty, nullOrOmitted, draftOnly, invalid}},
		{"lower bound", document.WhereClause{StateGt: &draft}, []any{path, domain, draft}, []string{readyOnly, mixed}},
		{"upper bound", document.WhereClause{StateLt: &ready}, []any{path, domain, ready}, []string{draftOnly, mixed}},
		{"separate elements satisfy bounds", document.WhereClause{StateGt: &draft, StateLt: &ready}, []any{path, domain, draft, path, domain, ready}, []string{mixed}},
		{"empty membership", document.WhereClause{StateIn: &noOperands}, nil, nil},
		{"empty negative membership", document.WhereClause{StateNin: &noOperands}, nil, []string{absent, empty, nullOrOmitted, draftOnly, readyOnly, mixed, invalid}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := document_list_search_record.WhereClause{Profiles: &tc.where}
			filter, args, err := preparePostgresSearchFilter(ctx, store, worker, where, 1)
			if err != nil || !reflect.DeepEqual(args, tc.args) || strings.Contains(filter, "draft") || strings.Contains(filter, "ready") {
				t.Fatalf("unexpected enum predicate %q, %v, %v", filter, args, err)
			}
			result, visible, err := client.Search(ctx, worker, where, QueryOptions{Projection: &projection, Limit: len(tc.want) + 1})
			if err != nil || result.Total != len(tc.want) || visible != projection {
				t.Fatalf("enum member filter returned %+v, %+v, %v", result, visible, err)
			}
			var ids []string
			for _, row := range result.Data {
				ids = append(ids, row.Id)
			}
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("enum member filter returned %v, want %v", ids, tc.want)
			}
		})
	}

	unlisted := enum_state.Value("unlisted")
	for _, where := range []document_list_search_record.WhereClause{
		{Profiles: &document.WhereClause{StateEq: &unlisted}},
		{Profiles: &document.WhereClause{StateIn: &[]enum_state.Value{draft, unlisted}}},
	} {
		filter, args, err := preparePostgresSearchFilter(ctx, store, worker, where, 0)
		if filter != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("unlisted enum reached PostgreSQL: %q, %v, %v", filter, args, err)
		}
	}

	where := document_list_search_record.WhereClause{Profiles: &document.WhereClause{StateEq: &draft}}
	_, args, err := preparePostgresSearchFilter(ctx, store, worker, where, 65532)
	if err != nil || !reflect.DeepEqual(args, []any{path, domain, draft}) {
		t.Fatalf("expected the last three parameters to bind path, domain and value: %v, %v", args, err)
	}
	args[1].([]string)[0] = "corrupt"
	_, args, err = preparePostgresSearchFilter(ctx, store, worker, where, 0)
	if err != nil || !reflect.DeepEqual(args, []any{path, domain, draft}) {
		t.Fatalf("domain mutation reached a subsequent query: %v, %v", args, err)
	}
	filter, args, err := preparePostgresSearchFilter(ctx, store, worker, where, 65533)
	if filter != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("enum member predicate exceeded the parameter limit: %q, %v, %v", filter, args, err)
	}

	protected := document_list_search_record.WhereClause{Profiles: &document.WhereClause{PrivateStateEq: &draft}}
	result, _, err := client.Search(ctx, permissions.NewSuperActor(), protected, QueryOptions{Projection: &projection})
	if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Id != draftOnly {
		t.Fatalf("readable protected enum filter returned %+v, %v", result, err)
	}
	for _, protectedWhere := range []document_list_search_record.WhereClause{
		protected,
		{Profiles: &document.WhereClause{PrivateStateNin: &noOperands}},
		{PrivateProfiles: &document.WhereClause{StateGt: &draft}},
	} {
		trace.Statement = ""
		result, visible, err := client.Search(ctx, worker, protectedWhere, QueryOptions{Projection: &projection})
		if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Total != 0 || result.Data != nil ||
			visible != (Projection{}) || trace.Statement != "" {
			t.Fatalf("protected enum filter reached PostgreSQL: %+v, %+v, %v", result, visible, err)
		}
	}
}

func TestGeneratedDocumentListMemberPresence(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_list_member_presence", trace)[record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const omitted = "000000000000000000000003"
	const explicitNull = "000000000000000000000004"
	const present = "000000000000000000000005"
	const mixed = "000000000000000000000006"
	const malformedLeaf = "000000000000000000000007"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+` (id,label,profiles) VALUES
		($1,'absent',NULL),($2,'empty','[]'),($3,'omitted','[{"count":1}]'),
		($4,'null','[{"count":1,"state":null}]'),($5,'present','[{"count":1,"state":"draft"}]'),
		($6,'mixed','[{"count":1},{"count":2,"state":"ready","privateState":null},{"count":3}]'),
		($7,'malformed leaf','[{"count":1,"state":{"invalid":true}}]')`,
		absent, empty, omitted, explicitNull, present, mixed, malformedLeaf)
	if err != nil {
		t.Fatal(err)
	}
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	projection := NewProjection(false)
	projection.Id = true
	for _, tc := range []struct {
		name   string
		exists bool
		want   []string
	}{
		{"present", true, []string{explicitNull, present, mixed, malformedLeaf}},
		{"missing", false, []string{absent, empty, omitted}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := document_list_search_record.WhereClause{Profiles: &document.WhereClause{StateExists: &tc.exists}}
			filter, args, err := preparePostgresSearchFilter(ctx, store, worker, where, 1)
			if err != nil || !reflect.DeepEqual(args, []any{[]string{"state"}}) || strings.Contains(filter, "'state'") {
				t.Fatalf("presence must bind only the member path: %q, %v, %v", filter, args, err)
			}
			result, visible, err := client.Search(ctx, worker, where, QueryOptions{Projection: &projection, Limit: 1})
			if err != nil || result.Total != len(tc.want) || visible != projection ||
				len(result.Data) != 1 || result.Data[0].Id != tc.want[0] {
				t.Fatalf("presence page returned %+v, %+v, %v", result, visible, err)
			}
			result, _, err = client.Search(ctx, worker, where, QueryOptions{Projection: &projection, Limit: len(tc.want) + 1})
			var ids []string
			for _, row := range result.Data {
				ids = append(ids, row.Id)
			}
			if err != nil || result.Total != len(tc.want) || !slices.Equal(ids, tc.want) {
				t.Fatalf("presence results returned %v and total %d, want %v: %v", ids, result.Total, tc.want, err)
			}

			// Evaluate invalid array shapes without weakening the stored list constraint.
			query := "SELECT " + filter + " FROM (SELECT '000000000000000000000001'::pg_catalog.text AS id, $1::pg_catalog.jsonb AS profiles) AS malformed"
			for _, malformed := range []struct {
				json   string
				hasKey bool
			}{
				{`{"state":1}`, false},
				{`null`, false},
				{`[false,null,["state"],{}]`, false},
				{`[false,{"state":null},null]`, true},
			} {
				var matches bool
				if err := store.Executor().QueryRow(ctx, query, malformed.json, args[0]).Scan(&matches); err != nil || matches != (malformed.hasKey == tc.exists) {
					t.Fatalf("existence over %s with exists=%t returned %t, %v", malformed.json, tc.exists, matches, err)
				}
			}
			_, args, err = preparePostgresSearchFilter(ctx, store, worker, where, 65534)
			if err != nil || !reflect.DeepEqual(args, []any{[]string{"state"}}) {
				t.Fatalf("last parameter must bind the member path: %v, %v", args, err)
			}
			filter, args, err = preparePostgresSearchFilter(ctx, store, worker, where, 65535)
			if filter != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
				t.Fatalf("presence exceeded bind budget: %q, %v, %v", filter, args, err)
			}

			protected := document_list_search_record.WhereClause{Profiles: &document.WhereClause{PrivateStateExists: &tc.exists}}
			result, _, err = client.Search(ctx, permissions.NewSuperActor(), protected, QueryOptions{Projection: &projection})
			wantTotal := 6
			if tc.exists {
				wantTotal = 1
			}
			if err != nil || result.Total != wantTotal || (tc.exists && (len(result.Data) != 1 || result.Data[0].Id != mixed)) {
				t.Fatalf("authorized protected member presence returned %+v, %v", result, err)
			}
			for _, denied := range []document_list_search_record.WhereClause{
				protected,
				{PrivateProfiles: &document.WhereClause{StateExists: &tc.exists}},
			} {
				trace.Statement = ""
				result, visible, err = client.Search(ctx, worker, denied, QueryOptions{Projection: &projection})
				if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Total != 0 || result.Data != nil ||
					visible != (Projection{}) || trace.Statement != "" {
					t.Fatalf("protected presence reached PostgreSQL: %+v, %+v, %v", result, visible, err)
				}
			}
		})
	}
}

func TestGeneratedDocumentListSelectById(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_list_lookup", trace)[record.StoreName]
	worker := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const present = "000000000000000000000003"
	const exact = int64(9007199254740993)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,label,profiles,"privateProfiles")
        VALUES ($1,'absent',NULL,NULL),($2,'empty','[]','[]'),
        ($3,'present','[{"count":9007199254740993,"nullableText":"first","privateText":"hidden"},
                        {"count":-2,"nullableText":null},
                        {"count":9007199254740993,"nullableText":"first","privateText":"hidden"}]',
                      '[{"count":7}]')`, absent, empty, present)
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Profiles, selection.PrivateProfiles = true, true
	selection.ProfilesFields.Count, selection.ProfilesFields.NullableText, selection.ProfilesFields.PrivateText = true, true, true
	selection.PrivateProfilesFields.Count = true
	wantVisible := NewProjection(false)
	wantVisible.Profiles = true
	wantVisible.ProfilesFields.Count, wantVisible.ProfilesFields.NullableText = true, true
	first := document.Model{Count: exact, NullableText: "first"}
	presentList := []document.Model{first, {Count: -2}, first}
	checkProjection := func(stage string, row Model, visible Projection) {
		t.Helper()
		var want []document.Model
		switch row.Id {
		case empty:
			want = []document.Model{}
		case present:
			want = presentList
		}
		if visible != wantVisible || row.Label != "" || row.PrivateProfiles != nil || !reflect.DeepEqual(row.Profiles, want) {
			t.Fatalf("%s received %+v, %+v", stage, row, visible)
		}
	}
	var hooks []string
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, err error) error {
			hooks = append(hooks, "search")
			if err != nil || len(result.Data) != 1 || result.Total != 1 {
				t.Fatalf("Search hook received %+v, %v", result, err)
			}
			row := result.Data[0]
			checkProjection("Search hook", row, visible)
			if row.Id == present {
				row.Profiles[0].NullableText = "changed in Search"
			}
			return nil
		},
		OnSelectById: func(_ context.Context, _ permissions.Actor, row Model, visible Projection, _ error) error {
			hooks = append(hooks, "first ID")
			checkProjection("first ID hook", row, visible)
			if row.Id == present {
				row.Profiles[0].Count = -1
			}
			return nil
		},
	}, Hooks{
		OnSelectById: func(_ context.Context, _ permissions.Actor, row Model, visible Projection, _ error) error {
			hooks = append(hooks, "second ID")
			checkProjection("second ID hook", row, visible)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{absent, empty, present} {
		hooks, trace.Statement = nil, ""
		row, visible, err := client.SelectById(ctx, worker, document_list_search_record.SelectByIdQuery{Id: id}, selection)
		wantArgs := []any{1, int64(0), []string{"count"}, []string{"nullableText"}, id}
		if err != nil || row.Id != id || !slices.Equal(hooks, []string{"search", "first ID", "second ID"}) ||
			!reflect.DeepEqual(trace.Arguments, wantArgs) || strings.Contains(trace.Statement, `candidate."profiles"`) ||
			strings.Contains(trace.Statement, `"privateProfiles"`) {
			t.Fatalf("lookup %s returned %+v, %+v, %v, hooks %v, SQL %q, args %v", id, row, visible, err, hooks, trace.Statement, trace.Arguments)
		}
		checkProjection("caller", row, visible)
	}
}
