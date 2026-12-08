package document_list_search_record_api

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/document"
	"example.com/forge-bootstrap-fixture/generated/document_list_search_record"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/document_list_search_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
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
