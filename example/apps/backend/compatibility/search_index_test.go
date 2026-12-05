package compatibility

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_trace"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/event"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Capture the actual generated Search command, rather than testing a separate
// hand-built pipeline that could pass while the generator still scans.
func TestGeneratedSearchFiltersBeforeFacet(t *testing.T) {
	uri := os.Getenv("FORGE_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("FORGE_TEST_MONGO_URI not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var mu sync.Mutex
	var aggregate bson.Raw
	monitor := &event.CommandMonitor{Started: func(_ context.Context, e *event.CommandStartedEvent) {
		if e.CommandName == "aggregate" {
			mu.Lock()
			aggregate = append(bson.Raw(nil), e.Command...)
			mu.Unlock()
		}
	}}
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri).SetMonitor(monitor))
	if err != nil { t.Fatal(err) }
	defer client.Disconnect(context.Background())
	db := client.Database("forge_search_index_" + primitive.NewObjectID().Hex())
	defer db.Drop(context.Background())
	const total = 2000
	docs := make([]interface{}, total)
	ids := make([]string, 0, 3)
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range docs {
		id := primitive.NewObjectID()
		if i < 3 { ids = append(ids, id.Hex()) }
		docs[i] = bson.M{"_id": id, "title": fmt.Sprintf("task-%04d", i), "status": "pending",
			"created": bson.M{"actorId": "owner", "at": at.Add(time.Duration(i)*time.Second)}}
	}
	if _, err := db.Collection("tasks").InsertMany(ctx, docs); err != nil { t.Fatal(err) }
	api := task_api.NewMongoBackedClient(db)
	proj := task_api.NewProjection(false)
	proj.Id, proj.Title = true, true
	search := func(where task.WhereClause, limit, skip int) task_api.QueryResult {
		t.Helper()
		result, _, err := api.Search(ctx, permissions.NewSuperActor(), where,
			task_api.QueryOptions{Projection: &proj, Sort: task.SortParams{CreatedAt: -1}, Limit: limit, Skip: skip})
		if err != nil { t.Fatal(err) }
		return result
	}
	page := search(task.WhereClause{IdIn: &ids}, 1, 1)
	if page.Total != 3 || len(page.Data) != 1 || page.Data[0].Title != "task-0001" {
		t.Fatalf("filtered pagination/count mismatch: %+v", page)
	}
	mu.Lock()
	command := append(bson.Raw(nil), aggregate...)
	mu.Unlock()
	stages, err := command.Lookup("pipeline").Array().Values()
	if err != nil || len(stages) != 2 { t.Fatalf("expected match then facet: %v %v", command, err) }
	if stages[0].Document().Lookup("$match").Type == 0 || stages[1].Document().Lookup("$facet").Type == 0 {
		t.Fatalf("root match not before facet: %v", command)
	}
	facet := stages[1].Document().Lookup("$facet").Document()
	for _, name := range []string{"data", "count"} {
		branch, err := facet.Lookup(name).Array().Values()
		if err != nil { t.Fatal(err) }
		for _, stage := range branch {
			if stage.Document().Lookup("$match").Type != 0 { t.Fatalf("redundant branch match: %s", name) }
		}
	}
	var explanation bson.M
	err = db.RunCommand(ctx, bson.D{{Key: "explain", Value: bson.D{
		{Key: "aggregate", Value: "tasks"}, {Key: "pipeline", Value: command.Lookup("pipeline")}, {Key: "cursor", Value: bson.D{}},
	}}, {Key: "verbosity", Value: "executionStats"}}).Decode(&explanation)
	if err != nil { t.Fatal(err) }
	// Mongo 7 can nest execution stats in stages.$cursor. Traverse BSON
	// documents/arrays rather than depending on a particular planner shape.
	var examined []int64
	var visit func(any)
	visit = func(v any) {
		switch x := v.(type) {
		case bson.M:
			if n, ok := x["totalDocsExamined"]; ok {
				switch n := n.(type) { case int32: examined = append(examined, int64(n)); case int64: examined = append(examined, n) }
			}
			for _, child := range x { visit(child) }
		case bson.A:
			for _, child := range x { visit(child) }
		}
	}
	visit(explanation)
	if len(examined) == 0 { t.Fatalf("no execution statistics: %v", explanation) }
	for _, n := range examined {
		if n > 3 { t.Fatalf("selective ID query examined %d of %d documents: %v", n, total, explanation) }
	}
	t.Logf("selective generated Search examined %v documents out of %d", examined, total)
	empty := search(task.WhereClause{}, 2, 0)
	if empty.Total != total || len(empty.Data) != 2 { t.Fatalf("empty filter mismatch: %+v", empty) }
	missing := []string{primitive.NewObjectID().Hex()}
	none := search(task.WhereClause{IdIn: &missing}, 10, 0)
	if none.Total != 0 || len(none.Data) != 0 { t.Fatalf("missing IDs mismatch: %+v", none) }
	beyond := search(task.WhereClause{IdIn: &ids}, 10, 10)
	if beyond.Total != 3 || len(beyond.Data) != 0 { t.Fatalf("skip beyond end mismatch: %+v", beyond) }
	owner := "owner"
	nested := search(task.WhereClause{Created: &actor_trace.WhereClause{ActorIdEq: &owner}}, 1, 0)
	if nested.Total != total || len(nested.Data) != 1 || nested.Data[0].Title != "task-1999" {
		t.Fatalf("nested filter/sort mismatch: %+v", nested)
	}
}
