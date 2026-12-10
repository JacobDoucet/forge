package api_test

import (
	"context"
	"testing"

	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/audit_record_api"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"example.com/forge-bootstrap-fixture/generated/work_record_api"
	"github.com/jackc/pgx/v5"
)

var baseline = contractBaseline{
	typedMutation: true,
	oversizedPage: coded_error.CodeInvalidRequest,
}

func bindContractFixture(t *testing.T, ctx context.Context, hooks ...work_record_api.Hooks) (*api.CustomClient, func(string) storedWorkRecord, func(string, string) error, bool) {
	t.Helper()
	return bindContractOptionsFixture(t, ctx, nil, hooks...)
}

func bindContractOptionsFixture(t *testing.T, ctx context.Context, options *api.ClientOptions, hooks ...work_record_api.Hooks) (*api.CustomClient, func(string) storedWorkRecord, func(string, string) error, bool) {
	t.Helper()
	stores := postgres_search_fixture.Bindings(t, ctx, "work_contract")
	if err := postgres_schema.CreateStoreSchemas(ctx, stores); err != nil {
		t.Fatal(err)
	}
	bindings := api.StoreBindings{
		"directory": api.BindMongoStore(fixtureMongo(t, ctx)),
		"audit":     api.BindPostgresStore(stores["audit"]),
		"work":      api.BindPostgresStore(stores["work"]),
	}
	var client *api.CustomClient
	var err error
	if options == nil {
		client, err = api.NewMixedStoreBackedClient(ctx, bindings, api.PostgresClientOptions{WorkRecord: work_record_api.PostgresClientOptions{Hooks: hooks, Mutation: work_record_api.MutationHooks{AcknowledgeLegacyUpdateHooks: true}}})
	} else {
		client, err = api.NewMixedStoreBackedClientWithOptions(ctx, bindings, *options)
	}
	if err != nil {
		t.Fatal(err)
	}
	if options != nil {
		if _, err := audit_record_api.AsBatchCreateClient(client.AuditRecord()); err != nil {
			t.Fatalf("ordinary PostgreSQL batch capability was lost: %v", err)
		}
	}
	_, mutationErr := work_record_api.AsMutationClient(client.WorkRecord())
	binding := stores["work"]
	table := pgx.Identifier{binding.Schema, "records"}.Sanitize()
	read := func(id string) storedWorkRecord {
		t.Helper()
		var record storedWorkRecord
		err := binding.Pool.QueryRow(ctx, `SELECT label,note IS NOT NULL,COALESCE(updated->>'actorId',''),"updatedByWorker" IS NOT NULL FROM `+table+" WHERE id=$1", id).
			Scan(&record.label, &record.notePresent, &record.updater, &record.workerUpdateTracePresent)
		if err != nil {
			t.Fatal(err)
		}
		return record
	}
	moveTenant := func(id, tenant string) error {
		result, err := binding.Pool.Exec(ctx, "UPDATE "+table+` SET "tenantId"=$2 WHERE id=$1`, id, tenant)
		if err == nil && result.RowsAffected() != 1 {
			t.Fatalf("fixture tenant move affected %d records", result.RowsAffected())
		}
		return err
	}
	return client, read, moveTenant, mutationErr == nil
}
