package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/http_server"
	"example.com/forge-bootstrap-fixture/generated/mcp_register"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/work_record"
	"example.com/forge-bootstrap-fixture/generated/work_record_api"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type contractBaseline struct {
	notePresent, unchangedTrace, typedMutation bool
	missingUpdate, oversizedPage               coded_error.Code
}

type storedWorkRecord struct {
	label       string
	notePresent bool
	updater     string
}

// TestStoreEngineContract runs unchanged against both normal CLI builds. The
// binding fixture names any currently approved difference for its engine.
func TestStoreEngineContract(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var lifecycle []string
	hooks := work_record_api.Hooks{
		OnBeforeCreate: func(_ context.Context, _ permissions.Actor, model work_record.Model, projection work_record.Projection) (work_record.Model, work_record.Projection, error) {
			lifecycle = append(lifecycle, "before create")
			model.Label += "-hook"
			return model, projection, nil
		},
		OnCreate: func(_ context.Context, actor permissions.Actor, model work_record.Model, _ work_record.Projection, err error) error {
			if err != nil {
				return err
			}
			if model.Label != "record-hook" || model.Id == "" || model.Created.ActorId != actor.GetActorId() {
				t.Fatalf("unexpected completion data: %+v", model)
			}
			lifecycle = append(lifecycle, "after create")
			return nil
		},
		OnBeforeSearch: func(_ context.Context, _ permissions.Actor, query work_record.WhereClause, options work_record_api.QueryOptions) (work_record.WhereClause, work_record_api.QueryOptions, error) {
			if query.LabelEq != nil && *query.LabelEq == "rewrite to protected field" {
				secret := "stored"
				query = work_record.WhereClause{SecretEq: &secret}
			}
			return query, options, nil
		},
		OnBeforeDelete: func(_ context.Context, _ permissions.Actor, id string) (string, error) {
			lifecycle = append(lifecycle, "before delete")
			return id, nil
		},
		OnDelete: func(_ context.Context, _ permissions.Actor, _ string, err error) error {
			if err != nil {
				return err
			}
			lifecycle = append(lifecycle, "delete veto")
			return coded_error.NewUnauthorizedError("contract veto")
		},
	}
	root, readStored, mutationAvailable := bindContractFixture(t, ctx, hooks)
	if mutationAvailable != baseline.typedMutation {
		t.Fatalf("ordinary root typed mutation available = %t, want %t", mutationAvailable, baseline.typedMutation)
	}

	admin := &tenantActor{super: true}
	handler, err := http_server.ServeMux(root, http_server.ServeMuxProps{
		ResolveActor: func(*http.Request) (permissions.Actor, error) { return admin, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	const body = `{"data":{"label":"record","tenantId":"alpha","secret":"stored"}}`
	req := httptest.NewRequest(http.MethodPost, "/work/create", strings.NewReader(body)).WithContext(ctx)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	var created struct{ Data map[string]any }
	err = json.Unmarshal(response.Body.Bytes(), &created)
	id, _ := created.Data["id"].(string)
	note, notePresent := created.Data["note"]
	if err != nil || response.Code != http.StatusOK || len(id) != 24 ||
		created.Data["label"] != "record-hook" || created.Data["secret"] != "stored" ||
		notePresent != baseline.notePresent || (notePresent && note != "") {
		t.Fatalf("Create returned %d %s, decode error %v", response.Code, response.Body.String(), err)
	}
	if !slices.Equal(lifecycle, []string{"before create", "after create"}) {
		t.Fatalf("Create hook order = %v", lifecycle)
	}
	wantStored := storedWorkRecord{label: "record-hook", notePresent: baseline.notePresent}
	if stored := readStored(id); stored != wantStored {
		t.Fatalf("stored Create = %+v, want %+v", stored, wantStored)
	}

	client := root.WorkRecord()
	actor := &tenantActor{}
	_, visible, err := client.SelectByByLabel(ctx, actor, work_record.SelectByByLabelQuery{Label: "record-hook"}, work_record_api.NewProjection(true))
	if err != nil || visible.Secret {
		t.Fatalf("scoped lookup returned visible secret=%t, error=%v", visible.Secret, err)
	}
	_, _, err = client.Update(ctx, actor, work_record.Model{Id: "000000000000000000000099", Label: "missing"}, work_record.Projection{Label: true})
	if got := coded_error.ResolveErrorCode(err); got != baseline.missingUpdate {
		t.Fatalf("missing Update = %q, want %q (%v)", got, baseline.missingUpdate, err)
	}
	_, projection, err := client.Update(ctx, actor, work_record.Model{Id: id, Label: "record-hook"}, work_record.Projection{Label: true})
	if err != nil || projection.Updated != baseline.unchangedTrace {
		t.Fatalf("unchanged Update returned updated=%t, error=%v", projection.Updated, err)
	}
	if baseline.unchangedTrace {
		wantStored.updater = actor.GetActorId()
	}
	if stored := readStored(id); stored != wantStored {
		t.Fatalf("stored unchanged Update = %+v, want %+v", stored, wantStored)
	}

	if err := client.Delete(ctx, actor, id); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("vetoed Delete returned %v", err)
	}
	if !slices.Equal(lifecycle, []string{"before create", "after create", "before delete", "delete veto"}) {
		t.Fatalf("hook order after Delete = %v", lifecycle)
	}
	if stored := readStored(id); stored != wantStored {
		t.Fatalf("vetoed Delete left %+v, want %+v", stored, wantStored)
	}

	server := mcp.NewServer(&mcp.Implementation{Name: "forge-contract", Version: "1"}, nil)
	if err := mcp_register.RegisterTools(server, root, mcp_register.RegisterProps{
		ResolveActor: func(context.Context) (permissions.Actor, error) { return actor, nil },
	}); err != nil {
		t.Fatal(err)
	}
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	mcpClient := mcp.NewClient(&mcp.Implementation{Name: "forge-contract-test", Version: "1"}, nil)
	session, err := mcpClient.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_work_record", Arguments: map[string]any{"id": id}})
	if err != nil || result.IsError {
		t.Fatalf("MCP lookup returned %+v, error=%v", result, err)
	}
	record, ok := result.StructuredContent.(map[string]any)
	_, exposed := record["secret"]
	if !ok || record["id"] != id || record["label"] != "record-hook" || exposed {
		t.Fatalf("MCP lookup returned unexpected data: %+v", result.StructuredContent)
	}

	t.Run("protected predicate dependencies", func(t *testing.T) {
		secret, rewrite := "stored", "rewrite to protected field"
		selection := work_record_api.NewProjection(false)
		selection.Id = true
		options := work_record_api.QueryOptions{Projection: &selection}
		predicate := work_record.WhereClause{SecretEq: &secret}
		page, projection, err := client.Search(ctx, admin, predicate, options)
		if err != nil || page.Total != 1 || len(page.Data) != 1 || page.Data[0].Id != id || projection.Secret {
			t.Fatalf("allowed protected predicate returned %+v, visible secret=%t, error=%v", page, projection.Secret, err)
		}
		for _, query := range []work_record.WhereClause{predicate, {LabelEq: &rewrite}} {
			page, _, err := client.Search(ctx, actor, query, options)
			if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || page.Total != 0 || len(page.Data) != 0 {
				t.Errorf("denied protected predicate returned %+v, error=%v", page, err)
			}
		}
	})

	t.Run("default batch terminates for populated and empty results", func(t *testing.T) {
		missing := "missing"
		for _, tc := range []struct {
			query work_record.WhereClause
			want  []string
		}{
			{want: []string{id}},
			{query: work_record.WhereClause{LabelEq: &missing}},
		} {
			streamCtx, stop := context.WithTimeout(ctx, 3*time.Second)
			rows, failures := client.PaginateAll(streamCtx, actor, tc.query, work_record_api.PaginationOptions{})
			var got []string
			for record := range rows {
				got = append(got, record.Id)
			}
			for err := range failures {
				t.Errorf("default batch failed: %v", err)
			}
			if streamCtx.Err() != nil || !slices.Equal(got, tc.want) {
				t.Errorf("default batch returned %v, context=%v, want %v", got, streamCtx.Err(), tc.want)
			}
			stop()
		}
	})

	for _, limit := range []int{1000, 1001} {
		page, projection, err := client.Search(ctx, actor, work_record.WhereClause{}, work_record_api.QueryOptions{Limit: limit})
		var wantCode coded_error.Code
		if limit == 1001 {
			wantCode = baseline.oversizedPage
		}
		if got := coded_error.ResolveErrorCode(err); got != wantCode {
			t.Fatalf("Search(%d) returned %q, want %q (%v)", limit, got, wantCode, err)
		}
		if err == nil && (page.Total != 1 || len(page.Data) != 1 || page.Data[0].Id != id || projection.Secret) {
			t.Fatalf("Search(%d) returned total=%d, rows=%d, visible secret=%t", limit, page.Total, len(page.Data), projection.Secret)
		}
	}
}
