package types

import (
	"strings"
	"testing"
)

func authorityTestRegistry(t *testing.T, obj Object) error {
	t.Helper()
	registry := NewRegistry("example.com/models/", "com.example")
	actorRole := Object{Name: "ActorRole", Fields: []Field{{Name: "role", Type: "Role"}}}
	if err := registry.RegisterPermissions(&actorRole, PermissionsDef{
		Abac: []PermissionsAbacDef{{Name: "TenantId", FieldType: "string"}},
		Rbac: []PermissionsRbacDef{{Name: "Admin"}, {Name: "User"}, {Name: "TenantMember", Abac: []string{"TenantId"}}},
	}); err != nil {
		t.Fatalf("register permissions: %v", err)
	}
	if err := registry.RegisterObject(actorRole); err != nil {
		t.Fatalf("register actor role: %v", err)
	}
	if err := registry.RegisterIfActor(obj); err != nil {
		t.Fatalf("register actor: %v", err)
	}
	if err := registry.RegisterObject(obj); err != nil {
		t.Fatalf("register object: %v", err)
	}
	return registry.Validate()
}

func authorityTestObject(mutate func(*Object)) Object {
	obj := Object{
		Name: "Agent",
		Fields: []Field{
			{Name: "email", Type: "string", Required: true},
			{Name: "tenantId", Type: "string"},
			{Name: "allowedScopes", Type: "List<string>"},
			{Name: "authorityRevision", Type: "int64"},
			{Name: "fixed", Type: "string", Immutable: true},
		},
		Collection: []Collection{{Type: "mongo", Name: "agents"}},
		Abac:       []AbacImpl{{Name: "TenantId", Field: "tenantId"}},
		Actor:      Actor{Id: "id", Username: "{email}"},
		Authority: &ObjectAuthority{
			Write:    []ObjectPermissionsDef{{Rbac: "Admin"}},
			Revision: "authorityRevision",
			Fields:   []string{"actorRoles", "tenantId", "allowedScopes"},
		},
	}
	if mutate != nil {
		mutate(&obj)
	}
	return obj
}

func TestObjectAuthorityValidation(t *testing.T) {
	if err := authorityTestRegistry(t, authorityTestObject(nil)); err != nil {
		t.Fatalf("valid authority block rejected: %v", err)
	}

	// Models that do not opt in are unaffected.
	if err := authorityTestRegistry(t, authorityTestObject(func(o *Object) { o.Authority = nil })); err != nil {
		t.Fatalf("model without authority rejected: %v", err)
	}

	cases := map[string]struct {
		mutate func(*Object)
		want   string
	}{
		"no collection": {func(o *Object) { o.Collection = nil }, "requires a db collection"},
		"no fields":     {func(o *Object) { o.Authority.Fields = nil }, "fields must list at least one field"},
		"no write":      {func(o *Object) { o.Authority.Write = nil }, "write must list at least one privileged role"},
		"no revision":   {func(o *Object) { o.Authority.Revision = "" }, "revision is required"},
		"abac scoped write": {func(o *Object) {
			o.Authority.Write = []ObjectPermissionsDef{{Rbac: "TenantMember", Abac: []string{"TenantId"}}}
		}, "plain rbac roles"},
		"abac only write": {func(o *Object) {
			o.Authority.Write = []ObjectPermissionsDef{{Abac: []string{"TenantId"}}}
		}, "plain rbac roles"},
		"unknown role": {func(o *Object) {
			o.Authority.Write = []ObjectPermissionsDef{{Rbac: "Nobody"}}
		}, "not defined"},
		"unknown field":     {func(o *Object) { o.Authority.Fields = []string{"missing"} }, "field missing does not exist"},
		"duplicate field":   {func(o *Object) { o.Authority.Fields = []string{"tenantId", "tenantId"} }, "listed more than once"},
		"identity field":    {func(o *Object) { o.Authority.Fields = []string{"id"} }, "document identity"},
		"immutable field":   {func(o *Object) { o.Authority.Fields = []string{"fixed"} }, "immutable"},
		"audit field":       {func(o *Object) { o.Authority.Fields = []string{"updated"} }, "audit field"},
		"actor audit field": {func(o *Object) { o.Authority.Fields = []string{"updatedByAgent"} }, "audit field"},
		"revision in fields": {func(o *Object) {
			o.Authority.Fields = []string{"authorityRevision"}
		}, "must not also be listed"},
		"missing revision field": {func(o *Object) { o.Authority.Revision = "nope" }, "revision field nope does not exist"},
		"non integer revision":   {func(o *Object) { o.Authority.Revision = "email" }, "must be int, int32 or int64"},
		"immutable revision": {func(o *Object) {
			o.Authority.Revision = "fixed"
		}, "must be int"},
		"revision with permissions": {func(o *Object) {
			for i := range o.Fields {
				if o.Fields[i].Name == "authorityRevision" {
					o.Fields[i].Permissions.Write = []ObjectPermissionsDef{{Rbac: "Admin"}}
				}
			}
		}, "must not declare field permissions"},
		"map field": {func(o *Object) {
			o.Fields = append(o.Fields, Field{Name: "labels", Type: "KeyVal<string>"})
			o.Authority.Fields = []string{"labels"}
		}, "key/value map"},
		"nested list": {func(o *Object) {
			o.Fields = append(o.Fields, Field{Name: "matrix", Type: "List<List<string>>"})
			o.Authority.Fields = []string{"matrix"}
		}, "nested list"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := authorityTestRegistry(t, authorityTestObject(tc.mutate))
			if err == nil {
				t.Fatalf("expected an error containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err, tc.want)
			}
		})
	}
}

func TestObjectAuthorityAccessors(t *testing.T) {
	var none Object
	if none.HasAuthority() || none.IsAuthorityField("tenantId") || none.IsAuthorityRevision("rev") || none.AuthorityWriteRoles() != nil {
		t.Fatal("object without authority must report nothing opted in")
	}
	o := authorityTestObject(nil)
	if !o.HasAuthority() || !o.IsAuthorityField("tenantId") || o.IsAuthorityField("email") {
		t.Fatal("authority field membership is wrong")
	}
	if !o.IsAuthorityRevision("authorityRevision") || o.IsAuthorityRevision("tenantId") {
		t.Fatal("authority revision detection is wrong")
	}
	if roles := o.AuthorityWriteRoles(); len(roles) != 1 || roles[0] != "Admin" {
		t.Fatalf("unexpected write roles %v", roles)
	}
}
