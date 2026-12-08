package api_test

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/audit_record"
	"example.com/forge-bootstrap-fixture/generated/audit_record_api"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	work_field "example.com/forge-bootstrap-fixture/generated/mutation/fields/work_record"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"example.com/forge-bootstrap-fixture/generated/work_record"
	"example.com/forge-bootstrap-fixture/generated/work_record_api"
	"github.com/jackc/pgx/v5"
)

type tenantActor struct{ permissions.SuperActor }

func (actor *tenantActor) Actor() permissions.Actor   { return actor }
func (*tenantActor) ActorType() permissions.ActorType { return permissions.ActorTypeWorker }
func (*tenantActor) GetActorId() string               { return "worker:root-fixture" }
func (*tenantActor) GetTenantId() string              { return "alpha" }
func (*tenantActor) GetActorRoles() []actor_role.Model {
	return []actor_role.Model{{Role: enum_role.TenantReader, TenantId: "alpha"}}
}
func (actor *tenantActor) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(actor.GetActorRoles())
}

func TestPostgresRootClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	bindings := postgres_search_fixture.Bindings(t, ctx, "root_client")
	canceled, stop := context.WithCancel(ctx)
	stop()
	if client, err := api.NewPostgresBackedClient(canceled, bindings, api.PostgresClientOptions{}); client != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled composition returned %v, %v", client, err)
	}

	for _, tc := range []struct {
		name      string
		edit      func(postgres_schema.StoreBindings)
		errorText string
	}{
		{"missing", func(b postgres_schema.StoreBindings) { delete(b, "audit") }, `store "audit" requires`},
		{"extra", func(b postgres_schema.StoreBindings) { b["unused"] = b["work"] }, "unexpected PostgreSQL schema store binding"},
		{"alias", func(b postgres_schema.StoreBindings) { b["work"] = b["audit"] }, "share a PostgreSQL pool"},
		{"wrong schema", func(b postgres_schema.StoreBindings) {
			b["work"] = postgres_schema.StoreBinding{Pool: b["work"].Pool, Schema: b["audit"].Schema}
		}, "requires current schema"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requested := maps.Clone(bindings)
			tc.edit(requested)
			client, err := api.NewPostgresBackedClient(ctx, requested, api.PostgresClientOptions{})
			if client != nil || err == nil || !strings.Contains(err.Error(), tc.errorText) {
				t.Fatalf("invalid bindings returned %v, %v", client, err)
			}
		})
	}

	invalid := api.PostgresClientOptions{WorkRecord: work_record_api.PostgresClientOptions{Hooks: []work_record_api.Hooks{{
		OnUpdate: func(context.Context, permissions.Actor, work_record.Model, work_record.Projection, error) error {
			return nil
		},
	}}}}
	if client, err := api.NewPostgresBackedClient(ctx, bindings, invalid); client != nil ||
		!errors.Is(err, mutation.ErrUnsupported) || !strings.Contains(err.Error(), "WorkRecord") {
		t.Fatalf("invalid hook configuration returned %v, %v", client, err)
	}
	for name, binding := range bindings {
		if err := binding.Pool.Ping(ctx); err != nil || binding.Pool.Stat().AcquiredConns() != 0 {
			t.Fatalf("failed construction closed or held a connection for %s: %v", name, err)
		}
	}

	var searchCalls, mutationCalls int
	root, err := api.NewPostgresBackedClient(ctx, bindings, api.PostgresClientOptions{
		WorkRecord: work_record_api.PostgresClientOptions{
			Mutation: work_record_api.MutationHooks{
				Before: func(_ context.Context, _ permissions.Actor, request work_record_api.MutationRequest) (work_record_api.MutationRequest, error) {
					mutationCalls++
					return request, nil
				},
			},
			Hooks: []work_record_api.Hooks{{
				OnSearch: func(_ context.Context, _ permissions.Actor, _ work_record_api.QueryResult, _ work_record_api.Projection, err error) error {
					searchCalls++
					return err
				},
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var client api.Client = root
	if err := client.ValidateClients(); err != nil {
		t.Fatal(err)
	}
	for name, binding := range bindings {
		table := pgx.Identifier{binding.Schema, "records"}.Sanitize()
		var exists bool
		if err := binding.Pool.QueryRow(ctx, "SELECT pg_catalog.to_regclass($1) IS NOT NULL", table).Scan(&exists); err != nil || exists {
			t.Fatalf("composition changed schema for %s: table exists=%t, %v", name, exists, err)
		}
	}
	if err := postgres_schema.CreateStoreSchemas(ctx, bindings); err != nil {
		t.Fatal(err)
	}

	const id = "000000000000000000000001"
	const foreign = "000000000000000000000002"
	for name, binding := range bindings {
		table := pgx.Identifier{binding.Schema, "records"}.Sanitize()
		if _, err := binding.Pool.Exec(ctx, "INSERT INTO "+table+` (id,label,"tenantId",secret) VALUES
			($1,$2,'alpha','restricted'),($3,'foreign','beta','restricted')`, id, name, foreign); err != nil {
			t.Fatal(err)
		}
	}

	actor := &tenantActor{}
	workProjection := work_record_api.NewProjection(false)
	workProjection.Id, workProjection.Label, workProjection.Secret = true, true, true
	auditProjection := audit_record_api.NewProjection(false)
	auditProjection.Id, auditProjection.Label, auditProjection.Secret = true, true, true
	checkRoutedRows := func(work string) {
		t.Helper()
		gotWork, workVisible, err := client.WorkRecord().Search(ctx, actor, work_record.WhereClause{}, work_record_api.QueryOptions{Projection: &workProjection})
		if err != nil || len(gotWork.Data) != 1 || gotWork.Total != 1 || gotWork.Data[0].Id != id ||
			gotWork.Data[0].Label != work || gotWork.Data[0].Secret != "" || workVisible.Secret || !workVisible.Label {
			t.Fatalf("work Search returned %+v, %+v, %v", gotWork, workVisible, err)
		}
		gotAudit, auditVisible, err := client.AuditRecord().Search(ctx, actor, audit_record.WhereClause{}, audit_record_api.QueryOptions{Projection: &auditProjection})
		if err != nil || len(gotAudit.Data) != 1 || gotAudit.Total != 1 || gotAudit.Data[0].Id != id ||
			gotAudit.Data[0].Label != "audit" || gotAudit.Data[0].Secret != "" || auditVisible.Secret || !auditVisible.Label {
			t.Fatalf("audit Search returned %+v, %+v, %v", gotAudit, auditVisible, err)
		}
	}
	checkRoutedRows("work")

	write, err := work_record_api.AsMutationClient(client.WorkRecord())
	if err != nil {
		t.Fatal(err)
	}
	result, err := write.Mutate(ctx, actor, work_record_api.MutationRequest{
		ID: id, Operations: mutation.New(work_field.Field_Label().Set("changed")),
	})
	if err != nil || result.Outcome != mutation.OutcomeModified {
		t.Fatalf("routed mutation returned %+v, %v", result, err)
	}
	checkRoutedRows("changed")
	if searchCalls != 2 || mutationCalls != 1 {
		t.Fatalf("root client lost hook configuration: Search %d, mutation %d", searchCalls, mutationCalls)
	}
	value, visible, err := client.WorkRecord().SelectByByLabel(ctx, actor, work_record.SelectByByLabelQuery{Label: "changed"}, workProjection)
	if err != nil || value.Id != id || value.Label != "changed" || value.Secret != "" || visible.Secret {
		t.Fatalf("routed unique lookup returned %+v, %+v, %v", value, visible, err)
	}
}
