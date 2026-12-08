package bootstrap_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/scoped_patch"
	mutation "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

type patchActor struct {
	permissions.SuperActor
	actorType permissions.ActorType
	roles     []actor_role.Model
	typeReads int
}

func (actor *patchActor) ActorType() permissions.ActorType {
	actor.typeReads++
	return actor.actorType
}
func (actor *patchActor) GetActorId() string                { return "worker:patch-authorization" }
func (actor *patchActor) GetActorRoles() []actor_role.Model { return actor.roles }

func TestGeneratedAuthorizedScalarPatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	work, _, stores := patchFixture(t, ctx, "authorized_patch")
	primary := stores["work"]
	const id = "abcdef000000000000000003"
	const missing = "abcdef000000000000000004"
	if _, err := work.Pool.Exec(ctx, `INSERT INTO create_records (id,label,"tenantId","writeOnly") VALUES ($1,'original','Alpha','hidden')`, id); err != nil {
		t.Fatal(err)
	}
	field := func(name string) mutation.Field[string] {
		return mutation.NewField[string](mutation.FieldSpec{Model: "CreateRecord", Name: name})
	}
	set := func(id, name, value string) mutation.Request {
		return mutation.Request{ID: id, Operations: mutation.New(field(name).Set(value))}
	}
	actor := func(role enum_role.Value, tenant string) *patchActor {
		return &patchActor{actorType: permissions.ActorTypeWorker, roles: []actor_role.Model{{Role: role, TenantId: tenant}}}
	}
	allowed := actor(enum_role.TenantUser, "Alpha")
	request := set(id, "label", "updated")
	deniedGuard := request
	deniedGuard.Where = mutation.Where(field("writeOnly").Eq("hidden"))
	for _, tc := range []struct {
		name    string
		actor   permissions.Actor
		request mutation.Request
		err     error
	}{
		{"typed nil", (*patchActor)(nil), request, mutation.ErrUnauthorized},
		{"unknown actor type", &patchActor{actorType: "Other", roles: allowed.roles}, request, mutation.ErrUnauthorized},
		{"write grant without read grant", actor(enum_role.CreateOnly, "Alpha"), request, mutation.ErrUnauthorized},
		{"empty trusted attribute", actor(enum_role.TenantUser, ""), request, mutation.ErrUnauthorized},
		{"read permission on blind write", allowed, set(id, "writeOnly", "hidden"), mutation.ErrUnauthorized},
		{"write permission on target", allowed, set(id, "guarded", "secret"), mutation.ErrUnauthorized},
		{"caller condition reads restricted field", allowed, deniedGuard, mutation.ErrUnauthorized},
		{"immutable scope field", allowed, set(id, "tenantId", "Beta"), mutation.ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := create_record.ApplyAuthorizedPatch(ctx, primary, tc.actor, tc.request)
			if got != (mutation.Result{Outcome: mutation.OutcomeRejected}) || !errors.Is(err, tc.err) {
				t.Fatalf("rejected operation returned %+v and %v, want %v", got, err, tc.err)
			}
		})
	}
	for _, tc := range []struct {
		actor *patchActor
		req   mutation.Request
	}{
		{actor(enum_role.TenantUser, "Beta"), request},
		{actor(enum_role.TenantUser, "alpha"), request},
		{allowed, set(missing, "label", "updated")},
	} {
		got, err := create_record.ApplyAuthorizedPatch(ctx, primary, tc.actor, tc.req)
		if got != (mutation.Result{Outcome: mutation.OutcomeNotMatched, CountsKnown: true}) || err != nil {
			t.Fatalf("non-disclosing match returned %+v and %v", got, err)
		}
	}
	read := func() create_record.FullRow {
		t.Helper()
		query := "SELECT " + create_record.ColumnsWithAudit + " FROM " + primary.Table(create_record.TableName) + " WHERE id=$1"
		row, err := create_record.ScanWithAudit(work.Pool.QueryRow(ctx, query, id))
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	if row := read(); row.Label == nil || *row.Label != "original" || row.Audit.Updated != nil {
		t.Fatalf("rejected patch changed storage: %+v", row)
	}
	request.Where = mutation.Where(field("label").Eq("original"))
	typeReads := allowed.typeReads
	got, err := create_record.ApplyAuthorizedPatch(ctx, primary, allowed, request)
	if got != (mutation.Result{Outcome: mutation.OutcomeModified, MatchedCount: 1, ModifiedCount: 1, CountsKnown: true}) || err != nil {
		t.Fatalf("authorized patch returned %+v and %v", got, err)
	}
	if allowed.typeReads != typeReads+1 {
		t.Fatal("the patch did not use one actor type snapshot")
	}
	row := read()
	if row.Label == nil || *row.Label != "updated" || row.Audit.Updated == nil ||
		row.Audit.Updated.ActorId != allowed.GetActorId() || row.Audit.Updated.ActorType != string(permissions.ActorTypeWorker) ||
		row.Audit.UpdatedByWorker == nil || *row.Audit.Updated != *row.Audit.UpdatedByWorker {
		t.Fatalf("expected generated actor trace and changed field: %+v", row)
	}
}

func TestGeneratedPatchRequiresCompleteIndependentRoleGrants(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	work, _, stores := patchFixture(t, ctx, "patch_grants")
	const id = "abcdef000000000000000005"
	if _, err := work.Pool.Exec(ctx, `INSERT INTO scoped_patches (id,"tenantId","regionId",value) VALUES ($1,'alpha','east',0)`, id); err != nil {
		t.Fatal(err)
	}
	reader := func(region string) actor_role.Model {
		return actor_role.Model{Role: enum_role.RegionReader, RegionId: region}
	}
	writer := func(tenant, region string) actor_role.Model {
		return actor_role.Model{Role: enum_role.ScopedWriter, TenantId: tenant, RegionId: region}
	}
	value := mutation.NewField[int32](mutation.FieldSpec{Model: "ScopedPatch", Name: "value"})
	request := mutation.Request{ID: id, Operations: mutation.New(value.Set(1)), Where: mutation.Where(value.Eq(0))}
	for _, tc := range []struct {
		name    string
		roles   []actor_role.Model
		outcome mutation.Outcome
		err     error
	}{
		{"missing reader", []actor_role.Model{writer("alpha", "east")}, mutation.OutcomeRejected, mutation.ErrUnauthorized},
		{"missing writer", []actor_role.Model{reader("east")}, mutation.OutcomeRejected, mutation.ErrUnauthorized},
		{"partial claims cannot combine", []actor_role.Model{reader("east"), writer("alpha", ""), writer("", "east")}, mutation.OutcomeRejected, mutation.ErrUnauthorized},
		{"independent read scope must also match", []actor_role.Model{reader("west"), writer("alpha", "east")}, mutation.OutcomeNotMatched, nil},
		{"complete write grants cannot cross", []actor_role.Model{reader("east"), writer("alpha", "west"), writer("beta", "east")}, mutation.OutcomeNotMatched, nil},
		{"both complete scopes match", []actor_role.Model{reader("west"), reader("east"), writer("alpha", "west"), writer("alpha", "east")}, mutation.OutcomeModified, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			who := &patchActor{actorType: permissions.ActorTypeWorker, roles: tc.roles}
			got, err := scoped_patch.ApplyAuthorizedPatch(ctx, stores["work"], who, request)
			if got.Outcome != tc.outcome || !errors.Is(err, tc.err) {
				t.Fatalf("got %+v and %v, expected %s and %v", got, err, tc.outcome, tc.err)
			}
		})
	}
}
