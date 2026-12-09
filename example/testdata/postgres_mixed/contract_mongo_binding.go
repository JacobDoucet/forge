package api_test

import (
	"context"
	"testing"

	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"example.com/forge-bootstrap-fixture/generated/work_record_api"
	"example.com/forge-bootstrap-fixture/generated/work_record_mongo"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

var baseline = contractBaseline{notePresent: true}

func bindContractFixture(t *testing.T, ctx context.Context, hooks ...work_record_api.Hooks) (*api.CustomClient, func(string) storedWorkRecord, func(string, string) error, bool) {
	t.Helper()
	return bindContractTypedFixture(t, ctx, nil, hooks...)
}

func bindContractTypedFixture(t *testing.T, ctx context.Context, typed *work_record_api.MutationHooks, hooks ...work_record_api.Hooks) (*api.CustomClient, func(string) storedWorkRecord, func(string, string) error, bool) {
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
	client, err := api.NewMixedStoreBackedClient(ctx, api.StoreBindings{
		"directory": api.BindMongoStore(directory),
		"audit":     api.BindPostgresStore(stores["audit"]),
		"work":      api.BindMongoStore(work),
	}, api.PostgresClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	_, mutationErr := work_record_api.AsMutationClient(client.WorkRecord())
	// The ordinary root currently has no way to supply Mongo hooks.
	if typed == nil {
		client.UseWorkRecordClient(work_record_api.NewMongoBackedClient(work, hooks...))
	} else {
		capable, err := work_record_api.NewMongoMutationClient(work, *typed, hooks...)
		if err != nil {
			t.Fatal(err)
		}
		client.UseWorkRecordClient(capable)
	}
	read := func(id string) storedWorkRecord {
		t.Helper()
		key, err := primitive.ObjectIDFromHex(id)
		if err != nil {
			t.Fatal(err)
		}
		var record struct {
			Label   string
			Note    *string
			Updated struct {
				ActorID string `bson:"actorId"`
			}
		}
		if err := work.Collection("records").FindOne(ctx, bson.M{"_id": key}).Decode(&record); err != nil {
			t.Fatal(err)
		}
		return storedWorkRecord{label: record.Label, notePresent: record.Note != nil, updater: record.Updated.ActorID}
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
