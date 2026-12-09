package array_record_api

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	model "example.com/forge-bootstrap-fixture/generated/array_record"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/array_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

type arrayCreateActor struct{ postgres_search_fixture.Worker }

func (*arrayCreateActor) GetActorRoles() []actor_role.Model {
	return []actor_role.Model{{Role: enum_role.User}}
}

func (actor *arrayCreateActor) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(actor.GetActorRoles())
}

func TestGeneratedNativeArrayCreate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "array_create")[record.StoreName]
	actor := &arrayCreateActor{}
	var after int
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnBeforeCreate: func(_ context.Context, _ permissions.Actor, value model.Model, selected model.Projection) (model.Model, model.Projection, error) {
			value.Texts[0] = "rewritten"
			return value, selected, nil
		},
		OnCreate: func(_ context.Context, _ permissions.Actor, value model.Model, selected model.Projection, err error) error {
			after++
			if err != nil || value.Id == "" || len(value.Texts) == 0 || value.Texts[0] != "rewritten" || selected.Ranks || value.Ranks != nil {
				t.Fatalf("hook received %+v, %+v and %v", value, selected, err)
			}
			value.Texts[0] = "after hook"
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if batch, err := AsBatchCreateClient(client); batch != nil || !errors.Is(err, mutation.ErrUnsupported) {
		t.Fatalf("batch capability skipped legacy Create hooks: %v, %v", batch, err)
	}

	value := model.Model{
		Bits: []bool{}, Counters: []int64{math.MinInt64, math.MaxInt64},
		Sizes: []int{-12, 13, -12}, Ranks: []int32{math.MinInt32, math.MaxInt32},
		Texts: []string{"proposed", "", "repeat", "repeat"},
	}
	selected := model.Projection{Bits: true, Counters: true, Sizes: true, Ranks: true, Texts: true}
	result, visible, err := client.Create(ctx, actor, value, selected)
	if err != nil || result.Id == "" || result.Created.ActorId != actor.GetActorId() || !visible.Created || after != 1 ||
		visible.Ranks || result.Ranks != nil || !visible.Texts || value.Texts[0] != "proposed" ||
		!reflect.DeepEqual(result.Texts, []string{"rewritten", "", "repeat", "repeat"}) {
		t.Fatalf("native array Create returned %+v, %+v and %v, caller value %+v", result, visible, err, value)
	}
	stored, _, err := client.SelectById(ctx, &arrayUpdateActor{}, model.SelectByIdQuery{Id: result.Id}, NewProjection(true))
	if err != nil || stored.Created != result.Created || !reflect.DeepEqual(stored.Bits, value.Bits) ||
		!reflect.DeepEqual(stored.Counters, value.Counters) || !reflect.DeepEqual(stored.Sizes, value.Sizes) ||
		!reflect.DeepEqual(stored.Ranks, value.Ranks) || !reflect.DeepEqual(stored.Texts, result.Texts) {
		t.Fatalf("authorized read returned %+v and %v", stored, err)
	}
}

func TestGeneratedNativeArrayBatchCreate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "array_batch")[record.StoreName]
	actor := &arrayCreateActor{}
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := AsBatchCreateClient(client)
	if err != nil {
		t.Fatal(err)
	}
	table := store.Table(record.TableName)
	assertCount := func(want int) {
		t.Helper()
		var count int
		if err := store.Executor().QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != want {
			t.Fatalf("stored count %d, want %d, error %v", count, want, err)
		}
	}
	item := func(bits []bool, texts []string, sizes []int) BatchCreateItem {
		return BatchCreateItem{
			Value:      model.Model{Bits: bits, Texts: texts, Sizes: sizes},
			Projection: model.Projection{Bits: true, Texts: true, Sizes: true},
		}
	}
	first := item([]bool{}, nil, []int{})
	second := item([]bool{false, true, false}, []string{}, nil)
	for _, invalid := range []BatchCreateItem{
		item(nil, nil, nil),
		item([]bool{}, []string{"valid", "\xff"}, nil),
	} {
		results, err := batch.CreateBatch(ctx, actor, []BatchCreateItem{first, invalid})
		if results != nil || coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
			t.Fatalf("invalid array batch returned %+v and %v", results, err)
		}
		assertCount(0)
	}

	results, err := batch.CreateBatch(ctx, actor, []BatchCreateItem{first, second})
	if err != nil || len(results) != 2 || results[0].Value.Id == results[1].Value.Id {
		t.Fatalf("array batch returned %+v and %v", results, err)
	}
	for i, want := range []BatchCreateItem{first, second} {
		got := results[i]
		stored, _, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: got.Value.Id}, NewProjection(true))
		if err != nil || got.Value.Id == "" || !got.Projection.Texts || !got.Projection.Sizes ||
			!reflect.DeepEqual(got.Value.Bits, want.Value.Bits) || !reflect.DeepEqual(got.Value.Texts, want.Value.Texts) ||
			!reflect.DeepEqual(got.Value.Sizes, want.Value.Sizes) || !reflect.DeepEqual(got.Value.Bits, stored.Bits) ||
			!reflect.DeepEqual(got.Value.Texts, stored.Texts) || !reflect.DeepEqual(got.Value.Sizes, stored.Sizes) {
			t.Fatalf("row %d returned %+v, stored %+v and %v", i, got, stored, err)
		}
	}
	assertCount(2)

	rewrite := store.Table("rewrite_inserted_array")
	if _, err := store.Executor().Exec(ctx, "CREATE FUNCTION "+rewrite+`() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.texts = ARRAY['trigger'] THEN NEW.texts := ARRAY['rewritten']; END IF;
			RETURN NEW;
		END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Executor().Exec(ctx, "CREATE TRIGGER rewrite_inserted_array BEFORE INSERT ON "+table+
		" FOR EACH ROW EXECUTE FUNCTION "+rewrite+"()"); err != nil {
		t.Fatal(err)
	}
	results, err = batch.CreateBatch(ctx, actor, []BatchCreateItem{first, item([]bool{}, []string{"trigger"}, nil)})
	if results != nil || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected {
		t.Fatalf("batch with a rewritten array returned %+v and %v", results, err)
	}
	assertCount(2)
}
