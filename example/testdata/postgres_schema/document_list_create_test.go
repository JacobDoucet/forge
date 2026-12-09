package document_list_create_record_api

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/document_list_create_record"
	"example.com/forge-bootstrap-fixture/generated/enum_model"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/event_subject"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/document_list_create_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

type documentListCreateActor struct{ postgres_search_fixture.Worker }

func (*documentListCreateActor) GetActorRoles() []actor_role.Model {
	return []actor_role.Model{{Role: enum_role.TenantUser, TenantId: "alpha"}}
}

func (actor *documentListCreateActor) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(actor.GetActorRoles())
}

func TestCheckedPostgresDocumentListCreate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "document_list_create", nil)[record.StoreName]
	actor := &documentListCreateActor{}
	hookCalls := 0
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnBeforeCreate: func(_ context.Context, _ permissions.Actor, value document_list_create_record.Model, projection document_list_create_record.Projection) (document_list_create_record.Model, document_list_create_record.Projection, error) {
			if value.Label == "before-hook" {
				value.Subjects[0].SubjectId = "rewritten"
			}
			return value, projection, nil
		},
		OnCreate: func(_ context.Context, _ permissions.Actor, result document_list_create_record.Model, _ document_list_create_record.Projection, err error) error {
			if err == nil && len(result.Subjects) != 0 {
				hookCalls++
				result.Subjects[0].SubjectId = "hook copy"
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	table := store.Table(record.TableName)
	checkStored := func(id, want string) {
		t.Helper()
		var stored *string
		if err := store.Executor().QueryRow(ctx, "SELECT subjects::text FROM "+table+" WHERE id=$1", id).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if want == "" {
			if stored != nil {
				t.Fatalf("stored document list = %s, want SQL NULL", *stored)
			}
			return
		}
		if stored == nil {
			t.Fatalf("stored document list is SQL NULL, want %s", want)
		}
		var got, expected []map[string]any
		if err := json.Unmarshal([]byte(*stored), &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(want), &expected); err != nil || !reflect.DeepEqual(got, expected) {
			t.Fatalf("stored document list = %s, want %s, decode error %v", *stored, want, err)
		}
	}
	selection := document_list_create_record.NewProjection(false)
	selection.Label, selection.TenantId, selection.Subjects = true, true, true
	selection.SubjectsFields.SubjectId, selection.SubjectsFields.SubjectType = true, true
	input := document_list_create_record.Model{Label: "subjects", TenantId: "alpha", Subjects: []event_subject.Model{
		{SubjectType: enum_model.Note, SubjectId: "first"},
		{SubjectType: enum_model.CreateRecord, SubjectId: "second"},
		{SubjectType: enum_model.Note, SubjectId: "first"},
	}}
	wantSubjects := `[{"subjectType":"Note","subjectId":"first"},{"subjectType":"CreateRecord","subjectId":"second"},{"subjectType":"Note","subjectId":"first"}]`
	created, visible, err := client.Create(ctx, actor, input, selection)
	if err != nil || len(created.Id) != 24 || !visible.Subjects || created.Created.ActorId != actor.GetActorId() ||
		!reflect.DeepEqual(created.Subjects, input.Subjects) || hookCalls != 1 || input.Subjects[0].SubjectId != "first" {
		t.Fatalf("Create returned %+v, %+v, %v and %d hook calls", created, visible, err, hookCalls)
	}
	checkStored(created.Id, wantSubjects)

	rewritten := input
	rewritten.Label = "before-hook"
	created, _, err = client.Create(ctx, actor, rewritten, selection)
	if err != nil || len(created.Subjects) != 3 || created.Subjects[0].SubjectId != "rewritten" || input.Subjects[0].SubjectId != "first" {
		t.Fatalf("before hook returned %+v, input %+v and error %v", created.Subjects, input.Subjects, err)
	}
	checkStored(created.Id, `[{"subjectType":"Note","subjectId":"rewritten"},{"subjectType":"CreateRecord","subjectId":"second"},{"subjectType":"Note","subjectId":"first"}]`)

	partial := selection
	partial.SubjectsFields.SubjectType = false
	created, visible, err = client.Create(ctx, actor, input, partial)
	if err != nil || !visible.SubjectsFields.SubjectId || visible.SubjectsFields.SubjectType || len(created.Subjects) != 3 || created.Subjects[0].SubjectType != "" {
		t.Fatalf("projected Create returned %+v, %+v and %v", created, visible, err)
	}
	checkStored(created.Id, `[{"subjectId":"first"},{"subjectId":"second"},{"subjectId":"first"}]`)

	withoutSubjects := selection
	withoutSubjects.Subjects = false
	created, visible, err = client.Create(ctx, actor, input, withoutSubjects)
	if err != nil || visible.Subjects || visible.SubjectsFields != event_subject.NewProjection(false) || created.Subjects != nil {
		t.Fatalf("omitted Create returned %+v, %+v and %v", created, visible, err)
	}
	checkStored(created.Id, "")

	invalid := input
	invalid.Subjects = []event_subject.Model{{SubjectType: enum_model.Value("invalid"), SubjectId: "type"}}
	if _, _, err := client.Create(ctx, actor, invalid, selection); coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
		t.Fatalf("invalid document enum returned %v", err)
	}
	foreign := input
	foreign.TenantId = "beta"
	if _, _, err := client.Create(ctx, actor, foreign, selection); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("foreign document list returned %v", err)
	}

	plain, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	batchClient, err := AsBatchCreateClient(plain)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := batchClient.CreateBatch(ctx, actor, []BatchCreateItem{
		{Value: document_list_create_record.Model{TenantId: "alpha", Label: "nil"}, Projection: selection},
		{Value: document_list_create_record.Model{TenantId: "alpha", Label: "empty", Subjects: []event_subject.Model{}}, Projection: selection},
		{Value: input, Projection: selection},
	})
	if err != nil || len(batch) != 3 || batch[0].Value.Subjects != nil || batch[1].Value.Subjects == nil || len(batch[1].Value.Subjects) != 0 ||
		!reflect.DeepEqual(batch[2].Value.Subjects, input.Subjects) {
		t.Fatalf("batch Create returned %+v and %v", batch, err)
	}
	for i, want := range []string{"", "[]", wantSubjects} {
		checkStored(batch[i].Value.Id, want)
	}
	if _, err := batchClient.CreateBatch(ctx, actor, []BatchCreateItem{
		{Value: input, Projection: selection}, {Value: invalid, Projection: selection},
	}); coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
		t.Fatalf("batch with an invalid document enum returned %v", err)
	}
	var count int
	if err := store.Executor().QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != 7 {
		t.Fatalf("document-list Create stored %d rows, error %v", count, err)
	}
}
