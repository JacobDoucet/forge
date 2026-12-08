package bootstrap_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/internal/postgres_binding"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/event"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/note"
	"github.com/jackc/pgx/v5"
)

func TestGeneratedRuntimeBindings(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := postgres_binding.Binding(createStore(t, ctx, admin, dsn, `Work-"Runtime`))
	audit := postgres_binding.Binding(createStore(t, ctx, admin, dsn, "Audit-Runtime"))
	duplicate := postgres_binding.Binding{Pool: newPool(t, ctx, dsn, audit.Schema), Schema: audit.Schema}
	closed := postgres_binding.Binding{Pool: newPool(t, ctx, dsn, work.Schema), Schema: work.Schema}
	closed.Pool.Close()
	shadowed := postgres_binding.Binding{Pool: newPool(t, ctx, dsn, work.Schema), Schema: work.Schema}
	if _, err := shadowed.Pool.Exec(ctx, "CREATE TEMP TABLE notes (marker text); INSERT INTO notes VALUES ('temporary')"); err != nil {
		t.Fatal(err)
	}
	if note.StoreName != "work" || event.StoreName != "audit" || note.TableName != "notes" {
		t.Fatal("generated record metadata does not identify the declared stores and table")
	}

	for _, tc := range []struct {
		name     string
		bindings map[string]postgres_binding.Binding
		want     string
	}{
		{"missing", map[string]postgres_binding.Binding{"audit": audit}, `store "work" requires`},
		{"unknown", map[string]postgres_binding.Binding{"audit": audit, "work": work, "extra": audit}, "unexpected PostgreSQL schema store binding"},
		{"missing pool", map[string]postgres_binding.Binding{"audit": audit, "work": {Schema: work.Schema}}, `store "work" requires`},
		{"malformed name", map[string]postgres_binding.Binding{"audit": audit, "work": {Pool: work.Pool, Schema: "invalid\x00"}}, "invalid PostgreSQL schema name"},
		{"repeated pool", map[string]postgres_binding.Binding{"audit": audit, "work": audit}, "share a PostgreSQL pool"},
		{"repeated schema", map[string]postgres_binding.Binding{"audit": audit, "work": duplicate}, "resolve to the same PostgreSQL schema"},
		{"wrong schema", map[string]postgres_binding.Binding{"audit": audit, "work": {Pool: work.Pool, Schema: audit.Schema}}, "requires current schema"},
		{"closed pool", map[string]postgres_binding.Binding{"audit": audit, "work": closed}, `connect to PostgreSQL store "work"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stores, err := postgres_binding.Resolve(ctx, tc.bindings)
			if stores != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("runtime stores=%v err=%v, want %q", stores, err, tc.want)
			}
			for name, binding := range tc.bindings {
				if binding.Pool != nil && binding.Pool.Stat().AcquiredConns() != 0 {
					t.Errorf("store %s kept an acquired connection after failure", name)
				}
			}
		})
	}

	bindings := map[string]postgres_binding.Binding{note.StoreName: work, event.StoreName: audit}
	stores, err := postgres_binding.Resolve(ctx, bindings)
	if err != nil || len(stores) != 2 {
		t.Fatalf("runtime stores=%v err=%v", stores, err)
	}
	for _, binding := range bindings {
		if binding.Pool.Stat().AcquiredConns() != 0 {
			t.Fatal("successful binding resolution kept an acquired connection")
		}
		assertTable(t, ctx, admin, binding.Schema, note.TableName, false)
	}

	for _, name := range []string{note.StoreName, event.StoreName} {
		store := stores[name]
		table := store.Table(note.TableName)
		if _, err := store.Executor().Exec(ctx, "CREATE TABLE "+table+" (marker text)"); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+" VALUES ($1)", name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := work.Pool.Exec(ctx, "SET search_path TO "+pgx.Identifier{audit.Schema}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	var unqualified string
	if err := work.Pool.QueryRow(ctx, "SELECT marker FROM notes").Scan(&unqualified); err != nil || unqualified != event.StoreName {
		t.Fatalf("fixture did not change the working connection's search path: got %q, err=%v", unqualified, err)
	}
	for _, name := range []string{note.StoreName, event.StoreName} {
		store := stores[name]
		assertMarker(t, ctx, store.Executor(), store.Table(note.TableName), name)
	}
	shadowStores, err := postgres_binding.Resolve(ctx, map[string]postgres_binding.Binding{note.StoreName: shadowed, event.StoreName: audit})
	if err != nil {
		t.Fatal(err)
	}
	shadowStore := shadowStores[note.StoreName]
	assertMarker(t, ctx, shadowStore.Executor(), "notes", "temporary")
	assertMarker(t, ctx, shadowStore.Executor(), shadowStore.Table(note.TableName), note.StoreName)
	tx, err := work.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	assertMarker(t, ctx, tx, stores[note.StoreName].Table(note.TableName), note.StoreName)
}

func assertMarker(t *testing.T, ctx context.Context, executor postgres_binding.Executor, table, want string) {
	t.Helper()
	var marker string
	if err := executor.QueryRow(ctx, "SELECT marker FROM "+table).Scan(&marker); err != nil || marker != want {
		t.Fatalf("marker at %s is %q, want %q, err=%v", table, marker, want, err)
	}
}
