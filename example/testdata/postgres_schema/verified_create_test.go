package create_record_api

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/create_record"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestGeneratedCreateRejectsTriggerRewrite(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	table := store.Table(record.TableName)
	move := store.Table("move_created_row")
	if _, err := store.Executor().Exec(ctx, "CREATE FUNCTION "+move+"() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN UPDATE "+table+` SET "tenantId"='beta' WHERE id=NEW.id; RETURN NULL; END $$`); err != nil {
		t.Fatal(err)
	}
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	var success int
	client := newPostgresCreateClient(store, Hooks{OnCreate: func(_ context.Context, _ permissions.Actor, _ create_record.Model, _ create_record.Projection, err error) error {
		if err == nil {
			success++
		}
		return nil
	}})
	for _, trigger := range []string{
		"CREATE TRIGGER move_created AFTER INSERT ON " + table + " FOR EACH ROW EXECUTE FUNCTION " + move + "()",
		"CREATE CONSTRAINT TRIGGER move_created AFTER INSERT ON " + table + " DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION " + move + "()",
	} {
		if _, err := store.Executor().Exec(ctx, trigger); err != nil {
			t.Fatal(err)
		}
		item := batchItem("creates outside scope", "alpha")
		got, projection, err := client.Create(ctx, actor, item.Value, item.Projection)
		if got != (create_record.Model{}) || projection != (create_record.Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected ||
			success != 0 {
			t.Fatalf("trigger rewrite claimed a committed record: %+v, %+v, %v, hooks=%d", got, projection, err, success)
		}
		assertCreateCount(t, ctx, store, 0)
		if _, err := store.Executor().Exec(ctx, "DROP TRIGGER move_created ON "+table); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGeneratedCreateRejectsChangedActor(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	var after, laterBefore int
	client := newPostgresCreateClient(store, Hooks{
		OnBeforeCreate: func(_ context.Context, _ permissions.Actor, obj create_record.Model, selection create_record.Projection) (create_record.Model, create_record.Projection, error) {
			actor.tenant = "beta"
			obj.TenantId = "beta"
			return obj, selection, nil
		},
		OnCreate: func(context.Context, permissions.Actor, create_record.Model, create_record.Projection, error) error {
			after++
			return nil
		},
	}, Hooks{OnBeforeCreate: func(_ context.Context, _ permissions.Actor, obj create_record.Model, selection create_record.Projection) (create_record.Model, create_record.Projection, error) {
		laterBefore++
		return obj, selection, nil
	}})
	item := batchItem("original tenant", "alpha")
	got, projection, err := client.Create(ctx, actor, item.Value, item.Projection)
	if got != (create_record.Model{}) || projection != (create_record.Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized ||
		after != 0 || laterBefore != 0 {
		t.Fatalf("changed actor reached storage or later hooks: %+v, %+v, %v, calls=%d/%d", got, projection, err, laterBefore, after)
	}
	assertCreateCount(t, ctx, store, 0)
}

func TestGeneratedCreateReportsUnknownCommit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	commitCtx, cancelCommit := context.WithCancel(ctx)
	defer cancelCommit()
	tracer := &patchCommitProbe{cancel: cancelCommit}
	store := createFixtureStore(t, ctx, tracer)
	var callbacks int
	client := newPostgresCreateClient(store, Hooks{OnCreate: func(context.Context, permissions.Actor, create_record.Model, create_record.Projection, error) error {
		callbacks++
		return nil
	}})
	tracer.active.Store(true)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	item := batchItem("uncertain", "alpha")
	got, projection, err := client.Create(commitCtx, actor, item.Value, item.Projection)
	if got != (create_record.Model{}) || projection != (create_record.Projection{}) || !errors.Is(err, mutation.ErrUnknownOutcome) ||
		coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || callbacks != 0 {
		t.Fatalf("unacknowledged Create returned %+v, %+v, %v, hooks=%d", got, projection, err, callbacks)
	}
}

func TestGeneratedCreateHookObservesCommittedProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	hookFailure := errors.New("fixture after-create failure")
	client := newPostgresCreateClient(store, Hooks{
		OnCreate: func(ctx context.Context, _ permissions.Actor, value create_record.Model, projection create_record.Projection, err error) error {
			if err != nil || value.Id == "" || value.WriteOnly != "" || projection.WriteOnly || !projection.Created {
				t.Fatalf("hook received an unverified or unprojected result: %+v, %+v, %v", value, projection, err)
			}
			assertCreateCount(t, ctx, store, 1)
			return hookFailure
		},
	})
	item := batchItem("committed before hook", "alpha")
	value, projection, err := client.Create(ctx, actor, item.Value, item.Projection)
	var postCommit *mutation.PostCommitError
	if !errors.As(err, &postCommit) || !errors.Is(err, hookFailure) || value.Label != item.Value.Label || !projection.Label {
		t.Fatalf("hook failure obscured the committed result: %+v, %+v, %v", value, projection, err)
	}
}
