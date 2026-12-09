package compatibility

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/coded_error"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_task_status"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user_api"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	_ func(*mongo.Database) api.Client                             = api.NewMongoBackedClient
	_ func(task.Projection) bson.M                                 = task.Projection.ToBson
	_ func(*task.Model, task.Projection) (task.MongoRecord, error) = (*task.Model).ToMongoRecord
	_ func(*task.MongoRecord) (task.Model, error)                  = (*task.MongoRecord).ToModel
	_ func(task.WhereClause) (task.MongoWhereClause, error)        = task.WhereClause.ToMongoWhereClause
)

func TestRootCustomClientBaseline(t *testing.T) {
	custom := api.NewUnimplementedClient()
	replacement := task_api.New(&legacyBackend{})
	if got := custom.UseTaskClient(replacement); got != &custom || got.Task() != replacement {
		t.Fatal("configured Task client was not retained")
	}
	custom.UseTaskClient(nil)
	if custom.Task() == nil || custom.Task() == replacement || custom.Event() == nil {
		t.Fatal("expected Task and Event fallback clients")
	}
}

func TestTaskWireAndBSONProjectionBaseline(t *testing.T) {
	const id = "507f1f77bcf86cd799439011"
	comment := task_comment.Model{AuthorId: "private", Text: "visible"}
	model := task.Model{Id: id, Status: enum_task_status.Pending, LatestComment: comment}
	projection := task.Projection{
		LatestComment: true, LatestCommentFields: task_comment.Projection{Text: true},
		Status: true, Tags: true,
	}
	record, err := model.ToHTTPRecord(projection)
	if err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(wire, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"id": id, "status": "pending", "tags": []any{},
		"latestComment": map[string]any{"text": "visible"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("wire result %s, want %v", wire, want)
	}
	wantBSON := bson.M{"_id": 1, "latestComment.text": 1, "status": 1, "tags": 1}
	if got := projection.ToBson(); !reflect.DeepEqual(got, wantBSON) {
		t.Fatalf("BSON projection %v, want %v", got, wantBSON)
	}
}

func TestMongoClientProjectedReadBaseline(t *testing.T) {
	uri := os.Getenv("FORGE_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("FORGE_TEST_MONGO_URI not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	db := client.Database("forge_projection_baseline_" + primitive.NewObjectID().Hex())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := db.Drop(ctx); err != nil {
			t.Errorf("drop fixture: %v", err)
		}
		if err := client.Disconnect(ctx); err != nil {
			t.Errorf("disconnect fixture: %v", err)
		}
	})

	actor := permissions.NewSuperActor()
	root := api.NewMongoBackedClient(db)
	taskClient := root.Task()
	createProjection := task.Projection{
		Title: true, Status: true, RequiredTags: true,
		LatestComment: true, LatestCommentFields: task_comment.NewProjection(true),
	}
	created, _, err := taskClient.Create(ctx, actor, task.Model{
		Title: "baseline", Status: enum_task_status.Pending, RequiredTags: []string{"test"},
		LatestComment: task_comment.Model{AuthorId: "private", Text: "visible"},
	}, createProjection)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := primitive.ObjectIDFromHex(created.Id); err != nil {
		t.Fatalf("generated ID %q: %v", created.Id, err)
	}
	full, _, err := taskClient.SelectById(ctx, actor, task.SelectByIdQuery{Id: created.Id}, task_api.NewProjection(true))
	if err != nil {
		t.Fatal(err)
	}
	if full.LatestComment.AuthorId != "private" {
		t.Fatalf("projection fixture did not preserve the original author: %+v", full.LatestComment)
	}

	projection := task_api.NewProjection(false)
	projection.Title = true
	projection.LatestComment = true
	projection.LatestCommentFields.Text = true
	result, _, err := taskClient.Search(ctx, actor, task.WhereClause{IdEq: &created.Id}, task_api.QueryOptions{
		Projection: &projection, Limit: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || len(result.Data) != 1 {
		t.Fatalf("expected one result, got total %d and %d rows", result.Total, len(result.Data))
	}
	got := result.Data[0]
	if got.Id != created.Id || got.Title != "baseline" || got.LatestComment.Text != "visible" || got.LatestComment.AuthorId != "" {
		t.Fatalf("unexpected projected result: %+v", got)
	}

	t.Run("mutable read callback data is isolated", func(t *testing.T) {
		hooked := task_api.NewMongoBackedClient(db,
			task_api.Hooks{OnSearch: func(_ context.Context, _ permissions.Actor, page task_api.QueryResult, _ task_api.Projection, err error) error {
				if err == nil && len(page.Data) == 1 {
					page.Data[0].RequiredTags[0] = "observer edit"
				}
				return nil
			}},
			task_api.Hooks{OnSearch: func(_ context.Context, _ permissions.Actor, page task_api.QueryResult, _ task_api.Projection, err error) error {
				if err == nil && len(page.Data) == 1 && !reflect.DeepEqual(page.Data[0].RequiredTags, []string{"test"}) {
					t.Fatalf("later observer saw edits: %v", page.Data[0].RequiredTags)
				}
				return nil
			}})
		page, _, err := hooked.Search(ctx, actor, task.WhereClause{IdEq: &created.Id}, task_api.QueryOptions{})
		if err != nil || len(page.Data) != 1 || !reflect.DeepEqual(page.Data[0].RequiredTags, []string{"test"}) {
			t.Fatalf("Search returned changed data: %+v, error=%v", page, err)
		}
	})

	t.Run("direct actor self-read with no role grants", func(t *testing.T) {
		own, foreign := primitive.NewObjectID(), primitive.NewObjectID()
		if _, err := db.Collection("users").InsertMany(ctx, []any{
			bson.M{"_id": own, "email": "own@example.test"},
			bson.M{"_id": foreign, "email": "foreign@example.test"},
		}); err != nil {
			t.Fatal(err)
		}
		actor := &user.Model{Id: own.Hex()}
		projection := user_api.NewProjection(false)
		projection.Id, projection.Email = true, true
		found, _, err := root.User().SelectById(ctx, actor, user.SelectByIdQuery{Id: own.Hex()}, projection)
		if err != nil || found.Id != own.Hex() || found.Email != "own@example.test" {
			t.Fatalf("self-read returned %+v, error=%v", found, err)
		}
		if _, _, err := root.User().SelectById(ctx, actor, user.SelectByIdQuery{Id: foreign.Hex()}, projection); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
			t.Fatalf("foreign actor read returned %v", err)
		}
	})
}
