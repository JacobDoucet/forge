package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/enum_event_type"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/http_server"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"example.com/forge-bootstrap-fixture/generated/work_detail"
	"example.com/forge-bootstrap-fixture/generated/work_record"
	"example.com/forge-bootstrap-fixture/generated/work_record_api"
	"github.com/jackc/pgx/v5"
)

func TestPostgresEmbeddedObjectCLI(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	bindings := postgres_search_fixture.Bindings(t, ctx, "embedded_cli", trace)
	if err := postgres_schema.CreateStoreSchemas(ctx, bindings); err != nil {
		t.Fatal(err)
	}
	root, err := api.NewPostgresBackedClient(ctx, bindings, api.PostgresClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	client := root.WorkRecord()
	writer := &eventActor{role: enum_role.Super}
	reader := &eventActor{role: enum_role.EventReader}
	denied := &postgres_search_fixture.Worker{}
	literal := "O'Reilly $1"
	detail := work_detail.Model{Note: literal, EventType: enum_event_type.RecordCreated}
	allDetail := work_detail.NewProjection(true)
	selection := work_record.Projection{Id: true, Label: true, Detail: true, DetailFields: allDetail}
	if _, _, err := client.Create(ctx, reader, work_record.Model{Label: "denied", Detail: detail}, selection); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("read-only actor Create returned %v", err)
	}
	created, _, err := client.Create(ctx, writer, work_record.Model{Label: "present", Detail: detail}, selection)
	if err != nil || len(created.Id) != 24 || created.Detail != detail || created.Created.ActorId != writer.GetActorId() {
		t.Fatalf("embedded object Create returned %+v, %v", created, err)
	}
	omitted := selection
	omitted.Detail = false
	absent, visibleCreate, err := client.Create(ctx, writer, work_record.Model{Label: "absent", Detail: detail}, omitted)
	if err != nil || len(absent.Id) != 24 || visibleCreate.Detail || absent.Detail != (work_detail.Model{}) {
		t.Fatalf("omitted object Create returned %+v, %+v, %v", absent, visibleCreate, err)
	}
	work := bindings["work"]
	table := pgx.Identifier{work.Schema, "records"}.Sanitize()
	assertStored := func(id, wantLabel string, want *work_detail.HTTPRecord) {
		t.Helper()
		var label string
		var stored []byte
		if err := work.Pool.QueryRow(ctx, "SELECT label,detail FROM "+table+" WHERE id=$1", id).Scan(&label, &stored); err != nil || label != wantLabel {
			t.Fatalf("stored object row has label %q, error %v", label, err)
		}
		if want == nil {
			if stored != nil {
				t.Fatalf("stored omitted object = %s, want SQL NULL", stored)
			}
			return
		}
		var object work_detail.HTTPRecord
		if err := json.Unmarshal(stored, &object); err != nil || !reflect.DeepEqual(object, *want) {
			t.Fatalf("stored object = %s, want %+v, error %v", stored, *want, err)
		}
	}
	storedDetail := work_detail.HTTPRecord{Note: &literal, EventType: &detail.EventType}
	assertStored(absent.Id, "absent", nil)
	assertStored(created.Id, "present", &storedDetail)

	selectionRead := work_record_api.NewProjection(false)
	selectionRead.Id, selectionRead.Detail, selectionRead.DetailFields.Note = true, true, true
	query := work_record.WhereClause{Detail: &work_detail.WhereClause{NoteEq: &literal}}
	page, visible, err := client.Search(ctx, reader, query, work_record_api.QueryOptions{Projection: &selectionRead})
	if err != nil || page.Total != 1 || len(page.Data) != 1 || page.Data[0].Id != created.Id ||
		page.Data[0].Label != "" || page.Data[0].Detail != (work_detail.Model{Note: literal}) || visible != selectionRead ||
		strings.Contains(trace.Statement, literal) || !slices.Contains(trace.Arguments, any(literal)) {
		t.Fatalf("typed embedded Search returned %+v, %+v, %v", page, visible, err)
	}
	if _, _, err := client.Search(ctx, denied, query, work_record_api.QueryOptions{}); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("denied embedded Search returned %v", err)
	}
	mux, err := http_server.ServeMux(root, http_server.ServeMuxProps{
		ResolveActor: func(*http.Request) (permissions.Actor, error) { return reader, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	body := `{"query":{"detail":{"noteEq":"O'Reilly $1"}},"projection":{"id":true,"detail":true,"detailFields":{"note":true}}}`
	req := httptest.NewRequest(http.MethodPost, "/work/search", strings.NewReader(body)).WithContext(ctx)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, req)
	var payload struct {
		Total int
		Data  []map[string]map[string]any
	}
	wantHTTP := map[string]any{"id": created.Id, "detail": map[string]any{"note": literal}}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || response.Code != http.StatusOK ||
		payload.Total != 1 || len(payload.Data) != 1 || !reflect.DeepEqual(payload.Data[0]["workRecord"], wantHTTP) {
		t.Fatalf("HTTP embedded Search returned %d %s, decode error %v", response.Code, response.Body, err)
	}

	update := work_record.Projection{Id: true, Detail: true, DetailFields: allDetail}
	input := work_record.Model{Id: created.Id, Detail: work_detail.Model{Note: "revised", EventType: detail.EventType}}
	partial := update
	partial.DetailFields.EventType = false
	if _, _, err := client.Update(ctx, writer, input, partial); coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
		t.Fatalf("partial embedded Update returned %v", err)
	}
	if _, _, err := client.Update(ctx, reader, input, update); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("read-only embedded Update returned %v", err)
	}
	assertStored(created.Id, "present", &storedDetail)
	updated, visibleUpdate, err := client.Update(ctx, writer, input, update)
	if err != nil || !visibleUpdate.Updated || updated.Detail != input.Detail || updated.Updated.ActorId != writer.GetActorId() {
		t.Fatalf("whole embedded Update returned %+v, %+v, %v", updated, visibleUpdate, err)
	}
	selectionRead.DetailFields = allDetail
	selected, readVisible, err := client.SelectById(ctx, reader, work_record.SelectByIdQuery{Id: created.Id}, selectionRead)
	if err != nil || readVisible != selectionRead || selected.Detail != input.Detail || selected.Id != created.Id {
		t.Fatalf("embedded ID lookup returned %+v, %+v, %v", selected, readVisible, err)
	}
	revised := work_detail.HTTPRecord{Note: &input.Detail.Note, EventType: &input.Detail.EventType}
	assertStored(created.Id, "present", &revised)
}
