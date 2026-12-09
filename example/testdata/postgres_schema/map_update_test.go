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
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	model "example.com/forge-bootstrap-fixture/generated/scoped_map_record"
)

func TestGeneratedLegacyScalarMapUpdate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "scalar_map_update", trace)[record.StoreName]
	actor := &mapLookupActor{tenant: "alpha"}
	const local = "000000000000000000000001"
	const foreign = "000000000000000000000002"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,"tenantId",flags,ranks,texts)
        VALUES ($1,'alpha','{}','{"private":7}','{"rewrite":"original"}'),
               ($2,'beta','{}','{"private":8}','{"rewrite":"foreign"}')`, local, foreign)
	if err != nil {
		t.Fatal(err)
	}
	before, after := 0, 0
	rewrite := false
	client, err := newPostgresMutationClient(store, MutationHooks{AcknowledgeLegacyUpdateHooks: true}, Hooks{
		OnBeforeUpdate: func(_ context.Context, _ permissions.Actor, value model.Model, fields model.Projection) (model.Model, model.Projection, error) {
			before++
			if rewrite {
				value.Texts["rewrite"] = "rewritten"
			}
			return value, fields, nil
		},
		OnUpdate: func(_ context.Context, _ permissions.Actor, value model.Model, _ model.Projection, _ error) error {
			after++
			if value.Texts != nil {
				value.Texts["rewrite"] = "after hook"
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	trace.Statement = ""
	mapField := core.NewField[map[string]string](core.FieldSpec{Model: "ScopedMapRecord", Name: "texts"})
	request := core.Request{ID: local, Operations: []core.Operation{mapField.Set(map[string]string{"typed": "denied"})}}
	if _, err := record.PrepareAuthorizedPatch(ctx, store, actor, request); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("typed patch accepted a legacy map assignment: %v", err)
	}
	for _, invalid := range []struct {
		value  model.Model
		fields model.Projection
	}{
		{model.Model{Id: local}, model.Projection{Flags: true}},
		{model.Model{Id: local, Ranks: map[string]int32{"private": 99}}, model.Projection{Ranks: true}},
		{model.Model{Id: local, Texts: map[string]string{"bad\xff": "valid"}}, model.Projection{Texts: true}},
		{model.Model{Id: local, Texts: map[string]string{"bad\x00": "valid"}}, model.Projection{Texts: true}},
		{model.Model{Id: local, Texts: map[string]string{"valid": "bad\x00"}}, model.Projection{Texts: true}},
	} {
		if _, _, err := client.Update(ctx, actor, invalid.value, invalid.fields); coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
			t.Fatalf("invalid map update returned %v, value %+v", err, invalid.value)
		}
	}
	if trace.Statement != "" || before != 0 || after != 0 {
		t.Fatalf("a rejected update reached SQL or hooks: %q, %d, %d", trace.Statement, before, after)
	}
	if _, _, err := client.Update(ctx, actor, model.Model{Id: foreign, Texts: map[string]string{"rewrite": "denied"}},
		model.Projection{Texts: true}); coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
		t.Fatalf("tenant mismatch returned %v", err)
	}

	actor.super, rewrite = true, true
	input := model.Model{
		Id: local, Flags: map[string]bool{},
		Large: map[string]int64{".key": 9007199254740993, "$key": math.MinInt64},
		Ranks: map[string]int32{"private": math.MinInt32}, Sizes: map[string]int{"large": 8192},
		Texts: map[string]string{"rewrite": "caller", "quote'\"": "unchanged"},
	}
	selected := model.Projection{Flags: true, Large: true, Ranks: true, Sizes: true, Texts: true}
	want := input
	want.Texts = map[string]string{"quote'\"": "unchanged", "rewrite": "rewritten"}
	value, visible, err := client.Update(ctx, actor, input, selected)
	if err != nil || !visible.Updated || !visible.UpdatedByWorker || value.Updated.ActorId != actor.GetActorId() ||
		value.Updated != value.UpdatedByWorker || input.Texts["rewrite"] != "caller" {
		t.Fatalf("map update returned %+v, %+v and %v, caller value %+v", value, visible, err, input)
	}
	read := func(id string) Model {
		t.Helper()
		row, _, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: id}, NewProjection(true))
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	checkValues := func(got model.Model) {
		t.Helper()
		if !reflect.DeepEqual(got.Flags, want.Flags) || !reflect.DeepEqual(got.Large, want.Large) ||
			!reflect.DeepEqual(got.Ranks, want.Ranks) || !reflect.DeepEqual(got.Sizes, want.Sizes) || !reflect.DeepEqual(got.Texts, want.Texts) {
			t.Fatalf("map values = %+v, want %+v", got, want)
		}
	}
	checkValues(value)
	checkValues(read(local).Model)
	if row := read(foreign); row.Texts["rewrite"] != "foreign" || row.Updated.ActorId != "" {
		t.Fatalf("denied tenant row changed: %+v", row)
	}

	rewrite = false
	previous := value.Updated
	value, visible, err = client.Update(ctx, actor, want, selected)
	if err != nil || visible.Updated || read(local).Updated != previous {
		t.Fatalf("identical map update returned %+v, %+v and %v", value, visible, err)
	}
	checkValues(value)
	for _, tc := range []struct {
		texts   map[string]string
		changed bool
	}{{nil, true}, {nil, false}, {map[string]string{}, true}, {map[string]string{}, false}} {
		value, visible, err = client.Update(ctx, actor, model.Model{Id: local, Texts: tc.texts}, model.Projection{Texts: true})
		stored := read(local)
		if err != nil || !visible.Texts || visible.Updated != tc.changed ||
			!reflect.DeepEqual(value.Texts, tc.texts) || !reflect.DeepEqual(stored.Texts, tc.texts) || stored.Flags == nil {
			t.Fatalf("map replacement returned %+v, %+v and %v, stored %+v", value, visible, err, stored)
		}
		if visible.Updated && stored.Updated != value.Updated || !visible.Updated && stored.Updated != previous {
			t.Fatalf("map replacement trace did not match storage: %+v, %+v", value, stored)
		}
		previous = stored.Updated
	}
}
