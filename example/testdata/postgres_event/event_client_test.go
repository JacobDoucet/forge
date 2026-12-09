package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/enum_event_type"
	"example.com/forge-bootstrap-fixture/generated/enum_model"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/event"
	"example.com/forge-bootstrap-fixture/generated/event_api"
	"example.com/forge-bootstrap-fixture/generated/event_subject"
	"example.com/forge-bootstrap-fixture/generated/http_server"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
)

type eventActor struct {
	postgres_search_fixture.Worker
	role enum_role.Value
}

func (actor *eventActor) Actor() permissions.Actor { return actor }
func (actor *eventActor) GetActorRoles() []actor_role.Model {
	return []actor_role.Model{{Role: actor.role}}
}
func (actor *eventActor) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(actor.GetActorRoles())
}

func TestPostgresEventCLI(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	bindings := postgres_search_fixture.Bindings(t, ctx, "event_cli")
	if err := postgres_schema.CreateStoreSchemas(ctx, bindings); err != nil {
		t.Fatal(err)
	}
	if _, err := api.NewPostgresBackedClient(ctx, postgres_schema.StoreBindings{"work": bindings["work"]}, api.PostgresClientOptions{}); err == nil {
		t.Fatal("constructor accepted missing Event store")
	}
	root, err := api.NewPostgresBackedClient(ctx, bindings, api.PostgresClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	reader := &eventActor{role: enum_role.EventReader}
	writer := &eventActor{role: enum_role.Super}
	denied := &postgres_search_fixture.Worker{}
	eventType := enum_event_type.RecordCreated
	subject := event_subject.Model{SubjectType: enum_model.WorkRecord, SubjectId: "first"}
	other := event_subject.Model{SubjectType: enum_model.WorkRecord, SubjectId: "second"}
	original := []event_subject.Model{subject, other, subject}
	selection := event.NewProjection(false)
	selection.Id, selection.Type, selection.Subjects = true, true, true
	selection.SubjectsFields = event_subject.NewProjection(true)
	client := root.Event()
	input := event.Model{Type: eventType, Subjects: original}
	if _, _, err := client.Create(ctx, reader, input, selection); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("read-only actor Create returned %v", err)
	}
	created, _, err := client.Create(ctx, writer, input, selection)
	if err != nil || len(created.Id) != 24 || created.Created.ActorId != writer.GetActorId() ||
		created.Type != eventType || !reflect.DeepEqual(created.Subjects, original) {
		t.Fatalf("Event Create returned %+v, %v", created, err)
	}
	for name, binding := range bindings {
		var exists bool
		table := pgx.Identifier{binding.Schema, "events"}.Sanitize()
		if err := binding.Pool.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", table).Scan(&exists); err != nil || exists != (name == "audit") {
			t.Fatalf("Event table in %q has existence %v, error %v", name, exists, err)
		}
	}
	query := event.WhereClause{TypeEq: &eventType, Subjects: &event_subject.WhereClause{SubjectIdEq: &subject.SubjectId}}
	fullRead := event_api.NewProjection(false)
	fullRead.Id, fullRead.Type, fullRead.Subjects = true, true, true
	fullRead.SubjectsFields = event_subject.NewProjection(true)
	projection := fullRead
	projection.Type = false
	projection.SubjectsFields.SubjectType = false
	page, visible, err := client.Search(ctx, reader, query, event_api.QueryOptions{
		Projection: &projection, Limit: 1, Sort: event.SortParams{Type: 1},
	})
	wantPartial := []event_subject.Model{{SubjectId: "first"}, {SubjectId: "second"}, {SubjectId: "first"}}
	if err != nil || page.Total != 1 || len(page.Data) != 1 || page.Data[0].Id != created.Id ||
		page.Data[0].Type != "" || visible.Type || visible.SubjectsFields.SubjectType || !reflect.DeepEqual(page.Data[0].Subjects, wantPartial) {
		t.Fatalf("Event Search returned %+v, %+v, %v", page, visible, err)
	}
	id := event.SelectByIdQuery{Id: created.Id}
	value, visible, err := client.SelectById(ctx, reader, id, projection)
	if err != nil || value.Id != created.Id || !visible.Subjects || !reflect.DeepEqual(value.Subjects, wantPartial) {
		t.Fatalf("Event SelectById returned %+v, %+v, %v", value, visible, err)
	}
	if _, _, err := client.Search(ctx, denied, query, event_api.QueryOptions{}); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("unauthorized Event Search returned %v", err)
	}

	handler, err := http_server.ServeMux(root, http_server.ServeMuxProps{
		ResolveActor: func(req *http.Request) (permissions.Actor, error) {
			if req.Header.Get("X-Fixture-Reader") == "yes" {
				return reader, nil
			}
			return denied, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := func(path, body string, authorized bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(ctx)
		if authorized {
			req.Header.Set("X-Fixture-Reader", "yes")
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	searchPath := "/events/search"
	lookupPath := "/events/id/" + created.Id
	search := `{"query":{"typeEq":"RecordCreated"},"projection":{"id":true,"subjects":true,"subjectsFields":{"subjectId":true}}}`
	lookup := `{"projection":{"id":true,"subjects":true,"subjectsFields":{"subjectId":true}}}`
	wantHTTP := map[string]any{"id": created.Id, "subjects": []any{
		map[string]any{"subjectId": "first"}, map[string]any{"subjectId": "second"}, map[string]any{"subjectId": "first"},
	}}
	response := request(searchPath, search, true)
	var result struct {
		Total int
		Data  []map[string]map[string]any
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || response.Code != http.StatusOK ||
		result.Total != 1 || len(result.Data) != 1 || !reflect.DeepEqual(result.Data[0]["event"], wantHTTP) {
		t.Fatalf("Event HTTP Search returned %d %s, error %v", response.Code, response.Body, err)
	}
	response = request(lookupPath, lookup, true)
	var payload map[string]map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || response.Code != http.StatusOK ||
		!reflect.DeepEqual(payload["event"], wantHTTP) {
		t.Fatalf("Event HTTP lookup returned %d %s, error %v", response.Code, response.Body, err)
	}
	for path, body := range map[string]string{searchPath: search, lookupPath: lookup} {
		if response := request(path, body, false); response.Code != http.StatusUnauthorized {
			t.Fatalf("unauthorized Event HTTP read %s returned %d %s", path, response.Code, response.Body)
		}
	}

	update := event.Projection{Id: true, Subjects: true, SubjectsFields: event_subject.NewProjection(true)}
	input.Id, input.Subjects = created.Id, []event_subject.Model{other}
	if _, _, err := client.Update(ctx, reader, input, update); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("read-only actor Update returned %v", err)
	}
	updated, updateVisible, err := client.Update(ctx, writer, input, update)
	if err != nil || !reflect.DeepEqual(updated.Subjects, input.Subjects) || !updateVisible.Updated ||
		updated.Updated.ActorId != writer.GetActorId() {
		t.Fatalf("Event Update returned %+v, %+v, %v", updated, updateVisible, err)
	}
	value, _, err = client.SelectById(ctx, reader, id, fullRead)
	if err != nil || value.Type != eventType || !reflect.DeepEqual(value.Subjects, input.Subjects) {
		t.Fatalf("Event Update changed omitted fields or lost the list: %+v, %v", value, err)
	}
	if err := client.Delete(ctx, reader, created.Id); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("read-only actor Delete returned %v", err)
	}
	if err := client.Delete(ctx, writer, created.Id); err != nil {
		t.Fatalf("Event Delete returned %v", err)
	}
	if _, _, err := client.SelectById(ctx, reader, id, fullRead); coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
		t.Fatalf("read of deleted Event returned %v", err)
	}
}
