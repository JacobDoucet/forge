package model_template_go

import (
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/types"
)

func authorityGenRegistry(t *testing.T, authority *types.ObjectAuthority) (types.Registry, types.Object) {
	t.Helper()
	registry := types.NewRegistry("example.com/gen/", "com.example")
	actorRole := types.Object{Name: "ActorRole", Fields: []types.Field{{Name: "role", Type: "Role"}}}
	if err := registry.RegisterPermissions(&actorRole, types.PermissionsDef{
		Abac: []types.PermissionsAbacDef{{Name: "TenantId", FieldType: "string"}},
		Rbac: []types.PermissionsRbacDef{{Name: "Admin"}, {Name: "TenantMember", Abac: []string{"TenantId"}}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterObject(actorRole); err != nil {
		t.Fatal(err)
	}
	agent := types.Object{
		Name: "Agent",
		Fields: []types.Field{
			{Name: "email", Type: "string", Required: true},
			{Name: "tenantId", Type: "string"},
			{Name: "allowedScopes", Type: "List<string>"},
			{Name: "authorityRevision", Type: "int64"},
		},
		Collection: []types.Collection{{Type: "mongo", Name: "agents"}},
		Abac:       []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
		Actor:      types.Actor{Id: "id", Username: "{email}"},
		Authority:  authority,
	}
	if err := registry.RegisterIfActor(agent); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterObject(agent); err != nil {
		t.Fatal(err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	registered, ok := registry.Get("Agent")
	if !ok {
		t.Fatal("agent not registered")
	}
	return registry, registered
}

func generateMutation(t *testing.T, authority *types.ObjectAuthority) (fields, permissions, client string) {
	t.Helper()
	registry, agent := authorityGenRegistry(t, authority)
	f, err := genMutationFields(agent, registry)
	if err != nil {
		t.Fatal(err)
	}
	p, err := genMutationPermissions(agent, registry)
	if err != nil {
		t.Fatal(err)
	}
	c, err := genMutationClient(agent, registry)
	if err != nil {
		t.Fatal(err)
	}
	return string(f), string(p), string(c)
}

func TestMutationGenerationWithoutAuthorityIsUnchanged(t *testing.T) {
	fields, permissions, client := generateMutation(t, nil)
	for name, out := range map[string]string{"fields": fields, "permissions": permissions, "client": client} {
		for _, forbidden := range []string{"AuthorityField_", "AuthoritySetProjected_", "AuthorityPolicy", "AuthorityMutation", "MutateAuthority", "AfterAuthority"} {
			if strings.Contains(out, forbidden) {
				t.Errorf("%s output of a model without an authority block contains %q", name, forbidden)
			}
		}
	}
	if !strings.Contains(fields, "Field_TenantId()") || !strings.Contains(fields, "Field_AllowedScopes()") {
		t.Error("ordinary mutation descriptors missing")
	}
}

func TestMutationGenerationWithAuthority(t *testing.T) {
	fields, permissions, client := generateMutation(t, &types.ObjectAuthority{
		Write:    []types.ObjectPermissionsDef{{Rbac: "Admin"}},
		Revision: "authorityRevision",
		Fields:   []string{"actorRoles", "tenantId", "allowedScopes"},
	})
	for _, want := range []string{"AuthorityField_TenantId()", "AuthorityField_AllowedScopes()", "AuthorityField_ActorRoles()"} {
		if !strings.Contains(fields, want) {
			t.Errorf("fields missing %q", want)
		}
	}
	// Authority fields keep read descriptors for conditions, and the revision is
	// exposed only as a read descriptor.
	if !strings.Contains(fields, "Field_AuthorityRevision()") || strings.Contains(fields, "AuthorityField_AuthorityRevision") {
		t.Error("revision must be readable but never writable")
	}
	if !strings.Contains(permissions, "AuthorityPolicy") || !strings.Contains(permissions, `"Admin"`) {
		t.Error("policy missing authority roles")
	}
	for _, want := range []string{"AuthorityMutationRequest", "AsAuthorityMutationClient", "MutateAuthority", "AfterAuthority"} {
		if !strings.Contains(client, want) {
			t.Errorf("client missing %q", want)
		}
	}
}
