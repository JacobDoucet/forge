package scoped_map_record_api

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/coded_error"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/scoped_map_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	model "example.com/forge-bootstrap-fixture/generated/scoped_map_record"
)

func TestGeneratedScalarMapCreate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "scalar_map_create", trace)[record.StoreName]
	actor := &mapLookupActor{tenant: "alpha"}
	after := 0
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnBeforeCreate: func(_ context.Context, _ permissions.Actor, value model.Model, projection model.Projection) (model.Model, model.Projection, error) {
			value.Texts["rewrite"] = "rewritten"
			return value, projection, nil
		},
		OnCreate: func(_ context.Context, _ permissions.Actor, value model.Model, projection model.Projection, err error) error {
			after++
			if err != nil || value.Id == "" || projection.Ranks || value.Ranks != nil || value.Texts["rewrite"] != "rewritten" {
				t.Fatalf("Create hook received %+v, %+v and %v", value, projection, err)
			}
			value.Texts["rewrite"] = "after hook"
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if batch, err := AsBatchCreateClient(client); batch != nil || !errors.Is(err, mutation.ErrUnsupported) {
		t.Fatalf("batch capability skipped native map hooks: %v, %v", batch, err)
	}
	input := model.Model{
		TenantId: "beta", Flags: map[string]bool{}, Large: map[string]int64{".key": 9007199254740993, "$key": math.MinInt64},
		Ranks: map[string]int32{"denied": 7}, Sizes: map[string]int{"size": 8192}, Texts: map[string]string{"rewrite": "caller"},
	}
	selected := model.Projection{TenantId: true, Flags: true, Large: true, Ranks: true, Sizes: true, Texts: true}
	trace.Statement = ""
	if _, _, err := client.Create(ctx, actor, input, selected); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || trace.Statement != "" || after != 0 {
		t.Fatalf("cross-tenant map Create returned %v, SQL %q, after-hooks %d", err, trace.Statement, after)
	}
	input.TenantId = "alpha"
	value, visible, err := client.Create(ctx, actor, input, selected)
	if err != nil || value.Id == "" || value.Created.ActorId != actor.GetActorId() || !visible.Created || after != 1 ||
		value.TenantId != "alpha" || visible.Ranks || value.Ranks != nil || input.Texts["rewrite"] != "caller" ||
		!reflect.DeepEqual(value.Texts, map[string]string{"rewrite": "rewritten"}) {
		t.Fatalf("scalar map Create returned %+v, %+v and %v, input %+v", value, visible, err, input)
	}
	stored, _, err := client.SelectById(ctx, &mapLookupActor{tenant: "alpha", super: true},
		model.SelectByIdQuery{Id: value.Id}, NewProjection(true))
	if err != nil || stored.Created != value.Created || stored.Ranks != nil || !reflect.DeepEqual(stored.Flags, input.Flags) ||
		!reflect.DeepEqual(stored.Large, input.Large) || !reflect.DeepEqual(stored.Sizes, input.Sizes) || !reflect.DeepEqual(stored.Texts, value.Texts) {
		t.Fatalf("authorized follow-up read returned %+v and %v", stored, err)
	}
}

func TestGeneratedScalarMapBatchCreate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "scalar_map_batch")[record.StoreName]
	actor := &mapLookupActor{tenant: "alpha", super: true}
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
	item := func(flags map[string]bool, texts map[string]string) BatchCreateItem {
		return BatchCreateItem{
			Value:      model.Model{TenantId: "alpha", Flags: flags, Texts: texts, Ranks: map[string]int32{"rank": math.MinInt32}},
			Projection: model.Projection{TenantId: true, Flags: true, Texts: true, Ranks: true},
		}
	}
	first := item(map[string]bool{}, nil)
	second := item(map[string]bool{"allowed": true}, map[string]string{})
	for _, invalid := range []BatchCreateItem{
		item(nil, nil),
		item(map[string]bool{"invalid\xff": true}, nil),
		item(map[string]bool{}, map[string]string{"literal": "invalid\x00"}),
	} {
		results, err := batch.CreateBatch(ctx, actor, []BatchCreateItem{first, invalid})
		if results != nil || coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
			t.Fatalf("invalid map batch returned %+v and %v", results, err)
		}
		assertCount(0)
	}
	results, err := batch.CreateBatch(ctx, actor, []BatchCreateItem{first, second})
	if err != nil || len(results) != 2 || results[0].Value.Id == results[1].Value.Id {
		t.Fatalf("map batch returned %+v and %v", results, err)
	}
	for i, want := range []BatchCreateItem{first, second} {
		got := results[i]
		stored, _, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: got.Value.Id}, NewProjection(true))
		if err != nil || got.Value.Id == "" || !got.Projection.Texts || !got.Projection.Ranks ||
			!reflect.DeepEqual(got.Value.Texts, want.Value.Texts) || !reflect.DeepEqual(got.Value.Texts, stored.Texts) ||
			!reflect.DeepEqual(got.Value.Flags, want.Value.Flags) || !reflect.DeepEqual(got.Value.Flags, stored.Flags) ||
			!reflect.DeepEqual(got.Value.Ranks, want.Value.Ranks) || !reflect.DeepEqual(got.Value.Ranks, stored.Ranks) {
			t.Fatalf("row %d returned %+v, stored %+v and %v", i, got, stored, err)
		}
	}
	assertCount(2)

	rewrite := store.Table("rewrite_inserted_map")
	if _, err := store.Executor().Exec(ctx, "CREATE FUNCTION "+rewrite+`() RETURNS trigger LANGUAGE plpgsql AS $$
        BEGIN
            IF NEW.texts = '{"trigger":"before"}'::jsonb THEN NEW.texts := '{"trigger":"during"}'::jsonb; END IF;
            RETURN NEW;
        END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Executor().Exec(ctx, "CREATE TRIGGER rewrite_inserted_map BEFORE INSERT ON "+table+
		" FOR EACH ROW EXECUTE FUNCTION "+rewrite+"()"); err != nil {
		t.Fatal(err)
	}
	results, err = batch.CreateBatch(ctx, actor, []BatchCreateItem{
		first, item(map[string]bool{}, map[string]string{"trigger": "before"}),
	})
	if results != nil || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected {
		t.Fatalf("batch with a rewritten map returned %+v and %v", results, err)
	}
	assertCount(2)
}
