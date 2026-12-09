package scoped_map_record_api

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/scoped_map_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	model "example.com/forge-bootstrap-fixture/generated/scoped_map_record"
)

type mapLookupActor struct {
	postgres_search_fixture.Worker
	tenant string
	super  bool
}

func (actor *mapLookupActor) GetActorRoles() []actor_role.Model {
	roles := []actor_role.Model{{Role: enum_role.TenantUser, TenantId: actor.tenant}}
	if actor.super {
		roles = append(roles, actor_role.Model{Role: enum_role.Super})
	}
	return roles
}

func (actor *mapLookupActor) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(actor.GetActorRoles())
}

func TestGeneratedScalarMapSelectById(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "scalar_map_lookup", trace)[record.StoreName]
	actor := &mapLookupActor{tenant: "alpha"}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const present = "000000000000000000000003"
	const denied = "000000000000000000000004"
	const missing = "000000000000000000000005"
	const exact = int64(9007199254740993)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,"tenantId",large,ranks,flags)
        VALUES ($1,'alpha',NULL,NULL,'{}'), ($2,'alpha','{}','{}','{}'),
               ($3,'alpha','{"exact":9007199254740993,"null":null}','{"private":7}','{}'),
               ($4,'beta','{"hidden":1}','{"private":8}','{}')`, absent, empty, present, denied)
	if err != nil {
		t.Fatal(err)
	}

	wantLarge := map[string]int64{"exact": exact, "null": 0}
	var calls []string
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, err error) error {
			calls = append(calls, "search")
			if err != nil || visible.Ranks || len(result.Data) > 1 || result.Total != len(result.Data) {
				t.Fatalf("wrong Search hook result: %+v, %+v, %v", result, visible, err)
			}
			if len(result.Data) == 1 && result.Data[0].Id == present {
				result.Data[0].Large["exact"] = -1
			}
			return nil
		},
		OnSelectById: func(_ context.Context, _ permissions.Actor, result Model, visible Projection, err error) error {
			calls = append(calls, "first lookup")
			if err != nil || visible.Ranks || result.Ranks != nil {
				t.Fatalf("wrong ID hook projection: %+v, %+v, %v", result, visible, err)
			}
			if result.Id == present {
				if !maps.Equal(result.Large, wantLarge) {
					t.Fatalf("Search hook changed the ID hook map: %+v", result.Large)
				}
				delete(result.Large, "null")
				result.Large["exact"] = -2
			}
			return nil
		},
	}, Hooks{
		OnSelectById: func(_ context.Context, _ permissions.Actor, result Model, _ Projection, _ error) error {
			calls = append(calls, "second lookup")
			if result.Id == present && !maps.Equal(result.Large, wantLarge) {
				t.Fatalf("first ID hook changed the second ID hook map: %+v", result.Large)
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	selection := NewProjection(false)
	selection.Large, selection.Ranks = true, true
	wantVisible := NewProjection(false)
	wantVisible.Large = true
	wantCalls := []string{"search", "first lookup", "second lookup"}

	for _, tc := range []struct {
		id    string
		large map[string]int64
	}{
		{absent, nil},
		{empty, map[string]int64{}},
		{present, wantLarge},
	} {
		calls, trace.Statement = nil, ""
		result, visible, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: tc.id}, selection)
		if err != nil || result.Id != tc.id || visible != wantVisible || result.Ranks != nil ||
			!maps.Equal(result.Large, tc.large) || (result.Large == nil) != (tc.large == nil) ||
			!slices.Equal(calls, wantCalls) || strings.Contains(trace.Statement, `"ranks"`) ||
			strings.Contains(trace.Statement, tc.id) || !slices.Contains(trace.Arguments, any(tc.id)) ||
			!slices.Contains(trace.Arguments, any("alpha")) {
			t.Fatalf("lookup %s returned %+v, %+v, %v, hooks %v, SQL %q, args %v", tc.id, result, visible, err, calls, trace.Statement, trace.Arguments)
		}
	}

	for _, tc := range []struct {
		id      string
		code    coded_error.Code
		wantSQL bool
		hooks   []string
	}{
		{denied, coded_error.CodeNotFound, true, wantCalls[:1]},
		{missing, coded_error.CodeNotFound, true, wantCalls[:1]},
		{"invalid", coded_error.CodeInvalidRequest, false, nil},
	} {
		calls, trace.Statement = nil, ""
		result, visible, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: tc.id}, selection)
		if coded_error.ResolveErrorCode(err) != tc.code || result.Id != "" || result.Large != nil ||
			visible != (Projection{}) || !slices.Equal(calls, tc.hooks) || (trace.Statement != "") != tc.wantSQL {
			t.Fatalf("lookup %s returned %+v, %+v, %v, hooks %v, SQL %q", tc.id, result, visible, err, calls, trace.Statement)
		}
	}
}
