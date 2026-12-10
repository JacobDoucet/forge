package api_test

import (
	"context"
	"testing"

	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/audit_record_api"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"example.com/forge-bootstrap-fixture/generated/physical_record_mongo"
	"example.com/forge-bootstrap-fixture/generated/work_record_api"
	"example.com/forge-bootstrap-fixture/generated/work_record_mongo"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

var baseline = contractBaseline{}

func bindContractFixture(t *testing.T, ctx context.Context, hooks ...work_record_api.Hooks) (*api.CustomClient, func(string) storedWorkRecord, func(string, string) error, bool) {
	t.Helper()
	return bindContractOptionsFixture(t, ctx, nil, hooks...)
}

func bindContractOptionsFixture(t *testing.T, ctx context.Context, options *api.ClientOptions, hooks ...work_record_api.Hooks) (*api.CustomClient, func(string) storedWorkRecord, func(string, string) error, bool) {
	t.Helper()
	stores := postgres_search_fixture.Bindings(t, ctx, "mongo_contract")
	delete(stores, "work") // The switched model now binds the Mongo database.
	if err := postgres_schema.CreateStoreSchemas(ctx, stores); err != nil {
		t.Fatal(err)
	}
	directory, work := fixtureMongo(t, ctx), fixtureMongo(t, ctx)
	if err := work_record_mongo.CreateIndexes(ctx, work); err != nil {
		t.Fatal(err)
	}
	if err := physical_record_mongo.CreateIndexes(ctx, work); err != nil {
		t.Fatal(err)
	}
	bindings := api.StoreBindings{
		"directory": api.BindMongoStore(directory),
		"audit":     api.BindPostgresStore(stores["audit"]),
		"work":      api.BindMongoStore(work),
	}
	var client *api.CustomClient
	var err error
	if options == nil {
		client, err = api.NewMixedStoreBackedClient(ctx, bindings, api.PostgresClientOptions{})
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
	// Retain the legacy per-model wiring when explicitly testing it.
	if options == nil {
		client.UseWorkRecordClient(work_record_api.NewMongoBackedClient(work, hooks...))
	}
	read := func(id string) storedWorkRecord {
		t.Helper()
		key, err := primitive.ObjectIDFromHex(id)
		if err != nil {
			t.Fatal(err)
		}
		var record struct {
			Label           string
			Note            *string
			UpdatedByWorker bson.Raw `bson:"updatedByWorker"`
			Updated         struct {
				ActorID string `bson:"actorId"`
			}
		}
		if err := work.Collection("records").FindOne(ctx, bson.M{"_id": key}).Decode(&record); err != nil {
			t.Fatal(err)
		}
		return storedWorkRecord{label: record.Label, notePresent: record.Note != nil, updater: record.Updated.ActorID, workerUpdateTracePresent: record.UpdatedByWorker != nil}
	}
	moveTenant := func(id, tenant string) error {
		key, err := primitive.ObjectIDFromHex(id)
		if err != nil {
			return err
		}
		result, err := work.Collection("records").UpdateOne(ctx, bson.M{"_id": key}, bson.M{"$set": bson.M{"tenantId": tenant}})
		if err == nil && result.ModifiedCount != 1 {
			t.Fatalf("fixture tenant move affected %d records", result.ModifiedCount)
		}
		return err
	}
	return client, read, moveTenant, mutationErr == nil
}
