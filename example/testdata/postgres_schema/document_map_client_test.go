package document_map_record_api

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
	model "example.com/forge-bootstrap-fixture/generated/document_map_record"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/document_map_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestGeneratedDocumentMapReads(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "document_map_client", trace)[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const present = "000000000000000000000003"
	const malformed = "000000000000000000000004"
	const key = "key.$水'"
	const protected = "protected fixture content"
	const exact = int64(9007199254740993)
	table := store.Table(record.TableName)
	payload := `{"key.$水'":{"count":9007199254740993,"size":-7,"nullableText":"visible","privateText":"protected fixture content","signedRank":"unselected malformed"},
        "omitted":{"count":-1},"null entry":null}`
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+`
        (id,entries,"privateEntries") VALUES ($1,NULL,NULL),($2,'{}','{}'),
        ($3,$4::pg_catalog.jsonb,'{"hidden":{"count":7}}')`, absent, empty, present, payload)
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Entries, selection.PrivateEntries = true, true
	selection.EntriesFields.Count, selection.EntriesFields.Size, selection.EntriesFields.NullableText, selection.EntriesFields.PrivateText = true, true, true, true
	selection.PrivateEntriesFields.Count = true
	wantVisible := NewProjection(false)
	wantVisible.Entries = true
	wantVisible.EntriesFields.Count, wantVisible.EntriesFields.Size, wantVisible.EntriesFields.NullableText = true, true, true
	wantPresent := map[string]document.Model{
		key: {Count: exact, Size: -7, NullableText: "visible"}, "omitted": {Count: -1}, "null entry": {},
	}
	check := func(stage string, row Model, visible Projection) {
		t.Helper()
		var want map[string]document.Model
		switch row.Id {
		case empty:
			want = map[string]document.Model{}
		case present:
			want = wantPresent
		}
		if visible != wantVisible || row.PrivateEntries != nil || !reflect.DeepEqual(row.Entries, want) {
			t.Fatalf("%s received %+v, %+v", stage, row, visible)
		}
	}

	var calls []string
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, err error) error {
			calls = append(calls, "search")
			if err != nil {
				if result.Data != nil || visible != (Projection{}) || strings.Contains(err.Error(), protected) {
					t.Fatalf("Search failure exposed data: %+v, %+v, %v", result, visible, err)
				}
				return nil
			}
			for _, row := range result.Data {
				check("Search hook", row, visible)
				if row.Id == present {
					delete(row.Entries, key)
				}
			}
			return nil
		},
		OnSelectById: func(_ context.Context, _ permissions.Actor, row Model, visible Projection, _ error) error {
			calls = append(calls, "first ID")
			check("first ID hook", row, visible)
			if row.Id == present {
				row.Entries[key] = document.Model{Count: -15}
			}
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
	if err != nil || page.Total != 3 || len(page.Data) != 3 || !slices.Equal(calls, []string{"search"}) {
		t.Fatalf("Search returned %+v, %+v, %v, calls %v", page, visible, err, calls)
	}
	for i, id := range []string{absent, empty, present} {
		if page.Data[i].Id != id {
			t.Fatalf("unexpected Search order: %+v", page.Data)
		}
		check("Search caller", page.Data[i], visible)
		calls = nil
		row, visible, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: id}, selection)
		wantArgs := []any{1, int64(0), []string{"count"}, []string{"nullableText"}, []string{"size"}, id}
		if err != nil || row.Id != id || !slices.Equal(calls, []string{"search", "first ID", "second ID"}) ||
			!reflect.DeepEqual(trace.Arguments, wantArgs) || strings.Contains(trace.Statement, `candidate."entries"`) ||
			strings.Contains(trace.Statement, `"privateEntries"`) {
			t.Fatalf("lookup %s returned %+v, %+v, %v, calls %v, SQL %q, args %v", id, row, visible, err, calls, trace.Statement, trace.Arguments)
		}
		check("ID caller", row, visible)
	}

	calls, trace.Statement = nil, ""
	unsupportedCount := exact
	filter := model.WhereClause{Entries: &document.WhereClause{CountEq: &unsupportedCount}}
	page, visible, err = client.Search(ctx, actor, filter, QueryOptions{Projection: &selection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest || !errors.Is(err, core.ErrUnsupported) ||
		page.Data != nil || page.Total != 0 || visible != (Projection{}) || len(calls) != 0 || trace.Statement != "" {
		t.Fatalf("unsupported map predicate reached hooks or SQL: %+v, %+v, %v, calls %v, SQL %q", page, visible, err, calls, trace.Statement)
	}

	_, err = store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,entries) VALUES ($1,$2::pg_catalog.jsonb)`,
		malformed, `{"protected fixture content":{"count":"protected fixture content"}}`)
	if err != nil {
		t.Fatal(err)
	}
	calls = nil
	page, visible, err = client.Search(ctx, actor, model.WhereClause{}, QueryOptions{Projection: &selection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || strings.Contains(err.Error(), protected) ||
		page.Data != nil || page.Total != 0 || visible != (Projection{}) || !slices.Equal(calls, []string{"search"}) {
		t.Fatalf("malformed map returned %+v, %+v, %v, calls %v", page, visible, err, calls)
	}
}
