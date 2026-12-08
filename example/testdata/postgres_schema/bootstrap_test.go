package bootstrap_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGeneratedBootstrapRoutesAndValidatesStores(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, "Work-Notes")
	audit := createStore(t, ctx, admin, dsn, "audit")
	shadowedWork := postgres_schema.StoreBinding{Pool: newPool(t, ctx, dsn, work.Schema), Schema: work.Schema}
	if _, err := shadowedWork.Pool.Exec(ctx, "CREATE TEMP TABLE notes (shadow text)"); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		bindings postgres_schema.StoreBindings
		want     string
	}{
		{"missing binding", postgres_schema.StoreBindings{"audit": audit}, `store "work" requires`},
		{"unknown binding", postgres_schema.StoreBindings{"audit": audit, "work": work, "extra": audit}, "unexpected PostgreSQL schema store binding"},
		{"same pool", postgres_schema.StoreBindings{"audit": audit, "work": audit}, "share a PostgreSQL pool"},
		{"same schema", postgres_schema.StoreBindings{"audit": audit, "work": {Pool: newPool(t, ctx, dsn, audit.Schema), Schema: audit.Schema}}, "same PostgreSQL schema"},
		{"unexpected current schema", postgres_schema.StoreBindings{"audit": audit, "work": {Pool: work.Pool, Schema: audit.Schema}}, "requires current schema"},
		{"temporary schema shadowing", postgres_schema.StoreBindings{"audit": audit, "work": shadowedWork}, "without temporary schema shadowing"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := postgres_schema.CreateStoreSchemas(ctx, tc.bindings)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("bootstrap error = %v, want %q", err, tc.want)
			}
			assertTable(t, ctx, admin, audit.Schema, "events", false)
			assertTable(t, ctx, admin, work.Schema, "notes", false)
		})
	}

	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"audit": audit, "work": work}); err != nil {
		t.Fatal(err)
	}
	assertTable(t, ctx, admin, audit.Schema, "events", true)
	assertTable(t, ctx, admin, audit.Schema, "notes", false)
	assertTable(t, ctx, admin, work.Schema, "notes", true)
	assertTable(t, ctx, admin, work.Schema, "events", false)
	if _, err := work.Pool.Exec(ctx, "INSERT INTO notes (id, label) VALUES ($1, $2)", "0123456789abcdef01234567", "label"); err != nil {
		t.Fatal(err)
	}
	_, err := work.Pool.Exec(ctx, "INSERT INTO notes (id, label) VALUES ($1, $2)", "0123456789abcdef01234568", "label")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("expected generated Note index to reject a duplicate label, got %v", err)
	}

	conflictedWork := createStore(t, ctx, admin, dsn, "conflict")
	untouchedAudit := createStore(t, ctx, admin, dsn, "untouched")
	if _, err := conflictedWork.Pool.Exec(ctx, "CREATE TABLE notes (marker text); INSERT INTO notes VALUES ('existing');"); err != nil {
		t.Fatal(err)
	}
	err = postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"audit": untouchedAudit, "work": conflictedWork})
	if err == nil || !strings.Contains(err.Error(), `create PostgreSQL schema for store "work"`) {
		t.Fatalf("unexpected conflict error: %v", err)
	}
	assertTable(t, ctx, admin, untouchedAudit.Schema, "events", false)
	var marker string
	if err := conflictedWork.Pool.QueryRow(ctx, "SELECT marker FROM notes").Scan(&marker); err != nil || marker != "existing" {
		t.Fatalf("existing table marker = %q, err = %v", marker, err)
	}
}

func fixtureDSN(t *testing.T) string {
	t.Helper()
	port, err := strconv.ParseUint(os.Getenv("FORGE_TEST_SCHEMA_POSTGRES_PORT"), 10, 16)
	if err != nil || port == 0 {
		t.Fatal("expected the disposable loopback PostgreSQL fixture port")
	}
	return fmt.Sprintf("host=127.0.0.1 port=%d user=forge_test dbname=forge_test password=forge_test sslmode=disable", port)
}

func newPool(t *testing.T, ctx context.Context, dsn, schema string) *pgxpool.Pool {
	t.Helper()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if schema != "" {
		config.ConnConfig.RuntimeParams["search_path"] = pgx.Identifier{schema}.Sanitize()
	}
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func createStore(t *testing.T, ctx context.Context, admin *pgxpool.Pool, dsn, purpose string) postgres_schema.StoreBinding {
	t.Helper()
	var token [8]byte
	if _, err := rand.Read(token[:]); err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("forge_bootstrap_%s_%x", purpose, token)
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	return postgres_schema.StoreBinding{Pool: newPool(t, ctx, dsn, schema), Schema: schema}
}

func assertTable(t *testing.T, ctx context.Context, admin *pgxpool.Pool, schema, table string, want bool) {
	t.Helper()
	var exists bool
	err := admin.QueryRow(ctx, "SELECT pg_catalog.to_regclass($1) IS NOT NULL", pgx.Identifier{schema, table}.Sanitize()).Scan(&exists)
	if err != nil || exists != want {
		t.Fatalf("table %s.%s exists = %t, want %t, err = %v", schema, table, exists, want, err)
	}
}
