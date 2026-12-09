package nested_unique_record_api_test

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/nested_unique_detail"
	"example.com/forge-bootstrap-fixture/generated/nested_unique_record"
	"example.com/forge-bootstrap-fixture/generated/nested_unique_record_api"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
)

type lookupTenantActor struct {
	postgres_search_fixture.Worker
	super bool
}

func (actor *lookupTenantActor) GetActorRoles() []actor_role.Model {
	roles := []actor_role.Model{{Role: enum_role.TenantUser, TenantId: "alpha"}}
	if actor.super {
		roles = append(roles, actor_role.Model{Role: enum_role.Super})
	}
	return roles
}

func (actor *lookupTenantActor) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(actor.GetActorRoles())
}

func TestGeneratedPostgresNestedUniqueLookup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	bindings := postgres_search_fixture.Bindings(t, ctx, "nested_unique_lookup", trace)
	client, err := nested_unique_record_api.NewPostgresNestedLookupClient(ctx, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := postgres_schema.CreateStoreSchemas(ctx, bindings); err != nil {
		t.Fatal(err)
	}
	binding := bindings["work"]
	mismatched := maps.Clone(bindings)
	mismatch := binding
	mismatch.Schema += "_missing"
	mismatched["work"] = mismatch
	if _, err := nested_unique_record_api.NewPostgresNestedLookupClient(ctx, mismatched); err == nil {
		t.Fatal("nested lookup accepted a mismatched schema binding")
	}

	const visibleID = "000000000000000000000001"
	const code = `literal.$key'/"`
	const rank = int64(9007199254740993)
	jsonDetails, err := json.Marshal(map[string]any{
		"code": code, "rank": rank, "note": "visible", "privateCode": "protected",
	})
	if err != nil {
		t.Fatal(err)
	}
	table := pgx.Identifier{binding.Schema, "nested_unique_records"}.Sanitize()
	_, err = binding.Pool.Exec(ctx, "INSERT INTO "+table+` (id,"tenantId",details) VALUES
		($1,'alpha',$2::jsonb), ('000000000000000000000002','beta',$3::jsonb)`,
		visibleID, jsonDetails, `{"code":"foreign","rank":9007199254740992,"privateCode":"foreign private"}`)
	if err != nil {
		t.Fatal(err)
	}

	actor := &lookupTenantActor{}
	projection := nested_unique_record.NewProjection(false)
	projection.Id, projection.Details = true, true
	projection.DetailsFields.Note, projection.DetailsFields.PrivateCode = true, true
	want := nested_unique_detail.Model{Note: "visible"}
	row, err := client.SelectByByCode(ctx, actor, nested_unique_record_api.SelectByByCodeQuery{DetailsCode: code}, projection)
	if err != nil || row.Id != visibleID || row.TenantId != "" || row.Details != want {
		t.Fatalf("lookup by text returned %+v and %v", row, err)
	}
	if strings.Contains(trace.Statement, code) || !slices.ContainsFunc(trace.Arguments, func(value any) bool {
		bound, ok := value.(string)
		return ok && bound == code
	}) {
		t.Fatal("lookup did not bind the literal key as a query parameter")
	}
	row, err = client.SelectByByRank(ctx, actor, nested_unique_record_api.SelectByByRankQuery{DetailsRank: rank}, projection)
	if err != nil || row.Id != visibleID || row.Details != want {
		t.Fatalf("lookup by exact int64 returned %+v and %v", row, err)
	}

	for _, missing := range []string{"absent", "foreign"} {
		if _, err := client.SelectByByCode(ctx, actor, nested_unique_record_api.SelectByByCodeQuery{DetailsCode: missing}, projection); coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
			t.Fatalf("lookup for %q returned %v", missing, err)
		}
	}
	if _, err := client.SelectByByCode(ctx, actor, nested_unique_record_api.SelectByByCodeQuery{DetailsCode: "bad\x00key"}, projection); coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
		t.Fatalf("lookup for a malformed key returned %v", err)
	}
	private := nested_unique_record_api.SelectByByPrivateCodeQuery{DetailsPrivateCode: "protected"}
	if _, err := client.SelectByByPrivateCode(ctx, actor, private, projection); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("lookup for a protected key returned %v", err)
	}
	row, err = client.SelectByByPrivateCode(ctx, &lookupTenantActor{super: true}, private, projection)
	if err != nil || row.Id != visibleID || row.Details.PrivateCode != "protected" || row.Details.Code != "" {
		t.Fatalf("authorized protected-key lookup returned %+v and %v", row, err)
	}
}
