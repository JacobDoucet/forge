package postgres_search_fixture

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_binding"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Worker struct{ permissions.SuperActor }

func (*Worker) ActorType() permissions.ActorType  { return permissions.ActorTypeWorker }
func (*Worker) GetActorId() string                { return "worker:search-fixture" }
func (*Worker) GetActorRoles() []actor_role.Model { return nil }
func (*Worker) GetRoleMap() permissions.RoleMap   { return permissions.BuildRoleMap(nil) }

type QueryTrace struct {
	Statement string
	Arguments []any
}

func (trace *QueryTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	trace.Statement = data.SQL
	trace.Arguments = append([]any(nil), data.Args...)
	return ctx
}

func (*QueryTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// CreateSchema registers cleanup for the exact randomly named schema it creates.
// Call it before registering the pools that use the schema.
func CreateSchema(t *testing.T, ctx context.Context, admin *pgxpool.Pool, prefix string) string {
	t.Helper()
	var token [8]byte
	if _, err := rand.Read(token[:]); err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("%s_%x", prefix, token)
	qualified := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+qualified); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+qualified+" CASCADE"); err != nil {
			t.Errorf("drop PostgreSQL fixture schema %q: %v", schema, err)
		}
	})
	return schema
}

func Stores(t *testing.T, ctx context.Context, purpose string, tracer ...pgx.QueryTracer) map[string]postgres_binding.Store {
	t.Helper()
	return stores(t, ctx, purpose, true, tracer)
}

func EmptyStores(t *testing.T, ctx context.Context, purpose string) map[string]postgres_binding.Store {
	t.Helper()
	return stores(t, ctx, purpose, false, nil)
}

func stores(t *testing.T, ctx context.Context, purpose string, initialize bool, tracer []pgx.QueryTracer) map[string]postgres_binding.Store {
	t.Helper()
	schemas := Bindings(t, ctx, purpose, tracer...)
	if initialize {
		if err := postgres_schema.CreateStoreSchemas(ctx, schemas); err != nil {
			t.Fatal(err)
		}
	}
	bindings := make(map[string]postgres_binding.Binding, len(schemas))
	for name, schema := range schemas {
		bindings[name] = postgres_binding.Binding(schema)
	}
	stores, err := postgres_binding.Resolve(ctx, bindings)
	if err != nil {
		t.Fatal(err)
	}
	return stores
}

// Bindings opens temporary store schemas and application-owned pools for a test.
func Bindings(t *testing.T, ctx context.Context, purpose string, tracer ...pgx.QueryTracer) postgres_schema.StoreBindings {
	t.Helper()
	port, err := strconv.ParseUint(os.Getenv("FORGE_TEST_SCHEMA_POSTGRES_PORT"), 10, 16)
	if err != nil || port == 0 {
		t.Fatal("expected the disposable loopback PostgreSQL fixture port")
	}
	dsn := fmt.Sprintf("host=127.0.0.1 port=%d user=forge_test dbname=forge_test password=forge_test sslmode=disable", port)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schemas := make(postgres_schema.StoreBindings)
	for _, name := range []string{"work", "audit"} {
		schema := CreateSchema(t, ctx, admin, "forge_"+purpose+"_"+name)
		qualified := pgx.Identifier{schema}.Sanitize()
		config, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			t.Fatal(err)
		}
		config.ConnConfig.RuntimeParams["search_path"] = qualified
		if name == "work" && len(tracer) != 0 {
			config.ConnConfig.Tracer = tracer[0]
		}
		pool, err := pgxpool.NewWithConfig(ctx, config)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		schemas[name] = postgres_schema.StoreBinding{Pool: pool, Schema: schema}
	}
	return schemas
}
