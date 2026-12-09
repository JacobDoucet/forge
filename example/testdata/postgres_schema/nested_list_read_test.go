package nested_list_read_record_api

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
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_list_read_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	model "example.com/forge-bootstrap-fixture/generated/nested_list_read_record"
)

func TestGeneratedNestedDocumentListReads(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "nested_list_read", trace)[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const present = "000000000000000000000001"
	const absent = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const malformed = "000000000000000000000004"
	const exact = int64(9007199254740993)
	const secret = "protected fixture content"
	table := store.Table(record.TableName)
	payload := `[{},{"attached":null},
        {"attached":{"document":{"count":9007199254740993,"nullableText":"selected","privateText":"protected fixture content"}},
         "omitted":{"count":11}},
        {"attached":{"document":{"count":-2,"nullableText":null}}},
        {"attached":{"document":{"count":9007199254740993,"nullableText":"selected"}}}]`
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,items) VALUES ($1,$4::pg_catalog.jsonb),($2,NULL),($3,'[]')`,
		present, absent, empty, payload)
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

	item := envelope.Model{Attached: document_link.Model{Document: document.Model{Count: exact, NullableText: "selected"}}}
	wantItems := []envelope.Model{{}, {}, item, {Attached: document_link.Model{Document: document.Model{Count: -2}}}, item}
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}

	page, visible, err := client.Search(ctx, actor, model.WhereClause{}, QueryOptions{Projection: &selection})
	wantPaths := []any{defaultPostgresSearchPageSize, int64(0), []string{"attached", "document", "count"}, []string{"attached", "document", "nullableText"}}
	if err != nil || page.Total != 3 || len(page.Data) != 3 || visible != wantVisible ||
		!reflect.DeepEqual(trace.Arguments, wantPaths) || strings.Contains(trace.Statement, `candidate."items"`) ||
		page.Data[0].Id != present || !reflect.DeepEqual(page.Data[0].Items, wantItems) ||
		page.Data[1].Id != absent || page.Data[1].Items != nil ||
		page.Data[2].Id != empty || page.Data[2].Items == nil || len(page.Data[2].Items) != 0 {
		t.Fatalf("nested list Search returned %+v, %+v, %v, SQL %q, args %v", page, visible, err, trace.Statement, trace.Arguments)
	}
	row, visible, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: present}, selection)
	if err != nil || row.Id != present || visible != wantVisible || !reflect.DeepEqual(row.Items, wantItems) {
		t.Fatalf("nested list ID lookup returned %+v, %+v, %v", row, visible, err)
	}

	stored, _, _, err := record.ReadSearchPage(ctx, store, actor, nil, []string{"items.attached.document.count"}, nil, postgres_read.PageBounds{Limit: 1})
	if err != nil || len(stored) != 1 || len(stored[0].Items) != len(wantItems) {
		t.Fatalf("typed storage projection returned %+v, %v", stored, err)
	}
	first, firstPresent := stored[0].Items[0].Attached.Value()
	second, secondPresent := stored[0].Items[1].Attached.Value()
	if first != nil || firstPresent || second != nil || !secondPresent {
		t.Fatalf("missing and null parent states changed: %+v, %+v", stored[0].Items[0], stored[0].Items[1])
	}

	count := exact
	filter := model.WhereClause{Items: &envelope.WhereClause{
		Attached: &document_link.WhereClause{Document: &document.WhereClause{CountEq: &count}},
	}}
	trace.Statement = ""
	page, visible, err = client.Search(ctx, actor, filter, QueryOptions{Projection: &selection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest || !errors.Is(err, core.ErrUnsupported) ||
		page.Data != nil || page.Total != 0 || visible != (Projection{}) || trace.Statement != "" {
		t.Fatalf("unsupported nested predicate reached SQL: %+v, %+v, %v, SQL %q", page, visible, err, trace.Statement)
	}

	_, err = store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,items) VALUES ($1,$2::pg_catalog.jsonb)`,
		malformed, `[{"attached":{},"privateLabel":"protected fixture content"}]`)
	if err != nil {
		t.Fatal(err)
	}
	page, visible, err = client.Search(ctx, actor, model.WhereClause{}, QueryOptions{Projection: &selection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || strings.Contains(err.Error(), secret) ||
		page.Data != nil || page.Total != 0 || visible != (Projection{}) {
		t.Fatalf("malformed required nested parent exposed partial data: %+v, %+v, %v", page, visible, err)
	}
}
