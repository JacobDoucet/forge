package map_record_api

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/map_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/map_record"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestGeneratedScalarMapSearchClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "scalar_map_client", trace)[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const populated = "000000000000000000000003"
	const exact = int64(9007199254740993)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,flags,large,ranks,sizes)
        VALUES ($1,'{}',NULL,NULL,NULL),
               ($2,'{}','{}','{}','{}'),
               ($3,'{"switch":false}','{"null":null,"exact":9007199254740993}','{"private":42}','{"size":7,"null":null}')`,
		absent, empty, populated)
	if err != nil {
		t.Fatal(err)
	}
	wantLarge := map[string]int64{"exact": exact, "null": 0}
	wantSizes := map[string]int{"size": 7, "null": 0}
	var calls []string
	client, err := newPostgresMutationClient(store, MutationHooks{},
		Hooks{
			OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where map_record.WhereClause, opts QueryOptions) (map_record.WhereClause, QueryOptions, error) {
				calls = append(calls, "before")
				return where, opts, nil
			},
			OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, fields Projection, err error) error {
				calls = append(calls, "after first")
				if err != nil || len(result.Data) == 0 || fields.Ranks {
					t.Fatalf("incorrect map hook projection: %+v, %+v, %v", result, fields, err)
				}
				last := &result.Data[len(result.Data)-1]
				if !maps.Equal(last.Large, wantLarge) || !maps.Equal(last.Sizes, wantSizes) || last.Ranks != nil {
					t.Fatalf("incorrect map values delivered to first hook: %+v", last)
				}
				delete(last.Large, "null")
				last.Large["exact"] = 8
				last.Sizes["size"] = 99
				return nil
			},
		}, Hooks{
			OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, _ Projection, _ error) error {
				calls = append(calls, "after second")
				last := &result.Data[len(result.Data)-1]
				if !maps.Equal(last.Large, wantLarge) || !maps.Equal(last.Sizes, wantSizes) {
					t.Fatalf("after hooks shared mutable maps: %+v", last)
				}
				return nil
			},
		})
	if err != nil {
		t.Fatal(err)
	}

	result, visible, err := client.Search(ctx, actor, map_record.WhereClause{}, QueryOptions{})
	if err != nil || result.Total != 3 || len(result.Data) != 3 || visible.Ranks || !visible.Flags || !visible.Large || !visible.Sizes ||
		strings.Contains(trace.Statement, `"ranks"`) || !slices.Equal(calls, []string{"before", "after first", "after second"}) {
		t.Fatalf("map Search returned %+v, %+v, %v, hooks %v, SQL %q", result, visible, err, calls, trace.Statement)
	}
	if result.Data[0].Id != absent || result.Data[0].Large != nil || result.Data[0].Sizes != nil ||
		result.Data[1].Id != empty || result.Data[1].Large == nil || len(result.Data[1].Large) != 0 || result.Data[1].Sizes == nil || len(result.Data[1].Sizes) != 0 ||
		result.Data[2].Id != populated || !maps.Equal(result.Data[2].Large, wantLarge) || !maps.Equal(result.Data[2].Sizes, wantSizes) ||
		!maps.Equal(result.Data[2].Flags, map[string]bool{"switch": false}) {
		t.Fatalf("Search lost map shape or shared maps with a hook: %+v", result.Data)
	}

	calls = nil
	projection := NewProjection(false)
	projection.Large, projection.Ranks, projection.Sizes = true, true, true
	id := populated
	filter := map_record.WhereClause{IdEq: &id}
	result, visible, err = client.Search(ctx, actor, filter, QueryOptions{Projection: &projection, Skip: -2})
	if err != nil || result.Total != 1 || result.Skip != -2 || len(result.Data) != 1 || !visible.Large || !visible.Sizes || visible.Ranks || visible.Flags ||
		result.Data[0].Flags != nil || !maps.Equal(result.Data[0].Large, wantLarge) || !maps.Equal(result.Data[0].Sizes, wantSizes) ||
		!slices.Equal(calls, []string{"before", "after first", "after second"}) {
		t.Fatalf("explicit map Search returned %+v, %+v, %v, hooks %v", result, visible, err, calls)
	}
}
