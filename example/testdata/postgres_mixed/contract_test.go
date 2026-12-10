package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/http_server"
	"example.com/forge-bootstrap-fixture/generated/mcp_register"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	workFields "example.com/forge-bootstrap-fixture/generated/mutation/fields/work_record"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/physical_record"
	"example.com/forge-bootstrap-fixture/generated/physical_record_api"
	"example.com/forge-bootstrap-fixture/generated/scope_link"
	"example.com/forge-bootstrap-fixture/generated/scope_link_api"
	"example.com/forge-bootstrap-fixture/generated/scope_record"
	"example.com/forge-bootstrap-fixture/generated/scope_record_api"
	"example.com/forge-bootstrap-fixture/generated/work_record"
	"example.com/forge-bootstrap-fixture/generated/work_record_api"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type contractBaseline struct {
	typedMutation bool
	oversizedPage coded_error.Code
}

type storedWorkRecord struct {
	label                    string
	notePresent              bool
	updater                  string
	workerUpdateTracePresent bool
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
	root, readStored, _, mutationAvailable := bindContractFixture(t, ctx, hooks)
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
	_, notePresent := created.Data["note"]
	if err != nil || response.Code != http.StatusOK || len(id) != 24 ||
		created.Data["label"] != "record-hook" || created.Data["secret"] != "stored" ||
		notePresent {
		t.Fatalf("Create returned %d %s, decode error %v", response.Code, response.Body.String(), err)
	}
	if !slices.Equal(lifecycle, []string{"before create", "after create"}) {
		t.Fatalf("Create hook order = %v", lifecycle)
	}
	wantStored := storedWorkRecord{label: "record-hook"}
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
	if got := coded_error.ResolveErrorCode(err); got != coded_error.CodeNotFound {
		t.Fatalf("missing Update = %q, want %q (%v)", got, coded_error.CodeNotFound, err)
	}
	_, projection, err := client.Update(ctx, actor, work_record.Model{Id: id, Label: "record-hook"}, work_record.Projection{Label: true})
	if err != nil || projection.Updated {
		t.Fatalf("unchanged Update returned updated=%t, error=%v", projection.Updated, err)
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

type projectReader struct{ tenantActor }

func (actor *projectReader) GetActorRoles() []actor_role.Model {
	return []actor_role.Model{
		{Role: enum_role.ProjectReader, TenantId: "alpha", ProjectId: "calendar"},
		{Role: enum_role.ProjectReader, TenantId: "beta", ProjectId: "files"},
	}
}

func (actor *projectReader) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(actor.GetActorRoles())
}

func TestStoreEngineContractCorrelatedReadScope(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	root, _, _, _ := bindContractFixture(t, ctx, work_record_api.Hooks{})
	client := root.ScopeRecord()
	admin := &tenantActor{super: true}
	input := scope_record.Projection{Label: true, TenantId: true, ProjectId: true, PrivateCount: true}
	ids := make(map[string]string)
	actor := &projectReader{}
	for _, sample := range []scope_record.Model{
		{Label: "accepted alpha", TenantId: "alpha", ProjectId: "calendar"},
		{Label: "accepted beta", TenantId: "beta", ProjectId: "files"},
		{Label: "crossed alpha", TenantId: "alpha", ProjectId: "files"},
		{Label: "crossed beta", TenantId: "beta", ProjectId: "calendar"},
	} {
		sample.PrivateCount = 7
		created, _, err := client.Create(ctx, admin, sample, input)
		if err != nil {
			t.Fatal(err)
		}
		ids[sample.Label] = created.Id
	}
	page, _, err := client.Search(ctx, actor, scope_record.WhereClause{}, scope_record_api.QueryOptions{})
	var labels []string
	for _, row := range page.Data {
		labels = append(labels, row.Label)
	}
	slices.Sort(labels)
	if err != nil || page.Total != 2 || !slices.Equal(labels, []string{"accepted alpha", "accepted beta"}) {
		t.Fatalf("correlated Search returned labels=%v, total=%d, error=%v", labels, page.Total, err)
	}
	label := "crossed alpha"
	page, _, err = client.Search(ctx, actor, scope_record.WhereClause{LabelEq: &label}, scope_record_api.QueryOptions{})
	if err != nil || page.Total != 0 || len(page.Data) != 0 {
		t.Fatalf("crossed Search returned %+v, error=%v", page, err)
	}

	t.Run("legacy flat scope fails closed", func(t *testing.T) {
		_, err := scope_record.ApplyActorReadPermissionsToWhereClause(actor, scope_record.WhereClause{})
		if coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
			t.Fatalf("flat adapter accepted disjoint compound grants: %v", err)
		}
	})

	t.Run("forward and reverse references", func(t *testing.T) {
		links := root.ScopeLink()
		selection := scope_link.Projection{Label: true, TenantId: true, ProjectId: true, ScopeRecordId: true}
		for _, link := range []scope_link.Model{
			{Label: "both sides allowed", TenantId: "alpha", ProjectId: "calendar", ScopeRecordId: ids["accepted alpha"]},
			{Label: "denied target", TenantId: "alpha", ProjectId: "calendar", ScopeRecordId: ids["crossed alpha"]},
			{Label: "denied reverse row", TenantId: "alpha", ProjectId: "files", ScopeRecordId: ids["accepted alpha"]},
		} {
			if _, _, err := links.Create(ctx, admin, link, selection); err != nil {
				t.Fatal(err)
			}
		}
		results, _, err := links.Search(ctx, actor, scope_link.WhereClause{}, scope_link_api.QueryOptions{})
		if err != nil || results.Total != 2 || len(results.Data) != 2 {
			t.Fatalf("forward lookup page returned %+v, error=%v", results, err)
		}
		for _, link := range results.Data {
			switch link.Label {
			case "both sides allowed":
				if link.ScopeRecord == nil || link.ScopeRecord.Label != "accepted alpha" || link.ScopeRecord.PrivateCount != 0 {
					t.Fatalf("allowed lookup returned %+v", link.ScopeRecord)
				}
			case "denied target":
				if link.ScopeRecord != nil {
					t.Fatalf("disallowed target was returned: %+v", link.ScopeRecord)
				}
			default:
				t.Fatalf("unexpected source row: %+v", link)
			}
		}
		alpha := "accepted alpha"
		reverse, _, err := client.Search(ctx, actor, scope_record.WhereClause{LabelEq: &alpha}, scope_record_api.QueryOptions{})
		if err != nil || reverse.Total != 1 || len(reverse.Data) != 1 {
			t.Fatalf("reverse lookup page returned %+v, error=%v", reverse, err)
		}
		children := reverse.Data[0].GetScopeLinks()
		if len(children) != 1 || children[0].Label != "both sides allowed" {
			t.Fatalf("reverse lookup returned %+v", children)
		}
	})

	t.Run("aggregation dependencies", func(t *testing.T) {
		group := scope_record_api.AggregateOptions{GroupBy: []scope_record_api.GroupByField{scope_record_api.GroupByFieldLabel}}
		result, err := client.Aggregate(ctx, actor, scope_record.WhereClause{}, group)
		if err != nil || result.Total != 2 {
			t.Fatalf("scoped grouping returned %+v, error=%v", result, err)
		}
		protected := scope_record_api.AggregateOptions{GroupBy: []scope_record_api.GroupByField{scope_record_api.GroupByFieldPrivateCount}}
		result, err = client.Aggregate(ctx, admin, scope_record.WhereClause{}, protected)
		if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].PrivateCount == nil || *result.Data[0].PrivateCount != 7 {
			t.Fatalf("permitted grouping on stored protected value returned %+v, error=%v", result, err)
		}
		secretCount := 7
		for _, tc := range []struct {
			query   scope_record.WhereClause
			options scope_record_api.AggregateOptions
		}{
			{options: protected},
			{options: scope_record_api.AggregateOptions{Fields: []scope_record_api.AggregateFieldSpec{scope_record_api.AggregateFieldPrivateCount.Sum()}}},
			{query: scope_record.WhereClause{PrivateCountEq: &secretCount}, options: group},
		} {
			result, err := client.Aggregate(ctx, actor, tc.query, tc.options)
			if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Total != 0 || len(result.Data) != 0 {
				t.Errorf("protected aggregation returned %+v, error=%v", result, err)
			}
		}
	})
}

// TestStoreEngineContractReadHooks uses the same generated hook contract through
// both native bindings, including a protected identity change during a rewrite.
func TestStoreEngineContractReadHooks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var order []string
	root, _, _, _ := bindContractFixture(t, ctx,
		work_record_api.Hooks{
			OnBeforeSelectByByLabel: func(_ context.Context, _ permissions.Actor, q work_record.SelectByByLabelQuery, p work_record_api.Projection) (work_record.SelectByByLabelQuery, work_record_api.Projection, error) {
				order = append(order, "before lookup")
				if q.Label == "alias" {
					q.Label = "source"
				}
				return q, p, nil
			},
			OnBeforeSearch: func(_ context.Context, actor permissions.Actor, q work_record.WhereClause, page work_record_api.QueryOptions) (work_record.WhereClause, work_record_api.QueryOptions, error) {
				order = append(order, "before search")
				if q.LabelEq != nil {
					switch *q.LabelEq {
					case "escalate":
						actor.(*tenantActor).super = true
					case "broaden":
						q.LabelEq = nil
					}
				}
				return q, page, nil
			},
			OnSearch: func(_ context.Context, _ permissions.Actor, page work_record_api.QueryResult, projection work_record_api.Projection, err error) error {
				order = append(order, "first result")
				if err == nil && len(page.Data) == 1 {
					if projection.Secret || page.Data[0].Secret != "" {
						t.Fatal("Search observer saw a protected field")
					}
					page.Data[0].Label = "observer edit"
				}
				return nil
			},
			OnSelectByByLabel: func(_ context.Context, _ permissions.Actor, record work_record_api.Model, _ work_record_api.Projection, _ error) error {
				order = append(order, "after lookup")
				if record.Label != "source" {
					t.Fatalf("lookup observer saw another observer's edit: %+v", record)
				}
				return nil
			},
		},
		work_record_api.Hooks{
			OnSearch: func(_ context.Context, _ permissions.Actor, page work_record_api.QueryResult, _ work_record_api.Projection, err error) error {
				order = append(order, "second result")
				if err == nil && len(page.Data) == 1 && page.Data[0].Label != "source" {
					t.Fatalf("second Search observer saw another observer's edit: %+v", page.Data[0])
				}
				return nil
			},
		},
	)
	client := root.WorkRecord()
	admin := &tenantActor{super: true}
	created, _, err := client.Create(ctx, admin, work_record.Model{Label: "source", TenantId: "alpha", Secret: "stored"}, work_record.Projection{Label: true, TenantId: true, Secret: true})
	if err != nil {
		t.Fatal(err)
	}
	actor := &tenantActor{}
	selection := work_record_api.NewProjection(true)
	found, projection, err := client.SelectByByLabel(ctx, actor, work_record.SelectByByLabelQuery{Label: "alias"}, selection)
	if err != nil || found.Id != created.Id || found.Label != "source" || projection.Secret {
		t.Fatalf("lookup returned %+v, visible secret=%t, error=%v", found, projection.Secret, err)
	}
	want := []string{"before lookup", "before search", "first result", "second result", "after lookup"}
	if !slices.Equal(order, want) {
		t.Fatalf("read hook order = %v, want %v", order, want)
	}
	_, _, err = client.SelectByByLabel(ctx, actor, work_record.SelectByByLabelQuery{Label: "broaden"}, selection)
	if coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
		t.Fatalf("lookup with broadened Search rewrite returned %v", err)
	}
	label := "escalate"
	_, _, err = client.Search(ctx, actor, work_record.WhereClause{LabelEq: &label}, work_record_api.QueryOptions{})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("Search with actor rewrite returned %v", err)
	}
}

func TestStoreEngineContractCreateHooks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	callbackError := errors.New("create callback")
	var succeeded, rejected int
	root, _, _, _ := bindContractFixture(t, ctx, work_record_api.Hooks{
		OnBeforeCreate: func(_ context.Context, _ permissions.Actor, value work_record.Model, projection work_record.Projection) (work_record.Model, work_record.Projection, error) {
			switch value.Label {
			case "invalid rewrite":
				value.Label = ""
			case "outside scope":
				value.TenantId = "beta"
			}
			return value, projection, nil
		},
		OnCreate: func(_ context.Context, _ permissions.Actor, value work_record.Model, projection work_record.Projection, err error) error {
			if err != nil {
				if value.Id != "" || projection.Secret {
					t.Errorf("rejected Create exposed data: %+v %+v", value, projection)
				}
				rejected++
				return nil
			}
			succeeded++
			if value.Id == "" || value.Secret != "" || projection.Secret || value.Created.ActorId == "" {
				t.Errorf("Create observer returned an unauthorized or incomplete view: %+v %+v", value, projection)
			}
			if value.Label == "committed callback error" {
				return callbackError
			}
			return nil
		},
	})
	client := root.WorkRecord()
	actor := &tenantActor{}
	selected := work_record.Projection{Label: true, TenantId: true, Secret: true}
	create := func(label string) (work_record.Model, work_record.Projection, error) {
		return client.Create(ctx, actor, work_record.Model{Label: label, TenantId: "alpha", Secret: "private"}, selected)
	}
	for _, tc := range []struct {
		label string
		code  coded_error.Code
	}{
		{"invalid rewrite", coded_error.CodeInvalidRequest},
		{"outside scope", coded_error.CodeUnauthorized},
	} {
		if _, _, err := create(tc.label); coded_error.ResolveErrorCode(err) != tc.code {
			t.Errorf("rewritten Create %q returned %v, want %s", tc.label, err, tc.code)
		}
	}
	if succeeded != 0 || rejected != 0 {
		t.Fatalf("storage observer ran for rejected rewrites: %d/%d", succeeded, rejected)
	}
	created, visible, err := create("successful create")
	if err != nil || created.Id == "" || created.Secret != "" || visible.Secret {
		t.Fatalf("public Create returned %+v %+v %v", created, visible, err)
	}
	if _, _, err := create("successful create"); err == nil || errors.Is(err, mutation.ErrUnknownOutcome) {
		t.Fatalf("duplicate Create acknowledgement returned %v", err)
	}
	committed, _, err := create("committed callback error")
	var afterCommit *mutation.PostCommitError
	if !errors.As(err, &afterCommit) || !errors.Is(err, callbackError) || committed.Id == "" || committed.Secret != "" {
		t.Fatalf("post-commit callback returned %+v, error=%v", committed, err)
	}
	admin := &tenantActor{super: true}
	page, _, err := client.Search(ctx, admin, work_record.WhereClause{}, work_record_api.QueryOptions{})
	if err != nil || page.Total != 2 || len(page.Data) != 2 || succeeded != 2 || rejected != 1 {
		t.Fatalf("storage or hook outcomes: %+v %v and %d/%d callbacks", page, err, succeeded, rejected)
	}
	for _, row := range page.Data {
		if row.Secret != "private" || row.TenantId != "alpha" || row.Created.ActorId != actor.GetActorId() {
			t.Fatalf("authorized readback lost stored data or trace: %+v", row)
		}
	}
}

func TestStoreEngineContractDeleteVetoAndScope(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	veto := errors.New("application delete veto")
	var allowed, vetoed, raced, racedEarly string
	var observed, observedAgain []string
	var moveTenant func(string, string) error
	root, _, move, _ := bindContractFixture(t, ctx, work_record_api.Hooks{
		OnBeforeDelete: func(_ context.Context, _ permissions.Actor, id string) (string, error) {
			if id == "rewritten" {
				return allowed, nil
			}
			return id, nil
		},
		OnDelete: func(_ context.Context, _ permissions.Actor, id string, err error) error {
			if err != nil {
				t.Fatalf("veto hook received storage error: %v", err)
			}
			observed = append(observed, id)
			switch id {
			case vetoed:
				return veto
			case racedEarly:
				return moveTenant(id, "beta")
			}
			return nil
		},
	}, work_record_api.Hooks{
		OnDelete: func(_ context.Context, _ permissions.Actor, id string, _ error) error {
			observedAgain = append(observedAgain, id)
			if id == raced {
				return moveTenant(id, "beta")
			}
			return nil
		},
	})
	moveTenant = move
	client := root.WorkRecord()
	actor := &tenantActor{}
	admin := &tenantActor{super: true}
	create := func(label, tenant string) string {
		t.Helper()
		value, _, err := client.Create(ctx, admin, work_record.Model{Label: label, TenantId: tenant}, work_record.Projection{Label: true, TenantId: true})
		if err != nil || value.Id == "" {
			t.Fatalf("create fixture %q: %+v, %v", label, value, err)
		}
		return value.Id
	}
	allowed = create("allowed delete", "alpha")
	vetoed = create("vetoed delete", "alpha")
	raced = create("raced delete", "alpha")
	racedEarly = create("raced delete before later veto", "alpha")
	outsideScope := create("out of scope delete", "beta")
	if err := client.Delete(ctx, actor, "rewritten"); err != nil {
		t.Fatalf("eligible rewritten Delete: %v", err)
	}
	if err := client.Delete(ctx, actor, vetoed); !errors.Is(err, veto) {
		t.Fatalf("vetoed Delete: %v", err)
	}
	for _, id := range []string{raced, racedEarly, allowed, outsideScope} {
		if err := client.Delete(ctx, actor, id); coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
			t.Errorf("missing or out-of-scope Delete %q returned %v", id, err)
		}
	}
	if !slices.Equal(observed, []string{allowed, vetoed, raced, racedEarly}) {
		t.Errorf("veto hook observed %v", observed)
	}
	if !slices.Equal(observedAgain, []string{allowed, raced}) {
		t.Errorf("later veto hook observed %v", observedAgain)
	}
	for id, tenant := range map[string]string{vetoed: "alpha", raced: "beta", racedEarly: "beta", outsideScope: "beta"} {
		value, _, err := client.SelectById(ctx, admin, work_record.SelectByIdQuery{Id: id}, work_record_api.Projection{Projection: work_record.Projection{Id: true, TenantId: true}})
		if err != nil || value.Id != id || value.TenantId != tenant {
			t.Errorf("Delete changed retained row %q: %+v, %v", id, value, err)
		}
	}
}

func TestStoreEngineContractUpdateLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	observerErr := errors.New("update observer failed")
	deniedRewrite := errors.New("application rejected Update")
	var observed []coded_error.Code
	root, readStored, _, _ := bindContractFixture(t, ctx, work_record_api.Hooks{
		OnBeforeUpdate: func(_ context.Context, actor permissions.Actor, value work_record.Model, projection work_record.Projection) (work_record.Model, work_record.Projection, error) {
			switch value.Label {
			case "rewrite update":
				value.Label = "observer failure"
			case "application rejected":
				return value, projection, deniedRewrite
			case "invalid rewrite":
				value.Label = ""
			case "actor authority changed":
				actor.(*tenantActor).super = true
			}
			return value, projection, nil
		},
		OnUpdate: func(_ context.Context, _ permissions.Actor, value work_record.Model, projection work_record.Projection, err error) error {
			observed = append(observed, coded_error.ResolveErrorCode(err))
			if value.Secret != "" || projection.Secret {
				t.Errorf("observer exposed a protected field: %+v, %+v", value, projection)
			}
			if value.Label == "observer failure" {
				if !projection.Updated || value.Updated.ActorId == "" {
					t.Errorf("modified Update observer lacks audit: %+v, %+v", value, projection)
				}
				return observerErr
			}
			return nil
		},
	})
	client := root.WorkRecord()
	actor := &tenantActor{}
	admin := &tenantActor{super: true}
	create := func(label, tenant string) string {
		t.Helper()
		value, _, err := client.Create(ctx, admin, work_record.Model{Label: label, TenantId: tenant, Secret: "original"}, work_record.Projection{Label: true, TenantId: true, Secret: true})
		if err != nil || value.Id == "" {
			t.Fatalf("create fixture %q: %+v, %v", label, value, err)
		}
		return value.Id
	}
	alpha := create("local", "alpha")
	foreign := create("foreign", "beta")
	occupied := create("occupied", "alpha")
	update := func(id, label string) (work_record.Model, work_record.Projection, error) {
		return client.Update(ctx, actor, work_record.Model{Id: id, Label: label},
			work_record.Projection{Id: true, Label: true})
	}
	if value, visible, err := client.Update(ctx, actor, work_record.Model{Id: alpha, Secret: "guess"},
		work_record.Projection{Secret: true}); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || value.Secret != "" || visible.Secret {
		t.Errorf("Update of an unreadable field returned %+v %+v %v", value, visible, err)
	}
	if _, _, err := update(alpha, "application rejected"); !errors.Is(err, deniedRewrite) {
		t.Errorf("Update veto returned %v", err)
	}
	if _, _, err := update(alpha, "invalid rewrite"); coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
		t.Errorf("Update of a rewritten empty required field returned %v", err)
	}
	if _, _, err := update(foreign, "actor authority changed"); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Errorf("Update actor rewrite returned %v", err)
	}
	actor.super = false
	for _, id := range []string{"000000000000000000000099", foreign} {
		value, visible, err := update(id, "outside")
		if coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound || visible.Label || value.Id != "" {
			t.Errorf("missing or out-of-scope Update returned %+v %+v %v", value, visible, err)
		}
	}
	value, visible, err := update(alpha, "local")
	if err != nil || value.Label != "local" || visible.Updated || visible.Secret || readStored(alpha).updater != "" {
		t.Fatalf("unchanged Update returned %+v %+v %v", value, visible, err)
	}
	if _, _, err := update(alpha, "occupied"); err == nil || errors.Is(err, mutation.ErrUnknownOutcome) {
		t.Fatalf("duplicate-key rejection returned %v", err)
	}
	if got := readStored(alpha); got.label != "local" || got.updater != "" {
		t.Fatalf("rejected Update changed row: %+v", got)
	}
	value, visible, err = update(alpha, "rewrite update")
	var postCommit *mutation.PostCommitError
	if !errors.As(err, &postCommit) || !errors.Is(err, observerErr) || value.Label != "observer failure" || !visible.Updated || visible.Secret {
		t.Fatalf("modified Update returned %+v %+v %v", value, visible, err)
	}
	if got := readStored(alpha); got.label != "observer failure" || got.updater != actor.GetActorId() {
		t.Fatalf("modified Update was not durable: %+v", got)
	}
	if got := readStored(foreign); got.label != "foreign" || got.updater != "" {
		t.Fatalf("out-of-scope Update changed row: %+v", got)
	}
	if got := readStored(occupied); got.label != "occupied" || got.updater != "" {
		t.Fatalf("conflicting Update changed unique-key owner: %+v", got)
	}
	result, _, err := client.SelectById(ctx, admin, work_record.SelectByIdQuery{Id: alpha}, work_record_api.NewProjection(true))
	if err != nil || result.Secret != "original" || result.TenantId != "alpha" {
		t.Fatalf("stored protected result was %+v %v", result, err)
	}
	if len(observed) != 5 || observed[0] != coded_error.CodeNotFound || observed[1] != coded_error.CodeNotFound ||
		observed[2] != "" || observed[3] == "" || observed[4] != "" {
		t.Errorf("observer outcomes: %v", observed)
	}
}

func TestStoreEngineContractTypedMutationLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	callbackErr := errors.New("typed observer failed")
	var mode string
	var observed []mutation.Outcome
	root, readStored, _, _ := bindContractOptionsFixture(t, ctx, &api.ClientOptions{WorkRecord: work_record_api.ClientOptions{Mutation: &work_record_api.MutationHooks{
		Before: func(_ context.Context, actor permissions.Actor, request work_record_api.MutationRequest) (work_record_api.MutationRequest, error) {
			switch mode {
			case "reject rewritten field":
				request.Operations[0] = workFields.Field_Secret().Set("protected")
			case "reject actor change":
				actor.(*tenantActor).super = true
			}
			return request, nil
		},
		After: func(_ context.Context, _ permissions.Actor, request work_record_api.MutationRequest, result mutation.Result, err error) error {
			if !result.CountsKnown || err != nil {
				t.Errorf("observer received unacknowledged outcome: %+v %v", result, err)
			}
			observed = append(observed, result.Outcome)
			if mode == "fail after commit" {
				request.Operations[0] = workFields.Field_Secret().Set("observer attempted rewrite")
				return callbackErr
			}
			return nil
		},
	}}})
	client, err := work_record_api.AsMutationClient(root.WorkRecord())
	if err != nil {
		t.Fatal(err)
	}
	admin, actor := &tenantActor{super: true}, &tenantActor{}
	create := func(label, tenant string) string {
		t.Helper()
		value, _, err := client.Create(ctx, admin, work_record.Model{Label: label, TenantId: tenant}, work_record.Projection{Label: true, TenantId: true})
		if err != nil || value.Id == "" {
			t.Fatalf("create %q: %+v, %v", label, value, err)
		}
		return value.Id
	}
	visible, foreign := create("before mutation", "alpha"), create("outside mutation", "beta")
	request := work_record_api.MutationRequest{ID: visible, Operations: mutation.New(workFields.Field_Label().Set("after mutation"))}
	mode = "reject rewritten field"
	if result, err := client.Mutate(ctx, actor, request); result.Outcome != mutation.OutcomeRejected || !errors.Is(err, mutation.ErrUnauthorized) {
		t.Fatalf("protected rewrite returned %+v %v", result, err)
	}
	mode = "reject actor change"
	if result, err := client.Mutate(ctx, actor, request); result.Outcome != mutation.OutcomeRejected || !errors.Is(err, mutation.ErrUnauthorized) {
		t.Fatalf("actor rewrite returned %+v %v", result, err)
	}
	actor.super = false
	mode = ""
	outside := request
	outside.ID = foreign
	if result, err := client.Mutate(ctx, actor, outside); result != (mutation.Result{Outcome: mutation.OutcomeNotMatched, CountsKnown: true}) || err != nil {
		t.Fatalf("atomic scope miss returned %+v %v", result, err)
	}
	mode = "fail after commit"
	var postCommit *mutation.PostCommitError
	if result, err := client.Mutate(ctx, actor, request); result != (mutation.Result{Outcome: mutation.OutcomeModified, CountsKnown: true, MatchedCount: 1, ModifiedCount: 1}) ||
		!errors.As(err, &postCommit) || !errors.Is(err, callbackErr) {
		t.Fatalf("acknowledged mutation and callback returned %+v %v", result, err)
	}
	mode = ""
	if result, err := client.Mutate(ctx, actor, request); result != (mutation.Result{Outcome: mutation.OutcomeUnchanged, CountsKnown: true, MatchedCount: 1}) || err != nil {
		t.Fatalf("unchanged mutation returned %+v %v", result, err)
	}
	if got := readStored(visible); got.label != "after mutation" || got.updater != actor.GetActorId() {
		t.Errorf("acknowledged typed mutation left %+v", got)
	}
	if got := readStored(foreign); got.label != "outside mutation" || got.updater != "" {
		t.Errorf("scoped typed mutation changed foreign row: %+v", got)
	}
	if !slices.Equal(observed, []mutation.Outcome{mutation.OutcomeNotMatched, mutation.OutcomeModified, mutation.OutcomeUnchanged}) {
		t.Errorf("typed observers saw %v", observed)
	}
}

func TestStoreEngineContractSparseTransports(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	root, readStored, _, _ := bindContractFixture(t, ctx)
	actor := &tenantActor{}
	httpHandler, err := http_server.ServeMux(root, http_server.ServeMuxProps{
		ResolveActor: func(*http.Request) (permissions.Actor, error) { return actor, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	type record struct {
		Id        string
		Note      *string
		Sequences *[]int64
	}
	httpWrite := func(method, route, body string) record {
		t.Helper()
		response := httptest.NewRecorder()
		req := httptest.NewRequest(method, route, strings.NewReader(body)).WithContext(ctx)
		httpHandler.ServeHTTP(response, req)
		var result struct{ Data record }
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Data.Id == "" {
			t.Fatalf("%s %s returned %d %s", method, route, response.Code, response.Body.String())
		}
		return result.Data
	}
	const exact = int64(9007199254740993)
	viaHTTP := httpWrite(http.MethodPost, "/work/create", `{"data":{"label":"HTTP sparse","tenantId":"alpha","sequences":[9007199254740993]}}`)
	if viaHTTP.Note != nil || viaHTTP.Sequences == nil || !slices.Equal(*viaHTTP.Sequences, []int64{exact}) || readStored(viaHTTP.Id).notePresent {
		t.Errorf("HTTP sparse Create returned %+v or materialized note", viaHTTP)
	}
	patched := httpWrite(http.MethodPatch, "/work/update", fmt.Sprintf(`{"data":{"id":%q,"note":"","sequences":[0]}}`, viaHTTP.Id))
	if patched.Note == nil || *patched.Note != "" || patched.Sequences == nil || !slices.Equal(*patched.Sequences, []int64{0}) || !readStored(viaHTTP.Id).notePresent {
		t.Fatalf("HTTP explicit empty and zero returned %+v", patched)
	}

	server := mcp.NewServer(&mcp.Implementation{Name: "shared-transport", Version: "1"}, nil)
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
	session, err := mcp.NewClient(&mcp.Implementation{Name: "shared-transport-test", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	mcpWrite := func(name, data string) record {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: json.RawMessage(data)})
		if err != nil || result.IsError || len(result.Content) != 1 {
			t.Fatalf("%s returned %+v, %v", name, result, err)
		}
		content, ok := result.Content[0].(*mcp.TextContent)
		var decoded record
		if !ok || json.Unmarshal([]byte(content.Text), &decoded) != nil || decoded.Id == "" {
			t.Fatalf("invalid %s content: %+v", name, result.Content)
		}
		return decoded
	}
	viaMCP := mcpWrite("create_work_record", `{"data":{"label":"MCP sparse","tenantId":"alpha","sequences":[9.007199254740993e15]}}`)
	if viaMCP.Note != nil || viaMCP.Sequences == nil || !slices.Equal(*viaMCP.Sequences, []int64{exact}) || readStored(viaMCP.Id).notePresent {
		t.Errorf("MCP sparse Create returned %+v or materialized note", viaMCP)
	}
	changed := mcpWrite("update_work_record", fmt.Sprintf(`{"data":{"id":%q,"note":"","sequences":[-9223372036854775808]}}`, viaMCP.Id))
	if changed.Note == nil || *changed.Note != "" || changed.Sequences == nil || !slices.Equal(*changed.Sequences, []int64{-9223372036854775808}) || !readStored(viaMCP.Id).notePresent {
		t.Fatalf("MCP explicit empty and int64 Update returned %+v", changed)
	}
	client := root.WorkRecord()
	final, _, err := client.SelectById(ctx, actor, work_record.SelectByIdQuery{Id: viaMCP.Id}, work_record_api.NewProjection(true))
	if err != nil || !slices.Equal(final.Sequences, []int64{-9223372036854775808}) || final.Label != "MCP sparse" || final.TenantId != "alpha" {
		t.Fatalf("MCP sparse Update changed unrelated fields or rounded an integer: %+v, %v", final, err)
	}
}

func TestStoreEngineContractCommonRootOptions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	observed := 0
	options := api.ClientOptions{
		WorkRecord: work_record_api.ClientOptions{Hooks: []work_record_api.Hooks{{
			OnBeforeUpdate: func(_ context.Context, _ permissions.Actor, m work_record.Model, p work_record.Projection) (work_record.Model, work_record.Projection, error) {
				m.Label = "configured lifecycle"
				return m, p, nil
			},
			OnUpdate: func(_ context.Context, _ permissions.Actor, m work_record.Model, p work_record.Projection, err error) error {
				if err != nil || !p.Updated || m.Label != "configured lifecycle" {
					t.Fatalf("configured completion received %+v %+v %v", m, p, err)
				}
				observed++
				return nil
			},
		}}},
	}
	root, readStored, _, mutated := bindContractOptionsFixture(t, ctx, &options)
	if mutated {
		t.Fatal("root options exposed typed mutation without an explicit opt-in")
	}
	actor := &tenantActor{}
	client := root.WorkRecord()
	created, _, err := client.Create(ctx, actor, work_record.Model{Label: "options", TenantId: "alpha"}, work_record.Projection{Label: true, TenantId: true})
	if err != nil || created.Id == "" {
		t.Fatalf("options fixture Create returned %+v %v", created, err)
	}
	updated, _, err := client.Update(ctx, actor, work_record.Model{Id: created.Id, Label: "before rewrite"}, work_record.Projection{Label: true})
	if err != nil || updated.Label != "configured lifecycle" || observed != 1 {
		t.Fatalf("configured Update returned %+v %v with %d observers", updated, err, observed)
	}
	if got := readStored(created.Id); got.label != "configured lifecycle" || got.updater != actor.GetActorId() {
		t.Fatalf("configured Update left %+v", got)
	}
}

func TestStoreEngineContractPhysicalOnlyIndex(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	root, _, _, _ := bindContractFixture(t, ctx)
	client := root.PhysicalRecord()
	if _, exposesLookup := reflect.TypeOf(client).MethodByName("SelectByByKey"); exposesLookup {
		t.Fatal("physical-only index generated an optional lookup")
	}
	actor := &tenantActor{super: true}
	create := func() (physical_record.Model, physical_record.Projection, error) {
		return client.Create(ctx, actor, physical_record.Model{Key: "unique value"}, physical_record.Projection{Key: true})
	}
	first, _, err := create()
	if err != nil || first.Id == "" {
		t.Fatalf("first indexed write returned %+v, %v", first, err)
	}
	if _, _, err := create(); err == nil || errors.Is(err, mutation.ErrUnknownOutcome) {
		t.Fatalf("physical constraint returned %v for a duplicate", err)
	}
	result, _, err := client.Search(ctx, actor, physical_record.WhereClause{}, physical_record_api.QueryOptions{})
	if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Id != first.Id {
		t.Fatalf("physical index storage verification returned %+v, %v", result, err)
	}
}
