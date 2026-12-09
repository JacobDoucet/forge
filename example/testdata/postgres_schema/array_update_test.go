package array_record_api

import (
	"context"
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
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

type arrayUpdateActor struct{ postgres_search_fixture.Worker }

func (*arrayUpdateActor) GetActorRoles() []actor_role.Model {
	return []actor_role.Model{{Role: enum_role.Super}}
}

func (actor *arrayUpdateActor) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(actor.GetActorRoles())
}

func TestGeneratedLegacyNativeArrayUpdate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "array_update")[record.StoreName]
	actor := &arrayUpdateActor{}
	const id = "000000000000000000000001"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+
		" (id,bits,texts) VALUES ($1,ARRAY[true],ARRAY['original'])", id)
	if err != nil {
		t.Fatal(err)
	}

	rewrite, before, after := true, 0, 0
	client, err := newPostgresMutationClient(store, MutationHooks{AcknowledgeLegacyUpdateHooks: true}, Hooks{
		OnBeforeUpdate: func(_ context.Context, _ permissions.Actor, value model.Model, fields model.Projection) (model.Model, model.Projection, error) {
			before++
			if rewrite {
				value.Texts[0] = "rewritten"
			}
			return value, fields, nil
		},
		OnUpdate: func(_ context.Context, _ permissions.Actor, value model.Model, _ model.Projection, _ error) error {
			after++
			if len(value.Texts) != 0 {
				value.Texts[0] = "after hook"
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	lookup := func() model.Model {
		t.Helper()
		value, _, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: id}, NewProjection(true))
		if err != nil {
			t.Fatal(err)
		}
		return value.Model
	}
	for _, invalid := range []struct {
		value  model.Model
		fields model.Projection
	}{
		{model.Model{Id: id}, model.Projection{Bits: true}},
		{model.Model{Id: id, Texts: []string{"ok", "\xff"}}, model.Projection{Texts: true}},
	} {
		if _, _, err := client.Update(ctx, actor, invalid.value, invalid.fields); coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
			t.Fatalf("invalid native array update returned %v", err)
		}
	}
	if before != 0 || after != 0 || !reflect.DeepEqual(lookup().Texts, []string{"original"}) {
		t.Fatal("invalid input reached hooks or changed storage")
	}

	fields := model.Projection{Id: true, Bits: true, Counters: true, Sizes: true, Ranks: true, Texts: true}
	input := model.Model{
		Id: id, Bits: []bool{}, Counters: []int64{math.MinInt64, math.MaxInt64},
		Sizes: []int{-12, 13}, Ranks: []int32{math.MinInt32, math.MaxInt32},
		Texts: []string{"proposed", "", "repeat", "repeat"},
	}
	want := input
	want.Texts = []string{"rewritten", "", "repeat", "repeat"}
	value, projection, err := client.Update(ctx, actor, input, fields)
	if err != nil || !projection.Updated || !projection.UpdatedByWorker ||
		value.Updated.ActorId != actor.GetActorId() || value.Updated != value.UpdatedByWorker ||
		input.Texts[0] != "proposed" {
		t.Fatalf("array Update returned %+v, %+v and %v, input %+v", value, projection, err, input)
	}
	trace := value.Updated
	assertValues := func(value model.Model, expected model.Model) {
		t.Helper()
		if !reflect.DeepEqual(value.Bits, expected.Bits) || !reflect.DeepEqual(value.Counters, expected.Counters) ||
			!reflect.DeepEqual(value.Sizes, expected.Sizes) || !reflect.DeepEqual(value.Ranks, expected.Ranks) ||
			!reflect.DeepEqual(value.Texts, expected.Texts) {
			t.Fatalf("array values = %+v, want %+v", value, expected)
		}
	}
	assertValues(value, want)
	assertValues(lookup(), want)

	rewrite = false
	value, projection, err = client.Update(ctx, actor, want, fields)
	if err != nil || projection != fields || lookup().Updated != trace {
		t.Fatalf("identical replacement returned %+v, %+v and %v", value, projection, err)
	}
	assertValues(value, want)

	for _, tc := range []struct {
		texts   []string
		changed bool
	}{
		{nil, true},
		{nil, false},
		{[]string{}, true},
	} {
		value, projection, err = client.Update(ctx, actor, model.Model{Id: id, Texts: tc.texts}, model.Projection{Texts: true})
		stored := lookup()
		if err != nil || !projection.Texts || projection.Updated != tc.changed ||
			!reflect.DeepEqual(value.Texts, tc.texts) || !reflect.DeepEqual(stored.Texts, tc.texts) || stored.Bits == nil {
			t.Fatalf("replacement %v returned %+v, %+v and %v, stored %+v", tc.texts, value, projection, err, stored)
		}
		if projection.Updated && stored.Updated != value.Updated || !projection.Updated && stored.Updated != trace {
			t.Fatalf("replacement trace did not match storage: %+v, %+v", value, stored)
		}
		trace = stored.Updated
	}
}
