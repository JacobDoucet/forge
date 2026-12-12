package compatibility

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	taskfields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/mongocompiler"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestObjectArrayStringKeyAtomicMongo(t *testing.T) {
	uri := os.Getenv("FORGE_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("FORGE_TEST_MONGO_URI not configured")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect(context.Background())
	db := client.Database("forge_keyed_array_" + primitive.NewObjectID().Hex())
	defer db.Drop(context.Background())
	col := db.Collection("tasks")
	id := primitive.NewObjectID()
	unrelated := bson.D{{Key: "authorId", Value: "unrelated"}, {Key: "legacy", Value: bson.M{"preserve": true}}}
	_, err = col.InsertOne(ctx, bson.M{"_id": id, "comments": bson.A{
		bson.D{{Key: "authorId", Value: "02:AA:00:00:00:01"}},
		bson.D{{Key: "authorId", Value: "02-AA-00-00-00-01"}, {Key: "text", Value: "duplicate spelling"}},
		unrelated,
	}})
	if err != nil {
		t.Fatal(err)
	}
	f := taskfields.Field_Comments()
	key := mutation.ArrayStringKey{Field: "authorId", Value: "02aa00000001", FoldHex48: true}
	compile := func(where task_api.MutationPredicate, op task_api.MutationOperation) (mongocompiler.Plan, error) {
		req := task_api.MutationRequest{ID: id.Hex(), Where: mutation.Where(where), Operations: []task_api.MutationOperation{op}}
		return mongocompiler.Compile(taskfields.Schema(), req.Lower())
	}
	existing, err := compile(f.ContainsStringKey(key), f.AddByStringKey(key, task_comment.Model{AuthorId: "02aa00000001", Text: "different metadata"}))
	if err != nil {
		t.Fatal(err)
	}
	unchanged, err := col.UpdateOne(ctx, existing.Filter, existing.Pipeline)
	if err != nil || unchanged.MatchedCount != 1 || unchanged.ModifiedCount != 0 {
		t.Fatalf("existing normalized key changed: %+v %v", unchanged, err)
	}

	fresh := mutation.ArrayStringKey{Field: "authorId", Value: "02aa00000002", FoldHex48: true}
	remove, err := compile(f.ContainsStringKey(key), f.RemoveByStringKey(key))
	if err != nil {
		t.Fatal(err)
	}
	appendOne, err := compile(mutation.Not(f.ContainsStringKey(fresh)), f.AddByStringKey(fresh, task_comment.Model{AuthorId: "02aa00000002", Text: "new"}))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, plan := range []mongocompiler.Plan{remove, appendOne, appendOne} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := col.UpdateOne(ctx, plan.Filter, plan.Pipeline); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	var doc bson.Raw
	if err := col.FindOne(ctx, bson.M{"_id": id}).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	elems, err := doc.Lookup("comments").Array().Values()
	if err != nil || len(elems) != 2 {
		t.Fatalf("expected unrelated and one new element: %v %v", elems, err)
	}
	original, err := bson.Marshal(unrelated)
	if err != nil || string(elems[0].Document()) != string(original) {
		t.Fatal("unrelated original BSON changed")
	}
	if elems[1].Document().Lookup("authorId").StringValue() != "02aa00000002" {
		t.Fatal("new key missing")
	}

	invalid := mutation.ArrayStringKey{Field: "legacy", Value: "x"}
	if _, err := compile(f.ContainsStringKey(invalid), f.RemoveByStringKey(invalid)); err == nil {
		t.Fatal("unmodeled key accepted")
	}
	if _, err := compile(f.ContainsStringKey(fresh), f.AddByStringKey(fresh, task_comment.Model{AuthorId: "different"})); err == nil {
		t.Fatal("candidate with a different key accepted")
	}
}
