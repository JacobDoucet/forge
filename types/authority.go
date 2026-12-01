package types

import (
	"errors"
	"fmt"
	"strings"
)

// ObjectAuthority is the explicit, per-object opt-in for atomic, conditional
// updates of protected authority fields (actor roles, ABAC tenant references,
// capability lists and similar). Without this block those fields stay
// read-only in the typed mutation API, exactly as before.
//
//	authority:
//	  write:
//	    - rbac: Admin     # privileged roles allowed to mutate authority
//	  revision: authorityRevision
//	  fields: [actorRoles, tenantId, accountId, allowedScopes]
type ObjectAuthority struct {
	// Fields lists top-level persisted fields that may be changed through the
	// authority mutation. Existing field-level permissions still apply.
	Fields []string `yaml:"fields"`
	// Revision names an integer field used as the compare-and-set token. Every
	// authority mutation requires the expected revision and advances it
	// atomically with the authority fields.
	Revision string `yaml:"revision"`
	// Write lists the privileged roles allowed to perform authority mutations.
	// Entries must be plain RBAC roles; ABAC-scoped alternatives are rejected
	// because an atomic mutation cannot prove the post-update scope.
	Write []ObjectPermissionsDef `yaml:"write"`
}

func (o *Object) HasAuthority() bool {
	return o.Authority != nil
}

// IsAuthorityField reports whether name is an opted-in authority field. The
// revision token is reported separately by IsAuthorityRevision.
func (o *Object) IsAuthorityField(name string) bool {
	if o.Authority == nil {
		return false
	}
	for _, f := range o.Authority.Fields {
		if f == name {
			return true
		}
	}
	return false
}

func (o *Object) IsAuthorityRevision(name string) bool {
	return o.Authority != nil && o.Authority.Revision == name
}

// AuthorityWriteRoles returns the configured privileged roles in declaration
// order.
func (o *Object) AuthorityWriteRoles() []string {
	if o.Authority == nil {
		return nil
	}
	var roles []string
	for _, w := range o.Authority.Write {
		roles = append(roles, w.Rbac)
	}
	return roles
}

func (o *Object) validateAuthority(registry Registry) error {
	a := o.Authority
	if a == nil {
		return nil
	}
	var err error
	fail := func(format string, args ...any) {
		err = errors.Join(err, fmt.Errorf("object %s authority: "+format, append([]any{o.Name}, args...)...))
	}

	if !o.HasCollection() {
		fail("requires a db collection")
	}
	if len(a.Fields) == 0 {
		fail("fields must list at least one field")
	}
	if len(a.Write) == 0 {
		fail("write must list at least one privileged role")
	}
	if a.Revision == "" {
		fail("revision is required so every authority update is compare-and-set")
	}

	for _, w := range a.Write {
		if w.Rbac == "" || len(w.Abac) > 0 {
			fail("write entries must be plain rbac roles without abac (got rbac=%q abac=%v)", w.Rbac, w.Abac)
		}
	}
	if len(a.Write) > 0 {
		if permErr := registry.ValidateObjectPermission(o.Name+"Authority", ObjectPermissions{Write: a.Write}); permErr != nil {
			fail("write: %v", permErr)
		}
	}

	seen := map[string]bool{}
	for _, name := range a.Fields {
		if seen[name] {
			fail("field %s is listed more than once", name)
			continue
		}
		seen[name] = true
		if name == a.Revision {
			fail("revision field %s must not also be listed in fields", name)
			continue
		}
		f, ok := o.GetField(name)
		if !ok {
			fail("field %s does not exist", name)
			continue
		}
		if reason := authorityFieldRejection(o, f); reason != "" {
			fail("field %s %s", name, reason)
		}
	}

	if a.Revision != "" {
		f, ok := o.GetField(a.Revision)
		switch {
		case !ok:
			fail("revision field %s does not exist", a.Revision)
		case f.Type != string(FieldTypeInt) && f.Type != string(FieldTypeInt32) && f.Type != string(FieldTypeInt64):
			fail("revision field %s must be int, int32 or int64 (got %s)", a.Revision, f.Type)
		case f.Immutable:
			fail("revision field %s must not be immutable", a.Revision)
		case len(f.Permissions.Read) > 0 || len(f.Permissions.Write) > 0:
			fail("revision field %s must not declare field permissions; it is advanced only by authority updates", a.Revision)
		default:
			if reason := authorityFieldRejection(o, f); reason != "" {
				fail("revision field %s %s", a.Revision, reason)
			}
		}
	}
	return err
}

// authorityFieldRejection explains why a field can never be an authority
// field. Identity, audit and immutable fields stay protected even with opt-in.
func authorityFieldRejection(o *Object, f Field) string {
	switch {
	case strings.Contains(f.Name, "."):
		return "must be a top-level field"
	case f.Name == "id":
		return "is the document identity and cannot be an authority field"
	case f.Immutable:
		return "is immutable and cannot be an authority field"
	case o.HasCollection() && (f.Name == "created" || f.Name == "updated" || strings.HasPrefix(f.Name, "updatedBy")):
		return "is an audit field and cannot be an authority field"
	}
	if _, isKeyVal := f.ParseKeyVal(); isKeyVal {
		return "is a key/value map, which the typed mutation API does not support"
	}
	if elem, isList := f.ParseList(); isList {
		inner := Field{Name: f.Name, Type: elem}
		if _, nestedList := inner.ParseList(); nestedList {
			return "is a nested list, which the typed mutation API does not support"
		}
		if _, nestedMap := inner.ParseKeyVal(); nestedMap {
			return "is a list of maps, which the typed mutation API does not support"
		}
	}
	return ""
}
