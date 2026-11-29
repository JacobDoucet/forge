package compatibility

import (
	"context"
	"reflect"
	"testing"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"go.mongodb.org/mongo-driver/mongo"
)

// Deliberately implement the pre-mutation interface without embedding it.
// An added mandatory method must cause a compile failure.
type legacyPublic struct{}

func (legacyPublic) Search(context.Context, permissions.Actor, task.WhereClause, task_api.QueryOptions) (task_api.QueryResult, task_api.Projection, error) {
	return task_api.QueryResult{}, task_api.Projection{}, nil
}
func (legacyPublic) SelectById(context.Context, permissions.Actor, task.SelectByIdQuery, task_api.Projection) (task_api.Model, task_api.Projection, error) {
	return task_api.Model{}, task_api.Projection{}, nil
}
func (legacyPublic) Create(context.Context, permissions.Actor, task.Model, task.Projection) (task.Model, task.Projection, error) {
	return task.Model{}, task.Projection{}, nil
}
func (legacyPublic) Update(context.Context, permissions.Actor, task.Model, task.Projection) (task.Model, task.Projection, error) {
	return task.Model{}, task.Projection{}, nil
}
func (legacyPublic) Delete(context.Context, permissions.Actor, string) error { return nil }
func (legacyPublic) PaginateAll(context.Context, permissions.Actor, task.WhereClause, task_api.PaginationOptions) (<-chan task_api.Model, <-chan error) {
	return nil, nil
}

// Numeric fixture fields activate Forge's existing aggregation capability.
func (legacyPublic) Aggregate(context.Context, permissions.Actor, task.WhereClause, task_api.AggregateOptions) (task_api.AggregateResult,error) {
	return task_api.AggregateResult{},nil
}

var _ task_api.Client = legacyPublic{}
var _ func(*mongo.Database, ...task_api.Hooks) task_api.Client = task_api.NewMongoBackedClient

// A standalone implementation of the original private clientImpl method set.
// Passing it to New checks compatibility even though clientImpl is unexported.
type legacyBackend struct {
	calls int
	obj task.Model
	where task.WhereClause
	projection task.Projection
}
func (*legacyBackend) Search(context.Context, task_api.WhereClause, task_api.QueryOptions) (task_api.QueryResult, error) {
	return task_api.QueryResult{}, nil
}
func (*legacyBackend) Create(_ context.Context, obj task.Model, _ task.Projection) (task.Model, error) { return obj, nil }
func (b *legacyBackend) Update(_ context.Context, obj task.Model, where task.WhereClause, p task.Projection) (task.Model, error) {
	b.calls++
	b.obj, b.where, b.projection = obj, where, p
	return obj, nil
}
func (*legacyBackend) Delete(context.Context, string) error { return nil }

func (*legacyBackend) Aggregate(context.Context, task_api.WhereClause, task_api.AggregateOptions) (task_api.AggregateResult,error) {
	return task_api.AggregateResult{},nil
}

func TestLegacyHooksShape(t *testing.T) {
	// Pin field count/order/type, equivalent to preserving positional literals
	// without introducing an external unkeyed-literal go vet warning.
	want := []struct { name string; typ reflect.Type }{
		{"OnBeforeSearch", reflect.TypeOf(task_api.OnBeforeSearchHook(nil))},
		{"OnSearch", reflect.TypeOf(task_api.OnSearchHook(nil))},
		{"OnBeforeSelectById", reflect.TypeOf(task_api.OnBeforeSelectByIdHook(nil))},
		{"OnSelectById", reflect.TypeOf(task_api.OnSelectByIdHook(nil))},
		{"OnBeforeCreate", reflect.TypeOf(task_api.OnBeforeCreateHook(nil))},
		{"OnCreate", reflect.TypeOf(task_api.OnCreateHook(nil))},
		{"OnBeforeUpdate", reflect.TypeOf(task_api.OnBeforeUpdateHook(nil))},
		{"OnUpdate", reflect.TypeOf(task_api.OnUpdateHook(nil))},
		{"OnBeforeDelete", reflect.TypeOf(task_api.OnBeforeDeleteHook(nil))},
		{"OnDelete", reflect.TypeOf(task_api.OnDeleteHook(nil))},
	}
	got := reflect.TypeOf(task_api.Hooks{})
	if got.NumField() != len(want) { t.Fatalf("Hooks field count: %d, want %d", got.NumField(), len(want)) }
	for i, w := range want {
		f := got.Field(i)
		if f.Name != w.name || f.Type != w.typ { t.Fatalf("Hooks field %d: %s %v, want %s %v", i, f.Name, f.Type, w.name, w.typ) }
	}
}

func TestLegacyUpdate(t *testing.T) {
	b := &legacyBackend{}
	var calls []string
	client := task_api.New(b, task_api.Hooks{
		OnBeforeUpdate: func(_ context.Context, _ permissions.Actor, obj task.Model, p task.Projection) (task.Model, task.Projection, error) {
			calls = append(calls, "before")
			obj.Tags = []string{"replacement"}
			return obj, p, nil
		},
		OnUpdate: func(_ context.Context, _ permissions.Actor, obj task.Model, p task.Projection, err error) error {
			calls = append(calls, "after")
			if b.calls != 1 || !reflect.DeepEqual(obj.Tags, []string{"replacement"}) || !p.Updated { t.Fatal("legacy after hook contract changed") }
			return err
		},
	})
	id := "507f1f77bcf86cd799439011"
	result, p, err := client.Update(context.Background(), permissions.NewSuperActor(), task.Model{Id:id, Tags:[]string{"original"}}, task.Projection{Tags:true, Created:true})
	if err != nil { t.Fatal(err) }
	if b.calls != 1 || b.where.IdEq == nil || *b.where.IdEq != id { t.Fatal("legacy backend update target changed") }
	if !reflect.DeepEqual(calls, []string{"before", "after"}) || !reflect.DeepEqual(result.Tags, []string{"replacement"}) { t.Fatal("legacy hook order or replacement behavior changed") }
	if !p.Tags || !p.Updated || p.Created || !b.projection.Updated || b.projection.Created { t.Fatal("legacy audit/projection behavior changed") }
}

func TestLegacyArrayProjection(t *testing.T) {
	obj := task.Model{Tags: []string{"a", "b"}}
	record, err := obj.ToMongoRecord(task.Projection{Tags:true})
	if err != nil || record.Tags == nil || !reflect.DeepEqual(*record.Tags, obj.Tags) { t.Fatalf("legacy array replacement conversion: %v, %v", record.Tags, err) }
	record, err = obj.ToMongoRecord(task.Projection{})
	if err != nil || record.Tags != nil { t.Fatal("unprojected array should be absent") }
	obj.Tags = nil
	record, err = obj.ToMongoRecord(task.Projection{Tags:true})
	if err != nil || record.Tags == nil || *record.Tags == nil || len(*record.Tags) != 0 { t.Fatal("projected nil array should become explicit empty array") }
}
