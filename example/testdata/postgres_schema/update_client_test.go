package create_record_api

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_trace"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/create_record"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestGeneratedPostgresClientCRUD(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	actor.Name = "Fixture Operator"
	var before, after int
	var mode string
	afterError := errors.New("fixture after-update failure")
	client, err := newPostgresMutationClient(store, MutationHooks{AcknowledgeLegacyUpdateHooks: true}, Hooks{
		OnBeforeUpdate: func(_ context.Context, _ permissions.Actor, obj create_record.Model, chosen create_record.Projection) (create_record.Model, create_record.Projection, error) {
			before++
			switch mode {
			case "invalid rewrite":
				obj.Label = ""
			case "actor changed":
				actor.tenant = "beta"
			case "rewrite":
				obj.Label = "rewritten"
				obj.TenantId = "beta"
			}
			return obj, chosen, nil
		},
		OnUpdate: func(_ context.Context, _ permissions.Actor, result create_record.Model, selected create_record.Projection, err error) error {
			after++
			if result.WriteOnly != "" || selected.WriteOnly || selected.TenantId || result.TenantId != "" {
				t.Fatalf("update hook received a protected or hidden field: %+v, %+v", result, selected)
			}
			if mode == "after failure" {
				return afterError
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	created, _, err := client.Create(ctx, actor, create_record.Model{Label: "original", TenantId: "alpha", WriteOnly: "private"}, create_record.Projection{
		Label: true, TenantId: true, WriteOnly: true,
	})
	if err != nil || created.Id == "" || created.Created.ActorId != actor.GetActorId() {
		t.Fatalf("generated Create returned %+v and %v", created, err)
	}
	id := created.Id
	lookup := func() Model {
		t.Helper()
		got, selected, err := client.SelectById(ctx, actor, create_record.SelectByIdQuery{Id: id}, NewProjection(true))
		if err != nil || got.Id != id || selected.WriteOnly || got.WriteOnly != "" {
			t.Fatalf("generated SelectById returned %+v, %+v and %v", got, selected, err)
		}
		return got
	}
	if row := lookup(); row.Label != "original" || row.TenantId != "alpha" || row.Updated.ActorId != "" {
		t.Fatalf("initial read returned %+v", row)
	}

	timestamp := time.Date(2026, 6, 12, 14, 0, 0, 123456789, time.FixedZone("local", 3600))
	obj := create_record.Model{
		Id: strings.ToUpper(id), Label: "proposed", TenantId: "beta", Guarded: "forged", OccurredAt: timestamp,
		Created: actor_trace.Model{ActorId: "forged-create"}, Updated: actor_trace.Model{ActorId: "forged-update"},
	}
	chosen := create_record.Projection{Label: true, TenantId: true, Guarded: true, OccurredAt: true, Created: true, Updated: true}
	var nilActor *fixtureActor
	invalidID := obj
	invalidID.Id = "bad"
	for _, tc := range []struct {
		name      string
		actor     *fixtureActor
		value     create_record.Model
		selection create_record.Projection
		code      coded_error.Code
	}{
		{"typed nil actor", nilActor, obj, chosen, coded_error.CodeUnauthorized},
		{"invalid ID", actor, invalidID, chosen, coded_error.CodeInvalidRequest},
		{"unreadable target", actor, obj, create_record.Projection{WriteOnly: true}, coded_error.CodeUnauthorized},
		{"missing root read grant", &fixtureActor{role: enum_role.CreateOnly, tenant: "alpha"}, obj, chosen, coded_error.CodeUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, p, err := client.Update(ctx, tc.actor, tc.value, tc.selection)
			if got != (create_record.Model{}) || p != (create_record.Projection{}) || coded_error.ResolveErrorCode(err) != tc.code || before != 0 || after != 0 {
				t.Fatalf("invalid update returned %+v, %+v and %v, hooks=%d/%d", got, p, err, before, after)
			}
		})
	}
	for _, tc := range []struct {
		mode string
		code coded_error.Code
	}{
		{"invalid rewrite", coded_error.CodeInvalidRequest},
		{"actor changed", coded_error.CodeUnauthorized},
	} {
		mode = tc.mode
		got, p, err := client.Update(ctx, actor, obj, chosen)
		actor.tenant = "alpha"
		if got != (create_record.Model{}) || p != (create_record.Projection{}) || coded_error.ResolveErrorCode(err) != tc.code || after != 0 {
			t.Fatalf("%s returned %+v, %+v and %v, after=%d", mode, got, p, err, after)
		}
	}
	mode = "missing"
	other := &fixtureActor{role: enum_role.TenantUser, tenant: "beta"}
	_, _, denied := client.Update(ctx, other, obj, chosen)
	missing := obj
	missing.Id = "000000000000000000000099"
	_, _, absent := client.Update(ctx, actor, missing, chosen)
	if coded_error.ResolveErrorCode(absent) != coded_error.CodeNotFound || denied == nil || denied.Error() != absent.Error() || after != 2 {
		t.Fatalf("filtered and missing updates differed: %v, %v, after=%d", denied, absent, after)
	}
	if row := lookup(); row.Label != "original" || row.TenantId != "alpha" || row.Updated.ActorId != "" {
		t.Fatalf("rejected updates changed the row: %+v", row)
	}

	mode = "rewrite"
	got, p, err := client.Update(ctx, actor, obj, chosen)
	if err != nil || got.Id != id || got.Label != "rewritten" || !got.OccurredAt.Equal(timestamp.UTC().Truncate(time.Millisecond)) ||
		p.TenantId || p.Guarded || p.Created || got.Created != (actor_trace.Model{}) || !p.Updated || !p.UpdatedByWorker ||
		got.Updated.ActorId != actor.GetActorId() || got.UpdatedByWorker != got.Updated {
		t.Fatalf("acknowledged Update returned %+v, %+v and %v", got, p, err)
	}
	trace := got.Updated
	row := lookup()
	if row.Label != "rewritten" || row.TenantId != "alpha" || row.Guarded != "" || row.Updated != trace ||
		row.Created != created.Created {
		t.Fatalf("stored update did not match the response: %+v", row)
	}

	mode = "no-op"
	obj.Label = "rewritten"
	got, p, err = client.Update(ctx, actor, obj, chosen)
	if err != nil || got.Label != "rewritten" || p.Updated || p.UpdatedByWorker || lookup().Updated != trace {
		t.Fatalf("no-op reported a new trace: %+v, %+v and %v", got, p, err)
	}

	mode = "after failure"
	obj.Label = "committed before hook failed"
	got, p, err = client.Update(ctx, actor, obj, chosen)
	var hookErr *mutation.PostCommitError
	if !errors.As(err, &hookErr) || !errors.Is(err, afterError) || got.Label != obj.Label || !p.Label || lookup().Label != obj.Label {
		t.Fatalf("post-commit hook erased the acknowledged update: %+v, %+v and %v", got, p, err)
	}
	if err := client.Delete(ctx, actor, id); err != nil {
		t.Fatal(err)
	}
	if _, _, err := client.SelectById(ctx, actor, create_record.SelectByIdQuery{Id: id}, NewProjection(true)); coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
		t.Fatalf("generated Delete left the ID readable: %v", err)
	}
}

func TestGeneratedUpdateClientReportsUnknownCommit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	commitCtx, cancelCommit := context.WithCancel(ctx)
	defer cancelCommit()
	tracer := &patchCommitProbe{cancel: cancelCommit}
	store := createFixtureStore(t, ctx, tracer)
	id := insertPatchFixture(t, ctx, store)
	var after int
	client, err := newPostgresMutationClient(store, MutationHooks{AcknowledgeLegacyUpdateHooks: true}, Hooks{
		OnUpdate: func(context.Context, permissions.Actor, create_record.Model, create_record.Projection, error) error {
			after++
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	tracer.active.Store(true)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	got, chosen, err := client.Update(commitCtx, actor, create_record.Model{Id: id, Label: "uncertain"}, create_record.Projection{Label: true})
	if got != (create_record.Model{}) || chosen != (create_record.Projection{}) || !errors.Is(err, mutation.ErrUnknownOutcome) ||
		coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || after != 0 {
		t.Fatalf("unacknowledged Update returned %+v, %+v and %v, callbacks=%d", got, chosen, err, after)
	}
}

func TestGeneratedUpdateClientPreservesStorageError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	id := insertPatchFixture(t, ctx, store)
	table := store.Table(record.TableName)
	if _, err := store.Executor().Exec(ctx, "CREATE RULE skip_update AS ON UPDATE TO "+table+" DO INSTEAD NOTHING"); err != nil {
		t.Fatal(err)
	}
	var after int
	client, err := newPostgresMutationClient(store, MutationHooks{AcknowledgeLegacyUpdateHooks: true}, Hooks{
		OnUpdate: func(_ context.Context, _ permissions.Actor, got create_record.Model, projection create_record.Projection, err error) error {
			after++
			if got != (create_record.Model{}) || projection != (create_record.Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected {
				t.Fatalf("failed update supplied a success observation: %+v, %+v and %v", got, projection, err)
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	got, chosen, err := client.Update(ctx, actor, create_record.Model{Id: id, Label: "requested"}, create_record.Projection{Label: true})
	if got != (create_record.Model{}) || chosen != (create_record.Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || after != 1 ||
		strings.Contains(err.Error(), "skip_update") {
		t.Fatalf("callback masked or exposed failure: %+v, %+v and %v, callbacks=%d", got, chosen, err, after)
	}
}

func TestGeneratedUpdateRejectsTriggerReversal(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	id := insertPatchFixture(t, ctx, store)
	table := store.Table(record.TableName)
	effects := store.Table("update_effects")
	reverse := store.Table("reverse_update")
	for _, sql := range []string{
		"CREATE TABLE " + effects + " (id text)",
		"CREATE FUNCTION " + reverse + "() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN " +
			"IF pg_catalog.pg_trigger_depth() = 1 THEN INSERT INTO " + effects + " VALUES (OLD.id); " +
			"UPDATE " + table + ` SET label=OLD.label,updated=OLD.updated,"updatedByWorker"=OLD."updatedByWorker" WHERE id=OLD.id; ` +
			"END IF; RETURN NULL; END $$",
	} {
		if _, err := store.Executor().Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	for _, trigger := range []string{
		"CREATE TRIGGER reverse_row AFTER UPDATE ON " + table + " FOR EACH ROW EXECUTE FUNCTION " + reverse + "()",
		"CREATE CONSTRAINT TRIGGER reverse_row AFTER UPDATE ON " + table + " DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION " + reverse + "()",
	} {
		if _, err := store.Executor().Exec(ctx, trigger); err != nil {
			t.Fatal(err)
		}
		row, selection, err := client.Update(ctx, actor, create_record.Model{Id: id, Label: "requested"}, create_record.Projection{Label: true})
		if row != (create_record.Model{}) || selection != (create_record.Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected {
			t.Fatalf("reversed update claimed success: %+v, %+v and %v", row, selection, err)
		}
		var changed bool
		if err := store.Executor().QueryRow(ctx, "SELECT EXISTS(SELECT FROM "+effects+")").Scan(&changed); err != nil || changed {
			t.Fatalf("reversed update committed side effects: changed=%t err=%v", changed, err)
		}
		if _, err := store.Executor().Exec(ctx, "DROP TRIGGER reverse_row ON "+table); err != nil {
			t.Fatal(err)
		}
	}
}
