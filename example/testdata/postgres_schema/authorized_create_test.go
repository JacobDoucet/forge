package create_record_api

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/actor_trace"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/create_record"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_binding"
	postgres_record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fixtureActor struct {
	permissions.SuperActor
	role   enum_role.Value
	tenant string
}

func (a *fixtureActor) GetActorId() string               { return "worker:fixture" }
func (a *fixtureActor) GetTenantId() string              { return a.tenant }
func (a *fixtureActor) ActorType() permissions.ActorType { return permissions.ActorTypeWorker }
func (a *fixtureActor) Actor() permissions.Actor         { return a }
func (a *fixtureActor) GetActorRoles() []actor_role.Model {
	if a.role == "" {
		return nil
	}
	return []actor_role.Model{{Role: a.role, TenantId: a.tenant}}
}
func (a *fixtureActor) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(a.GetActorRoles())
}

func TestAuthorizedPostgresCreate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	called := 0
	client := newPostgresCreateClient(store, Hooks{
		OnBeforeCreate: func(_ context.Context, _ permissions.Actor, obj create_record.Model, selection create_record.Projection) (create_record.Model, create_record.Projection, error) {
			switch obj.Label {
			case "invalid after hook":
				obj.Label = ""
			case "forbidden after hook":
				obj.TenantId = "beta"
			default:
				obj.Label = "hooked " + obj.Label
			}
			return obj, selection, nil
		},
		OnCreate: func(_ context.Context, _ permissions.Actor, _ create_record.Model, _ create_record.Projection, err error) error {
			if err == nil {
				called++
			}
			return err
		},
	})
	selection := create_record.NewProjection(false)
	selection.Label = true
	selection.TenantId = true
	selection.Guarded = true
	selection.WriteOnly = true
	selection.OccurredAt = true
	input := create_record.Model{
		Label: "original", TenantId: "alpha", Guarded: "must not persist", WriteOnly: "stored but hidden",
		OccurredAt: time.Date(2026, 1, 1, 1, 2, 3, 456789000, time.FixedZone("east", 3600)),
		Created:    actor_trace.Model{ActorId: "forged"},
		Updated:    actor_trace.Model{ActorId: "forged"},
	}
	result, visible, err := client.Create(ctx, actor, input, selection)
	if err != nil || result.Id == "" || result.Label != "hooked original" || result.Guarded != "" || result.WriteOnly != "" ||
		!visible.Label || visible.WriteOnly || visible.Guarded || called != 1 {
		t.Fatalf("authorized result=%+v projection=%+v hooks=%d err=%v", result, visible, called, err)
	}
	if result.Created.ActorId != actor.GetActorId() || result.Created.ActorType != string(actor.ActorType()) ||
		result.Created.At.IsZero() || result.Created.At.Nanosecond()%int(time.Millisecond) != 0 ||
		result.OccurredAt.Format(time.RFC3339Nano) != "2026-01-01T00:02:03.456Z" {
		t.Fatalf("unexpected generated trace or timestamp: %+v", result)
	}
	query := "SELECT " + postgres_record.ColumnsWithAudit + " FROM " + store.Table(postgres_record.TableName) + " WHERE id = $1"
	stored, err := postgres_record.ScanWithAudit(store.Executor().QueryRow(ctx, query, result.Id))
	if err != nil || stored.Label == nil || *stored.Label != result.Label || stored.Guarded != nil || stored.WriteOnly == nil || *stored.WriteOnly != input.WriteOnly ||
		stored.TenantId == nil || *stored.TenantId != actor.tenant || stored.Audit.Created == nil || *stored.Audit.Created != result.Created || stored.Audit.Updated != nil {
		t.Fatalf("stored create row=%+v err=%v", stored, err)
	}

	for _, tc := range []struct {
		name      string
		actor     permissions.Actor
		value     create_record.Model
		selection create_record.Projection
		code      coded_error.Code
	}{
		{"denied actor", &fixtureActor{tenant: "alpha"}, input, selection, coded_error.CodeUnauthorized},
		{"wrong tenant", &fixtureActor{role: enum_role.TenantUser, tenant: "beta"}, input, selection, coded_error.CodeUnauthorized},
		{"hook changes tenant", actor, create_record.Model{Label: "forbidden after hook", TenantId: "alpha"}, selection, coded_error.CodeUnauthorized},
		{"missing required fields", actor, input, create_record.NewProjection(false), coded_error.CodeInvalidRequest},
		{"hook invalidates required field", actor, create_record.Model{Label: "invalid after hook", TenantId: "alpha"}, selection, coded_error.CodeInvalidRequest},
		{"explicit ID", actor, create_record.Model{Id: "0123456789abcdef01234567", Label: "valid", TenantId: "alpha"}, selection, coded_error.CodeInvalidRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := client.Create(ctx, tc.actor, tc.value, tc.selection)
			if got.Id != "" || coded_error.ResolveErrorCode(err) != tc.code {
				t.Fatalf("expected %s, got model=%+v err=%v", tc.code, got, err)
			}
		})
	}
	if got, _, err := client.Create(ctx, actor, input, selection); got.Id != "" || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected ||
		strings.Contains(err.Error(), "hooked original") || strings.Contains(err.Error(), "23505") {
		t.Fatalf("duplicate create returned model=%+v err=%v", got, err)
	}
	suppressingClient := newPostgresCreateClient(store, Hooks{
		OnCreate: func(context.Context, permissions.Actor, create_record.Model, create_record.Projection, error) error {
			return nil
		},
	})
	duplicate := input
	duplicate.Label = "hooked original"
	if got, _, err := suppressingClient.Create(ctx, actor, duplicate, selection); got.Id != "" || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected {
		t.Fatalf("hook suppressed failed create: model=%+v err=%v", got, err)
	}
	assertCreateCount(t, ctx, store, 1)
	if called != 1 {
		t.Fatalf("denied or invalid requests reached the successful create hook: %d", called)
	}

	writeOnlyActor := &fixtureActor{role: enum_role.CreateOnly, tenant: "alpha"}
	input.Label = "read denied"
	got, deniedProjection, err := client.Create(ctx, writeOnlyActor, input, selection)
	if err != nil || got.Id != "" || got.Label != "" || deniedProjection.Label || deniedProjection.Created {
		t.Fatalf("write-only actor was given a readable record: model=%+v projection=%+v err=%v", got, deniedProjection, err)
	}
	assertCreateCount(t, ctx, store, 2)
}

func createFixtureStore(t *testing.T, ctx context.Context, trace ...pgx.QueryTracer) postgres_binding.Store {
	t.Helper()
	stores, _ := createFixtureStores(t, ctx, trace...)
	return stores[postgres_record.StoreName]
}

func createFixtureStores(t *testing.T, ctx context.Context, trace ...pgx.QueryTracer) (map[string]postgres_binding.Store, postgres_schema.StoreBindings) {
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
	schemaBindings := make(postgres_schema.StoreBindings)
	runtimeBindings := make(map[string]postgres_binding.Binding)
	for _, name := range []string{"work", "audit"} {
		var token [8]byte
		if _, err := rand.Read(token[:]); err != nil {
			t.Fatal(err)
		}
		schema := fmt.Sprintf("forge_authorized_create_%s_%x", name, token)
		qualified := pgx.Identifier{schema}.Sanitize()
		if _, err := admin.Exec(ctx, "CREATE SCHEMA "+qualified); err != nil {
			t.Fatal(err)
		}
		config, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			t.Fatal(err)
		}
		config.ConnConfig.RuntimeParams["search_path"] = qualified
		if name == "work" && len(trace) != 0 {
			config.ConnConfig.Tracer = trace[0]
		}
		pool, err := pgxpool.NewWithConfig(ctx, config)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		binding := postgres_schema.StoreBinding{Pool: pool, Schema: schema}
		schemaBindings[name] = binding
		runtimeBindings[name] = postgres_binding.Binding(binding)
	}
	if err := postgres_schema.CreateStoreSchemas(ctx, schemaBindings); err != nil {
		t.Fatal(err)
	}
	stores, err := postgres_binding.Resolve(ctx, runtimeBindings)
	if err != nil {
		t.Fatal(err)
	}
	return stores, schemaBindings
}

func assertCreateCount(t *testing.T, ctx context.Context, store postgres_binding.Store, want int) {
	t.Helper()
	var count int
	if err := store.Executor().QueryRow(ctx, "SELECT count(*) FROM "+store.Table(postgres_record.TableName)).Scan(&count); err != nil || count != want {
		t.Fatalf("authorized create table has %d rows, want %d, err=%v", count, want, err)
	}
}
