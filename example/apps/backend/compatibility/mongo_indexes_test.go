package compatibility

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/index_fixture_mongo"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestMongoStorageIndexes(t *testing.T) {
	uri := os.Getenv("FORGE_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("FORGE_TEST_MONGO_URI not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	mc, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	defer mc.Disconnect(context.Background())
	db := mc.Database("forge_storage_indexes_" + primitive.NewObjectID().Hex())
	defer db.Drop(context.Background())
	for n := 0; n < 2; n++ {
		if err := index_fixture_mongo.CreateIndexes(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	c := db.Collection(index_fixture_mongo.CollectionName)
	specs, err := c.Indexes().ListSpecifications(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range specs {
		if s.Name == "expire_cancelled" && s.ExpireAfterSeconds != nil && *s.ExpireAfterSeconds == 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("missing zero-second expiration")
	}
	insert := func(status, owner, author string, duplicate bool) {
		t.Helper()
		_, err := c.InsertOne(ctx, bson.M{"status": status, "assigneeId": owner, "comments": bson.A{bson.M{"authorId": author}}})
		if duplicate && !mongo.IsDuplicateKeyError(err) || !duplicate && err != nil {
			t.Fatalf("%s %s %s duplicate=%t: %v", status, owner, author, duplicate, err)
		}
	}
	insert("completed", "a", "x", false)
	insert("completed", "a", "x", false)
	insert("in_progress", "a", "x", false)
	insert("in_progress", "a", "y", true)
	insert("in_progress", "b", "x", true)
	insert("in_progress", "b", "y", false)
	if _, err := c.UpdateOne(ctx, bson.M{"status": "in_progress", "assigneeId": "a"}, bson.M{"$set": bson.M{"status": "completed"}}); err != nil {
		t.Fatal(err)
	}
	insert("in_progress", "a", "x", false)
}
