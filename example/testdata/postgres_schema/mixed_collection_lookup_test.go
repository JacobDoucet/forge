package mixed_collection_record_api

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/mixed_collection_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	model "example.com/forge-bootstrap-fixture/generated/mixed_collection_record"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestGeneratedMixedScalarCollectionSelectById(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "mixed_collection_lookup", trace)[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const id = "000000000000000000000001"
	const exact = int64(9007199254740993)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,texts,large,ranks)
        VALUES ($1,'{"same","same",""}','{"exact":9007199254740993,"null":null}','{"private":7}')`, id)
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Texts, selection.Large, selection.Ranks = true, true, true
	wantVisible := NewProjection(false)
	wantVisible.Texts, wantVisible.Large = true, true
	wantTexts := []string{"same", "same", ""}
	wantLarge := map[string]int64{"exact": exact, "null": 0}
	assertResult := func(stage string, result Model, visible Projection, err error) {
		t.Helper()
		if err != nil || result.Id != id || visible != wantVisible || result.Ranks != nil ||
			!slices.Equal(result.Texts, wantTexts) || !maps.Equal(result.Large, wantLarge) {
			t.Fatalf("%s got %+v, %+v, %v", stage, result, visible, err)
		}
	}

	var calls []string
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, err error) error {
			calls = append(calls, "search")
			if err != nil || len(result.Data) != 1 || result.Total != 1 {
				t.Fatalf("Search hook got %+v, %v", result, err)
			}
			row := result.Data[0]
			assertResult("Search hook", row, visible, nil)
			row.Texts[0], row.Large["exact"] = "search hook", -1
			return nil
		},
		OnSelectById: func(_ context.Context, _ permissions.Actor, result Model, visible Projection, err error) error {
			calls = append(calls, "first lookup")
			assertResult("first ID hook", result, visible, err)
			result.Texts[0] = "first ID hook"
			delete(result.Large, "null")
			return nil
		},
	}, Hooks{
		OnSelectById: func(_ context.Context, _ permissions.Actor, result Model, visible Projection, err error) error {
			calls = append(calls, "second lookup")
			assertResult("second ID hook", result, visible, err)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, visible, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: id}, selection)
	assertResult("ID caller", result, visible, err)
	if !slices.Equal(calls, []string{"search", "first lookup", "second lookup"}) ||
		strings.Contains(trace.Statement, `"ranks"`) || !slices.Contains(trace.Arguments, any(id)) {
		t.Fatalf("ID lookup hooks %v, SQL %q, args %v", calls, trace.Statement, trace.Arguments)
	}

	calls = nil
	page, visible, err := client.Search(ctx, actor, model.WhereClause{}, QueryOptions{Projection: &selection})
	if err != nil || len(page.Data) != 1 || page.Total != 1 || !slices.Equal(calls, []string{"search"}) {
		t.Fatalf("Search returned %+v, %v, hooks %v", page, err, calls)
	}
	assertResult("Search caller", page.Data[0], visible, nil)
}
