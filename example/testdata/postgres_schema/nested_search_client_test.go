package nested_record_api

import (
	"context"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/document"
	"example.com/forge-bootstrap-fixture/generated/envelope"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/nested_record"
)

func TestGeneratedNestedDocumentSearchClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "nested_search_client", trace)[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}

	const absent = "000000000000000000000001"
	const missingParent = "000000000000000000000002"
	const nullParent = "000000000000000000000003"
	const present = "000000000000000000000004"
	const exact = int64(9007199254740993)
	const match = "deep text"
	_, err = store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,body) VALUES ($1,NULL),
        ($2,'{"empty":{},"summary":"only root"}'),
        ($3,'{"empty":{},"attached":null}'),
        ($4,'{"empty":{"summary":"required branch"},"attached":{"document":{"count":9007199254740993,"size":-8,"emptyText":"unselected","nullableText":"deep text","privateText":"restricted"}},"omitted":{"count":1,"emptyText":"restricted"}}')`,
		absent, missingParent, nullParent, present)
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Id, selection.Body, selection.BodyFields.Attached = true, true, true
	attached := &selection.BodyFields.AttachedFields
	attached.Document = true
	attached.DocumentFields.Count, attached.DocumentFields.NullableText, attached.DocumentFields.Size = true, true, true
	attached.DocumentFields.PrivateText = true
	selection.BodyFields.Omitted, selection.BodyFields.OmittedFields.EmptyText = true, true

	wantVisible := selection
	wantVisible.BodyFields.AttachedFields.DocumentFields.PrivateText = false
	wantVisible.BodyFields.Omitted, wantVisible.BodyFields.OmittedFields.EmptyText = false, false
	result, visible, err := client.Search(ctx, actor, nested_record.WhereClause{}, QueryOptions{Projection: &selection})
	if err != nil || result.Total != 4 || len(result.Data) != 4 || visible != wantVisible {
		t.Fatalf("explicit Search returned %+v, %+v, %v", result, visible, err)
	}
	for i, id := range []string{absent, missingParent, nullParent} {
		if row := result.Data[i]; row.Id != id || row.Body != (envelope.Model{}) {
			t.Fatalf("row %s has wrong public value for an absent branch: %+v", id, row)
		}
	}
	if row := result.Data[3]; row.Id != present || row.Body.Attached.Document != (document.Model{Count: exact, NullableText: match, Size: -8}) ||
		row.Body.Omitted != (document.Model{}) || row.Body.Empty.Summary != "" {
		t.Fatalf("explicit Search returned wrong projected values: %+v", row)
	}

	result, visible, err = client.Search(ctx, actor, nested_record.WhereClause{}, QueryOptions{})
	if err != nil || result.Total != 4 || len(result.Data) != 4 || !visible.BodyFields.EmptyFields.Summary ||
		!visible.BodyFields.AttachedFields.DocumentFields.EmptyText ||
		visible.BodyFields.AttachedFields.DocumentFields.PrivateText || visible.BodyFields.Omitted ||
		strings.Contains(trace.Statement, `candidate."body"`) {
		t.Fatalf("default Search returned %+v, %+v, %v, SQL %q", result, visible, err, trace.Statement)
	}
	if row := result.Data[3]; row.Body.Empty.Summary != "required branch" || row.Body.Attached.Document.EmptyText != "unselected" ||
		row.Body.Attached.Document.PrivateText != "" || row.Body.Omitted != (document.Model{}) {
		t.Fatalf("default Search returned wrong projected values: %+v", row)
	}

	for _, tc := range []struct {
		name    string
		disable func(*Projection)
	}{
		{"root", func(p *Projection) { p.Body = false }},
		{"intermediate", func(p *Projection) { p.BodyFields.Attached = false }},
		{"nearest", func(p *Projection) { p.BodyFields.AttachedFields.Document = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			partial := selection
			tc.disable(&partial)
			result, visible, err := client.Search(ctx, actor, nested_record.WhereClause{}, QueryOptions{Projection: &partial})
			if err != nil || len(result.Data) != 4 || visible.Body || result.Data[3].Body != (envelope.Model{}) ||
				strings.Contains(trace.Statement, `"body"`) {
				t.Fatalf("disabled ancestor reached projection: %+v, %+v, %v, SQL %q", result, visible, err, trace.Statement)
			}
		})
	}

	where := nestedWhere(document.WhereClause{NullableTextEq: nestedValue(match)})
	result, visible, err = client.Search(ctx, actor, where, QueryOptions{Projection: &selection})
	if err != nil || result.Total != 1 || len(result.Data) != 1 || visible != wantVisible || result.Data[0].Id != present {
		t.Fatalf("filtered Search returned %+v, %+v, %v", result, visible, err)
	}

	trace.Statement = ""
	where = nestedWhere(document.WhereClause{PrivateTextExists: nestedValue(true)})
	result, visible, err = client.Search(ctx, actor, where, QueryOptions{Projection: &selection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Data != nil || visible != (Projection{}) || trace.Statement != "" {
		t.Fatalf("protected predicate reached storage: %+v, %+v, %v, SQL %q", result, visible, err, trace.Statement)
	}
}
