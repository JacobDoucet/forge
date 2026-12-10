package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_trace"
	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/http_server"
	"example.com/forge-bootstrap-fixture/generated/mcp_register"
	"example.com/forge-bootstrap-fixture/generated/packing_detail"
	"example.com/forge-bootstrap-fixture/generated/packing_note"
	"example.com/forge-bootstrap-fixture/generated/packing_note_api"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/scope_link"
	"example.com/forge-bootstrap-fixture/generated/scope_link_api"
	"example.com/forge-bootstrap-fixture/generated/scope_record"
	"example.com/forge-bootstrap-fixture/generated/scope_record_api"
	"example.com/forge-bootstrap-fixture/generated/work_record"
	"example.com/forge-bootstrap-fixture/generated/work_record_api"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestStoreEngineContractReviewLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var searchCalls, createCalls int
	root, stored, _, _ := bindContractFixture(t, ctx, work_record_api.Hooks{
		OnBeforeSearch: func(_ context.Context, _ permissions.Actor, q work_record.WhereClause, p work_record_api.QueryOptions) (work_record.WhereClause, work_record_api.QueryOptions, error) {
			searchCalls++
			return q, p, nil
		},
		OnBeforeCreate: func(_ context.Context, _ permissions.Actor, value work_record.Model, p work_record.Projection) (work_record.Model, work_record.Projection, error) {
			value.UpdatedByWorker = actor_trace.Model{ActorId: "fixture rewrite", At: time.Now().UTC()}
			p.UpdatedByWorker, p.UpdatedByWorkerFields = true, actor_trace.NewProjection(true)
			return value, p, nil
		},
		OnCreate: func(_ context.Context, _ permissions.Actor, value work_record.Model, p work_record.Projection, err error) error {
			createCalls++
			if err != nil || p.Updated || p.UpdatedByWorker || value.UpdatedByWorker.ActorId != "" || value.Created.ActorId == "" {
				t.Errorf("Create hook saw an invalid trace: %+v %+v %v", value, p, err)
			}
			return nil
		},
	})
	client, actor := root.WorkRecord(), &tenantActor{}
	stopped, stop := context.WithCancel(ctx)
	stop()
	if _, _, err := client.Search(stopped, actor, work_record.WhereClause{}, work_record_api.QueryOptions{}); !errors.Is(err, context.Canceled) || searchCalls != 0 {
		t.Fatalf("canceled Search returned %v after %d before-hooks", err, searchCalls)
	}

	value, p, err := client.Create(ctx, actor, work_record.Model{Label: "review record", TenantId: "alpha"}, work_record.NewProjection(true))
	if err != nil || value.Id == "" || p.Updated || p.UpdatedByWorker || value.UpdatedByWorker.ActorId != "" || createCalls != 1 {
		t.Fatalf("Create returned %+v %+v %v after %d callbacks", value, p, err, createCalls)
	}
	if row := stored(value.Id); row.updater != "" || row.workerUpdateTracePresent {
		t.Fatalf("Create stored update traces: %+v", row)
	}
	if _, _, err := client.Search(ctx, actor, work_record.WhereClause{}, work_record_api.QueryOptions{}); err != nil || searchCalls != 1 {
		t.Fatalf("live Search returned %v after %d before-hooks", err, searchCalls)
	}
}

// PackingNote uses the directory store in both versions of the paired fixture.
func TestStoreEngineContractReviewMongoEmbeddedWrites(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := fixtureMongo(t, ctx)
	client := packing_note_api.NewMongoBackedClient(db, packing_note_api.Hooks{
		OnBeforeCreate: func(_ context.Context, _ permissions.Actor, value packing_note.Model, p packing_note.Projection) (packing_note.Model, packing_note.Projection, error) {
			if value.Detail.Label == "reviewed" {
				value.Detail.InternalNote = "fixture note"
				p.DetailFields.InternalNote = true
			}
			return value, p, nil
		},
	})
	root := api.NewUnimplementedClient()
	root.UsePackingNoteClient(client)
	actor, admin := &tenantActor{}, &tenantActor{super: true}
	mux, err := http_server.ServeMux(&root, http_server.ServeMuxProps{
		ResolveActor: func(r *http.Request) (permissions.Actor, error) {
			if r.Method == http.MethodPatch {
				return admin, nil
			}
			return actor, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	write := func(method, route, body string, status int) string {
		t.Helper()
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(method, route, strings.NewReader(body)).WithContext(ctx))
		if response.Code != status {
			t.Fatalf("%s %s returned %d %s", method, route, response.Code, response.Body)
		}
		if status != http.StatusOK {
			return ""
		}
		var result struct{ Data struct{ Id string } }
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Data.Id == "" {
			t.Fatalf("decode Create response %s: %v", response.Body, err)
		}
		return result.Data.Id
	}
	collection := db.Collection("packing_notes")
	stored := func(id string) (bson.M, []bson.M) {
		t.Helper()
		key, err := primitive.ObjectIDFromHex(id)
		if err != nil {
			t.Fatal(err)
		}
		var row struct {
			Detail bson.M
			Items  []bson.M
		}
		if err := collection.FindOne(ctx, bson.M{"_id": key}).Decode(&row); err != nil {
			t.Fatal(err)
		}
		return row.Detail, row.Items
	}
	id := write(http.MethodPost, "/packing/create", `{"data":{"tenantId":"alpha","detail":{"label":"crate"},"items":[{"label":"first","color":""},{"label":"second","color":""}]}}`, http.StatusOK)
	detail, items := stored(id)
	if detail["label"] != "crate" || len(detail) != 1 || len(items) != 2 || items[0]["color"] != "" || items[1]["label"] != "second" {
		t.Fatalf("sparse Create stored detail=%v items=%v", detail, items)
	}
	write(http.MethodPost, "/packing/create", `{"data":{"tenantId":"alpha","items":[{"label":"first"},{"color":"blue"}]}}`, http.StatusBadRequest)

	selection := packing_note.Projection{TenantId: true, Detail: true, DetailFields: packing_detail.Projection{Label: true}}
	candidate := packing_note.Model{TenantId: "alpha", Detail: packing_detail.Model{Label: "reviewed"}}
	if _, _, err := client.Create(ctx, actor, candidate, selection); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("restricted Create rewrite returned %v", err)
	}
	value, _, err := client.Create(ctx, admin, candidate, selection)
	if err != nil || value.Id == "" {
		t.Fatalf("authorized Create rewrite returned %+v, %v", value, err)
	}
	protected, _ := stored(value.Id)
	if protected["internalNote"] != "fixture note" {
		t.Fatalf("authorized Create rewrite stored %v", protected)
	}
	if count, err := collection.CountDocuments(ctx, bson.M{}); err != nil || count != 2 {
		t.Fatalf("a rejected Create changed stored rows: %d, %v", count, err)
	}

	complete := write(http.MethodPost, "/packing/create", `{"data":{"tenantId":"alpha","detail":{"label":"box","color":"blue"}}}`, http.StatusOK)
	write(http.MethodPatch, "/packing/update", fmt.Sprintf(`{"data":{"id":%q,"detail":{"label":"large box"}}}`, complete), http.StatusBadRequest)
	detail, _ = stored(complete)
	if detail["label"] != "box" || detail["color"] != "blue" {
		t.Fatalf("partial replacement changed stored detail: %v", detail)
	}

	server := mcp.NewServer(&mcp.Implementation{Name: "embedded-review", Version: "1"}, nil)
	if err := mcp_register.RegisterTools(server, &root, mcp_register.RegisterProps{
		ResolveActor: func(context.Context) (permissions.Actor, error) { return admin, nil },
	}); err != nil {
		t.Fatal(err)
	}
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	mcpClient, err := mcp.NewClient(&mcp.Implementation{Name: "embedded-review-caller", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer mcpClient.Close()
	created, err := mcpClient.CallTool(ctx, &mcp.CallToolParams{Name: "create_packing_note", Arguments: map[string]any{
		"data": map[string]any{"tenantId": "alpha", "detail": map[string]any{"label": "MCP box", "color": ""}},
	}})
	if err != nil || created == nil || created.IsError || len(created.Content) != 1 {
		t.Fatalf("MCP Create returned %+v, %v", created, err)
	}
	content, ok := created.Content[0].(*mcp.TextContent)
	var output struct{ Id string }
	if !ok || json.Unmarshal([]byte(content.Text), &output) != nil || output.Id == "" {
		t.Fatalf("MCP Create returned invalid content: %+v", created.Content)
	}
	detail, _ = stored(output.Id)
	if detail["label"] != "MCP box" || detail["color"] != "" || len(detail) != 2 {
		t.Fatalf("MCP Create lost supplied empty value or filled an omission: %v", detail)
	}

	result, err := mcpClient.CallTool(ctx, &mcp.CallToolParams{Name: "update_packing_note", Arguments: map[string]any{
		"data": map[string]any{"id": complete, "detail": map[string]any{"label": "large box"}},
	}})
	if err == nil && (result == nil || !result.IsError) {
		t.Fatalf("MCP accepted a partial embedded replacement: %+v", result)
	}
	detail, _ = stored(complete)
	if detail["label"] != "box" || detail["color"] != "blue" {
		t.Fatalf("MCP partial replacement changed stored detail: %v", detail)
	}

	write(http.MethodPatch, "/packing/update", fmt.Sprintf(`{"data":{"id":%q,"detail":{"label":"large box","color":"blue","internalNote":""},"items":[]}}`, complete), http.StatusOK)
	detail, items = stored(complete)
	if detail["label"] != "large box" || detail["color"] != "blue" || detail["internalNote"] != "" || items == nil || len(items) != 0 {
		t.Fatalf("complete replacement stored detail=%v items=%v", detail, items)
	}
}

func TestStoreEngineContractReviewMongoReadCollation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := fixtureMongo(t, ctx)
	for _, name := range []string{"scoped_records", "scoped_links"} {
		if err := db.CreateCollection(ctx, name, options.CreateCollection().SetCollation(&options.Collation{Locale: "en", Strength: 2})); err != nil {
			t.Fatal(err)
		}
	}
	records := scope_record_api.NewMongoBackedClient(db)
	links := scope_link_api.NewMongoBackedClient(db)
	admin, actor := &tenantActor{super: true}, &projectReader{}
	create := func(label, tenant string) string {
		t.Helper()
		value, _, err := records.Create(ctx, admin, scope_record.Model{Label: label, TenantId: tenant, ProjectId: "calendar"}, scope_record.Projection{Label: true, TenantId: true, ProjectId: true})
		if err != nil || value.Id == "" {
			t.Fatalf("create %s: %+v %v", label, value, err)
		}
		return value.Id
	}
	allowed := create("Visible Package", "alpha")
	other := create("Other Package", "Alpha")
	create("Other Prefix", "alphab")
	for _, item := range []scope_link.Model{
		{Label: "visible link", TenantId: "alpha", ProjectId: "calendar", ScopeRecordId: allowed},
		{Label: "different target", TenantId: "alpha", ProjectId: "calendar", ScopeRecordId: other},
		{Label: "different owner", TenantId: "Alpha", ProjectId: "calendar", ScopeRecordId: allowed},
	} {
		if _, _, err := links.Create(ctx, admin, item, scope_link.Projection{Label: true, TenantId: true, ProjectId: true, ScopeRecordId: true}); err != nil {
			t.Fatal(err)
		}
	}
	page, _, err := records.Search(ctx, actor, scope_record.WhereClause{}, scope_record_api.QueryOptions{})
	if err != nil || page.Total != 1 || len(page.Data) != 1 || page.Data[0].Id != allowed || len(page.Data[0].GetScopeLinks()) != 1 {
		t.Fatalf("scoped Search and reverse join returned %+v %v", page, err)
	}
	lowerLabel := "visible package"
	page, _, err = records.Search(ctx, actor, scope_record.WhereClause{LabelEq: &lowerLabel}, scope_record_api.QueryOptions{})
	if err != nil || page.Total != 1 {
		t.Fatalf("caller equality lost collection collation: %+v %v", page, err)
	}
	joined, _, err := links.Search(ctx, actor, scope_link.WhereClause{}, scope_link_api.QueryOptions{})
	if err != nil || joined.Total != 2 || len(joined.Data) != 2 {
		t.Fatalf("scoped link page returned %+v %v", joined, err)
	}
	for _, row := range joined.Data {
		if (row.ScopeRecord != nil) != (row.Label == "visible link") {
			t.Errorf("target scope did not match caller grant: %+v", row)
		}
	}
	group := scope_record_api.AggregateOptions{GroupBy: []scope_record_api.GroupByField{scope_record_api.GroupByFieldLabel}}
	result, err := records.Aggregate(ctx, actor, scope_record.WhereClause{}, group)
	if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Label == nil || *result.Data[0].Label != "Visible Package" {
		t.Fatalf("scoped grouping returned %+v %v", result, err)
	}
}
