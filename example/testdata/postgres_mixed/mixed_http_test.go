package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/audit_record_api"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/http_server"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"example.com/forge-bootstrap-fixture/generated/profile_record_api"
	"example.com/forge-bootstrap-fixture/generated/work_record_api"
	"github.com/jackc/pgx/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	mixedReadFirstID   = "000000000000000000000001"
	mixedReadSecondID  = "000000000000000000000002"
	mixedReadForeignID = "000000000000000000000003"
	mixedReadArrayID   = "000000000000000000000004"
	mixedReadMapID     = "000000000000000000000005"
)

func newMixedReadFixture(t *testing.T, ctx context.Context, options api.PostgresClientOptions) (*api.CustomClient, postgres_schema.StoreBindings) {
	t.Helper()
	stores := postgres_search_fixture.Bindings(t, ctx, "mixed_read")
	directory := fixtureMongo(t, ctx)
	root, err := api.NewMixedStoreBackedClient(ctx, api.StoreBindings{
		"directory": api.BindMongoStore(directory),
		"work":      api.BindPostgresStore(stores["work"]),
		"audit":     api.BindPostgresStore(stores["audit"]),
	}, options)
	if err != nil {
		t.Fatal(err)
	}
	if err := postgres_schema.CreateStoreSchemas(ctx, stores); err != nil {
		t.Fatal(err)
	}
	work := stores["work"]
	table := pgx.Identifier{work.Schema, "records"}.Sanitize()
	if _, err := work.Pool.Exec(ctx, "INSERT INTO "+table+`(id,label,"tenantId",secret) VALUES
		($1,'alpha-a','alpha','hidden'),($2,'alpha-b','alpha','hidden'),($3,'foreign','beta','hidden')`,
		mixedReadFirstID, mixedReadSecondID, mixedReadForeignID); err != nil {
		t.Fatal(err)
	}
	audit := stores["audit"]
	auditTable := pgx.Identifier{audit.Schema, "records"}.Sanitize()
	if _, err := audit.Pool.Exec(ctx, "INSERT INTO "+auditTable+`(id,label,"tenantId",tags,samples) VALUES
		($1,'absent','alpha',NULL,ARRAY[7]),($2,'empty','alpha',ARRAY[]::text[],ARRAY[7]),
		($3,'foreign','beta',ARRAY['kept'],ARRAY[7]),($4,'populated','alpha',ARRAY['kept','','kept'],ARRAY[7])`,
		mixedReadFirstID, mixedReadSecondID, mixedReadForeignID, mixedReadArrayID); err != nil {
		t.Fatal(err)
	}
	profileTable := pgx.Identifier{audit.Schema, "profile_records"}.Sanitize()
	if _, err := audit.Pool.Exec(ctx, "INSERT INTO "+profileTable+`(id,label,"tenantId",secret,labels,counts,code) VALUES
		($1,'blank','alpha','hidden',NULL,'{"hidden":9007199254740993}',NULL),
		($2,'blank','alpha','hidden','{}','{"hidden":9007199254740993}',NULL),
		($3,'matched','beta','hidden','{"$key":"foreign"}','{"hidden":9007199254740993}','foreign-code'),
		($4,'matched','alpha','hidden','{"$key":"kept","literal.key":""}','{"hidden":9007199254740993}','profile-code')`,
		mixedReadFirstID, mixedReadSecondID, mixedReadForeignID, mixedReadMapID); err != nil {
		t.Fatal(err)
	}
	var documents []any
	for _, row := range []struct{ id, label, tenant string }{
		{mixedReadFirstID, "alpha-a", "alpha"}, {mixedReadSecondID, "alpha-b", "alpha"}, {mixedReadForeignID, "foreign", "beta"},
	} {
		id, err := primitive.ObjectIDFromHex(row.id)
		if err != nil {
			t.Fatal(err)
		}
		documents = append(documents, bson.M{"_id": id, "label": row.label, "tenantId": row.tenant, "secret": "hidden"})
	}
	if _, err := directory.Collection("records").InsertMany(ctx, documents); err != nil {
		t.Fatal(err)
	}
	return root, stores
}

func TestMixedHTTPReads(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	workSearches := 0
	vetoDelete := func(_ context.Context, _ permissions.Actor, id string, err error) error {
		if id == mixedReadSecondID {
			return coded_error.NewUnauthorizedError("fixture veto")
		}
		return err
	}
	root, stores := newMixedReadFixture(t, ctx, api.PostgresClientOptions{
		WorkRecord: work_record_api.PostgresClientOptions{Hooks: []work_record_api.Hooks{{
			OnSearch: func(_ context.Context, _ permissions.Actor, _ work_record_api.QueryResult, _ work_record_api.Projection, err error) error {
				workSearches++
				return err
			},
			OnDelete: vetoDelete,
		}}},
		AuditRecord:   audit_record_api.PostgresClientOptions{Hooks: []audit_record_api.Hooks{{OnDelete: vetoDelete}}},
		ProfileRecord: profile_record_api.PostgresClientOptions{Hooks: []profile_record_api.Hooks{{OnDelete: vetoDelete}}},
	})
	handler, err := http_server.ServeMux(root, http_server.ServeMuxProps{
		ResolveActor: func(*http.Request) (permissions.Actor, error) { return &tenantActor{}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	const search = `{"query":{"labelIn":["alpha-a","alpha-b","foreign"]},"sort":{"label":-1},
		"projection":{"id":true,"label":true,"secret":true},"limit":1,"skip":1}`
	const selectFields = `{"projection":{"id":true,"label":true,"secret":true}}`
	type pageResponse struct {
		Data        []map[string]map[string]any
		Total, Skip int
	}
	for _, adapter := range []struct {
		path, model, invalidIDCode string
		invalidIDStatus            int
	}{
		{"/work", "workRecord", string(coded_error.CodeInvalidRequest), http.StatusBadRequest},
		{"/directory", "directoryRecord", string(coded_error.CodeUnexpected), http.StatusInternalServerError},
	} {
		t.Run(adapter.model, func(t *testing.T) {
			page := request(http.MethodPost, adapter.path+"/search", search)
			var result pageResponse
			if err := json.Unmarshal(page.Body.Bytes(), &result); err != nil || page.Code != http.StatusOK ||
				page.Header().Get("Content-Type") != "application/json" ||
				result.Total != 2 || result.Skip != 1 || len(result.Data) != 1 ||
				!reflect.DeepEqual(result.Data[0][adapter.model], map[string]any{"id": mixedReadFirstID, "label": "alpha-a"}) {
				t.Fatalf("search returned %d %s, decode error %v", page.Code, page.Body.String(), err)
			}
			if adapter.path == "/work" && workSearches != 1 {
				t.Fatalf("HTTP Search invoked %d PostgreSQL Search hooks", workSearches)
			}
			query := request(http.MethodGet, adapter.path+"/search?label=alpha-b&Limit=1", "")
			result = pageResponse{}
			if err := json.Unmarshal(query.Body.Bytes(), &result); err != nil || query.Code != http.StatusOK ||
				result.Total != 1 || len(result.Data) != 1 || result.Data[0][adapter.model]["id"] != mixedReadSecondID {
				t.Fatalf("query string search returned %d %s, decode error %v", query.Code, query.Body.String(), err)
			}
			if _, exposed := result.Data[0][adapter.model]["secret"]; exposed {
				t.Fatalf("default projection included secret: %s", query.Body.String())
			}
			for _, lookup := range []struct{ path, id, label string }{
				{"/id/" + mixedReadFirstID, mixedReadFirstID, "alpha-a"}, {"/label/alpha-b", mixedReadSecondID, "alpha-b"},
			} {
				record := request(http.MethodPost, adapter.path+lookup.path, selectFields)
				payload := make(map[string]map[string]any)
				if err := json.Unmarshal(record.Body.Bytes(), &payload); err != nil || record.Code != http.StatusOK ||
					!reflect.DeepEqual(payload[adapter.model], map[string]any{"id": lookup.id, "label": lookup.label}) {
					t.Fatalf("lookup %s returned %d %s, decode error %v", lookup.path, record.Code, record.Body.String(), err)
				}
			}
			for _, failure := range []struct {
				path, body, code string
				status           int
			}{
				{"/id/" + mixedReadForeignID, selectFields, string(coded_error.CodeNotFound), http.StatusNotFound},
				{"/id/not-an-object-id", selectFields, adapter.invalidIDCode, adapter.invalidIDStatus},
				{"/search", `{"limit":1001}`, "MAX_LIMIT_1000", http.StatusBadRequest},
			} {
				got := request(http.MethodPost, adapter.path+failure.path, failure.body)
				if got.Code != failure.status || strings.TrimSpace(got.Body.String()) != failure.code {
					t.Fatalf("%s returned %d %q, want %d %q", failure.path, got.Code, got.Body.String(), failure.status, failure.code)
				}
			}
		})
	}
	for _, denied := range []string{
		`{"query":{"secretEq":"hidden"}}`,
		`{"sort":{"secret":1}}`,
	} {
		result := request(http.MethodPost, "/work/search", denied)
		if result.Code != http.StatusUnauthorized || strings.TrimSpace(result.Body.String()) != string(coded_error.CodeUnauthorized) {
			t.Fatalf("protected search %s returned %d %s", denied, result.Code, result.Body.String())
		}
	}
	t.Run("auditRecord native arrays", func(t *testing.T) {
		const arrayProjection = `{"projection":{"id":true,"tags":true,"samples":true}}`
		for _, tc := range []struct {
			id   string
			tags []any
		}{
			{mixedReadFirstID, []any{}},
			{mixedReadSecondID, []any{}},
			{mixedReadArrayID, []any{"kept", "", "kept"}},
		} {
			record := request(http.MethodPost, "/audit/id/"+tc.id, arrayProjection)
			var payload map[string]map[string]any
			if err := json.Unmarshal(record.Body.Bytes(), &payload); err != nil || record.Code != http.StatusOK ||
				!reflect.DeepEqual(payload["auditRecord"], map[string]any{"id": tc.id, "tags": tc.tags}) {
				t.Fatalf("audit lookup returned %d %s, decode error %v", record.Code, record.Body.String(), err)
			}
		}
		unselected := request(http.MethodPost, "/audit/id/"+mixedReadArrayID, `{"projection":{"id":true}}`)
		var payload map[string]map[string]any
		if err := json.Unmarshal(unselected.Body.Bytes(), &payload); err != nil || unselected.Code != http.StatusOK ||
			!reflect.DeepEqual(payload["auditRecord"], map[string]any{"id": mixedReadArrayID}) {
			t.Fatalf("unselected audit arrays returned %d %s, decode error %v", unselected.Code, unselected.Body.String(), err)
		}
		unique := request(http.MethodPost, "/audit/label/populated", arrayProjection)
		payload = nil
		if err := json.Unmarshal(unique.Body.Bytes(), &payload); err != nil || unique.Code != http.StatusOK ||
			!reflect.DeepEqual(payload["auditRecord"], map[string]any{"id": mixedReadArrayID, "tags": []any{"kept", "", "kept"}}) {
			t.Fatalf("unique audit lookup returned %d %s, decode error %v", unique.Code, unique.Body.String(), err)
		}
		for _, tc := range []struct {
			body, id    string
			total, skip int
			tags        []any
		}{
			{`{"query":{"tagsEq":"kept"},"projection":{"id":true,"tags":true,"samples":true},"limit":1}`, mixedReadArrayID, 1, 0, []any{"kept", "", "kept"}},
			{`{"query":{"tagsEmpty":true},"projection":{"id":true,"tags":true,"samples":true},"limit":1,"skip":1}`, mixedReadSecondID, 2, 1, []any{}},
		} {
			page := request(http.MethodPost, "/audit/search", tc.body)
			var result pageResponse
			if err := json.Unmarshal(page.Body.Bytes(), &result); err != nil || page.Code != http.StatusOK ||
				result.Total != tc.total || result.Skip != tc.skip || len(result.Data) != 1 ||
				!reflect.DeepEqual(result.Data[0]["auditRecord"], map[string]any{"id": tc.id, "tags": tc.tags}) {
				t.Fatalf("audit Search returned %d %s, decode error %v", page.Code, page.Body.String(), err)
			}
		}
		for _, failure := range []struct {
			path, body, code string
			status           int
		}{
			{"/audit/id/" + mixedReadForeignID, arrayProjection, "NOT_FOUND", http.StatusNotFound},
			{"/audit/search", `{"query":{"samplesEq":7}}`, "UNAUTHORIZED", http.StatusUnauthorized},
		} {
			got := request(http.MethodPost, failure.path, failure.body)
			if got.Code != failure.status || strings.TrimSpace(got.Body.String()) != failure.code {
				t.Fatalf("%s returned %d %s", failure.path, got.Code, got.Body.String())
			}
		}
	})
	t.Run("profileRecord scalar maps", func(t *testing.T) {
		const mapProjection = `{"projection":{"id":true,"labels":true,"counts":true}}`
		literal := map[string]any{"$key": "kept", "literal.key": ""}
		for _, tc := range []struct {
			id     string
			labels map[string]any
		}{
			{mixedReadFirstID, map[string]any{}},
			{mixedReadSecondID, map[string]any{}},
			{mixedReadMapID, literal},
		} {
			record := request(http.MethodPost, "/profiles/id/"+tc.id, mapProjection)
			var payload map[string]map[string]any
			if err := json.Unmarshal(record.Body.Bytes(), &payload); err != nil || record.Code != http.StatusOK ||
				!reflect.DeepEqual(payload["profileRecord"], map[string]any{"id": tc.id, "labels": tc.labels}) {
				t.Fatalf("profile lookup returned %d %s, decode error %v", record.Code, record.Body.String(), err)
			}
		}
		unselected := request(http.MethodPost, "/profiles/id/"+mixedReadMapID, `{"projection":{"id":true}}`)
		var payload map[string]map[string]any
		if err := json.Unmarshal(unselected.Body.Bytes(), &payload); err != nil || unselected.Code != http.StatusOK ||
			!reflect.DeepEqual(payload["profileRecord"], map[string]any{"id": mixedReadMapID}) {
			t.Fatalf("unselected profile maps returned %d %s, decode error %v", unselected.Code, unselected.Body.String(), err)
		}
		unique := request(http.MethodPost, "/profiles/code/profile-code", mapProjection)
		payload = nil
		if err := json.Unmarshal(unique.Body.Bytes(), &payload); err != nil || unique.Code != http.StatusOK ||
			!reflect.DeepEqual(payload["profileRecord"], map[string]any{"id": mixedReadMapID, "labels": literal}) {
			t.Fatalf("unique profile lookup returned %d %s, decode error %v", unique.Code, unique.Body.String(), err)
		}
		for _, tc := range []struct {
			body, id    string
			total, skip int
			labels      map[string]any
		}{
			{`{"query":{"labelEq":"matched"},"projection":{"id":true,"labels":true,"counts":true},"limit":1}`, mixedReadMapID, 1, 0, literal},
			{`{"query":{"labelEq":"blank"},"projection":{"id":true,"labels":true,"counts":true},"limit":1,"skip":1}`, mixedReadSecondID, 2, 1, map[string]any{}},
		} {
			page := request(http.MethodPost, "/profiles/search", tc.body)
			var result pageResponse
			if err := json.Unmarshal(page.Body.Bytes(), &result); err != nil || page.Code != http.StatusOK ||
				result.Total != tc.total || result.Skip != tc.skip || len(result.Data) != 1 ||
				!reflect.DeepEqual(result.Data[0]["profileRecord"], map[string]any{"id": tc.id, "labels": tc.labels}) {
				t.Fatalf("profile Search returned %d %s, decode error %v", page.Code, page.Body.String(), err)
			}
		}
		for _, failure := range []struct {
			path, body, code string
			status           int
		}{
			{"/profiles/id/" + mixedReadForeignID, mapProjection, "NOT_FOUND", http.StatusNotFound},
			{"/profiles/search", `{"query":{"secretEq":"hidden"}}`, "UNAUTHORIZED", http.StatusUnauthorized},
		} {
			got := request(http.MethodPost, failure.path, failure.body)
			if got.Code != failure.status || strings.TrimSpace(got.Body.String()) != failure.code {
				t.Fatalf("%s returned %d %s", failure.path, got.Code, got.Body.String())
			}
		}
		if response := request(http.MethodPost, "/directory/create", "{}"); response.Code != http.StatusNotFound {
			t.Fatalf("unexpected GET-only directory write route response: %d", response.Code)
		}
	})
	t.Run("auditRecord native-array Create", func(t *testing.T) {
		audit := stores["audit"]
		table := pgx.Identifier{audit.Schema, "records"}.Sanitize()
		for _, tc := range []struct {
			name, arrayField string
			tags             []string
		}{
			{name: "omitted"},
			{name: "empty", arrayField: `,"tags":[]`, tags: []string{}},
			{name: "populated", arrayField: `,"tags":["http-array","","http-array"]`, tags: []string{"http-array", "", "http-array"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				const sample = int64(9007199254740993)
				label := "http-array-create-" + tc.name
				body := fmt.Sprintf(`{"data":{"label":%q,"tenantId":"alpha","samples":[%d]%s}}`, label, sample, tc.arrayField)
				response := request(http.MethodPost, "/audit/create", body)
				var payload struct {
					Data struct {
						Id, Label, TenantId string
						Tags                *[]string
						Samples             json.RawMessage
						Created             struct{ ActorId string }
					}
				}
				if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || response.Code != http.StatusOK ||
					response.Header().Get("Content-Type") != "application/json" || len(payload.Data.Id) != 24 ||
					payload.Data.Label != label || payload.Data.TenantId != "alpha" || len(payload.Data.Samples) != 0 ||
					payload.Data.Created.ActorId != (&tenantActor{}).GetActorId() {
					t.Fatalf("native-array HTTP Create returned %d %s, decode error %v", response.Code, response.Body, err)
				}
				if tc.tags == nil && payload.Data.Tags != nil ||
					tc.tags != nil && (payload.Data.Tags == nil || !reflect.DeepEqual(*payload.Data.Tags, tc.tags)) {
					t.Fatalf("native-array HTTP Create returned unexpected tags: %s", response.Body)
				}
				var storedTags []string
				var storedSamples []int64
				err := audit.Pool.QueryRow(ctx, "SELECT tags,samples FROM "+table+" WHERE id=$1", payload.Data.Id).Scan(&storedTags, &storedSamples)
				if err != nil || !reflect.DeepEqual(storedTags, tc.tags) || !reflect.DeepEqual(storedSamples, []int64{sample}) {
					t.Fatalf("stored arrays = %#v, %#v, error %v", storedTags, storedSamples, err)
				}
				selected := request(http.MethodPost, "/audit/id/"+payload.Data.Id, `{"projection":{"id":true,"tags":true,"samples":true}}`)
				var readback struct {
					AuditRecord struct {
						Id      string
						Tags    []string
						Samples json.RawMessage
					}
				}
				wantTags := tc.tags
				if wantTags == nil {
					wantTags = []string{}
				}
				if err := json.Unmarshal(selected.Body.Bytes(), &readback); err != nil || selected.Code != http.StatusOK ||
					readback.AuditRecord.Id != payload.Data.Id || !reflect.DeepEqual(readback.AuditRecord.Tags, wantTags) ||
					len(readback.AuditRecord.Samples) != 0 {
					t.Fatalf("native-array readback returned %d %s, decode error %v", selected.Code, selected.Body, err)
				}
			})
		}
		denied := request(http.MethodPost, "/audit/create", `{"data":{"label":"http-array-denied","tenantId":"beta","tags":["foreign"]}}`)
		if denied.Code != http.StatusUnauthorized || strings.TrimSpace(denied.Body.String()) != "UNAUTHORIZED" {
			t.Fatalf("cross-tenant native-array HTTP Create returned %d %s", denied.Code, denied.Body)
		}
		var deniedRows int
		if err := audit.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE label=$1", "http-array-denied").Scan(&deniedRows); err != nil || deniedRows != 0 {
			t.Fatalf("after denied native-array Create found %d matching rows, error %v", deniedRows, err)
		}
	})
	t.Run("auditRecord native-array PATCH", func(t *testing.T) {
		const label = "http-array-to-update"
		created := request(http.MethodPost, "/audit/create",
			`{"data":{"label":"http-array-to-update","tenantId":"alpha","tags":["original"],"samples":[7]}}`)
		var insert struct{ Data struct{ Id string } }
		if err := json.Unmarshal(created.Body.Bytes(), &insert); err != nil || created.Code != http.StatusOK || len(insert.Data.Id) != 24 {
			t.Fatalf("native-array PATCH fixture Create returned %d %s, decode error %v", created.Code, created.Body, err)
		}
		id := insert.Data.Id
		audit := stores["audit"]
		table := pgx.Identifier{audit.Schema, "records"}.Sanitize()
		checkStored := func(id, wantLabel string, tags []string) string {
			t.Helper()
			var persistedLabel, tenant, trace string
			var persistedTags []string
			var samples []int64
			err := audit.Pool.QueryRow(ctx, `SELECT label,"tenantId",tags,samples,COALESCE(updated::text,'') FROM `+table+" WHERE id=$1", id).
				Scan(&persistedLabel, &tenant, &persistedTags, &samples, &trace)
			wantTenant := "alpha"
			if id == mixedReadForeignID {
				wantTenant = "beta"
			}
			if err != nil || tenant != wantTenant || persistedLabel != wantLabel || !reflect.DeepEqual(persistedTags, tags) ||
				!reflect.DeepEqual(samples, []int64{7}) {
				t.Fatalf("stored PATCH row = %q %q %#v %#v, error %v", persistedLabel, tenant, persistedTags, samples, err)
			}
			return trace
		}
		for _, tc := range []struct {
			body   string
			status int
			code   string
		}{
			{fmt.Sprintf(`{"data":{"id":%q,"tenantId":"beta"}}`, id), http.StatusBadRequest, "INVALID_REQUEST"},
			{fmt.Sprintf(`{"data":{"id":%q,"samples":[8]}}`, id), http.StatusUnauthorized, "UNAUTHORIZED"},
			{fmt.Sprintf(`{"data":{"id":%q,"tags":["foreign"]}}`, mixedReadForeignID), http.StatusNotFound, "NOT_FOUND"},
		} {
			response := request(http.MethodPatch, "/audit/update", tc.body)
			if response.Code != tc.status || strings.TrimSpace(response.Body.String()) != tc.code {
				t.Fatalf("native-array HTTP PATCH %s returned %d %s", tc.body, response.Code, response.Body)
			}
		}
		if checkStored(id, label, []string{"original"}) != "" || checkStored(mixedReadForeignID, "foreign", []string{"kept"}) != "" {
			t.Fatal("rejected native-array PATCH changed an audit trace")
		}
		type patchData struct {
			Id       string
			Label    string
			Tags     *[]string
			TenantId json.RawMessage
			Samples  json.RawMessage
			Updated  *struct{ ActorId string }
		}
		patch := func(fields string, modified bool) patchData {
			t.Helper()
			response := request(http.MethodPatch, "/audit/update", fmt.Sprintf(`{"data":{"id":%q%s}}`, id, fields))
			var payload struct{ Data patchData }
			if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || response.Code != http.StatusOK ||
				payload.Data.Id != id || len(payload.Data.TenantId) != 0 || len(payload.Data.Samples) != 0 ||
				(payload.Data.Updated != nil) != modified ||
				modified && payload.Data.Updated.ActorId != (&tenantActor{}).GetActorId() {
				t.Fatalf("native-array HTTP PATCH returned %d %s, decode error %v", response.Code, response.Body, err)
			}
			return payload.Data
		}
		const revised = "http-array-patched"
		if result := patch(`,"label":"http-array-patched","tenantId":"beta"`, true); result.Label != revised || result.Tags != nil {
			t.Fatalf("label-only PATCH included an array or lost the label: %+v", result)
		}
		checkStored(id, revised, []string{"original"})
		for _, tc := range []struct {
			input string
			tags  []string
		}{
			{`,"tags":[]`, []string{}},
			{`,"tags":["http-patch","","http-patch"]`, []string{"http-patch", "", "http-patch"}},
		} {
			if result := patch(tc.input, true); result.Tags == nil || !reflect.DeepEqual(*result.Tags, tc.tags) {
				t.Fatalf("array PATCH did not return %#v: %+v", tc.tags, result)
			}
			trace := checkStored(id, revised, tc.tags)
			if result := patch(tc.input, false); result.Tags == nil || !reflect.DeepEqual(*result.Tags, tc.tags) {
				t.Fatalf("unchanged array PATCH did not return %#v: %+v", tc.tags, result)
			}
			if checkStored(id, revised, tc.tags) != trace {
				t.Fatal("unchanged array PATCH updated the stored trace")
			}
		}
	})
	t.Run("collection DELETE", func(t *testing.T) {
		const target = "000000000000000000000008"
		const missing = "000000000000000000000009"
		for _, tc := range []struct {
			path, table, fixture string
		}{
			{"/audit", "records", ` (id,label,"tenantId",tags) VALUES ($1,'delete array','alpha',ARRAY['kept','kept'])`},
			{"/profiles", "profile_records", ` (id,label,"tenantId",labels) VALUES ($1,'delete map','alpha','{"literal.key":"kept"}')`},
		} {
			t.Run(tc.table, func(t *testing.T) {
				audit := stores["audit"]
				table := pgx.Identifier{audit.Schema, tc.table}.Sanitize()
				if _, err := audit.Pool.Exec(ctx, "INSERT INTO "+table+tc.fixture, target); err != nil {
					t.Fatal(err)
				}
				deletePath := tc.path + "/delete/"
				lookupPath := tc.path + "/id/"
				for _, failure := range []struct {
					id, code string
					status   int
				}{
					{mixedReadForeignID, "NOT_FOUND", http.StatusNotFound},
					{missing, "NOT_FOUND", http.StatusNotFound},
					{mixedReadSecondID, "UNAUTHORIZED", http.StatusUnauthorized},
					{"invalid-id", "INVALID_REQUEST", http.StatusBadRequest},
				} {
					response := request(http.MethodDelete, deletePath+failure.id, "")
					if response.Code != failure.status || strings.TrimSpace(response.Body.String()) != failure.code {
						t.Fatalf("collection HTTP DELETE %s returned %d %s", failure.id, response.Code, response.Body)
					}
				}
				if response := request(http.MethodPost, lookupPath+target, `{"projection":{"id":true}}`); response.Code != http.StatusOK {
					t.Fatalf("collection DELETE fixture read returned %d %s", response.Code, response.Body)
				}
				response := request(http.MethodDelete, deletePath+target, "")
				var receipt struct{ Id string }
				if err := json.Unmarshal(response.Body.Bytes(), &receipt); err != nil || response.Code != http.StatusOK ||
					response.Header().Get("Content-Type") != "application/json" || receipt.Id != target {
					t.Fatalf("collection HTTP DELETE returned %d %s, decode error %v", response.Code, response.Body, err)
				}
				if response := request(http.MethodPost, lookupPath+target, `{"projection":{"id":true}}`); response.Code != http.StatusNotFound || strings.TrimSpace(response.Body.String()) != "NOT_FOUND" {
					t.Fatalf("collection lookup after DELETE returned %d %s", response.Code, response.Body)
				}
				if response := request(http.MethodDelete, deletePath+target, ""); response.Code != http.StatusNotFound || strings.TrimSpace(response.Body.String()) != "NOT_FOUND" {
					t.Fatalf("collection DELETE retry returned %d %s", response.Code, response.Body)
				}
				var deleted, preserved int
				err := audit.Pool.QueryRow(ctx, "SELECT count(*) FILTER (WHERE id=$1), count(*) FILTER (WHERE id IN ($2,$3)) FROM "+table,
					target, mixedReadForeignID, mixedReadSecondID).Scan(&deleted, &preserved)
				if err != nil || deleted != 0 || preserved != 2 {
					t.Fatalf("collection DELETE storage has target=%d and preserved=%d, error %v", deleted, preserved, err)
				}
			})
		}
		if response := request(http.MethodDelete, "/directory/delete/"+mixedReadFirstID, ""); response.Code != http.StatusNotFound {
			t.Fatalf("unexpected GET-only directory delete route response: %d", response.Code)
		}
	})
	t.Run("profileRecord scalar-map writes", func(t *testing.T) {
		const exact = int64(9007199254740993)
		audit := stores["audit"]
		table := pgx.Identifier{audit.Schema, "profile_records"}.Sanitize()
		type mutationData struct {
			Id, Label string
			Labels    *map[string]string
			Counts    json.RawMessage
			Created   *struct{ ActorId string }
			Updated   *struct{ ActorId string }
		}
		checkResponse := func(response *httptest.ResponseRecorder, want map[string]string) mutationData {
			t.Helper()
			var payload struct{ Data mutationData }
			if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || response.Code != http.StatusOK ||
				response.Header().Get("Content-Type") != "application/json" || len(payload.Data.Id) != 24 ||
				len(payload.Data.Counts) != 0 {
				t.Fatalf("scalar-map write returned %d %s, decode error %v", response.Code, response.Body, err)
			}
			if want == nil && payload.Data.Labels != nil ||
				want != nil && (payload.Data.Labels == nil || !reflect.DeepEqual(*payload.Data.Labels, want)) {
				t.Fatalf("scalar-map write returned unexpected labels: %s", response.Body)
			}
			return payload.Data
		}
		checkStored := func(id, wantLabel string, labels map[string]string) string {
			t.Helper()
			var label, tenant, trace string
			var storedLabels map[string]string
			var storedCounts map[string]int64
			err := audit.Pool.QueryRow(ctx, `SELECT label,"tenantId",labels,counts,COALESCE(updated::text,'') FROM `+table+" WHERE id=$1", id).
				Scan(&label, &tenant, &storedLabels, &storedCounts, &trace)
			if err != nil || label != wantLabel || tenant != "alpha" || !reflect.DeepEqual(storedLabels, labels) ||
				!reflect.DeepEqual(storedCounts, map[string]int64{"exact": exact}) {
				t.Fatalf("stored scalar-map row = %q %q %#v %#v, error %v", label, tenant, storedLabels, storedCounts, err)
			}
			return trace
		}
		literal := map[string]string{"literal.key": "", "$literal": "kept"}
		var id string
		for _, sample := range []struct {
			name, field string
			want        map[string]string
		}{
			{"omitted", "", nil},
			{"empty", `,"labels":{}`, map[string]string{}},
			{"literal", `,"labels":{"literal.key":"","$literal":"kept"}`, literal},
		} {
			label := "http-map-" + sample.name
			body := fmt.Sprintf(`{"data":{"label":%q,"tenantId":"alpha","counts":{"exact":%d}%s}}`, label, exact, sample.field)
			created := checkResponse(request(http.MethodPost, "/profiles/create", body), sample.want)
			if created.Label != label || created.Created == nil || created.Created.ActorId != (&tenantActor{}).GetActorId() {
				t.Fatalf("scalar-map Create returned %+v", created)
			}
			checkStored(created.Id, label, sample.want)
			if sample.name == "literal" {
				id = created.Id
			}
		}
		for _, denied := range []struct {
			method, path, body, code string
			status                   int
		}{
			{http.MethodPost, "/profiles/create", `{"data":{"label":"http-map-denied","tenantId":"beta","labels":{}}}`, "UNAUTHORIZED", http.StatusUnauthorized},
			{http.MethodPatch, "/profiles/update", fmt.Sprintf(`{"data":{"id":%q,"counts":{"exact":5}}}`, id), "UNAUTHORIZED", http.StatusUnauthorized},
			{http.MethodPatch, "/profiles/update", fmt.Sprintf(`{"data":{"id":%q,"labels":{}}}`, mixedReadForeignID), "NOT_FOUND", http.StatusNotFound},
		} {
			response := request(denied.method, denied.path, denied.body)
			if response.Code != denied.status || strings.TrimSpace(response.Body.String()) != denied.code {
				t.Fatalf("%s %s returned %d %s", denied.method, denied.path, response.Code, response.Body)
			}
		}
		if checkStored(id, "http-map-literal", literal) != "" {
			t.Fatal("rejected scalar-map PATCH changed the stored trace")
		}
		var deniedCreates, intactForeign int
		if err := audit.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE label='http-map-denied'),
			count(*) FILTER (WHERE id=$1 AND "tenantId"='beta' AND labels='{"$key":"foreign"}'::jsonb) FROM `+table, mixedReadForeignID).
			Scan(&deniedCreates, &intactForeign); err != nil || deniedCreates != 0 || intactForeign != 1 {
			t.Fatalf("denied map writes left denied Creates=%d and intact foreign rows=%d, error %v", deniedCreates, intactForeign, err)
		}
		const revised = "http-map-patched"
		patch := func(fields string, want map[string]string, modified bool) {
			t.Helper()
			response := request(http.MethodPatch, "/profiles/update", fmt.Sprintf(`{"data":{"id":%q%s}}`, id, fields))
			value := checkResponse(response, want)
			if value.Id != id || (value.Updated != nil) != modified ||
				modified && value.Updated.ActorId != (&tenantActor{}).GetActorId() {
				t.Fatalf("scalar-map PATCH returned %+v", value)
			}
		}
		patch(`,"label":"http-map-patched","tenantId":"beta"`, nil, true)
		checkStored(id, revised, literal)
		for _, sample := range []struct {
			field string
			want  map[string]string
		}{
			{`,"labels":{}`, map[string]string{}},
			{`,"labels":{"next.key":"value","$next":""}`, map[string]string{"next.key": "value", "$next": ""}},
		} {
			patch(sample.field, sample.want, true)
			trace := checkStored(id, revised, sample.want)
			patch(sample.field, sample.want, false)
			if checkStored(id, revised, sample.want) != trace {
				t.Fatal("unchanged scalar-map PATCH changed the stored trace")
			}
			selected := request(http.MethodPost, "/profiles/id/"+id, `{"projection":{"id":true,"labels":true,"counts":true}}`)
			var readback struct {
				ProfileRecord struct {
					Id     string
					Labels map[string]string
					Counts json.RawMessage
				}
			}
			if err := json.Unmarshal(selected.Body.Bytes(), &readback); err != nil || selected.Code != http.StatusOK ||
				readback.ProfileRecord.Id != id || !reflect.DeepEqual(readback.ProfileRecord.Labels, sample.want) ||
				len(readback.ProfileRecord.Counts) != 0 {
				t.Fatalf("scalar-map readback returned %d %s, decode error %v", selected.Code, selected.Body, err)
			}
		}
	})
	t.Run("workRecord scalar Create", func(t *testing.T) {
		for _, invalid := range []struct {
			body, code string
			status     int
		}{
			{`{`, "INVALID_REQUEST", http.StatusBadRequest},
			{`{"data":{"tenantId":"alpha"}}`, "INVALID_REQUEST", http.StatusBadRequest},
			{`{"data":{"id":"000000000000000000000099","label":"forged","tenantId":"alpha"}}`, "INVALID_REQUEST", http.StatusBadRequest},
			{`{"data":{"label":"outside scope","tenantId":"beta"}}`, "UNAUTHORIZED", http.StatusUnauthorized},
		} {
			response := request(http.MethodPost, "/work/create", invalid.body)
			if response.Code != invalid.status || strings.TrimSpace(response.Body.String()) != invalid.code {
				t.Fatalf("invalid scalar Create returned %d %s, want %d %s", response.Code, response.Body.String(), invalid.status, invalid.code)
			}
		}
		response := request(http.MethodPost, "/work/create", `{"data":{
			"label":"http-created","tenantId":"alpha","secret":"private",
			"created":{"actorId":"forged"}
		}}`)
		var result struct {
			Data map[string]any
		}
		err := json.Unmarshal(response.Body.Bytes(), &result)
		id, _ := result.Data["id"].(string)
		created, _ := result.Data["created"].(map[string]any)
		_, exposed := result.Data["secret"]
		if err != nil || response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" ||
			len(id) != 24 || result.Data["label"] != "http-created" || result.Data["tenantId"] != "alpha" ||
			created["actorId"] != (&tenantActor{}).GetActorId() || exposed {
			t.Fatalf("scalar Create returned %d %s, decode error %v", response.Code, response.Body.String(), err)
		}
		work := stores["work"]
		table := pgx.Identifier{work.Schema, "records"}.Sanitize()
		var label, tenant, secret, recordedActor string
		err = work.Pool.QueryRow(ctx, "SELECT label,\"tenantId\",secret,created->>'actorId' FROM "+table+" WHERE id=$1", id).
			Scan(&label, &tenant, &secret, &recordedActor)
		if err != nil || label != "http-created" || tenant != "alpha" || secret != "private" || recordedActor != (&tenantActor{}).GetActorId() {
			t.Fatalf("stored scalar Create = %q, %q, %q, %q and %v", label, tenant, secret, recordedActor, err)
		}
		var count int
		if err := work.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != 4 {
			t.Fatalf("work schema stored %d rows after accepted and rejected requests: %v", count, err)
		}
	})
	t.Run("workRecord scalar Create presence", func(t *testing.T) {
		// Give the fixture actor access to secret so the response can show its presence.
		readable, err := http_server.ServeMux(root, http_server.ServeMuxProps{
			ResolveActor: func(*http.Request) (permissions.Actor, error) { return &tenantActor{super: true}, nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		work := stores["work"]
		table := pgx.Identifier{work.Schema, "records"}.Sanitize()
		for _, tc := range []struct {
			label, optionalJSON string
			present             bool
		}{
			{label: "omitted-secret"},
			{label: "empty-secret", optionalJSON: `,"secret":""`, present: true},
		} {
			body := fmt.Sprintf(`{"data":{"label":%q,"tenantId":"alpha"%s}}`, tc.label, tc.optionalJSON)
			req := httptest.NewRequest(http.MethodPost, "/work/create", strings.NewReader(body)).WithContext(ctx)
			response := httptest.NewRecorder()
			readable.ServeHTTP(response, req)
			var result struct{ Data map[string]any }
			err := json.Unmarshal(response.Body.Bytes(), &result)
			id, _ := result.Data["id"].(string)
			created, _ := result.Data["created"].(map[string]any)
			secret, present := result.Data["secret"]
			if err != nil || response.Code != http.StatusOK || len(id) != 24 || result.Data["label"] != tc.label ||
				created["actorId"] != (&tenantActor{}).GetActorId() || present != tc.present || present && secret != "" {
				t.Errorf("Create %s returned %d %s, decode error %v", tc.label, response.Code, response.Body.String(), err)
			}
			var stored string
			var storedPresent bool
			err = work.Pool.QueryRow(ctx, "SELECT secret IS NOT NULL, COALESCE(secret, '') FROM "+table+" WHERE id=$1", id).
				Scan(&storedPresent, &stored)
			if err != nil || storedPresent != tc.present || stored != "" {
				t.Errorf("Create %s stored secret %q with presence %t, want presence %t, error %v", tc.label, stored, storedPresent, tc.present, err)
			}
		}
	})
	t.Run("workRecord scalar Update", func(t *testing.T) {
		create := request(http.MethodPost, "/work/create", `{"data":{"label":"http-update-source","tenantId":"alpha","secret":"original"}}`)
		var created struct {
			Data struct{ Id string }
		}
		if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil || create.Code != http.StatusOK || len(created.Data.Id) != 24 {
			t.Fatalf("Update fixture Create returned %d %s, decode error %v", create.Code, create.Body.String(), err)
		}
		id := created.Data.Id
		for _, invalid := range []struct {
			body, code string
			status     int
		}{
			{`{"data":{"label":"omitted id"}}`, "INVALID_REQUEST", http.StatusBadRequest},
			{`{"data":{"id":"invalid","label":"malformed id"}}`, "INVALID_REQUEST", http.StatusBadRequest},
			{fmt.Sprintf(`{"data":{"id":%q,"label":"outside scope"}}`, mixedReadForeignID), "NOT_FOUND", http.StatusNotFound},
			{`{"data":{"id":"000000000000000000000099","label":"missing row"}}`, "NOT_FOUND", http.StatusNotFound},
			{fmt.Sprintf(`{"data":{"id":%q,"tenantId":"beta"}}`, id), "INVALID_REQUEST", http.StatusBadRequest},
		} {
			response := request(http.MethodPatch, "/work/update", invalid.body)
			if response.Code != invalid.status || strings.TrimSpace(response.Body.String()) != invalid.code {
				t.Fatalf("invalid scalar Update returned %d %s, want %d %s", response.Code, response.Body.String(), invalid.status, invalid.code)
			}
		}

		body := fmt.Sprintf(`{"data":{"id":%q,"label":"http-patched","tenantId":"beta",
			"created":{"actorId":"forged"},"updated":{"actorId":"forged"}}}`, id)
		var updated struct{ Data map[string]any }
		response := request(http.MethodPatch, "/work/update", body)
		if err := json.Unmarshal(response.Body.Bytes(), &updated); err != nil || response.Code != http.StatusOK ||
			response.Header().Get("Content-Type") != "application/json" || updated.Data["id"] != id || updated.Data["label"] != "http-patched" ||
			len(updated.Data) != 4 {
			t.Fatalf("scalar Update returned %d %s, decode error %v", response.Code, response.Body.String(), err)
		}
		actorID := (&tenantActor{}).GetActorId()
		trace, _ := updated.Data["updated"].(map[string]any)
		if trace["actorId"] != actorID || !reflect.DeepEqual(updated.Data["updatedByWorker"], trace) {
			t.Fatalf("scalar Update returned unexpected trace: %v", trace)
		}

		work := stores["work"]
		table := pgx.Identifier{work.Schema, "records"}.Sanitize()
		readStored := func(wantLabel, wantSecret string) string {
			t.Helper()
			var label, tenant, secret, creator, updater, updatedJSON string
			err := work.Pool.QueryRow(ctx, `SELECT label,"tenantId",secret,created->>'actorId',updated->>'actorId',updated::text FROM `+table+" WHERE id=$1", id).
				Scan(&label, &tenant, &secret, &creator, &updater, &updatedJSON)
			if err != nil || label != wantLabel || tenant != "alpha" || secret != wantSecret || creator != actorID || updater != actorID {
				t.Fatalf("stored scalar Update = %q, %q, %q, %q, %q and %v", label, tenant, secret, creator, updater, err)
			}
			return updatedJSON
		}
		storedTrace := readStored("http-patched", "original")
		unchanged := request(http.MethodPatch, "/work/update", body)
		updated.Data = nil
		if err := json.Unmarshal(unchanged.Body.Bytes(), &updated); err != nil || unchanged.Code != http.StatusOK ||
			!reflect.DeepEqual(updated.Data, map[string]any{"id": id, "label": "http-patched"}) {
			t.Fatalf("unchanged scalar Update returned %d %s, decode error %v", unchanged.Code, unchanged.Body.String(), err)
		}
		if got := readStored("http-patched", "original"); got != storedTrace {
			t.Fatalf("unchanged scalar Update changed trace from %s to %s", storedTrace, got)
		}

		secretPatch := request(http.MethodPatch, "/work/update", fmt.Sprintf(`{"data":{"id":%q,"secret":"replacement"}}`, id))
		if secretPatch.Code != http.StatusUnauthorized || strings.TrimSpace(secretPatch.Body.String()) != "UNAUTHORIZED" {
			t.Fatalf("read-protected scalar Update returned %d %s", secretPatch.Code, secretPatch.Body.String())
		}
		if got := readStored("http-patched", "original"); got != storedTrace {
			t.Fatalf("denied scalar Update changed trace from %s to %s", storedTrace, got)
		}
		lookup := request(http.MethodPost, "/work/id/"+id, `{"projection":{"id":true,"label":true,"tenantId":true,"secret":true}}`)
		var row map[string]map[string]any
		if err := json.Unmarshal(lookup.Body.Bytes(), &row); err != nil || lookup.Code != http.StatusOK ||
			!reflect.DeepEqual(row["workRecord"], map[string]any{"id": id, "label": "http-patched", "tenantId": "alpha"}) {
			t.Fatalf("canonical read after scalar Update returned %d %s, decode error %v", lookup.Code, lookup.Body.String(), err)
		}
	})

	t.Run("workRecord scalar Delete", func(t *testing.T) {
		const route = "/work/delete/"
		for _, invalid := range []struct {
			id, code string
			status   int
		}{
			{"invalid", "INVALID_REQUEST", http.StatusBadRequest},
			{mixedReadForeignID, "NOT_FOUND", http.StatusNotFound},
			{"000000000000000000000099", "NOT_FOUND", http.StatusNotFound},
			{mixedReadSecondID, "UNAUTHORIZED", http.StatusUnauthorized},
		} {
			response := request(http.MethodDelete, route+invalid.id, "")
			if response.Code != invalid.status || strings.TrimSpace(response.Body.String()) != invalid.code {
				t.Fatalf("Delete %q returned %d %s, want %d %s", invalid.id, response.Code, response.Body.String(), invalid.status, invalid.code)
			}
		}

		created := request(http.MethodPost, "/work/create", `{"data":{"label":"http-delete-source","tenantId":"alpha"}}`)
		var result struct {
			Data struct{ Id string }
		}
		if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil || created.Code != http.StatusOK || len(result.Data.Id) != 24 {
			t.Fatalf("Delete fixture Create returned %d %s, decode error %v", created.Code, created.Body.String(), err)
		}
		id := result.Data.Id
		deleted := request(http.MethodDelete, route+id, "")
		sent := deleted.Result()
		defer sent.Body.Close()
		var response map[string]any
		if err := json.NewDecoder(sent.Body).Decode(&response); err != nil || sent.StatusCode != http.StatusOK ||
			sent.Header.Get("Content-Type") != "application/json" ||
			!reflect.DeepEqual(response, map[string]any{"id": id, "metadata": map[string]any{}}) {
			t.Fatalf("Delete returned %d %s with headers %v, decode error %v", sent.StatusCode, deleted.Body.String(), sent.Header, err)
		}
		for _, response := range []*httptest.ResponseRecorder{
			request(http.MethodDelete, route+id, ""),
			request(http.MethodPost, "/work/id/"+id, `{"projection":{"id":true}}`),
		} {
			if response.Code != http.StatusNotFound || strings.TrimSpace(response.Body.String()) != "NOT_FOUND" {
				t.Fatalf("deleted record returned %d %s", response.Code, response.Body.String())
			}
		}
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

	if wire := os.Getenv("FORGE_TEST_MIXED_TYPESCRIPT_WIRE"); wire != "" {
		t.Run("TypeScript clients", func(t *testing.T) {
			server := httptest.NewServer(handler)
			defer server.Close()
			command := exec.CommandContext(ctx, "node",
				filepath.Join(wire, "read-client.test.cjs"),
				filepath.Join(wire, "api", "work-record-endpoints.js"),
				filepath.Join(wire, "api", "directory-record-endpoints.js"),
				filepath.Join(wire, "api", "audit-record-endpoints.js"),
				filepath.Join(wire, "api", "profile-record-endpoints.js"),
				server.URL,
			)
			output, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("generated TypeScript clients: %v\n%s", err, output)
			}
			t.Log(strings.TrimSpace(string(output)))
		})
	}

	if classpathFile := os.Getenv("FORGE_TEST_MIXED_KOTLIN_CLASSPATH"); classpathFile != "" {
		t.Run("Kotlin clients", func(t *testing.T) {
			classpath, err := os.ReadFile(classpathFile)
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if (r.URL.Path == "/work/create" || r.URL.Path == "/work/update" || r.URL.Path == "/audit/update" ||
					r.URL.Path == "/profiles/update") &&
					r.Header.Get("Authorization") != "Bearer forge-kotlin-fixture" {
					http.Error(w, "UNAUTHORIZED", http.StatusUnauthorized)
					return
				}
				handler.ServeHTTP(w, r)
			}))
			defer server.Close()
			command := exec.CommandContext(ctx, "java", "-cp", strings.TrimSpace(string(classpath)), "MixedReadProbeKt", server.URL)
			output, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("generated Kotlin clients: %v\n%s", err, output)
			}
			t.Log(strings.TrimSpace(string(output)))
		})
	}
}
