package api_test

import (
	"context"
	"testing"

	"example.com/forge-bootstrap-fixture/generated/api"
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
	return bindContractTypedFixture(t, ctx, nil, hooks...)
}

func bindContractTypedFixture(t *testing.T, ctx context.Context, typed *work_record_api.MutationHooks, hooks ...work_record_api.Hooks) (*api.CustomClient, func(string) storedWorkRecord, func(string, string) error, bool) {
	t.Helper()
	stores := postgres_search_fixture.Bindings(t, ctx, "work_contract")
	if err := postgres_schema.CreateStoreSchemas(ctx, stores); err != nil {
		t.Fatal(err)
	}
	options := work_record_api.PostgresClientOptions{Hooks: hooks, Mutation: work_record_api.MutationHooks{AcknowledgeLegacyUpdateHooks: true}}
	if typed != nil {
		options.Mutation = *typed
	}
	client, err := api.NewMixedStoreBackedClient(ctx, api.StoreBindings{
		"directory": api.BindMongoStore(fixtureMongo(t, ctx)),
		"audit":     api.BindPostgresStore(stores["audit"]),
		"work":      api.BindPostgresStore(stores["work"]),
	}, api.PostgresClientOptions{
		WorkRecord: options,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, mutationErr := work_record_api.AsMutationClient(client.WorkRecord())
	binding := stores["work"]
	table := pgx.Identifier{binding.Schema, "records"}.Sanitize()
	read := func(id string) storedWorkRecord {
		t.Helper()
		var record storedWorkRecord
		err := binding.Pool.QueryRow(ctx, "SELECT label,note IS NOT NULL,COALESCE(updated->>'actorId','') FROM "+table+" WHERE id=$1", id).
			Scan(&record.label, &record.notePresent, &record.updater)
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
