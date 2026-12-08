package create_record_api

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/create_record"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_value"
)

func batchItem(label, tenant string) BatchCreateItem {
	return BatchCreateItem{
		Value:      create_record.Model{Label: label, TenantId: tenant, WriteOnly: "private"},
		Projection: create_record.Projection{Label: true, TenantId: true, WriteOnly: true},
	}
}

func TestGeneratedAuthorizedBatchCreate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := AsBatchCreateClient(client)
	if err != nil {
		t.Fatal(err)
	}
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	actor.Name = "Batch Tester"
	if got, err := batch.CreateBatch(ctx, actor, nil); got == nil || len(got) != 0 || err != nil {
		t.Fatalf("empty batch returned %+v and %v", got, err)
	}
	oversized := make([]BatchCreateItem, record.MaxInsertBatchRows+1)
	if got, err := batch.CreateBatch(ctx, actor, oversized); got != nil || coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
		t.Fatalf("oversized batch returned %d rows and %v", len(got), err)
	}

	forged := batchItem("forged ID", "alpha")
	forged.Value.Id = "abcdef000000000000000099"
	for _, tc := range []struct {
		item BatchCreateItem
		code coded_error.Code
	}{
		{batchItem("", "alpha"), coded_error.CodeInvalidRequest},
		{batchItem("other tenant", "beta"), coded_error.CodeUnauthorized},
		{forged, coded_error.CodeInvalidRequest},
	} {
		got, err := batch.CreateBatch(ctx, actor, []BatchCreateItem{batchItem("would be valid", "alpha"), tc.item})
		if got != nil || coded_error.ResolveErrorCode(err) != tc.code {
			t.Fatalf("invalid final item returned %+v and %v", got, err)
		}
		assertCreateCount(t, ctx, store, 0)
	}

	result, err := batch.CreateBatch(ctx, actor, []BatchCreateItem{batchItem("first", "alpha"), batchItem("second", "alpha")})
	if err != nil || len(result) != 2 {
		t.Fatalf("batch returned %+v and %v", result, err)
	}
	for index, label := range []string{"first", "second"} {
		item := result[index]
		id, err := postgres_value.NormalizeID(item.Value.Id)
		if err != nil || id != item.Value.Id || item.Value.Label != label || item.Value.TenantId != "alpha" ||
			item.Value.WriteOnly != "" || item.Projection.WriteOnly || !item.Projection.Created ||
			item.Value.Created.ActorId != actor.GetActorId() || item.Value.Created.ActorName != actor.Name {
			t.Fatalf("unexpected ordered result for %q: %+v and %v", label, item, err)
		}
		stored, _, err := client.SelectById(ctx, actor, create_record.SelectByIdQuery{Id: id}, NewProjection(true))
		if err != nil || stored.Label != label || stored.Created != item.Value.Created {
			t.Fatalf("authorized follow-up read differed from the committed batch: %+v and %v", stored, err)
		}
	}
	if result[0].Value.Id == result[1].Value.Id {
		t.Fatal("batch returned repeated identifiers")
	}

	duplicate := []BatchCreateItem{batchItem("before duplicate", "alpha"), batchItem("first", "alpha")}
	if got, err := batch.CreateBatch(ctx, actor, duplicate); got != nil || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected ||
		strings.Contains(err.Error(), "23505") {
		t.Fatalf("duplicate batch returned %+v and %v", got, err)
	}
	assertCreateCount(t, ctx, store, 2)

	writer := &fixtureActor{role: enum_role.CreateOnly, tenant: "alpha"}
	redacted, err := batch.CreateBatch(ctx, writer, []BatchCreateItem{batchItem("write only row", "alpha")})
	if err != nil || len(redacted) != 1 || redacted[0] != (BatchCreateResult{}) {
		t.Fatalf("writer received a readable row: %+v and %v", redacted, err)
	}
	assertCreateCount(t, ctx, store, 3)

	calls := 0
	withLegacyHook, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnBeforeCreate: func(_ context.Context, _ permissions.Actor, value create_record.Model, projection create_record.Projection) (create_record.Model, create_record.Projection, error) {
			calls++
			return value, projection, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := AsBatchCreateClient(withLegacyHook); got != nil || !errors.Is(err, mutation.ErrUnsupported) || calls != 0 {
		t.Fatalf("batch capability skipped a create hook: %v and %v, calls=%d", got, err, calls)
	}
	single := batchItem("single with hook", "alpha")
	if _, _, err := withLegacyHook.Create(ctx, actor, single.Value, single.Projection); err != nil || calls != 1 {
		t.Fatalf("ordinary Create did not preserve the hook: %v, calls=%d", err, calls)
	}
}

func TestGeneratedBatchCreateRollsBackSuppression(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := AsBatchCreateClient(client)
	if err != nil {
		t.Fatal(err)
	}
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	table := store.Table(record.TableName)
	if _, err := store.Executor().Exec(ctx, "CREATE RULE suppress_item AS ON INSERT TO "+table+" WHERE NEW.label='suppressed' DO INSTEAD NOTHING"); err != nil {
		t.Fatal(err)
	}
	items := []BatchCreateItem{batchItem("would insert", "alpha"), batchItem("suppressed", "alpha")}
	if got, err := batch.CreateBatch(ctx, actor, items); got != nil || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected {
		t.Fatalf("partly suppressed batch returned %+v and %v", got, err)
	}
	assertCreateCount(t, ctx, store, 0)
}

type changingBatchActor struct {
	fixtureActor
	reads int
}

func (actor *changingBatchActor) GetActorRoles() []actor_role.Model {
	actor.reads++
	tenant := "alpha"
	if actor.reads == 4 {
		tenant = "beta"
	}
	return []actor_role.Model{{Role: enum_role.TenantUser, TenantId: tenant}}
}

func TestGeneratedBatchCreateUsesOneActorScope(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := AsBatchCreateClient(client)
	if err != nil {
		t.Fatal(err)
	}
	actor := &changingBatchActor{fixtureActor: fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}}
	items := []BatchCreateItem{batchItem("first scope", "alpha"), batchItem("temporary scope", "beta")}
	if got, err := batch.CreateBatch(ctx, actor, items); got != nil || coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("batch combined changing actor claims: %+v and %v, role reads=%d", got, err, actor.reads)
	}
	assertCreateCount(t, ctx, store, 0)
}

func TestGeneratedBatchCreateRejectsAfterInsertRewrite(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := AsBatchCreateClient(client)
	if err != nil {
		t.Fatal(err)
	}
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	table := store.Table(record.TableName)
	move := store.Table("move_after_create")
	if _, err := store.Executor().Exec(ctx, "CREATE FUNCTION "+move+"() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN UPDATE "+table+` SET "tenantId"='beta' WHERE id=NEW.id AND label='move me'; RETURN NULL; END $$`); err != nil {
		t.Fatal(err)
	}
	for _, trigger := range []string{
		"CREATE TRIGGER move_row AFTER INSERT ON " + table + " FOR EACH ROW EXECUTE FUNCTION " + move + "()",
		"CREATE CONSTRAINT TRIGGER move_row AFTER INSERT ON " + table + " DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION " + move + "()",
	} {
		if _, err := store.Executor().Exec(ctx, trigger); err != nil {
			t.Fatal(err)
		}
		items := []BatchCreateItem{batchItem("keep me", "alpha"), batchItem("move me", "alpha")}
		if got, err := batch.CreateBatch(ctx, actor, items); got != nil || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected {
			t.Fatalf("batch returned rows outside its verified scope: %+v and %v", got, err)
		}
		assertCreateCount(t, ctx, store, 0)
		if _, err := store.Executor().Exec(ctx, "DROP TRIGGER move_row ON "+table); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGeneratedBatchCreateReportsUnknownCommit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	commitCtx, cancelCommit := context.WithCancel(ctx)
	defer cancelCommit()
	tracer := &patchCommitProbe{cancel: cancelCommit}
	store := createFixtureStore(t, ctx, tracer)
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := AsBatchCreateClient(client)
	if err != nil {
		t.Fatal(err)
	}
	tracer.active.Store(true)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	items := []BatchCreateItem{batchItem("uncertain", "alpha")}
	if results, err := batch.CreateBatch(commitCtx, actor, items); results != nil || !errors.Is(err, mutation.ErrUnknownOutcome) {
		t.Fatalf("unacknowledged batch returned %+v and %v", results, err)
	}
}
