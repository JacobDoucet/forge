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
