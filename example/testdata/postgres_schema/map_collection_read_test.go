package map_collection_read_record_api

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
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/map_collection_read_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	model "example.com/forge-bootstrap-fixture/generated/map_collection_read_record"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestGeneratedDocumentMapScalarCollectionReads(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "map_collection_read", trace)[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const present = "000000000000000000000003"
	const malformed = "000000000000000000000004"
	const key = "key.$水'"
	const secret = "protected fixture content"
	table := store.Table(record.TableName)
	payload := `{
        "key.$水'":{"content":{"counts":{"signed":-27,"null":null},"labels":["same","same"],"values":{"name":"visible"}},
                   "privateValues":{"name":"protected fixture content"}},
        "empty":{"content":{"counts":{},"labels":[],"values":{}}},
        "null leaves":{"content":{"counts":null,"labels":null,"values":null}},
        "null entry":null
    }`
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,items) VALUES ($1,NULL),($2,'{}'),($3,$4::pg_catalog.jsonb)`,
		absent, empty, present, payload)
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Items, selection.ItemsFields.Content, selection.ItemsFields.PrivateValues = true, true, true
	selection.ItemsFields.ContentFields.Counts, selection.ItemsFields.ContentFields.Labels, selection.ItemsFields.ContentFields.Values = true, true, true
	wantVisible := selection
	wantVisible.ItemsFields.PrivateValues = false
	wantPresent := map[string]collection_search_detail.Model{
		key: {Content: collection_branch.Model{
			Counts: map[string]int{"signed": -27, "null": 0}, Labels: []string{"same", "same"}, Values: map[string]string{"name": "visible"},
		}},
		"empty":       {Content: collection_branch.Model{Counts: map[string]int{}, Labels: []string{}, Values: map[string]string{}}},
		"null leaves": {},
		"null entry":  {},
	}
	check := func(stage string, row Model, visible Projection) {
		t.Helper()
		var want map[string]collection_search_detail.Model
		switch row.Id {
		case empty:
			want = map[string]collection_search_detail.Model{}
		case present:
			want = wantPresent
		}
		if visible != wantVisible || !reflect.DeepEqual(row.Items, want) {
			t.Fatalf("%s received %+v, %+v", stage, row, visible)
		}
	}
	change := func(row Model) {
		if row.Id == present {
			content := row.Items[key].Content
			content.Counts["signed"] = 0
			content.Labels[0] = "changed"
			delete(content.Values, "name")
			delete(row.Items, "null entry")
		}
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
			for _, row := range found.Data {
				check("Search hook", row, visible)
				change(row)
			}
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

	page, visible, err := client.Search(ctx, actor, model.WhereClause{}, QueryOptions{Projection: &selection})
	if err != nil || len(page.Data) != 3 || page.Total != 3 || !slices.Equal(calls, []string{"search"}) {
		t.Fatalf("map collection Search returned %+v, %+v, %v, hooks %v", page, visible, err, calls)
	}
	for i, id := range []string{absent, empty, present} {
		if page.Data[i].Id != id {
			t.Fatalf("unexpected Search order: %+v", page.Data)
		}
		check("Search caller", page.Data[i], visible)
	}
	calls = nil
	row, visible, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: present}, selection)
	wantArgs := []any{1, int64(0), []string{"content", "counts"}, []string{"content", "labels"}, []string{"content", "values"}, present}
	if err != nil || row.Id != present || !slices.Equal(calls, []string{"search", "first ID", "second ID"}) ||
		!reflect.DeepEqual(trace.Arguments, wantArgs) || strings.Contains(trace.Statement, `candidate."items"`) {
		t.Fatalf("map collection lookup returned %+v, %+v, %v, hooks %v, SQL %q, args %v", row, visible, err, calls, trace.Statement, trace.Arguments)
	}
	check("ID caller", row, visible)

	label := "same"
	filter := model.WhereClause{Items: &collection_search_detail.WhereClause{Content: &collection_branch.WhereClause{LabelsEq: &label}}}
	calls, trace.Statement = nil, ""
	page, visible, err = client.Search(ctx, actor, filter, QueryOptions{Projection: &selection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest || !errors.Is(err, core.ErrUnsupported) ||
		page.Data != nil || page.Total != 0 || visible != (Projection{}) || len(calls) != 0 || trace.Statement != "" {
		t.Fatalf("unsupported map predicate reached hooks or SQL: %+v, %+v, %v, calls %v, SQL %q", page, visible, err, calls, trace.Statement)
	}

	_, err = store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,items) VALUES ($1,$2::pg_catalog.jsonb)`,
		malformed, `{"secret":{"content":{"counts":{"key":"protected fixture content"}}}}`)
	if err != nil {
		t.Fatal(err)
	}
	calls = nil
	page, visible, err = client.Search(ctx, actor, model.WhereClause{}, QueryOptions{Projection: &selection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || strings.Contains(err.Error(), secret) ||
		page.Data != nil || page.Total != 0 || visible != (Projection{}) || !slices.Equal(calls, []string{"search"}) {
		t.Fatalf("malformed map collection exposed partial data: %+v, %+v, %v, calls %v", page, visible, err, calls)
	}
}
