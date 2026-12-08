package bootstrap_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_binding"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_delete"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_collection_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/note"
	mutation "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGeneratedScopedDeleteOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, _, stores := patchFixture(t, ctx, "scoped_delete")
	store := stores["work"]
	table := store.Table(create_record.TableName)
	const id = "abcdef000000000000000010"
	const missing = "000000000000000000000010"
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,label,"tenantId") VALUES ($1,'original','alpha')`, id); err != nil {
		t.Fatal(err)
	}
	actor := func(role enum_role.Value, scope string) *patchActor {
		return &patchActor{actorType: permissions.ActorTypeWorker, roles: []actor_role.Model{{Role: role, TenantId: scope}}}
	}
	allowed := actor(enum_role.TenantUser, "alpha")
	rejected := mutation.Result{Outcome: mutation.OutcomeRejected}
	for _, tc := range []struct {
		name  string
		id    string
		store postgres_binding.Store
		actor *patchActor
		err   error
	}{
		{"wrong store", id, stores["audit"], allowed, mutation.ErrInvalid},
		{"invalid ID", "bad", store, allowed, mutation.ErrInvalid},
		{"write without read", id, store, actor(enum_role.CreateOnly, "alpha"), mutation.ErrUnauthorized},
		{"incomplete scope", id, store, actor(enum_role.TenantUser, ""), mutation.ErrUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := create_record.DeleteByID(ctx, tc.store, tc.actor, tc.id); got != rejected || !errors.Is(err, tc.err) {
				t.Fatalf("got %+v and %v, want %v", got, err, tc.err)
			}
		})
	}

	noMatch := mutation.Result{Outcome: mutation.OutcomeNotMatched, CountsKnown: true}
	if got, err := create_record.DeleteByID(ctx, store, allowed, missing); got != noMatch || err != nil {
		t.Fatalf("missing delete returned %+v and %v", got, err)
	}
	if got, err := create_record.DeleteByID(ctx, store, actor(enum_role.TenantUser, "other"), id); got != noMatch || err != nil {
		t.Fatalf("unauthorized row and absent row differ: %+v and %v", got, err)
	}
	assertDeletePresence(t, ctx, store, table, id, true)

	noteTable := store.Table(note.TableName)
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+noteTable+` (id,label) VALUES ($1,'protected')`, id); err != nil {
		t.Fatal(err)
	}
	if got, err := note.DeleteByID(ctx, store, actor(enum_role.User, ""), id); got != rejected || !errors.Is(err, mutation.ErrUnauthorized) {
		t.Fatalf("default delete policy allowed %+v and %v", got, err)
	}
	assertDeletePresence(t, ctx, store, noteTable, id, true)

	effects := store.Table("delete_effects")
	hook := store.Table("discard_delete")
	for _, statement := range []string{
		"CREATE TABLE " + effects + " (id text)",
		"CREATE FUNCTION " + hook + "() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN INSERT INTO " + effects + " VALUES (OLD.id); RETURN NULL; END $$",
		"CREATE TRIGGER prevent_delete BEFORE DELETE ON " + table + " FOR EACH ROW EXECUTE FUNCTION " + hook + "()",
	} {
		if _, err := store.Executor().Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := create_record.DeleteByID(ctx, store, allowed, id); got != rejected || !errors.Is(err, postgres_delete.ErrDeleteCount) {
		t.Fatalf("trigger-suppressed delete returned %+v and %v", got, err)
	}
	assertDeletePresence(t, ctx, store, table, id, true)
	assertDeletePresence(t, ctx, store, effects, id, false)
	if _, err := store.Executor().Exec(ctx, "DROP TRIGGER prevent_delete ON "+table); err != nil {
		t.Fatal(err)
	}

	reinsert := store.Table("reinsert_deleted_row")
	procedure := "CREATE FUNCTION " + reinsert + "() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN INSERT INTO " + table + ` (id,label,"tenantId") VALUES (OLD.id,'replacement','other'); RETURN NULL; END $$`
	if _, err := store.Executor().Exec(ctx, procedure); err != nil {
		t.Fatal(err)
	}
	for _, trigger := range []string{
		"CREATE TRIGGER reinsert_row AFTER DELETE ON " + table + " FOR EACH ROW EXECUTE FUNCTION " + reinsert + "()",
		"CREATE CONSTRAINT TRIGGER reinsert_row AFTER DELETE ON " + table + " DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION " + reinsert + "()",
	} {
		if _, err := store.Executor().Exec(ctx, trigger); err != nil {
			t.Fatal(err)
		}
		if got, err := create_record.DeleteByID(ctx, store, allowed, id); got != rejected || !errors.Is(err, postgres_delete.ErrDeleteState) {
			t.Fatalf("delete that left a replacement returned %+v and %v", got, err)
		}
		var original string
		if err := store.Executor().QueryRow(ctx, "SELECT label FROM "+table+" WHERE id=$1", id).Scan(&original); err != nil || original != "original" {
			t.Fatalf("replacement trigger survived rollback: label=%q err=%v", original, err)
		}
		if _, err := store.Executor().Exec(ctx, "DROP TRIGGER reinsert_row ON "+table); err != nil {
			t.Fatal(err)
		}
	}

	ack := mutation.Result{Outcome: mutation.OutcomeModified, CountsKnown: true, MatchedCount: 1, ModifiedCount: 1}
	if got, err := create_record.DeleteByID(ctx, store, allowed, strings.ToUpper(id)); got != ack || err != nil {
		t.Fatalf("committed scoped delete returned %+v and %v", got, err)
	}
	assertDeletePresence(t, ctx, store, table, id, false)
	if got, err := create_record.DeleteByID(ctx, store, allowed, id); got != noMatch || err != nil {
		t.Fatalf("repeated delete returned %+v and %v", got, err)
	}
}

func TestGeneratedDeleteRespectsRestrictedReference(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, _, stores := patchFixture(t, ctx, "referenced_delete")
	store := stores["work"]
	table := store.Table(nested_collection_record.TableName)
	owner := store.Table("junction_owners")
	const rowID = "abcdef000000000000000011"
	const ownerID = "abcdef000000000000000012"
	if _, err := nested_collection_record.Insert(ctx, store, nested_collection_record.FullRow{Row: nested_collection_record.Row{Id: rowID}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+owner+" (id) VALUES ($1)", ownerID); err != nil {
		t.Fatal(err)
	}
	var association string
	if err := store.Executor().QueryRow(ctx, `SELECT pg_catalog.quote_ident(ns.nspname) || '.' || pg_catalog.quote_ident(relation.relname)
		FROM pg_catalog.pg_constraint AS fk
		JOIN pg_catalog.pg_class AS relation ON relation.oid = fk.conrelid
		JOIN pg_catalog.pg_namespace AS ns ON ns.oid = relation.relnamespace
		WHERE fk.confrelid = pg_catalog.to_regclass($1) AND fk.conname = 'fk_target'`, table).Scan(&association); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+association+" (owner_id, ordinal, target_id) VALUES ($1,0,$2)", ownerID, rowID); err != nil {
		t.Fatal(err)
	}
	actor := &patchActor{actorType: permissions.ActorTypeWorker, roles: []actor_role.Model{{Role: enum_role.User}}}
	var pgErr *pgconn.PgError
	if got, err := nested_collection_record.DeleteByID(ctx, store, actor, rowID); got.Outcome != mutation.OutcomeRejected || !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Fatalf("referenced delete returned %+v and %v", got, err)
	}
	assertDeletePresence(t, ctx, store, table, rowID, true)
	var associated bool
	if err := store.Executor().QueryRow(ctx, "SELECT EXISTS(SELECT FROM "+association+" WHERE owner_id=$1 AND target_id=$2)", ownerID, rowID).Scan(&associated); err != nil || !associated {
		t.Fatalf("delete changed the reference: present=%t err=%v", associated, err)
	}
	if _, err := store.Executor().Exec(ctx, "DELETE FROM "+association+" WHERE owner_id=$1 AND target_id=$2", ownerID, rowID); err != nil {
		t.Fatal(err)
	}
	if got, err := nested_collection_record.DeleteByID(ctx, store, actor, rowID); got.Outcome != mutation.OutcomeModified || err != nil {
		t.Fatalf("delete after reference removal returned %+v and %v", got, err)
	}
	assertDeletePresence(t, ctx, store, owner, ownerID, true)
}

func TestGeneratedDeleteRechecksLockedScope(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	work, observer, stores := patchFixture(t, ctx, "delete_lock_scope")
	store := stores["work"]
	table := store.Table(create_record.TableName)
	const id = "abcdef000000000000000013"
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,label,"tenantId") VALUES ($1,'scope race','alpha')`, id); err != nil {
		t.Fatal(err)
	}
	var waiter int32
	if err := work.Pool.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&waiter); err != nil {
		t.Fatal(err)
	}
	admin := newPool(t, ctx, fixtureDSN(t), "")
	tx, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	blocker := int32(tx.Conn().PgConn().PID())
	if _, err := tx.Exec(ctx, "UPDATE "+table+` SET "tenantId"='beta' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}

	type outcome struct {
		result mutation.Result
		err    error
	}
	results := make(chan outcome, 1)
	go func() {
		actor := &patchActor{actorType: permissions.ActorTypeWorker, roles: []actor_role.Model{{Role: enum_role.TenantUser, TenantId: "alpha"}}}
		got, err := create_record.DeleteByID(ctx, store, actor, id)
		results <- outcome{got, err}
	}()
	awaitFixtureLock(t, ctx, observer.Pool, blocker, waiter)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	got := <-results
	if got.result != (mutation.Result{Outcome: mutation.OutcomeNotMatched, CountsKnown: true}) || got.err != nil {
		t.Fatalf("delete used stale scope: %+v and %v", got.result, got.err)
	}
	assertDeletePresence(t, ctx, store, table, id, true)
}

func TestGeneratedDeleteReportsUnknownCommit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	work, audit, stores := patchFixture(t, ctx, "delete_commit")
	const id = "abcdef000000000000000014"
	table := stores["work"].Table(create_record.TableName)
	if _, err := work.Pool.Exec(ctx, "INSERT INTO "+table+` (id,label,"tenantId") VALUES ($1,'commit testing','alpha')`, id); err != nil {
		t.Fatal(err)
	}
	commitCtx, cancelCommit := context.WithCancel(ctx)
	defer cancelCommit()
	config, err := pgxpool.ParseConfig(fixtureDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = pgx.Identifier{work.Schema}.Sanitize()
	config.ConnConfig.Tracer = cancelOnCommit{cancel: cancelCommit}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	faulting, err := postgres_binding.Resolve(ctx, map[string]postgres_binding.Binding{
		"work": {Pool: pool, Schema: work.Schema}, "audit": postgres_binding.Binding(audit),
	})
	if err != nil {
		t.Fatal(err)
	}
	actor := &patchActor{actorType: permissions.ActorTypeWorker, roles: []actor_role.Model{{Role: enum_role.TenantUser, TenantId: "alpha"}}}
	got, err := create_record.DeleteByID(commitCtx, faulting["work"], actor, id)
	if got != (mutation.Result{Outcome: mutation.OutcomeUnknown}) || !errors.Is(err, mutation.ErrUnknownOutcome) || !errors.Is(err, context.Canceled) {
		t.Fatalf("unacknowledged delete returned %+v and %v", got, err)
	}
}

func assertDeletePresence(t *testing.T, ctx context.Context, store postgres_binding.Store, table, id string, want bool) {
	t.Helper()
	var present bool
	if err := store.Executor().QueryRow(ctx, "SELECT EXISTS(SELECT FROM "+table+" WHERE id=$1)", id).Scan(&present); err != nil || present != want {
		t.Fatalf("storage presence for %q = %t, want %t, err=%v", id, present, want, err)
	}
}
