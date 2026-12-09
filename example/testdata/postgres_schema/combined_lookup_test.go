package combined_read_record_api

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/collection_branch"
	model "example.com/forge-bootstrap-fixture/generated/combined_read_record"
	"example.com/forge-bootstrap-fixture/generated/document"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/combined_read_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestGeneratedCombinedProjectionSelectById(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "combined_lookup", trace)[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const id = "000000000000000000000001"
	const exact = int64(9007199254740993)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,tags,scores,detail,profiles)
        VALUES ($1,'{"same","same"}','{"exact":9007199254740993}',
               '{"content":{"labels":["nested"],"values":{"label":"value"}},"privateValues":{"label":"hidden"}}',
               '[{"count":9007199254740993,"privateText":"hidden"},{"count":-2}]')`, id)
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Tags, selection.Scores, selection.Detail, selection.Profiles = true, true, true, true
	selection.DetailFields.Content, selection.DetailFields.PrivateValues = true, true
	selection.DetailFields.ContentFields.Labels, selection.DetailFields.ContentFields.Values = true, true
	selection.ProfilesFields.Count, selection.ProfilesFields.PrivateText = true, true
	wantVisible := selection
	wantVisible.DetailFields.PrivateValues = false
	wantVisible.ProfilesFields.PrivateText = false
	wantTags := []string{"same", "same"}
	wantScores := map[string]int64{"exact": exact}
	wantContent := collection_branch.Model{Labels: []string{"nested"}, Values: map[string]string{"label": "value"}}
	wantProfiles := []document.Model{{Count: exact}, {Count: -2}}
	check := func(stage string, row Model, visible Projection, err error) {
		t.Helper()
		if err != nil || row.Id != id || visible != wantVisible || row.Detail.PrivateValues != nil ||
			!slices.Equal(row.Tags, wantTags) || !maps.Equal(row.Scores, wantScores) ||
			!reflect.DeepEqual(row.Detail.Content, wantContent) || !reflect.DeepEqual(row.Profiles, wantProfiles) {
			t.Fatalf("%s received %+v, %+v, %v", stage, row, visible, err)
		}
	}
	change := func(row Model) {
		row.Tags[0] = "different"
		delete(row.Scores, "exact")
		row.Detail.Content.Labels[0] = "different"
		delete(row.Detail.Content.Values, "label")
		row.Profiles[0].Count = -1
	}
	var calls []string
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, err error) error {
			calls = append(calls, "search")
			if err != nil || result.Total != 1 || len(result.Data) != 1 {
				t.Fatalf("Search hook received %+v, %v", result, err)
			}
			check("Search hook", result.Data[0], visible, nil)
			change(result.Data[0])
			return nil
		},
		OnSelectById: func(_ context.Context, _ permissions.Actor, row Model, visible Projection, err error) error {
			calls = append(calls, "first ID")
			check("first ID hook", row, visible, err)
			change(row)
			return nil
		},
	}, Hooks{
		OnSelectById: func(_ context.Context, _ permissions.Actor, row Model, visible Projection, err error) error {
			calls = append(calls, "second ID")
			check("second ID hook", row, visible, err)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	row, visible, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: id}, selection)
	check("caller", row, visible, err)
	wantArgs := []any{1, int64(0), []string{"content", "labels"}, []string{"content", "values"}, []string{"count"}, id}
	if !slices.Equal(calls, []string{"search", "first ID", "second ID"}) ||
		!reflect.DeepEqual(trace.Arguments, wantArgs) || strings.Contains(trace.Statement, `candidate."detail"`) ||
		strings.Contains(trace.Statement, `candidate."profiles"`) {
		t.Fatalf("combined lookup hooks %v, SQL %q, args %v", calls, trace.Statement, trace.Arguments)
	}
}
