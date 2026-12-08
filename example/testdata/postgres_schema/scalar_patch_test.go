package bootstrap_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_trace"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_binding"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_patch"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/note"
	mutation "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGeneratedScalarPatchOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	work, audit, stores := patchFixture(t, ctx, "scalar_patch")
	const id = "abcdef000000000000000001"
	const seed = `INSERT INTO "notes" ("id","label","counter") VALUES ($1, 'in-scope', NULL)`
	if _, err := work.Pool.Exec(ctx, seed, id); err != nil {
		t.Fatal(err)
	}
	primary := stores["work"]
	label := predicateField[string]("label")
	counter := predicateField[int]("counter")
	tenant := label.Eq("in-scope")
	trace := actor_trace.Model{ActorId: "worker:patch", ActorType: "Worker", ActorName: "Patch Tester", At: time.UnixMilli(990).UTC()}
	row := func() note.FullRow {
		t.Helper()
		record, err := note.ScanWithAudit(primary.Executor().QueryRow(ctx, "SELECT "+note.ColumnsWithAudit+" FROM "+primary.Table(note.TableName)+" WHERE id=$1", id))
		if err != nil {
			t.Fatal(err)
		}
		return record
	}
	request := mutation.Request{ID: strings.ToUpper(id), Operations: mutation.New(counter.Set(0))}
	assertPatch := func(req mutation.Request, scope mutation.Predicate, audit actor_trace.Model, matched, modified int64) {
		t.Helper()
		want, err := mutation.Acknowledged(matched, modified)
		if err != nil {
			t.Fatal(err)
		}
		got, err := note.ApplyPatch(ctx, primary, req, scope, audit)
		if err != nil || got != want {
			t.Fatalf("partial update returned %+v, want %+v, err=%v", got, want, err)
		}
	}
	assertPatch(request, label.Eq("other-tenant"), trace, 0, 0)
	withCondition := request
	withCondition.Where = mutation.Where(counter.Exists())
	assertPatch(withCondition, tenant, trace, 0, 0)
	if current := row(); current.Counter != nil || current.Audit.Updated != nil {
		t.Fatalf("failed scope or guard changed the row: %+v", current)
	}
	withCondition.Where = mutation.Where(counter.IsMissing())
	assertPatch(withCondition, tenant, trace, 1, 1)
	first := row()
	if first.Counter == nil || *first.Counter != 0 || first.Audit.Created != nil ||
		first.Audit.Updated == nil || *first.Audit.Updated != trace || first.Audit.UpdatedByWorker == nil || *first.Audit.UpdatedByWorker != trace {
		t.Fatalf("zero value and actor traces did not persist: %+v", first)
	}

	newTrace := trace
	newTrace.ActorId = "worker:next"
	newTrace.At = time.UnixMilli(1990).UTC()
	assertPatch(request, tenant, newTrace, 1, 0)
	if current := row(); current.Audit.Updated == nil || *current.Audit.Updated != trace || current.Audit.UpdatedByWorker == nil || *current.Audit.UpdatedByWorker != trace {
		t.Fatalf("a no-op rewrote the actor trace: %+v", current.Audit)
	}
	unset := mutation.Request{ID: id, Operations: mutation.New(counter.Unset())}
	assertPatch(unset, tenant, newTrace, 1, 1)
	if current := row(); current.Counter != nil || current.Audit.Updated == nil || *current.Audit.Updated != newTrace ||
		current.Audit.UpdatedByWorker == nil || *current.Audit.UpdatedByWorker != newTrace {
		t.Fatalf("unset did not persist SQL NULL and actor trace: %+v", current)
	}
	assertPatch(unset, tenant, trace, 1, 0)

	for _, tc := range []struct {
		name    string
		store   postgres_binding.Store
		request mutation.Request
		scope   mutation.Predicate
	}{
		{"wrong store", stores["audit"], request, tenant},
		{"missing trusted scope", primary, request, mutation.Predicate{}},
		{"malformed ID", primary, mutation.Request{ID: "bad", Operations: request.Operations}, tenant},
		{"unsupported operation", primary, mutation.Request{ID: id, Operations: mutation.New(counter.Increment(1))}, tenant},
		{"forged type", primary, mutation.Request{ID: id, Operations: mutation.New(predicateField[int64]("counter").Set(1))}, tenant},
		{"ID assignment", primary, mutation.Request{ID: id, Operations: mutation.New(predicateField[string]("id").Set(id))}, tenant},
		{"empty required string", primary, mutation.Request{ID: id, Operations: mutation.New(label.Set(""))}, tenant},
		{"unset required field", primary, mutation.Request{ID: id, Operations: mutation.New(label.Unset())}, tenant},
		{"duplicate assignment", primary, mutation.Request{ID: id, Operations: mutation.New(counter.Set(1), counter.Unset())}, tenant},
		{"reference or collection", primary, mutation.Request{ID: id, Operations: mutation.New(predicateField[string]("tags").Set("tag"))}, tenant},
		{"caller-supplied audit", primary, mutation.Request{ID: id, Operations: mutation.New(predicateField[string]("updated").Set("forged"))}, tenant},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := note.ApplyPatch(ctx, tc.store, tc.request, tc.scope, trace)
			if got != (mutation.Result{Outcome: mutation.OutcomeRejected}) || !errors.Is(err, mutation.ErrInvalid) {
				t.Fatalf("invalid patch returned %+v and %v", got, err)
			}
		})
	}

	tenantID := mutation.NewField[string](mutation.FieldSpec{Model: "CreateRecord", Name: "tenantId", Writable: true})
	changeScope := mutation.Request{ID: id, Operations: mutation.New(tenantID.Set("other"))}
	if got, err := create_record.ApplyPatch(ctx, primary, changeScope, tenantID.Eq("one"), trace); got.Outcome != mutation.OutcomeRejected ||
		!errors.Is(err, mutation.ErrInvalid) || !strings.Contains(err.Error(), "immutable target") {
		t.Fatalf("access-scope write returned %+v and %v", got, err)
	}

	if _, err := work.Pool.Exec(ctx, `CREATE FUNCTION alter_patch() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF TG_ARGV[0] = 'cancel' THEN RETURN NULL; END IF;
			RETURN OLD;
		END $$`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mode string
		err  error
	}{
		{"cancel", postgres_patch.ErrUpdateCount},
		{"rewrite", postgres_patch.ErrUpdateState},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			trigger := "CREATE TRIGGER alter_patch BEFORE UPDATE ON notes FOR EACH ROW EXECUTE FUNCTION alter_patch('" + tc.mode + "')"
			if _, err := work.Pool.Exec(ctx, trigger); err != nil {
				t.Fatal(err)
			}
			if got, err := note.ApplyPatch(ctx, primary, request, tenant, trace); got.Outcome != mutation.OutcomeRejected || !errors.Is(err, tc.err) {
				t.Fatalf("unexpected trigger result %+v and %v", got, err)
			}
			if current := row(); current.Counter != nil || current.Audit.Updated == nil || *current.Audit.Updated != newTrace {
				t.Fatalf("failed update persisted data: %+v", current)
			}
			if _, err := work.Pool.Exec(ctx, `DROP TRIGGER alter_patch ON notes`); err != nil {
				t.Fatal(err)
			}
		})
	}
	commitCtx, cancelCommit := context.WithCancel(ctx)
	defer cancelCommit()
	cfg, err := pgxpool.ParseConfig(fixtureDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = pgx.Identifier{work.Schema}.Sanitize()
	cfg.ConnConfig.Tracer = cancelOnCommit{cancel: cancelCommit}
	faulting, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(faulting.Close)
	faultStores, err := postgres_binding.Resolve(ctx, map[string]postgres_binding.Binding{
		"work": {Pool: faulting, Schema: work.Schema}, "audit": postgres_binding.Binding(audit),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := note.ApplyPatch(commitCtx, faultStores["work"], request, tenant, trace); got != (mutation.Result{Outcome: mutation.OutcomeUnknown}) ||
		!errors.Is(err, mutation.ErrUnknownOutcome) || !errors.Is(err, context.Canceled) {
		t.Fatalf("unacknowledged commit returned %+v and %v", got, err)
	}
}

func TestGeneratedScalarPatchRechecksLockedRow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	work, observer, stores := patchFixture(t, ctx, "concurrent_scalar_patch")
	const id = "abcdef000000000000000002"
	counter := predicateField[int]("counter")
	label := predicateField[string]("label")
	trace := actor_trace.Model{ActorType: "Worker", ActorId: "second", At: time.UnixMilli(50).UTC()}
	table := stores["work"].Table(note.TableName)
	for _, tc := range []struct {
		name    string
		next    string
		matched int64
	}{
		{"scope change", "other-tenant", 0},
		{"becomes a no-op", "tenant", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			init := "INSERT INTO " + table + " (id,label,counter) VALUES ($1,'tenant',1) ON CONFLICT (id) DO UPDATE SET label='tenant',counter=1"
			if _, err := work.Pool.Exec(ctx, init, id); err != nil {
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
			if _, err := tx.Exec(ctx, "UPDATE "+table+" SET label=$1,counter=2 WHERE id=$2", tc.next, id); err != nil {
				t.Fatal(err)
			}

			type outcome struct {
				result mutation.Result
				err    error
			}
			results := make(chan outcome, 1)
			go func() {
				request := mutation.Request{ID: id, Operations: mutation.New(counter.Set(2))}
				res, err := note.ApplyPatch(ctx, stores["work"], request, label.Eq("tenant"), trace)
				results <- outcome{res, err}
			}()
			awaitFixtureLock(t, ctx, observer.Pool, blocker, waiter)
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			got := <-results
			want, err := mutation.Acknowledged(tc.matched, 0)
			if err != nil || got.err != nil || got.result != want {
				t.Fatalf("after waiting on the row got %+v and %v, want %+v", got.result, got.err, want)
			}
			out, err := note.ScanWithAudit(work.Pool.QueryRow(ctx, "SELECT "+note.ColumnsWithAudit+" FROM "+table+" WHERE id=$1", id))
			if err != nil || out.Counter == nil || *out.Counter != 2 || out.Audit.Updated != nil {
				t.Fatalf("waiting patch changed data or audit: %+v and %v", out, err)
			}
		})
	}
}

func patchFixture(t *testing.T, ctx context.Context, purpose string) (postgres_schema.StoreBinding, postgres_schema.StoreBinding, map[string]postgres_binding.Store) {
	t.Helper()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, purpose)
	audit := createStore(t, ctx, admin, dsn, purpose+"_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"work": work, "audit": audit}); err != nil {
		t.Fatal(err)
	}
	stores, err := postgres_binding.Resolve(ctx, map[string]postgres_binding.Binding{
		"work": postgres_binding.Binding(work), "audit": postgres_binding.Binding(audit),
	})
	if err != nil {
		t.Fatal(err)
	}
	return work, audit, stores
}

func awaitFixtureLock(t *testing.T, ctx context.Context, observer postgres_binding.Executor, blocker, waiter int32) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var blocked bool
		err := observer.QueryRow(ctx, "SELECT $1 = ANY(pg_blocking_pids($2))", blocker, waiter).Scan(&blocked)
		if err != nil {
			t.Fatal(err)
		}
		if blocked {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("operation did not wait for the competing row update")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
