package api_test

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/audit_record_api"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/mcp_register"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/profile_record_api"
	"example.com/forge-bootstrap-fixture/generated/work_record_api"
	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMixedMCPReads(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	vetoDelete := func(_ context.Context, _ permissions.Actor, id string, err error) error {
		if id == mixedReadSecondID {
			return coded_error.NewUnauthorizedError("fixture veto")
		}
		return err
	}
	root, stores := newMixedReadFixture(t, ctx, api.PostgresClientOptions{
		WorkRecord:    work_record_api.PostgresClientOptions{Hooks: []work_record_api.Hooks{{OnDelete: vetoDelete}}},
		AuditRecord:   audit_record_api.PostgresClientOptions{Hooks: []audit_record_api.Hooks{{OnDelete: vetoDelete}}},
		ProfileRecord: profile_record_api.PostgresClientOptions{Hooks: []profile_record_api.Hooks{{OnDelete: vetoDelete}}},
	})
	server := mcp.NewServer(&mcp.Implementation{Name: "forge-mixed-fixture", Version: "1"}, nil)
	var superReader atomic.Bool
	if err := mcp_register.RegisterTools(server, root, mcp_register.RegisterProps{
		ResolveActor: func(context.Context) (permissions.Actor, error) {
			return &tenantActor{super: superReader.Load()}, nil
		},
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
		"create_audit_record", "create_packing_note", "create_profile_record", "create_work_record",
		"delete_audit_record", "delete_profile_record", "delete_work_record",
		"get_audit_record", "get_directory_record", "get_profile_record", "get_work_record",
		"search_audit_records", "search_directory_records", "search_profile_records", "search_work_records",
		"update_audit_record", "update_packing_note", "update_profile_record", "update_work_record",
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
	t.Run("exact int64 Search operand", func(t *testing.T) {
		if result := call(t, "search_work_records", nil, ""); !strings.Contains(result, `"total":2`) {
			t.Fatalf("MCP Search without arguments returned %s", result)
		}
		const low = "000000000000000000000010"
		const high = "000000000000000000000011"
		audit := stores["audit"]
		table := pgx.Identifier{audit.Schema, "records"}.Sanitize()
		if _, err := audit.Pool.Exec(ctx, "INSERT INTO "+table+
			` (id,label,"tenantId",samples) VALUES ($1,'exact low','alpha',$3),($2,'exact high','alpha',$4)`,
			low, high, []int64{9007199254740992}, []int64{9007199254740993}); err != nil {
			t.Fatal(err)
		}
		superReader.Store(true)
		defer superReader.Store(false)
		for _, value := range []json.Number{"9007199254740993", "9.007199254740993e15"} {
			result := call(t, "search_audit_records", map[string]any{
				"query": map[string]any{"idIn": []string{low, high}, "samplesEq": value},
				"limit": json.Number("1.0"),
			}, "")
			var page pageResponse
			if err := json.Unmarshal([]byte(result), &page); err != nil || page.Total != 1 ||
				len(page.Data) != 1 || page.Data[0]["auditRecord"]["id"] != high ||
				!strings.Contains(result, "9007199254740993") {
				t.Fatalf("MCP Search rounded an exact int64 operand: %s, decode error %v", result, err)
			}
		}
		call(t, "search_audit_records", map[string]any{"query": map[string]any{
			"idIn": []string{low, high}, "samplesEq": json.Number("9007199254740993.1"),
		}}, "INVALID_REQUEST")
	})
	for _, tc := range []struct {
		model, table, field, protected       string
		empty, replacement, secret, overflow any
	}{
		{
			model: "audit_record", table: "records", field: "tags", protected: "samples",
			empty: []any{}, replacement: []any{"mcp-array", "", "mcp-array"},
			secret:   []any{json.Number("9007199254740993"), json.Number("9223372036854775807"), json.Number("-9223372036854775808")},
			overflow: []any{json.Number("9223372036854775808")},
		},
		{
			model: "profile_record", table: "profile_records", field: "labels", protected: "counts",
			empty: map[string]any{}, replacement: map[string]any{"literal.key": "", "$literal": "kept"},
			secret:   map[string]any{"exact": json.Number("9007199254740993"), "min": json.Number("-9223372036854775808"), "max": json.Number("9223372036854775807")},
			overflow: map[string]any{"invalid": json.Number("9223372036854775808")},
		},
	} {
		t.Run(tc.model+" collection writes", func(t *testing.T) {
			create, update, remove, get := "create_"+tc.model, "update_"+tc.model, "delete_"+tc.model, "get_"+tc.model
			audit := stores["audit"]
			table := pgx.Identifier{audit.Schema, tc.table}.Sanitize()
			field := pgx.Identifier{tc.field}.Sanitize()
			protected := pgx.Identifier{tc.protected}.Sanitize()
			actorID := (&tenantActor{}).GetActorId()
			record := func(payload string) map[string]any {
				t.Helper()
				var value map[string]any
				err := json.Unmarshal([]byte(payload), &value)
				if _, exposed := value[tc.protected]; err != nil || exposed {
					t.Fatalf("collection write or read returned %s, decode error %v", payload, err)
				}
				return value
			}
			checkStored := func(id, wantLabel string, want any) string {
				t.Helper()
				var display []byte
				var label, tenant, secret, trace string
				err := audit.Pool.QueryRow(ctx, `SELECT label,"tenantId",to_jsonb(`+field+")::text,to_jsonb("+protected+
					")::text,COALESCE(updated::text,'') FROM "+table+" WHERE id=$1", id).
					Scan(&label, &tenant, &display, &secret, &trace)
				var stored any
				if display != nil {
					if err := json.Unmarshal(display, &stored); err != nil {
						t.Fatal(err)
					}
				}
				var storedProtected any
				decoder := json.NewDecoder(strings.NewReader(secret))
				decoder.UseNumber()
				if decodeErr := decoder.Decode(&storedProtected); decodeErr != nil {
					t.Fatalf("decode stored protected fixture value: %v, query error %v", decodeErr, err)
				}
				if err != nil || label != wantLabel || tenant != "alpha" ||
					!reflect.DeepEqual(stored, want) || !reflect.DeepEqual(storedProtected, tc.secret) {
					t.Fatalf("stored collection has label %q, tenant %q, value %#v, protected fixture value %q and error %v",
						label, tenant, stored, secret, err)
				}
				return trace
			}
			for _, sample := range []struct {
				name string
				want any
			}{{"omitted", nil}, {"empty", tc.empty}} {
				label := "mcp-collection-" + sample.name
				data := map[string]any{"label": label, "tenantId": "alpha", tc.protected: tc.secret}
				if sample.want != nil {
					data[tc.field] = sample.want
				}
				value := record(call(t, create, map[string]any{"data": data}, ""))
				id, _ := value["id"].(string)
				trace, _ := value["created"].(map[string]any)
				selected, present := value[tc.field]
				if len(id) != 24 || value["label"] != label || trace["actorId"] != actorID ||
					present != (sample.want != nil) || !reflect.DeepEqual(selected, sample.want) {
					t.Fatalf("collection Create returned %+v", value)
				}
				if checkStored(id, label, sample.want) != "" {
					t.Fatal("collection Create wrote an update trace")
				}
			}
			call(t, create, map[string]any{"data": map[string]any{
				"label": "mcp-denied-collection", "tenantId": "beta", tc.field: tc.empty,
			}}, "UNAUTHORIZED")
			call(t, create, map[string]any{"data": map[string]any{
				"label": "mcp-denied-collection", "tenantId": "alpha", tc.protected: tc.overflow,
			}}, "INVALID_REQUEST")
			call(t, create, map[string]any{"data": map[string]any{
				"label": "mcp-denied-collection", "tenantId": "alpha", tc.field: true,
			}}, "validating")
			const label = "mcp-collection-source"
			created := record(call(t, create, map[string]any{"data": map[string]any{
				"label": label, "tenantId": "alpha", tc.field: tc.replacement, tc.protected: tc.secret,
			}}, ""))
			id, _ := created["id"].(string)
			if len(id) != 24 || !reflect.DeepEqual(created[tc.field], tc.replacement) {
				t.Fatalf("collection Update fixture Create returned %+v", created)
			}
			call(t, update, map[string]any{"data": map[string]any{"id": id, tc.protected: tc.secret}}, "UNAUTHORIZED")
			call(t, update, map[string]any{"data": map[string]any{"id": mixedReadForeignID, tc.field: tc.empty}}, "NOT_FOUND")
			if checkStored(id, label, tc.replacement) != "" {
				t.Fatal("rejected collection Update changed the stored trace")
			}
			const revised = "mcp-collection-patched"
			sparse := record(call(t, update, map[string]any{"data": map[string]any{"id": id, "label": revised, "tenantId": "beta"}}, ""))
			if _, selected := sparse[tc.field]; selected || sparse["label"] != revised {
				t.Fatalf("sparse Update returned %+v", sparse)
			}
			checkStored(id, revised, tc.replacement)
			for _, want := range []any{tc.empty, tc.replacement} {
				input := map[string]any{"data": map[string]any{"id": id, tc.field: want}}
				value := record(call(t, update, input, ""))
				trace, _ := value["updated"].(map[string]any)
				if value["id"] != id || !reflect.DeepEqual(value[tc.field], want) || trace["actorId"] != actorID {
					t.Fatalf("collection Update returned %+v", value)
				}
				storedTrace := checkStored(id, revised, want)
				retry := record(call(t, update, input, ""))
				if !reflect.DeepEqual(retry, map[string]any{"id": id, tc.field: want}) || checkStored(id, revised, want) != storedTrace {
					t.Fatalf("unchanged collection Update returned %+v or changed the stored trace", retry)
				}
				selected := record(call(t, get, map[string]any{"id": id}, ""))
				if selected["id"] != id || selected["tenantId"] != "alpha" || !reflect.DeepEqual(selected[tc.field], want) {
					t.Fatalf("collection lookup returned %+v", selected)
				}
			}
			call(t, remove, map[string]any{"id": mixedReadForeignID}, "NOT_FOUND")
			call(t, remove, map[string]any{"id": mixedReadSecondID}, "UNAUTHORIZED")
			arguments := map[string]any{"id": id}
			deleted := record(call(t, remove, arguments, ""))
			if !reflect.DeepEqual(deleted, map[string]any{"ok": true, "id": id}) {
				t.Fatalf("collection Delete returned %+v", deleted)
			}
			call(t, get, arguments, "NOT_FOUND")
			call(t, remove, arguments, "NOT_FOUND")
			var removed, kept, deniedCreates int
			err := audit.Pool.QueryRow(ctx, "SELECT count(*) FILTER (WHERE id=$1), count(*) FILTER (WHERE id IN ($2,$3)), "+
				"count(*) FILTER (WHERE label=$4) FROM "+table,
				id, mixedReadForeignID, mixedReadSecondID, "mcp-denied-collection").Scan(&removed, &kept, &deniedCreates)
			if err != nil || removed != 0 || kept != 2 || deniedCreates != 0 {
				t.Fatalf("collection storage after Delete has target=%d, preserved=%d and denied Create=%d, error %v",
					removed, kept, deniedCreates, err)
			}
		})
	}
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
