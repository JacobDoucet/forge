package document_search_record_api

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/document"
	"example.com/forge-bootstrap-fixture/generated/document_search_record"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/document_search_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

type documentSearchActor struct {
	postgres_search_fixture.Worker
	tenant string
}

func (actor *documentSearchActor) GetActorRoles() []actor_role.Model {
	return []actor_role.Model{{Role: enum_role.TenantUser, TenantId: actor.tenant}}
}

func (actor *documentSearchActor) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(actor.GetActorRoles())
}

func TestGeneratedDirectDocumentSearchClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_search_client", trace)[record.StoreName]
	actor := &documentSearchActor{tenant: "alpha"}
	const absent = "000000000000000000000001"
	const explicitNull = "000000000000000000000002"
	const present = "000000000000000000000003"
	const otherTenant = "000000000000000000000004"
	const exact = int64(9007199254740993)
	match := "match"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,"tenantId",label,detail)
        VALUES ($1,'alpha','without detail',NULL),
               ($2,'alpha','with null','{"count":0,"nullableText":null}'),
               ($3,'alpha','visible','{"count":9007199254740993,"nullableText":"match","size":-8,"privateText":"private value"}'),
               ($4,'beta','hidden','{"count":1,"nullableText":"match","size":7}')`, absent, explicitNull, present, otherTenant)
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	mode := ""
	client, err := newPostgresMutationClient(store, MutationHooks{},
		Hooks{
			OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where document_search_record.WhereClause, options QueryOptions) (document_search_record.WhereClause, QueryOptions, error) {
				calls = append(calls, "before")
				switch mode {
				case "rewrite":
					options.Skip = -2
					where.Detail = &document.WhereClause{NullableTextEq: &match}
				case "changed actor":
					actor.tenant = "beta"
				}
				return where, options, nil
			},
			OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, err error) error {
				calls = append(calls, "after first")
				if err != nil || len(result.Data) == 0 || visible.DetailFields.PrivateText {
					t.Fatalf("unexpected hook view: %+v, %+v, %v", result, visible, err)
				}
				row := &result.Data[len(result.Data)-1]
				if row.Id != present || row.Detail.NullableText != match || row.Detail.PrivateText != "" {
					t.Fatalf("hook saw wrong tenant, selection, or value: %+v", row)
				}
				row.Detail.NullableText = "changed by hook"
				row.Detail.PrivateText = "injected by hook"
				return nil
			},
		}, Hooks{
			OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, _ error) error {
				calls = append(calls, "after second")
				row := &result.Data[len(result.Data)-1]
				if row.Detail.NullableText != match || row.Detail.PrivateText != "" || visible.DetailFields.PrivateText {
					t.Fatalf("callback mutation reached another hook: %+v, %+v", row, visible)
				}
				return nil
			},
		})
	if err != nil {
		t.Fatal(err)
	}
	allHooks := []string{"before", "after first", "after second"}
	result, visible, err := client.Search(ctx, actor, document_search_record.WhereClause{}, QueryOptions{})
	if err != nil || result.Total != 3 || len(result.Data) != 3 || !visible.Detail || !visible.DetailFields.Count ||
		!visible.DetailFields.Size || visible.DetailFields.PrivateText || !slices.Equal(calls, allHooks) ||
		strings.Contains(trace.Statement, `candidate."detail"`) {
		t.Fatalf("default Search returned %+v, %+v, %v, hooks %v, SQL %q", result, visible, err, calls, trace.Statement)
	}
	if result.Data[0].Id != absent || result.Data[0].Detail != (document.Model{}) ||
		result.Data[1].Id != explicitNull || result.Data[1].Detail.NullableText != "" ||
		result.Data[2].Id != present || result.Data[2].Detail.Count != exact || result.Data[2].Detail.Size != -8 ||
		result.Data[2].Detail.NullableText != match || result.Data[2].Detail.PrivateText != "" {
		t.Fatalf("default Search changed values or scope: %+v", result.Data)
	}

	selection := NewProjection(false)
	selection.Detail = true
	selection.DetailFields.NullableText, selection.DetailFields.PrivateText = true, true
	mode, calls = "rewrite", nil
	result, visible, err = client.Search(ctx, actor, document_search_record.WhereClause{}, QueryOptions{Projection: &selection})
	if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Skip != -2 || !visible.Detail || visible.DetailFields.PrivateText ||
		!visible.DetailFields.NullableText || visible.DetailFields.Count || visible.DetailFields.Size || !slices.Equal(calls, allHooks) ||
		result.Data[0].Id != present || result.Data[0].Detail.Count != 0 || result.Data[0].Detail.Size != 0 ||
		result.Data[0].Detail.NullableText != match || result.Data[0].Detail.PrivateText != "" || result.Data[0].TenantId != "" {
		t.Fatalf("rewritten Search returned %+v, %+v, %v, hooks %v", result, visible, err, calls)
	}

	mode, calls, trace.Statement = "changed actor", nil, ""
	result, visible, err = client.Search(ctx, actor, document_search_record.WhereClause{}, QueryOptions{Projection: &selection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Data != nil || visible != (Projection{}) ||
		!slices.Equal(calls, []string{"before"}) || trace.Statement != "" {
		t.Fatalf("changed actor queried storage or received results: %+v, %+v, %v, hooks %v, SQL %q", result, visible, err, calls, trace.Statement)
	}
}

func TestGeneratedDirectDocumentSelectById(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_lookup", trace)[record.StoreName]
	actor := &documentSearchActor{tenant: "alpha"}
	const absent = "000000000000000000000001"
	const explicitNull = "000000000000000000000002"
	const present = "000000000000000000000003"
	const denied = "000000000000000000000004"
	const missing = "000000000000000000000005"
	const exact = int64(9007199254740993)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,"tenantId",detail)
        VALUES ($1,'alpha',NULL), ($2,'alpha','{"count":0,"nullableText":null}'),
               ($3,'alpha','{"count":9007199254740993,"nullableText":"match","privateText":"protected"}'),
               ($4,'beta','{"count":1,"nullableText":"hidden"}')`, absent, explicitNull, present, denied)
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Detail = true
	selection.DetailFields.Count, selection.DetailFields.NullableText, selection.DetailFields.PrivateText = true, true, true
	wantVisible := selection
	wantVisible.DetailFields.PrivateText = false
	wantDetail := document.Model{Count: exact, NullableText: "match"}
	assertProjection := func(stage string, row Model, visible Projection) {
		t.Helper()
		var detail document.Model
		if row.Id == present {
			detail = wantDetail
		}
		if visible != wantVisible || row.TenantId != "" || row.Detail != detail {
			t.Fatalf("%s received %+v, %+v", stage, row, visible)
		}
	}

	var calls []string
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, err error) error {
			calls = append(calls, "search")
			if err != nil || len(result.Data) > 1 || result.Total != len(result.Data) {
				t.Fatalf("Search hook received %+v, %v", result, err)
			}
			if len(result.Data) == 1 {
				assertProjection("Search hook", result.Data[0], visible)
				result.Data[0].Detail.NullableText = "changed during Search"
			}
			return nil
		},
		OnSelectById: func(_ context.Context, _ permissions.Actor, row Model, visible Projection, _ error) error {
			calls = append(calls, "first lookup")
			assertProjection("first lookup hook", row, visible)
			row.Detail.Count = -1
			row.Detail.PrivateText = "injected"
			return nil
		},
	}, Hooks{
		OnSelectById: func(_ context.Context, _ permissions.Actor, row Model, visible Projection, _ error) error {
			calls = append(calls, "second lookup")
			assertProjection("second lookup hook", row, visible)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{absent, explicitNull, present} {
		calls, trace.Statement = nil, ""
		row, visible, err := client.SelectById(ctx, actor, document_search_record.SelectByIdQuery{Id: id}, selection)
		hasPrivatePath := slices.ContainsFunc(trace.Arguments, func(argument any) bool {
			path, ok := argument.([]string)
			return ok && slices.Contains(path, "privateText")
		})
		if err != nil || row.Id != id || !slices.Equal(calls, []string{"search", "first lookup", "second lookup"}) ||
			strings.Contains(trace.Statement, `candidate."detail"`) || hasPrivatePath ||
			!slices.Contains(trace.Arguments, any(id)) || !slices.Contains(trace.Arguments, any("alpha")) {
			t.Fatalf("ID lookup %s returned %+v, %+v, %v, hooks %v, SQL %q, args %v", id, row, visible, err, calls, trace.Statement, trace.Arguments)
		}
		assertProjection("caller", row, visible)
	}

	for _, id := range []string{denied, missing} {
		calls = nil
		row, visible, err := client.SelectById(ctx, actor, document_search_record.SelectByIdQuery{Id: id}, selection)
		if coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound || row.Id != "" || row.Detail != (document.Model{}) ||
			visible != (Projection{}) || !slices.Equal(calls, []string{"search"}) {
			t.Fatalf("ID lookup %s returned %+v, %+v, %v, hooks %v", id, row, visible, err, calls)
		}
	}
}

func TestGeneratedEmbeddedScalarSearchOrdering(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "embedded_int64_sort", trace)[record.StoreName]
	actor := &documentSearchActor{tenant: "alpha"}
	const absent = "000000000000000000000001"
	const negative = "000000000000000000000002"
	const first = "000000000000000000000003"
	const tied = "000000000000000000000004"
	const larger = "000000000000000000000005"
	const denied = "000000000000000000000006"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,"tenantId",label,detail,"__forge_sort_0")
        VALUES ($1,'alpha','absent',NULL,'stored'), ($2,'alpha','negative','{"count":-7,"privateCount":4,"signedRank":50,"size":20,"active":true,"privateActive":true,"emptyText":"a"}','stored'),
               ($3,'alpha','first','{"count":9007199254740992,"privateCount":5,"signedRank":-2147483648,"size":9007199254740992,"active":false,"privateActive":true,"emptyText":"Z","privateText":"secret"}','stored'),
               ($4,'alpha','tied','{"count":9007199254740992,"privateCount":2,"signedRank":0,"size":-9,"active":false,"privateActive":true,"emptyText":"Z"}','stored'),
               ($5,'alpha','larger','{"count":9007199254740993,"privateCount":1,"signedRank":2147483647,"size":9007199254740993,"active":true,"privateActive":true,"emptyText":""}','stored'),
               ($6,'beta','other tenant','{"count":2,"privateCount":3}','stored')`, absent, negative, first, tied, larger, denied)
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Label, selection.ForgeSort0 = true, true
	rewrite := false
	before := 0
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where document_search_record.WhereClause, options QueryOptions) (document_search_record.WhereClause, QueryOptions, error) {
			before++
			if rewrite {
				options.Sort.DetailPrivateActive = 1
			}
			return where, options, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name        string
		sort        document_search_record.SortParams
		limit, skip int
		want        []string
	}{
		{"ascending", document_search_record.SortParams{DetailCount: 1}, 5, 0, []string{absent, negative, first, tied, larger}},
		{"descending", document_search_record.SortParams{DetailCount: -1}, 5, 0, []string{larger, first, tied, negative, absent}},
		{"across tie", document_search_record.SortParams{DetailCount: 1}, 2, 2, []string{first, tied}},
		{"after first tie", document_search_record.SortParams{DetailCount: 1}, 2, 3, []string{tied, larger}},
		{"exhausted", document_search_record.SortParams{DetailCount: -1}, 2, 6, nil},
		{"int32 ascending", document_search_record.SortParams{DetailSignedRank: 1}, 5, 0, []string{absent, first, tied, negative, larger}},
		{"int descending", document_search_record.SortParams{DetailSize: -1}, 5, 0, []string{larger, first, negative, tied, absent}},
		{"bool ascending", document_search_record.SortParams{DetailActive: 1}, 5, 0, []string{absent, first, tied, negative, larger}},
		{"bool descending", document_search_record.SortParams{DetailActive: -1}, 5, 0, []string{negative, larger, first, tied, absent}},
		{"string ascending", document_search_record.SortParams{DetailEmptyText: 1}, 5, 0, []string{absent, larger, first, tied, negative}},
		{"string descending", document_search_record.SortParams{DetailEmptyText: -1}, 5, 0, []string{negative, first, tied, larger, absent}},
		{"string across tie", document_search_record.SortParams{DetailEmptyText: 1}, 2, 2, []string{first, tied}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, visible, err := client.Search(ctx, actor, document_search_record.WhereClause{}, QueryOptions{
				Projection: &selection, Sort: tc.sort, Limit: tc.limit, Skip: tc.skip,
			})
			got := make([]string, len(page.Data))
			for i, row := range page.Data {
				got[i] = row.Id
				if row.Label == "" || row.ForgeSort0 != "stored" || row.Detail != (document.Model{}) || row.TenantId != "" {
					t.Fatalf("ordering exposed unselected fields: %+v", row)
				}
			}
			outerSelect, _, _ := strings.Cut(trace.Statement, " FROM observation")
			if err != nil || page.Total != 5 || page.Skip != tc.skip || visible != selection || !slices.Equal(got, tc.want) ||
				!strings.Contains(trace.Statement, "pg_catalog.jsonb_extract_path") ||
				!strings.Contains(trace.Statement, `candidate."__forge_sort_1"`) ||
				strings.Contains(outerSelect, `"__forge_sort_1"`) || strings.Contains(outerSelect, `candidate."detail"`) {
				t.Fatalf("Search returned %+v, %+v, %v, IDs %v, SQL %q", page, visible, err, got, trace.Statement)
			}
			if tc.sort.DetailEmptyText != 0 && !strings.Contains(trace.Statement, ` COLLATE pg_catalog."C"`) {
				t.Fatalf("string sort lost its binary collation: %q", trace.Statement)
			}
		})
	}

	for _, tc := range []struct {
		name      string
		sort      document_search_record.SortParams
		rewrite   bool
		wantHooks int
	}{
		{"direct protected sort", document_search_record.SortParams{DetailPrivateCount: 1}, false, 0},
		{"direct protected bool sort", document_search_record.SortParams{DetailPrivateActive: 1}, false, 0},
		{"direct protected string sort", document_search_record.SortParams{DetailPrivateText: 1}, false, 0},
		{"hook protected sort", document_search_record.SortParams{DetailCount: 1}, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, rewrite, trace.Statement = 0, tc.rewrite, ""
			page, visible, err := client.Search(ctx, actor, document_search_record.WhereClause{}, QueryOptions{
				Projection: &selection, Sort: tc.sort,
			})
			if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || before != tc.wantHooks ||
				page.Data != nil || page.Total != 0 || visible != (Projection{}) || trace.Statement != "" {
				t.Fatalf("protected sort returned %+v, %+v, %v, hooks %d, SQL %q", page, visible, err, before, trace.Statement)
			}
		})
	}
}
