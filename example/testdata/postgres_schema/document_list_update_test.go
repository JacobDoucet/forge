package document_list_create_record_api

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/document_list_create_record"
	"example.com/forge-bootstrap-fixture/generated/enum_model"
	"example.com/forge-bootstrap-fixture/generated/event_subject"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/document_list_create_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestCheckedPostgresDocumentListUpdate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "document_list_update", nil)[record.StoreName]
	actor := &documentListCreateActor{}
	hooks := Hooks{
		OnBeforeUpdate: func(_ context.Context, _ permissions.Actor, value document_list_create_record.Model, projection document_list_create_record.Projection) (document_list_create_record.Model, document_list_create_record.Projection, error) {
			if projection.Subjects && len(value.Subjects) != 0 && value.Subjects[0].SubjectId == "rewrite" {
				value.Subjects[0].SubjectId = "revised"
			}
			return value, projection, nil
		},
		OnUpdate: func(_ context.Context, _ permissions.Actor, value document_list_create_record.Model, _ document_list_create_record.Projection, err error) error {
			if err == nil && len(value.Subjects) != 0 {
				value.Subjects[0].SubjectId = "hook copy"
			}
			return nil
		},
	}
	if _, err := newPostgresMutationClient(store, MutationHooks{}, hooks); !errors.Is(err, mutation.ErrUnsupported) {
		t.Fatalf("unacknowledged legacy hooks returned %v", err)
	}
	client, err := newPostgresMutationClient(store, MutationHooks{AcknowledgeLegacyUpdateHooks: true}, hooks)
	if err != nil {
		t.Fatal(err)
	}
	selection := document_list_create_record.NewProjection(false)
	selection.Id, selection.Label, selection.TenantId, selection.Subjects = true, true, true, true
	selection.SubjectsFields = event_subject.NewProjection(true)
	original := []event_subject.Model{{SubjectType: enum_model.Note, SubjectId: "original"}}
	created, _, err := client.Create(ctx, actor, document_list_create_record.Model{Label: "original", TenantId: "alpha", Subjects: original}, selection)
	if err != nil || len(created.Id) != 24 {
		t.Fatalf("document-list seed returned %+v and %v", created, err)
	}
	const foreignID = "000000000000000000000099"
	table := store.Table(record.TableName)
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,"tenantId",label,subjects) VALUES ($1,'beta','foreign','[]')`, foreignID); err != nil {
		t.Fatal(err)
	}

	assertStored := func(id, wantTenant, wantLabel string, wantSubjects []event_subject.Model) string {
		t.Helper()
		var raw *string
		var tenant, label, trace string
		err := store.Executor().QueryRow(ctx, `SELECT "tenantId",label,subjects::text,COALESCE(updated::text,'') FROM `+table+" WHERE id=$1", id).
			Scan(&tenant, &label, &raw, &trace)
		if err != nil || tenant != wantTenant || label != wantLabel {
			t.Fatalf("stored row has tenant %q, label %q and error %v", tenant, label, err)
		}
		var stored []event_subject.Model
		if raw != nil {
			if err := json.Unmarshal([]byte(*raw), &stored); err != nil {
				t.Fatal(err)
			}
		}
		if !reflect.DeepEqual(stored, wantSubjects) {
			t.Fatalf("stored document list = %#v, want %#v", stored, wantSubjects)
		}
		return trace
	}

	id := created.Id
	labelOnly := document_list_create_record.Projection{Id: true, Label: true}
	input := document_list_create_record.Model{Id: id, Label: "label only", Subjects: []event_subject.Model{}}
	value, visible, err := client.Update(ctx, actor, input, labelOnly)
	if err != nil || value.Label != "label only" || value.Subjects != nil || visible.Subjects || value.Updated.ActorId != actor.GetActorId() {
		t.Fatalf("label-only Update returned %+v, %+v and %v", value, visible, err)
	}
	priorTrace := assertStored(id, "alpha", "label only", original)

	wholeList := document_list_create_record.Projection{Id: true, Subjects: true, SubjectsFields: event_subject.NewProjection(true)}
	partial := wholeList
	partial.SubjectsFields.SubjectType = false
	input.Subjects = []event_subject.Model{{SubjectType: enum_model.Note, SubjectId: "first"}}
	if _, _, err := client.Update(ctx, actor, input, partial); coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
		t.Fatalf("partial list Update returned %v", err)
	}
	invalid := input
	invalid.Subjects = []event_subject.Model{{SubjectType: enum_model.Value("invalid"), SubjectId: "invalid"}}
	if _, _, err := client.Update(ctx, actor, invalid, wholeList); coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
		t.Fatalf("invalid enum Update returned %v", err)
	}
	foreign := input
	foreign.Id = foreignID
	if _, _, err := client.Update(ctx, actor, foreign, wholeList); coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
		t.Fatalf("foreign list Update returned %v", err)
	}
	if got := assertStored(id, "alpha", "label only", original); got != priorTrace {
		t.Fatal("a rejected Update changed the stored trace")
	}
	assertStored(foreignID, "beta", "foreign", []event_subject.Model{})

	input.Subjects = []event_subject.Model{
		{SubjectType: enum_model.Note, SubjectId: "rewrite"},
		{SubjectType: enum_model.CreateRecord, SubjectId: "second"},
		{SubjectType: enum_model.CreateRecord, SubjectId: "second"},
	}
	want := append([]event_subject.Model(nil), input.Subjects...)
	want[0].SubjectId = "revised"
	value, visible, err = client.Update(ctx, actor, input, wholeList)
	if err != nil || !reflect.DeepEqual(value.Subjects, want) || input.Subjects[0].SubjectId != "rewrite" ||
		!visible.Subjects || visible.SubjectsFields != wholeList.SubjectsFields || value.Updated.ActorId != actor.GetActorId() {
		t.Fatalf("document-list Update returned %+v, %+v and %v, input %+v", value, visible, err, input)
	}
	trace := assertStored(id, "alpha", "label only", want)
	value, visible, err = client.Update(ctx, actor, input, wholeList)
	if err != nil || !reflect.DeepEqual(value.Subjects, want) || visible.Updated {
		t.Fatalf("unchanged document-list Update returned %+v, %+v and %v", value, visible, err)
	}
	if got := assertStored(id, "alpha", "label only", want); got != trace {
		t.Fatal("an unchanged Update changed the stored trace")
	}

	for _, subjects := range [][]event_subject.Model{{}, nil} {
		input.Subjects = subjects
		value, visible, err := client.Update(ctx, actor, input, wholeList)
		if err != nil || !reflect.DeepEqual(value.Subjects, subjects) || !visible.Updated || value.Updated.ActorId != actor.GetActorId() {
			t.Fatalf("empty or nil document-list Update returned %+v, %+v and %v", value, visible, err)
		}
		assertStored(id, "alpha", "label only", subjects)
	}
}
