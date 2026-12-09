package collection_search_record_api

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/collection_branch"
	"example.com/forge-bootstrap-fixture/generated/collection_search_detail"
	"example.com/forge-bootstrap-fixture/generated/collection_search_record"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/collection_search_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestGeneratedEmbeddedCollectionSearchClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "embedded_collection_search", trace)[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const nullParent = "000000000000000000000002"
	const nullValues = "000000000000000000000003"
	const empty = "000000000000000000000004"
	const present = "000000000000000000000005"
	const key = "key.$水'"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,label,detail) VALUES ($1,'absent',NULL), ($2,'null parent','{"content":null}'),
        ($3,'null values','{"content":{"counts":null,"labels":null,"numbers":null,"values":null}}'),
        ($4,'empty','{"content":{"counts":{},"labels":[],"numbers":[],"values":{}}}'),
        ($5,'visible',pg_catalog.jsonb_build_object(
            'content',pg_catalog.jsonb_build_object('counts','{"signed":-27,"null":null}'::pg_catalog.jsonb,
                'labels','["same","same","last"]'::pg_catalog.jsonb,'numbers','[1,-2,3]'::pg_catalog.jsonb,
                'values',pg_catalog.jsonb_build_object($6::pg_catalog.text,'text','null',NULL::pg_catalog.text)),
            'privateValues','{"hidden":"private"}'::pg_catalog.jsonb))`,
		absent, nullParent, nullValues, empty, present, key)
	if err != nil {
		t.Fatal(err)
	}
	wantContent := collection_branch.Model{
		Counts: map[string]int{"signed": -27, "null": 0}, Labels: []string{"same", "same", "last"},
		Numbers: []int{1, -2, 3}, Values: map[string]string{key: "text", "null": ""},
	}
	var calls []string
	verifyHook := func(result QueryResult, visible Projection, err error) bool {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if !visible.DetailFields.Content {
			return false
		}
		if len(result.Data) != 5 || visible.DetailFields.PrivateValues ||
			result.Data[4].Detail.PrivateValues != nil || !reflect.DeepEqual(result.Data[4].Detail.Content, wantContent) {
			t.Fatalf("unexpected hook projection: %+v, %+v", result, visible)
		}
		return true
	}
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, err error) error {
			calls = append(calls, "first")
			if verifyHook(result, visible, err) {
				content := &result.Data[4].Detail.Content
				content.Counts["signed"] = 100
				content.Labels[0] = "changed"
				content.Numbers[0] = 90
				delete(content.Values, key)
			}
			return nil
		},
	}, Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, err error) error {
			calls = append(calls, "second")
			verifyHook(result, visible, err)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Id, selection.Detail = true, true
	selection.DetailFields.Content, selection.DetailFields.PrivateValues = true, true
	selection.DetailFields.ContentFields = collection_branch.NewProjection(true)
	wantVisible := selection
	wantVisible.DetailFields.PrivateValues = false
	result, visible, err := client.Search(ctx, actor, collection_search_record.WhereClause{}, QueryOptions{Projection: &selection})
	args := []any{defaultPostgresSearchPageSize, int64(0), []string{"content", "counts"}, []string{"content", "labels"},
		[]string{"content", "numbers"}, []string{"content", "values"}}
	if err != nil || result.Total != 5 || len(result.Data) != 5 || visible != wantVisible ||
		!slices.Equal(calls, []string{"first", "second"}) || !reflect.DeepEqual(trace.Arguments, args) ||
		strings.Contains(trace.Statement, `candidate."detail"`) {
		t.Fatalf("explicit embedded collection Search returned %+v, %+v, %v, hooks %v, SQL %q, args %v", result, visible, err, calls, trace.Statement, trace.Arguments)
	}
	for i, id := range []string{absent, nullParent, nullValues} {
		if row := result.Data[i]; row.Id != id || !reflect.DeepEqual(row.Detail.Content, collection_branch.Model{}) {
			t.Fatalf("row %s changed missing or null collection shape: %+v", id, row)
		}
	}
	if row := result.Data[3]; row.Id != empty || row.Detail.Content.Counts == nil || row.Detail.Content.Labels == nil ||
		row.Detail.Content.Numbers == nil || row.Detail.Content.Values == nil ||
		len(row.Detail.Content.Counts)+len(row.Detail.Content.Labels)+len(row.Detail.Content.Numbers)+len(row.Detail.Content.Values) != 0 {
		t.Fatalf("explicit empty collections changed: %+v", row)
	}
	if row := result.Data[4]; row.Id != present || row.Label != "" || row.Detail.PrivateValues != nil ||
		!reflect.DeepEqual(row.Detail.Content, wantContent) {
		t.Fatalf("callback mutation or unselected value reached the caller: %+v", row)
	}

	result, visible, err = client.Search(ctx, actor, collection_search_record.WhereClause{}, QueryOptions{})
	if err != nil || len(result.Data) != 5 || !visible.DetailFields.ContentFields.Counts || !visible.DetailFields.ContentFields.Numbers ||
		visible.DetailFields.PrivateValues || result.Data[4].Label != "visible" || !maps.Equal(result.Data[4].Detail.Content.Values, wantContent.Values) {
		t.Fatalf("default embedded collection Search returned %+v, %+v, %v", result, visible, err)
	}

	selection.DetailFields.Content = false
	result, visible, err = client.Search(ctx, actor, collection_search_record.WhereClause{}, QueryOptions{Projection: &selection})
	if err != nil || len(result.Data) != 5 || visible.Detail || !reflect.DeepEqual(result.Data[4].Detail.Content, collection_branch.Model{}) ||
		strings.Contains(trace.Statement, `"detail"`) {
		t.Fatalf("disabled collection ancestor reached SQL or results: %+v, %+v, %v, SQL %q", result, visible, err, trace.Statement)
	}
}

func TestGeneratedEmbeddedMapPresenceSearchClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "embedded_map_presence_search")[record.StoreName]
	const missing = "000000000000000000000001"
	const explicitNull = "000000000000000000000002"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,label,detail) VALUES ($1,'missing','{"content":{}}'), ($2,'present','{"content":{"values":null}}')`,
		missing, explicitNull)
	if err != nil {
		t.Fatal(err)
	}
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	actor := &postgres_search_fixture.Worker{}
	selection := NewProjection(false)
	selection.Id = true
	for _, tc := range []struct {
		present bool
		want    string
	}{{true, explicitNull}, {false, missing}} {
		where := collection_search_record.WhereClause{Detail: &collection_search_detail.WhereClause{
			Content: &collection_branch.WhereClause{ValuesExists: &tc.present},
		}}
		result, visible, err := client.Search(ctx, actor, where, QueryOptions{Projection: &selection})
		if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Id != tc.want || visible != selection {
			t.Fatalf("map presence %v returned %+v, %+v, %v", tc.present, result, visible, err)
		}
	}
}

func TestGeneratedEmbeddedCollectionSelectById(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "embedded_collection_lookup", trace)[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const present = "000000000000000000000003"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,label,detail) VALUES ($1,'absent',NULL),
        ($2,'empty','{"content":{"labels":[],"values":{}}}'),
        ($3,'present','{"content":{"labels":["same","same"],"values":{"name":"ready","null":null}},"privateValues":{"name":"protected"}}')`,
		absent, empty, present)
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Detail = true
	selection.DetailFields.Content, selection.DetailFields.PrivateValues = true, true
	selection.DetailFields.ContentFields.Labels, selection.DetailFields.ContentFields.Values = true, true
	wantVisible := selection
	wantVisible.DetailFields.PrivateValues = false
	emptyContent := collection_branch.Model{Labels: []string{}, Values: map[string]string{}}
	presentContent := collection_branch.Model{Labels: []string{"same", "same"}, Values: map[string]string{"name": "ready", "null": ""}}
	checkProjection := func(stage string, row Model, visible Projection) {
		t.Helper()
		var want collection_branch.Model
		switch row.Id {
		case empty:
			want = emptyContent
		case present:
			want = presentContent
		}
		if visible != wantVisible || row.Label != "" || row.Detail.PrivateValues != nil || !reflect.DeepEqual(row.Detail.Content, want) {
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
				row.Detail.Content.Labels[0], row.Detail.Content.Values["name"] = "changed in Search", "changed in Search"
			}
			return nil
		},
		OnSelectById: func(_ context.Context, _ permissions.Actor, row Model, visible Projection, _ error) error {
			hooks = append(hooks, "first ID")
			checkProjection("first ID hook", row, visible)
			if row.Id == present {
				row.Detail.Content.Labels[0] = "changed during lookup"
				delete(row.Detail.Content.Values, "null")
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
		row, visible, err := client.SelectById(ctx, actor, collection_search_record.SelectByIdQuery{Id: id}, selection)
		wantArgs := []any{1, int64(0), []string{"content", "labels"}, []string{"content", "values"}, id}
		if err != nil || row.Id != id || !slices.Equal(hooks, []string{"search", "first ID", "second ID"}) ||
			!reflect.DeepEqual(trace.Arguments, wantArgs) || strings.Contains(trace.Statement, `candidate."detail"`) {
			t.Fatalf("lookup %s returned %+v, %+v, %v, hooks %v, SQL %q, args %v", id, row, visible, err, hooks, trace.Statement, trace.Arguments)
		}
		checkProjection("caller", row, visible)
	}
}
