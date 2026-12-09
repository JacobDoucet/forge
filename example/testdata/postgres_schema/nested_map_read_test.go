package nested_map_read_record_api

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/document"
	"example.com/forge-bootstrap-fixture/generated/document_link"
	"example.com/forge-bootstrap-fixture/generated/envelope"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_map_read_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	model "example.com/forge-bootstrap-fixture/generated/nested_map_read_record"
)

func TestGeneratedNestedDocumentMapReads(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "nested_map_read", trace)[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const present = "000000000000000000000003"
	const malformed = "000000000000000000000004"
	const key = "key.$水'"
	const exact = int64(9007199254740993)
	const secret = "protected fixture content"
	table := store.Table(record.TableName)
	payload := `{"missing parent":{},"null parent":{"attached":null},"null entry":null,
        "key.$水'":{"attached":{"document":{"count":9007199254740993,"nullableText":"selected","privateText":"protected fixture content"}},
                   "omitted":{"count":11}},
        "other":{"attached":{"document":{"count":-2,"nullableText":null}}}}`
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,items) VALUES ($1,NULL),($2,'{}'),($3,$4::pg_catalog.jsonb)`,
		absent, empty, present, payload)
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Items, selection.ItemsFields.Attached, selection.ItemsFields.Omitted = true, true, true
	selection.ItemsFields.AttachedFields.Document = true
	fields := &selection.ItemsFields.AttachedFields.DocumentFields
	fields.Count, fields.NullableText, fields.PrivateText = true, true, true
	selection.ItemsFields.OmittedFields.Count = true
	wantVisible := NewProjection(false)
	wantVisible.Items, wantVisible.ItemsFields.Attached, wantVisible.ItemsFields.AttachedFields.Document = true, true, true
	wantVisible.ItemsFields.AttachedFields.DocumentFields.Count, wantVisible.ItemsFields.AttachedFields.DocumentFields.NullableText = true, true

	wantItems := map[string]envelope.Model{
		"missing parent": {}, "null parent": {}, "null entry": {},
		key:     {Attached: document_link.Model{Document: document.Model{Count: exact, NullableText: "selected"}}},
		"other": {Attached: document_link.Model{Document: document.Model{Count: -2}}},
	}
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}

	page, visible, err := client.Search(ctx, actor, model.WhereClause{}, QueryOptions{Projection: &selection})
	wantPaths := []any{defaultPostgresSearchPageSize, int64(0), []string{"attached", "document", "count"}, []string{"attached", "document", "nullableText"}}
	if err != nil || page.Total != 3 || len(page.Data) != 3 || visible != wantVisible ||
		!reflect.DeepEqual(trace.Arguments, wantPaths) || strings.Contains(trace.Statement, `candidate."items"`) ||
		page.Data[0].Id != absent || page.Data[0].Items != nil ||
		page.Data[1].Id != empty || page.Data[1].Items == nil || len(page.Data[1].Items) != 0 ||
		page.Data[2].Id != present || !reflect.DeepEqual(page.Data[2].Items, wantItems) {
		t.Fatalf("nested map Search returned %+v, %+v, %v, SQL %q, args %v", page, visible, err, trace.Statement, trace.Arguments)
	}
	row, visible, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: present}, selection)
	if err != nil || row.Id != present || visible != wantVisible || !reflect.DeepEqual(row.Items, wantItems) {
		t.Fatalf("nested map ID lookup returned %+v, %+v, %v", row, visible, err)
	}

	stored, _, _, err := record.ReadSearchPage(ctx, store, actor, nil, []string{"items.attached.document.count"}, nil, postgres_read.PageBounds{Limit: 3})
	if err != nil || len(stored) != 3 || len(stored[2].Items) != len(wantItems) {
		t.Fatalf("typed storage projection returned %+v, %v", stored, err)
	}
	entries := stored[2].Items
	nullEntry, hasNullEntry := entries["null entry"]
	missingParent, nullParent := entries["missing parent"], entries["null parent"]
	if nullEntry != nil || !hasNullEntry || missingParent == nil || nullParent == nil {
		t.Fatalf("map keys or null entry changed: %+v", entries)
	}
	first, firstPresent := missingParent.Attached.Value()
	second, secondPresent := nullParent.Attached.Value()
	if first != nil || firstPresent || second != nil || !secondPresent {
		t.Fatalf("missing and null entry or ancestor states changed: %+v", entries)
	}

	count := exact
	filter := model.WhereClause{Items: &envelope.WhereClause{
		Attached: &document_link.WhereClause{Document: &document.WhereClause{CountEq: &count}},
	}}
	trace.Statement = ""
	page, visible, err = client.Search(ctx, actor, filter, QueryOptions{Projection: &selection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest || !errors.Is(err, core.ErrUnsupported) ||
		page.Data != nil || page.Total != 0 || visible != (Projection{}) || trace.Statement != "" {
		t.Fatalf("unsupported nested map predicate reached SQL: %+v, %+v, %v, SQL %q", page, visible, err, trace.Statement)
	}

	_, err = store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,items) VALUES ($1,$2::pg_catalog.jsonb)`,
		malformed, `{"protected fixture content":{"attached":{}}}`)
	if err != nil {
		t.Fatal(err)
	}
	page, visible, err = client.Search(ctx, actor, model.WhereClause{}, QueryOptions{Projection: &selection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || strings.Contains(err.Error(), secret) ||
		page.Data != nil || page.Total != 0 || visible != (Projection{}) {
		t.Fatalf("malformed required nested parent exposed partial data: %+v, %+v, %v", page, visible, err)
	}
}
