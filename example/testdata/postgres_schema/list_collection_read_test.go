package list_collection_read_record_api

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/collection_branch"
	"example.com/forge-bootstrap-fixture/generated/collection_search_detail"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/list_collection_read_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	model "example.com/forge-bootstrap-fixture/generated/list_collection_read_record"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestGeneratedDocumentListScalarCollectionReads(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "list_collection_read", trace)[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const id = "000000000000000000000001"
	const malformed = "000000000000000000000002"
	const secret = "protected fixture content"
	table := store.Table(record.TableName)
	payload := `[
        {"content":{"counts":{"signed":-27,"null":null},"labels":["same","same"],"values":{"name":"visible"}},
         "privateValues":{"name":"protected fixture content"}},
        {"content":{"counts":{},"labels":[],"values":{}}},
        {"content":{"counts":null,"labels":null,"values":null}}
    ]`
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,items) VALUES ($1,$2::pg_catalog.jsonb)`, id, payload)
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Items, selection.ItemsFields.Content, selection.ItemsFields.PrivateValues = true, true, true
	selection.ItemsFields.ContentFields.Counts, selection.ItemsFields.ContentFields.Labels, selection.ItemsFields.ContentFields.Values = true, true, true
	wantVisible := selection
	wantVisible.ItemsFields.PrivateValues = false
	wantItems := []collection_search_detail.Model{
		{Content: collection_branch.Model{
			Counts: map[string]int{"signed": -27, "null": 0}, Labels: []string{"same", "same"}, Values: map[string]string{"name": "visible"},
		}},
		{Content: collection_branch.Model{Counts: map[string]int{}, Labels: []string{}, Values: map[string]string{}}},
		{},
	}
	check := func(stage string, row Model, visible Projection) {
		t.Helper()
		if row.Id != id || visible != wantVisible || !reflect.DeepEqual(row.Items, wantItems) {
			t.Fatalf("%s received %+v, %+v", stage, row, visible)
		}
	}
	change := func(row Model) {
		content := row.Items[0].Content
		content.Counts["signed"] = 0
		content.Labels[0] = "changed"
		delete(content.Values, "name")
	}
	var calls []string
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, found QueryResult, visible Projection, err error) error {
			calls = append(calls, "search")
			if err != nil {
				if found.Data != nil || found.Total != 0 || visible != (Projection{}) || strings.Contains(err.Error(), secret) {
					t.Fatalf("failed Search exposed data: %+v, %+v, %v", found, visible, err)
				}
				return nil
			}
			if len(found.Data) != 1 || found.Total != 1 {
				t.Fatalf("Search hook received %+v", found)
			}
			check("Search hook", found.Data[0], visible)
			change(found.Data[0])
			return nil
		},
		OnSelectById: func(_ context.Context, _ permissions.Actor, row Model, visible Projection, _ error) error {
			calls = append(calls, "first ID")
			check("first ID hook", row, visible)
			change(row)
			return nil
		},
	}, Hooks{
		OnSelectById: func(_ context.Context, _ permissions.Actor, row Model, visible Projection, _ error) error {
			calls = append(calls, "second ID")
			check("second ID hook", row, visible)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	row, visible, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: id}, selection)
	wantArgs := []any{1, int64(0), []string{"content", "counts"}, []string{"content", "labels"}, []string{"content", "values"}, id}
	if err != nil || !slices.Equal(calls, []string{"search", "first ID", "second ID"}) ||
		!reflect.DeepEqual(trace.Arguments, wantArgs) || strings.Contains(trace.Statement, `candidate."items"`) {
		t.Fatalf("projected lookup returned %+v, %+v, %v, hooks %v, SQL %q, args %v", row, visible, err, calls, trace.Statement, trace.Arguments)
	}
	check("ID caller", row, visible)

	label := "same"
	filter := model.WhereClause{Items: &collection_search_detail.WhereClause{
		Content: &collection_branch.WhereClause{LabelsEq: &label},
	}}
	calls, trace.Statement = nil, ""
	result, visible, err := client.Search(ctx, actor, filter, QueryOptions{Projection: &selection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest || !errors.Is(err, core.ErrUnsupported) ||
		result.Data != nil || result.Total != 0 || visible != (Projection{}) || len(calls) != 0 || trace.Statement != "" {
		t.Fatalf("unsupported collection predicate reached hooks or SQL: %+v, %+v, %v, calls %v, SQL %q", result, visible, err, calls, trace.Statement)
	}

	_, err = store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,items) VALUES ($1,$2::pg_catalog.jsonb)`,
		malformed, `[{"content":{"counts":{"key":"protected fixture content"}}}]`)
	if err != nil {
		t.Fatal(err)
	}
	calls = nil
	result, visible, err = client.Search(ctx, actor, model.WhereClause{}, QueryOptions{Projection: &selection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || strings.Contains(err.Error(), secret) ||
		result.Data != nil || result.Total != 0 || visible != (Projection{}) || !slices.Equal(calls, []string{"search"}) {
		t.Fatalf("malformed collection exposed partial data: %+v, %+v, %v, calls %v", result, visible, err, calls)
	}
}
