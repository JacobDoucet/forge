package namedmongo

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/archived_item"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/archived_item_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/event"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/event_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/live_item"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/live_item_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestNamedMongoStoreBindings(t *testing.T) {
	for name, bindings := range map[string]api.StoreBindings{
		"missing":      {},
		"nil":          {"default": nil, "archive": nil},
		"nil database": {"default": api.BindMongoStore(nil), "archive": api.BindMongoStore(nil)},
	} {
		t.Run(name, func(t *testing.T) {
			if client, err := api.NewStoreBackedClient(bindings); err == nil || client != nil {
				t.Fatalf("invalid bindings yielded %v, %v", client, err)
			}
		})
	}
}

func TestNamedMongoStoreRouting(t *testing.T) {
	uri := os.Getenv("FORGE_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("FORGE_TEST_MONGO_URI not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	mc, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	id := primitive.NewObjectID().Hex()
	live, archive := mc.Database("forge_named_live_"+id), mc.Database("forge_named_archive_"+id)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, db := range []*mongo.Database{live, archive} {
			if err := db.Drop(ctx); err != nil {
				t.Errorf("drop fixture %s: %v", db.Name(), err)
			}
		}
		if err := mc.Disconnect(ctx); err != nil {
			t.Errorf("disconnect fixture: %v", err)
		}
	})

	duplicate := api.StoreBindings{"default": api.BindMongoStore(live), "archive": api.BindMongoStore(mc.Database(live.Name()))}
	if client, err := api.NewStoreBackedClient(duplicate); err == nil || client != nil {
		t.Fatalf("duplicate database binding accepted: %v, %v", client, err)
	}

	bindings := api.StoreBindings{"default": api.BindMongoStore(live), "archive": api.BindMongoStore(archive)}
	bindings["unknown"] = api.BindMongoStore(live)
	if client, err := api.NewStoreBackedClient(bindings); err == nil || client != nil {
		t.Fatalf("unknown binding accepted: %v, %v", client, err)
	}
	if err := api.CreateStoreIndexes(ctx, bindings); err == nil {
		t.Fatal("indexes accepted an unexpected store")
	}
	for _, db := range []*mongo.Database{live, archive} {
		names, err := db.ListCollectionNames(ctx, bson.M{})
		if err != nil {
			t.Fatal(err)
		}
		if len(names) != 0 {
			t.Fatalf("invalid bindings initialized collections in %s: %v", db.Name(), names)
		}
	}

	delete(bindings, "unknown")
	for i := 0; i < 2; i++ {
		if err := api.CreateStoreIndexes(ctx, bindings); err != nil {
			t.Fatal(err)
		}
	}
	for _, fixture := range []struct {
		db                            *mongo.Database
		collection, name, key, absent string
		order                         int64
	}{
		{live, "items", "live_label", "label", "archive_label", 1},
		{archive, "items", "archive_label", "label", "live_label", -1},
		{archive, "events", "type", "type", "", 1},
	} {
		specs, err := fixture.db.Collection(fixture.collection).Indexes().ListSpecifications(ctx)
		if err != nil {
			t.Fatal(err)
		}
		indexes := make(map[string]bson.Raw, len(specs))
		for _, spec := range specs {
			indexes[spec.Name] = spec.KeysDocument
		}
		keys := indexes[fixture.name]
		order, ok := keys.Lookup(fixture.key).AsInt64OK()
		if !ok || order != fixture.order || indexes[fixture.absent] != nil {
			t.Fatalf("unexpected indexes for %s.%s: %v", fixture.db.Name(), fixture.collection, indexes)
		}
	}
	names, err := live.ListCollectionNames(ctx, bson.M{"name": "events"})
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 0 {
		t.Fatalf("Event indexes initialized in the wrong database: %v", names)
	}

	client, err := api.NewStoreBackedClient(bindings)
	if err != nil {
		t.Fatal(err)
	}
	if client.RemoteItem() == nil {
		t.Fatal("custom accessor lost its default implementation")
	}
	actor := permissions.NewSuperActor()
	if _, _, err := client.LiveItem().Create(ctx, actor, live_item.Model{Label: "live"}, live_item.NewProjection(true)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := client.ArchivedItem().Create(ctx, actor, archived_item.Model{Label: "archived"}, archived_item.NewProjection(true)); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range []struct {
		db    *mongo.Database
		label string
	}{
		{live, "live"}, {archive, "archived"},
	} {
		if err := fixture.db.Collection("items").FindOne(ctx, bson.M{"label": fixture.label}).Err(); err != nil {
			t.Fatalf("expected %q in physical database %s: %v", fixture.label, fixture.db.Name(), err)
		}
	}
	current, _, err := client.LiveItem().Search(ctx, actor, live_item.WhereClause{}, live_item_api.QueryOptions{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	history, _, err := client.ArchivedItem().Search(ctx, actor, archived_item.WhereClause{}, archived_item_api.QueryOptions{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if current.Total != 1 || len(current.Data) != 1 || current.Data[0].Label != "live" ||
		history.Total != 1 || len(history.Data) != 1 || history.Data[0].Label != "archived" {
		t.Fatalf("same-name collections were not isolated: live=%+v archive=%+v", current, history)
	}
	eventID := primitive.NewObjectID()
	if _, err := archive.Collection("events").InsertOne(ctx, bson.M{"_id": eventID, "type": "ItemCreated"}); err != nil {
		t.Fatal(err)
	}
	events, _, err := client.Event().Search(ctx, actor, event.WhereClause{}, event_api.QueryOptions{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if events.Total != 1 || len(events.Data) != 1 || events.Data[0].Id != eventID.Hex() {
		t.Fatalf("Event did not route to archive: %+v", events)
	}
}
