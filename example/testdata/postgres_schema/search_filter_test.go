package create_record_api

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/actor_trace"
	"example.com/forge-bootstrap-fixture/generated/create_record"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/enum_state"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_binding"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	scoped "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/scoped_patch"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"github.com/jackc/pgx/v5"
)

func searchValue[T any](value T) *T { return &value }

func TestGeneratedScalarSearchFilter(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	const first = "00000000000000000000000a"
	const second = "00000000000000000000000b"
	const empty = "00000000000000000000000c"
	const missing = "00000000000000000000000d"
	const explicitNull = "00000000000000000000000e"
	const text = "O'Reilly $1"
	start := time.Date(2026, time.December, 8, 9, 14, 2, 123000000, time.FixedZone("fixture", -5*60*60))
	end := start.Add(time.Millisecond)
	table := store.Table(record.TableName)
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+`
        (id,label,"tenantId",guarded,"counter32","occurredAt","counter64",enabled,state)
        VALUES ($1,'first','tenant',$6,2,$8,9223372036854775807,true,'ready'),
               ($2,'second','tenant',$7,2,$9,-1,false,'draft'),
               ($3,'empty','tenant','',0,NULL,0,false,NULL),
               ($4,'missing','tenant',NULL,NULL,NULL,NULL,NULL,NULL),
               ($5,'null','tenant',NULL,NULL,NULL,NULL,NULL,NULL)`,
		first, second, empty, missing, explicitNull, text, strings.ToLower(text), start, end); err != nil {
		t.Fatal(err)
	}

	var nilMembers []string
	for _, tc := range []struct {
		name  string
		where create_record.WhereClause
		want  []string
	}{
		{"no filter", create_record.WhereClause{}, []string{first, second, empty, missing, explicitNull}},
		{"exact text", create_record.WhereClause{GuardedEq: searchValue(text)}, []string{first}},
		{"empty string", create_record.WhereClause{GuardedEq: searchValue("")}, []string{empty}},
		{"zero", create_record.WhereClause{Counter32Eq: searchValue(int32(0))}, []string{empty}},
		{"membership", create_record.WhereClause{GuardedIn: searchValue([]string{text, ""})}, []string{first, empty}},
		{"empty membership", create_record.WhereClause{GuardedIn: searchValue([]string{})}, nil},
		{"nil slice membership", create_record.WhereClause{GuardedIn: &nilMembers}, nil},
		{"canonical ID", create_record.WhereClause{IdEq: searchValue(strings.ToUpper(first))}, []string{first}},

		{"canonical ID exists", create_record.WhereClause{IdExists: searchValue(true)}, []string{first, second, empty, missing, explicitNull}},
		{"canonical ID missing", create_record.WhereClause{IdExists: searchValue(false)}, nil},
		{"canonical ID membership", create_record.WhereClause{IdIn: searchValue([]string{strings.ToUpper(first), missing})}, []string{first, missing}},
		{"inequality includes absence", create_record.WhereClause{GuardedNe: searchValue(text)}, []string{second, empty, missing, explicitNull}},
		{"zero inequality", create_record.WhereClause{Counter32Ne: searchValue(int32(0))}, []string{first, second, missing, explicitNull}},
		{"negative membership", create_record.WhereClause{GuardedNin: searchValue([]string{text, ""})}, []string{second, missing, explicitNull}},
		{"empty negative membership", create_record.WhereClause{GuardedNin: searchValue([]string{})}, []string{first, second, empty, missing, explicitNull}},
		{"nil slice negative membership", create_record.WhereClause{GuardedNin: &nilMembers}, []string{first, second, empty, missing, explicitNull}},
		{"canonical ID negative membership", create_record.WhereClause{IdNin: searchValue([]string{strings.ToUpper(first), missing})}, []string{second, empty, explicitNull}},
		{"negative conjunction on one field", create_record.WhereClause{GuardedNe: searchValue(text), GuardedIn: searchValue([]string{text, ""})}, []string{empty}},

		{"inclusive zero and exclusive upper bound", create_record.WhereClause{Counter32Gte: searchValue(int32(0)), Counter32Lt: searchValue(int32(2))}, []string{empty}},
		{"exclusive zero and inclusive upper bound", create_record.WhereClause{Counter32Gt: searchValue(int32(0)), Counter32Lte: searchValue(int32(2))}, []string{first, second}},
		{"binary text order", create_record.WhereClause{GuardedGt: searchValue(""), GuardedLt: searchValue("o'")}, []string{first}},
		{"normalized timestamp range", create_record.WhereClause{OccurredAtGt: searchValue(start.Add(900 * time.Microsecond)), OccurredAtLte: searchValue(end.Add(900 * time.Microsecond))}, []string{second}},
		{"boolean range", create_record.WhereClause{EnabledGt: searchValue(false)}, []string{first}},
		{"enum range", create_record.WhereClause{StateGt: searchValue(enum_state.Draft)}, []string{first}},
		{"int64 range", create_record.WhereClause{Counter64Gte: searchValue(int64(1<<63 - 1))}, []string{first}},
		{"same field conjunction", create_record.WhereClause{GuardedEq: searchValue(text), GuardedIn: searchValue([]string{""})}, nil},
		{"conjunction", create_record.WhereClause{GuardedIn: searchValue([]string{text, ""}), Counter32Eq: searchValue(int32(0))}, []string{empty}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actor := &fixtureActor{role: enum_role.TenantUser, tenant: "tenant"}
			filter, args, err := preparePostgresSearchFilter(ctx, store, actor, tc.where, 1)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(filter, text) {
				t.Fatalf("literal leaked into SQL: %s", filter)
			}
			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::pg_catalog.bool AND "+filter+" ORDER BY id", append([]any{true}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v, err=%v", got, tc.want, err)
			}
		})
	}

	// A text range permitted by Search must not widen a typed mutation guard.
	textField := core.NewField[string](core.FieldSpec{Model: "CreateRecord", Name: "guarded"})
	if sql, args, err := record.CompilePredicate(textField.Gt(""), 0); sql != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("search ordering widened mutation predicates: %q, %v, %v", sql, args, err)
	}

	if sql, args, err := record.CompilePredicate(textField.In(), 0); sql != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("empty search membership widened mutation predicates: %q, %v, %v", sql, args, err)
	}

}

func TestGeneratedScalarSearchRejectsUnsupportedAndInvalidTerms(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "tenant"}
	for _, tc := range []struct {
		name  string
		where create_record.WhereClause
		err   error
	}{

		{"optional scalar presence remains gated", create_record.WhereClause{GuardedExists: searchValue(true)}, core.ErrUnsupported},
		{"unsupported alongside supported", create_record.WhereClause{LabelEq: searchValue("valid"), GuardedLike: searchValue("other")}, core.ErrUnsupported},
		{"unsupported alongside empty", create_record.WhereClause{GuardedIn: searchValue([]string{}), Created: &actor_trace.WhereClause{}}, core.ErrUnsupported},
		{"oversized membership", create_record.WhereClause{GuardedIn: searchValue(make([]string, core.MaxPredicateOperands+1))}, core.ErrInvalid},
		{"oversized negative membership", create_record.WhereClause{GuardedNin: searchValue(make([]string, core.MaxPredicateOperands+1))}, core.ErrInvalid},
		{"invalid canonical ID in negative membership", create_record.WhereClause{GuardedNin: searchValue([]string{}), IdNin: searchValue([]string{"bad"})}, core.ErrInvalid},
		{"invalid alongside empty", create_record.WhereClause{GuardedIn: searchValue([]string{}), IdEq: searchValue("bad")}, core.ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter, args, err := preparePostgresSearchFilter(ctx, store, actor, tc.where, 0)
			if filter != "" || args != nil || !errors.Is(err, tc.err) {
				t.Fatalf("invalid filter returned %q, %v, %v", filter, args, err)
			}
		})
	}
}

type searchScopeActor struct {
	fixtureActor
	grants []actor_role.Model
}

func (actor *searchScopeActor) GetActorRoles() []actor_role.Model { return actor.grants }

func (actor *searchScopeActor) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(actor.GetActorRoles())
}

func TestGeneratedScalarSearchReadScope(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	probe := &scalarReadProbe{}
	stores, _ := createFixtureStores(t, ctx, probe)
	store := stores[record.StoreName]
	table := store.Table(record.TableName)
	const alphaEast = "000000000000000000000001"
	const alphaWest = "000000000000000000000002"
	const betaEast = "000000000000000000000003"
	const betaWest = "000000000000000000000004"
	const unknown = "000000000000000000000005"
	const match = "O'Reilly $3"
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+`
        (id,label,"tenantId",guarded,"writeOnly")
        VALUES ($1,'alpha east','alpha',$5,'private'),
               ($2,'alpha west','alpha',$5,'private'),
               ($3,'beta east','beta',$5,'private'),
               ($4,'beta west','beta',$5,'private')`,
		alphaEast, alphaWest, betaEast, betaWest, match); err != nil {
		t.Fatal(err)
	}

	tenant := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	privileged := permissions.NewSuperActor()
	for _, tc := range []struct {
		name  string
		actor permissions.Actor
		where create_record.WhereClause
		want  []string
	}{
		{"empty caller scope", tenant, create_record.WhereClause{}, []string{alphaEast, alphaWest}},
		{"caller membership", tenant, create_record.WhereClause{IdIn: searchValue([]string{alphaEast, betaEast}), GuardedEq: searchValue(match)}, []string{alphaEast}},
		{"privileged filter", privileged, create_record.WhereClause{WriteOnlyEq: searchValue("private")}, []string{alphaEast, alphaWest, betaEast, betaWest}},
		{"out of scope", tenant, create_record.WhereClause{IdEq: searchValue(betaEast)}, nil},
		{"missing", tenant, create_record.WhereClause{IdEq: searchValue(unknown)}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter, params, err := preparePostgresSearchFilter(ctx, store, tc.actor, tc.where, 2)
			if err != nil || strings.Contains(filter, match) || strings.Contains(filter, "'alpha'") {
				t.Fatalf("unexpected filter %q, err=%v", filter, err)
			}
			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::boolean AND $2::boolean AND "+filter+" ORDER BY id", append([]any{true, true}, params...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v, err=%v", got, tc.want, err)
			}
		})
	}

	for _, tc := range []struct {
		name   string
		store  postgres_binding.Store
		actor  permissions.Actor
		where  create_record.WhereClause
		offset int
		want   error
	}{
		{"write only actor", store, &fixtureActor{role: enum_role.CreateOnly, tenant: "alpha"}, create_record.WhereClause{}, 0, core.ErrUnauthorized},
		{"hidden with readable", store, tenant, create_record.WhereClause{LabelEq: searchValue("alpha east"), WriteOnlyEq: searchValue("private")}, 0, core.ErrUnauthorized},
		{"hidden empty membership", store, tenant, create_record.WhereClause{WriteOnlyIn: searchValue([]string{})}, 0, core.ErrUnauthorized},
		{"hidden alongside empty membership", store, tenant, create_record.WhereClause{GuardedIn: searchValue([]string{}), WriteOnlyEq: searchValue("private")}, 0, core.ErrUnauthorized},
		{"wrong store", stores["audit"], tenant, create_record.WhereClause{}, 0, core.ErrInvalid},
		{"scope and caller exceed combined bound", store, tenant, create_record.WhereClause{LabelEq: searchValue("alpha east")}, 65534, core.ErrInvalid},
		{"invalid offset on empty filter", store, tenant, create_record.WhereClause{}, -1, core.ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := len(probe.Queries())
			filter, args, err := preparePostgresSearchFilter(ctx, tc.store, tc.actor, tc.where, tc.offset)
			if filter != "" || args != nil || !errors.Is(err, tc.want) || len(probe.Queries()) != before {
				t.Fatalf("rejected filter returned %q, %v, %v, want %v without querying", filter, args, err, tc.want)
			}
		})
	}
}

func TestGeneratedSearchScopePreservesCompoundGrants(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	table := store.Table(scoped.TableName)
	const alphaEast = "000000000000000000000001"
	const alphaWest = "000000000000000000000002"
	const betaEast = "000000000000000000000003"
	const betaWest = "000000000000000000000004"
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+`
        (id,"tenantId","regionId",value)
        VALUES ($1,'alpha','east',1), ($2,'alpha','west',1),
               ($3,'beta','east',1), ($4,'beta','west',1)`,
		alphaEast, alphaWest, betaEast, betaWest); err != nil {
		t.Fatal(err)
	}
	actor := &searchScopeActor{grants: []actor_role.Model{
		{Role: enum_role.ScopedReader, TenantId: "alpha", RegionId: "east"},
		{Role: enum_role.ScopedReader, TenantId: "beta", RegionId: "west"},
		{Role: enum_role.ScopedReader, TenantId: "beta"},
	}}
	caller := core.NewField[int32](core.FieldSpec{Model: "ScopedPatch", Name: "value"}).Eq(1)
	filter, params, err := scoped.AuthorizeSearchFilter(ctx, store, actor, &caller, 0)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE "+filter+" ORDER BY id", params...)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || !slices.Equal(got, []string{alphaEast, betaWest}) {
		t.Fatalf("compound grants matched %v, err=%v", got, err)
	}

	hidden := core.NewField[string](core.FieldSpec{Model: "ScopedPatch", Name: "regionId"}).Eq("east")
	filter, params, err = scoped.AuthorizeSearchFilter(ctx, store, actor, &hidden, 0)
	if filter != "" || params != nil || !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("caller used hidden claim column: %q, %v, %v", filter, params, err)
	}
}
