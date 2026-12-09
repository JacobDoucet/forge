package api_test

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/mcp_register"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/work_record_api"
	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMixedMCPReads(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	root, stores := newMixedReadFixture(t, ctx, api.PostgresClientOptions{WorkRecord: work_record_api.PostgresClientOptions{Hooks: []work_record_api.Hooks{{
		OnDelete: func(_ context.Context, _ permissions.Actor, id string, err error) error {
			if id == mixedReadSecondID {
				return coded_error.NewUnauthorizedError("fixture veto")
			}
			return err
		},
	}}}})
	server := mcp.NewServer(&mcp.Implementation{Name: "forge-mixed-fixture", Version: "1"}, nil)
	if err := mcp_register.RegisterTools(server, root, mcp_register.RegisterProps{
		ResolveActor: func(context.Context) (permissions.Actor, error) { return &tenantActor{}, nil },
	}); err != nil {
		t.Fatal(err)
	}

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	mcpClient := mcp.NewClient(&mcp.Implementation{Name: "forge-mixed-test-client", Version: "1"}, nil)
	session, err := mcpClient.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	wantNames := []string{
		"create_work_record", "delete_work_record",
		"get_audit_record", "get_directory_record", "get_profile_record", "get_work_record",
		"search_audit_records", "search_directory_records", "search_profile_records", "search_work_records",
		"update_work_record",
	}
	if !slices.Equal(names, wantNames) {
		t.Fatalf("registered tools %v, want %v", names, wantNames)
	}

	call := func(t *testing.T, name string, arguments map[string]any, wantError string) string {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
		if err != nil {
			t.Fatalf("tool %s transport error: %v", name, err)
		}
		if len(result.Content) != 1 {
			t.Fatalf("tool %s returned %d content items", name, len(result.Content))
		}
		content, ok := result.Content[0].(*mcp.TextContent)
		if !ok || result.IsError != (wantError != "") {
			t.Fatalf("tool %s returned unexpected content and error flag: %+v", name, result)
		}
		if wantError != "" && !strings.Contains(content.Text, wantError) {
			t.Fatalf("tool %s returned %q, want error containing %q", name, content.Text, wantError)
		}
		if wantError == "" {
			var payload any
			if err := json.Unmarshal([]byte(content.Text), &payload); err != nil ||
				!reflect.DeepEqual(result.StructuredContent, payload) {
				t.Fatalf("tool %s returned differing text and structured payloads: %s, %+v, %v", name, content.Text, result.StructuredContent, err)
			}
		}
		return content.Text
	}

	type pageResponse struct {
		Data        []map[string]map[string]any
		Total, Skip int
	}
	for _, adapter := range []struct{ get, search, model string }{
		{"get_work_record", "search_work_records", "workRecord"},
		{"get_directory_record", "search_directory_records", "directoryRecord"},
	} {
		t.Run(adapter.model, func(t *testing.T) {
			result := call(t, adapter.get, map[string]any{"id": mixedReadFirstID}, "")
			var record map[string]any
			if err := json.Unmarshal([]byte(result), &record); err != nil ||
				record["id"] != mixedReadFirstID || record["label"] != "alpha-a" {
				t.Fatalf("lookup returned %s, decode error %v", result, err)
			}
			if _, exposed := record["secret"]; exposed {
				t.Fatalf("lookup disclosed a protected field: %s", result)
			}
			call(t, adapter.get, map[string]any{"id": mixedReadForeignID}, "NOT_FOUND")

			result = call(t, adapter.search, map[string]any{
				"query": map[string]any{"labelEq": "alpha-b"},
				"limit": 1,
			}, "")
			var page pageResponse
			if err := json.Unmarshal([]byte(result), &page); err != nil || page.Total != 1 || page.Skip != 0 ||
				len(page.Data) != 1 || page.Data[0][adapter.model]["id"] != mixedReadSecondID ||
				page.Data[0][adapter.model]["label"] != "alpha-b" {
				t.Fatalf("filtered search returned %s, decode error %v", result, err)
			}
			if _, exposed := page.Data[0][adapter.model]["secret"]; exposed {
				t.Fatalf("filtered search disclosed a protected field: %s", result)
			}

			result = call(t, adapter.search, map[string]any{"limit": 1, "skip": 1}, "")
			page = pageResponse{}
			if err := json.Unmarshal([]byte(result), &page); err != nil || page.Total != 2 || page.Skip != 1 ||
				len(page.Data) != 1 || page.Data[0][adapter.model]["tenantId"] != "alpha" {
				t.Fatalf("scoped search page returned %s, decode error %v", result, err)
			}
		})
	}
	call(t, "get_work_record", map[string]any{"id": "invalid-id"}, "INVALID_REQUEST")
	call(t, "get_directory_record", map[string]any{"id": "invalid-id"}, "not a valid ObjectID")
	call(t, "search_work_records", map[string]any{"query": map[string]any{"secretEq": "hidden"}}, "UNAUTHORIZED")

	t.Run("auditRecord native arrays", func(t *testing.T) {
		kept := []any{"kept", "", "kept"}
		assertRecord := func(record map[string]any, id string, tags []any) {
			t.Helper()
			if _, protected := record["samples"]; protected || record["id"] != id || record["tenantId"] != "alpha" ||
				!reflect.DeepEqual(record["tags"], tags) {
				t.Fatalf("audit tool record = %+v, want authorized tag list %v for %s", record, tags, id)
			}
		}
		for _, tc := range []struct {
			id   string
			tags []any
		}{
			{mixedReadFirstID, []any{}},
			{mixedReadSecondID, []any{}},
			{mixedReadArrayID, kept},
		} {
			result := call(t, "get_audit_record", map[string]any{"id": tc.id}, "")
			var record map[string]any
			if err := json.Unmarshal([]byte(result), &record); err != nil {
				t.Fatalf("audit lookup returned %s, decode error %v", result, err)
			}
			assertRecord(record, tc.id, tc.tags)
		}
		for _, tc := range []struct {
			query       map[string]any
			id          string
			total, skip int
			tags        []any
		}{
			{map[string]any{"tagsEq": "kept"}, mixedReadArrayID, 1, 0, kept},
			{map[string]any{"tagsEmpty": true}, mixedReadSecondID, 2, 1, []any{}},
		} {
			result := call(t, "search_audit_records", map[string]any{
				"query": tc.query, "limit": 1, "skip": tc.skip,
			}, "")
			var page pageResponse
			if err := json.Unmarshal([]byte(result), &page); err != nil || page.Total != tc.total ||
				page.Skip != tc.skip || len(page.Data) != 1 {
				t.Fatalf("audit search returned %s, decode error %v", result, err)
			}
			assertRecord(page.Data[0]["auditRecord"], tc.id, tc.tags)
		}
		call(t, "get_audit_record", map[string]any{"id": mixedReadForeignID}, "NOT_FOUND")
		call(t, "get_audit_record", map[string]any{"id": "invalid-id"}, "INVALID_REQUEST")
		call(t, "search_audit_records", map[string]any{"query": map[string]any{"samplesEq": 7}}, "UNAUTHORIZED")
	})
	t.Run("profileRecord scalar maps", func(t *testing.T) {
		literal := map[string]any{"$key": "kept", "literal.key": ""}
		assertRecord := func(record map[string]any, id string, labels map[string]any) {
			t.Helper()
			_, privateCounts := record["counts"]
			_, privateSecret := record["secret"]
			if privateCounts || privateSecret || record["id"] != id || record["tenantId"] != "alpha" ||
				!reflect.DeepEqual(record["labels"], labels) {
				t.Fatalf("profile tool record = %+v, want authorized labels %v for %s", record, labels, id)
			}
		}
		for _, tc := range []struct {
			id     string
			labels map[string]any
		}{
			{mixedReadFirstID, map[string]any{}},
			{mixedReadSecondID, map[string]any{}},
			{mixedReadMapID, literal},
		} {
			result := call(t, "get_profile_record", map[string]any{"id": tc.id}, "")
			var record map[string]any
			if err := json.Unmarshal([]byte(result), &record); err != nil {
				t.Fatalf("profile lookup returned %s, decode error %v", result, err)
			}
			assertRecord(record, tc.id, tc.labels)
		}
		for _, tc := range []struct {
			filter, id  string
			total, skip int
			labels      map[string]any
		}{
			{"matched", mixedReadMapID, 1, 0, literal},
			{"blank", mixedReadSecondID, 2, 1, map[string]any{}},
		} {
			result := call(t, "search_profile_records", map[string]any{
				"query": map[string]any{"labelEq": tc.filter}, "limit": 1, "skip": tc.skip,
			}, "")
			var page pageResponse
			if err := json.Unmarshal([]byte(result), &page); err != nil || page.Total != tc.total ||
				page.Skip != tc.skip || len(page.Data) != 1 {
				t.Fatalf("profile search returned %s, decode error %v", result, err)
			}
			assertRecord(page.Data[0]["profileRecord"], tc.id, tc.labels)
		}
		call(t, "get_profile_record", map[string]any{"id": mixedReadForeignID}, "NOT_FOUND")
		call(t, "get_profile_record", map[string]any{"id": "invalid-id"}, "INVALID_REQUEST")
		call(t, "search_profile_records", map[string]any{"query": map[string]any{"secretEq": "hidden"}}, "UNAUTHORIZED")
	})
	t.Run("workRecord scalar Create", func(t *testing.T) {
		const tool = "create_work_record"
		for _, invalid := range []struct {
			data map[string]any
			code string
		}{
			{map[string]any{"tenantId": "alpha"}, "INVALID_REQUEST"},
			{map[string]any{"id": mixedReadFirstID, "label": "forged", "tenantId": "alpha"}, "INVALID_REQUEST"},
			{map[string]any{"label": "foreign create", "tenantId": "beta"}, "UNAUTHORIZED"},
		} {
			call(t, tool, map[string]any{"data": invalid.data}, invalid.code)
		}

		work := stores["work"]
		table := pgx.Identifier{work.Schema, "records"}.Sanitize()
		for _, tc := range []struct {
			label       string
			secretGiven bool
		}{
			{"mcp-omitted-secret", false}, {"mcp-empty-secret", true},
		} {
			input := map[string]any{"label": tc.label, "tenantId": "alpha", "created": map[string]any{"actorId": "forged"}}
			if tc.secretGiven {
				input["secret"] = ""
			}
			result := call(t, tool, map[string]any{"data": input}, "")
			var record map[string]any
			err := json.Unmarshal([]byte(result), &record)
			id, _ := record["id"].(string)
			created, _ := record["created"].(map[string]any)
			_, exposed := record["secret"]
			if err != nil || len(id) != 24 || record["label"] != tc.label || record["tenantId"] != "alpha" ||
				created["actorId"] != (&tenantActor{}).GetActorId() || exposed {
				t.Fatalf("MCP Create returned %s, decode error %v", result, err)
			}
			var label, tenant, secret, actorID string
			var storedPresent bool
			err = work.Pool.QueryRow(ctx, `SELECT label,"tenantId",secret IS NOT NULL,COALESCE(secret,''),created->>'actorId' FROM `+table+" WHERE id=$1", id).
				Scan(&label, &tenant, &storedPresent, &secret, &actorID)
			if err != nil || label != tc.label || tenant != "alpha" || storedPresent != tc.secretGiven || secret != "" ||
				actorID != (&tenantActor{}).GetActorId() {
				t.Errorf("MCP Create stored %q, tenant %q, secret %q with presence %t, actor %q and error %v", label, tenant, secret, storedPresent, actorID, err)
			}
			lookup := call(t, "get_work_record", map[string]any{"id": id}, "")
			var selected map[string]any
			err = json.Unmarshal([]byte(lookup), &selected)
			_, exposed = selected["secret"]
			if err != nil || selected["id"] != id || selected["label"] != tc.label || exposed {
				t.Fatalf("MCP lookup after Create returned %s, decode error %v", lookup, err)
			}
		}
		var count int
		if err := work.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != 5 {
			t.Fatalf("work schema stored %d rows after accepted and rejected MCP requests: %v", count, err)
		}
	})
	t.Run("workRecord scalar Update", func(t *testing.T) {
		const tool = "update_work_record"
		created := call(t, "create_work_record", map[string]any{"data": map[string]any{
			"label": "mcp-update-source", "tenantId": "alpha", "secret": "original",
		}}, "")
		var source struct{ Id string }
		if err := json.Unmarshal([]byte(created), &source); err != nil || len(source.Id) != 24 {
			t.Fatalf("MCP Update fixture returned %s, decode error %v", created, err)
		}
		id := source.Id
		for _, invalid := range []struct {
			data map[string]any
			code string
		}{
			{map[string]any{"label": "omitted id"}, "INVALID_REQUEST"},
			{map[string]any{"id": "invalid", "label": "malformed id"}, "INVALID_REQUEST"},
			{map[string]any{"id": mixedReadForeignID, "label": "outside scope"}, "NOT_FOUND"},
			{map[string]any{"id": "000000000000000000000099", "label": "missing row"}, "NOT_FOUND"},
			{map[string]any{"id": id, "secret": "read-protected target"}, "UNAUTHORIZED"},
		} {
			call(t, tool, map[string]any{"data": invalid.data}, invalid.code)
		}
		patch := map[string]any{"data": map[string]any{
			"id": id, "label": "mcp-patched", "tenantId": "beta",
			"created": map[string]any{"actorId": "forged"}, "updated": map[string]any{"actorId": "forged"},
		}}
		result := call(t, tool, patch, "")
		var record map[string]any
		err := json.Unmarshal([]byte(result), &record)
		trace, _ := record["updated"].(map[string]any)
		actorID := (&tenantActor{}).GetActorId()
		if err != nil || len(record) != 4 || record["id"] != id || record["label"] != "mcp-patched" ||
			trace["actorId"] != actorID || !reflect.DeepEqual(record["updatedByWorker"], trace) {
			t.Fatalf("MCP Update returned %s, decode error %v", result, err)
		}

		work := stores["work"]
		table := pgx.Identifier{work.Schema, "records"}.Sanitize()
		readStored := func() string {
			t.Helper()
			var label, tenant, secret, creator, updater, traceJSON string
			err := work.Pool.QueryRow(ctx, `SELECT label,"tenantId",secret,created->>'actorId',updated->>'actorId',updated::text FROM `+table+" WHERE id=$1", id).
				Scan(&label, &tenant, &secret, &creator, &updater, &traceJSON)
			if err != nil || label != "mcp-patched" || tenant != "alpha" || secret != "original" || creator != actorID || updater != actorID {
				t.Fatalf("MCP Update stored %q, tenant %q, secret %q, creator %q, updater %q and error %v", label, tenant, secret, creator, updater, err)
			}
			return traceJSON
		}
		storedTrace := readStored()
		unchanged := call(t, tool, patch, "")
		var unchangedRecord map[string]any
		if err := json.Unmarshal([]byte(unchanged), &unchangedRecord); err != nil ||
			!reflect.DeepEqual(unchangedRecord, map[string]any{"id": id, "label": "mcp-patched"}) {
			t.Fatalf("unchanged MCP Update returned %s, decode error %v", unchanged, err)
		}
		if got := readStored(); got != storedTrace {
			t.Fatalf("unchanged MCP Update changed trace from %s to %s", storedTrace, got)
		}
		lookup := call(t, "get_work_record", map[string]any{"id": id}, "")
		var selected map[string]any
		err = json.Unmarshal([]byte(lookup), &selected)
		_, exposed := selected["secret"]
		if err != nil || selected["id"] != id || selected["label"] != "mcp-patched" || selected["tenantId"] != "alpha" || exposed {
			t.Fatalf("MCP lookup after Update returned %s, decode error %v", lookup, err)
		}
	})
	t.Run("workRecord scalar Delete", func(t *testing.T) {
		const tool = "delete_work_record"
		for _, invalid := range []struct{ id, code string }{
			{"", "INVALID_REQUEST"},
			{"invalid", "INVALID_REQUEST"},
			{mixedReadForeignID, "NOT_FOUND"},
			{"000000000000000000000099", "NOT_FOUND"},
			{mixedReadSecondID, "UNAUTHORIZED"},
		} {
			call(t, tool, map[string]any{"id": invalid.id}, invalid.code)
		}

		created := call(t, "create_work_record", map[string]any{"data": map[string]any{
			"label": "mcp-delete-source", "tenantId": "alpha",
		}}, "")
		var source struct{ Id string }
		if err := json.Unmarshal([]byte(created), &source); err != nil || len(source.Id) != 24 {
			t.Fatalf("MCP Delete fixture returned %s, decode error %v", created, err)
		}
		id := source.Id
		arguments := map[string]any{"id": id}
		result := call(t, tool, arguments, "")
		var acknowledgement map[string]any
		if err := json.Unmarshal([]byte(result), &acknowledgement); err != nil ||
			!reflect.DeepEqual(acknowledgement, map[string]any{"ok": true, "id": id}) {
			t.Fatalf("MCP Delete returned %s, decode error %v", result, err)
		}
		call(t, tool, arguments, "NOT_FOUND")
		call(t, "get_work_record", arguments, "NOT_FOUND")

		work := stores["work"]
		table := pgx.Identifier{work.Schema, "records"}.Sanitize()
		for _, row := range []struct {
			id   string
			want bool
		}{
			{id, false}, {mixedReadForeignID, true}, {mixedReadSecondID, true},
		} {
			var exists bool
			err := work.Pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM "+table+" WHERE id=$1)", row.id).Scan(&exists)
			if err != nil || exists != row.want {
				t.Fatalf("stored row %s exists = %t with error %v, want %t", row.id, exists, err, row.want)
			}
		}
	})
}
