package mongocompiler

import (
	"fmt"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/core"
	"go.mongodb.org/mongo-driver/bson"
)

type RoleGrant struct {
	Role       string
	Attributes map[string]string
}
type Identity struct {
	ID    string
	Type  string
	Name  string
	Roles []RoleGrant
}
type AttributeRule struct {
	Attribute string
	Field     string
}
type PermissionRule struct {
	Role        string
	Attributes  []AttributeRule
	Unsupported bool
}
type FieldPolicy struct {
	// Each group is an independent required permission check. Within a
	// group any explicitly allowed unscoped role is sufficient.
	Read, Write [][]string
	Protected   bool
}
type Policy struct {
	Model       string
	Read, Write []PermissionRule
	// An empty permission list is open only on non-ABAC objects.
	HasABAC bool
	Fields  map[string]FieldPolicy
	// Authority is nil unless the model explicitly opted in to authority
	// mutations. Without it every authority request is denied.
	Authority *AuthorityPolicy
}

// AuthorityPolicy is the generated opt-in for authority mutations.
type AuthorityPolicy struct {
	// Roles may perform authority mutations. Super is always implicitly allowed.
	Roles []string
	// ActorType and ActorField identify the model's own actor records, so an
	// actor can never change its own authority. Empty for non-actor models.
	ActorType, ActorField string
}

func denied() error { return fmt.Errorf("%w: mutation access denied", mutation.ErrUnauthorized) }

func (i Identity) hasRole(role string) bool {
	for _, grant := range i.Roles {
		if grant.Role == role {
			return true
		}
	}
	return false
}
func (i Identity) allows(groups [][]string) bool {
	if i.hasRole("Super") {
		return true
	}
	for _, group := range groups {
		allowed := false
		for _, role := range group {
			if i.hasRole(role) {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}
	return true
}

// Authorize requires independent root read and write grants and all field
// dependencies. It never uses a pre-read, nor unions attributes across roles.
func Authorize(schema mutation.Schema, policy Policy, identity Identity, r mutation.Request) (bson.D, error) {
	if identity.Type == "" || (identity.ID == "" && !(identity.Type == "Super" && identity.hasRole("Super"))) {
		return nil, denied()
	}
	authority := r.Authority != nil
	if authority {
		if err := authorizeAuthority(policy, identity, r); err != nil {
			return nil, err
		}
	}
	if err := schema.CheckAccess(r, func(f mutation.FieldSpec, mode mutation.AccessMode) error {
		p, ok := policy.Fields[f.Name]
		if !ok || f.Model != policy.Model {
			return denied()
		}
		if mode == mutation.Write {
			// Authority fields are protected for ordinary requests only. Their
			// field-level write permissions still apply in authority mode.
			if (p.Protected && !(authority && f.Authority)) || !identity.allows(p.Write) {
				return denied()
			}
		} else if !identity.allows(p.Read) {
			return denied()
		}
		return nil
	}); err != nil {
		return nil, err
	}
	read, err := permissionExpression(schema, policy, identity, policy.Read)
	if err != nil {
		return nil, err
	}
	if !authority {
		write, err := permissionExpression(schema, policy, identity, policy.Write)
		if err != nil {
			return nil, err
		}
		return bson.D{{Key: "$expr", Value: and(read, write)}}, nil
	}
	terms := []any{read}
	if self, err := notSelfExpression(schema, policy, identity); err != nil {
		return nil, err
	} else if self != nil {
		terms = append(terms, self)
	}
	return bson.D{{Key: "$expr", Value: and(terms...)}}, nil
}

// authorizeAuthority gates privileged authority mutations. Unlike ordinary
// writes, the object-level write grant must come from an unscoped rule held
// through an authority role: an atomic update cannot prove that attribute
// scope still holds after the authority fields (which may include the scope
// attributes themselves) are rewritten.
func authorizeAuthority(policy Policy, identity Identity, r mutation.Request) error {
	a := policy.Authority
	if a == nil || len(a.Roles) == 0 {
		return denied()
	}
	if identity.hasRole("Super") {
		return nil
	}
	// Defense in depth for the common case; the atomic filter below remains
	// authoritative for actor identifiers stored under other field names.
	if a.ActorType != "" && a.ActorField == "id" && identity.Type == a.ActorType && identity.ID == r.ID {
		return denied()
	}
	allowedRole := map[string]bool{}
	for _, role := range a.Roles {
		allowedRole[role] = true
	}
	for _, grant := range identity.Roles {
		if !allowedRole[grant.Role] {
			continue
		}
		if len(policy.Write) == 0 {
			if policy.HasABAC {
				continue
			}
			return nil
		}
		for _, rule := range policy.Write {
			if rule.Role == grant.Role && !rule.Unsupported && len(rule.Attributes) == 0 {
				return nil
			}
		}
	}
	return denied()
}

// notSelfExpression excludes the authenticated actor's own record. Super
// identities are exempt because they are not records of the target model.
func notSelfExpression(schema mutation.Schema, policy Policy, identity Identity) (any, error) {
	a := policy.Authority
	if a == nil || a.ActorType == "" || identity.Type != a.ActorType || identity.hasRole("Super") {
		return nil, nil
	}
	f, err := schema.Resolve(policy.Model, a.ActorField)
	if err != nil || f.Array || f.Object || f.Encode == nil {
		return nil, denied()
	}
	encoded, err := f.Encode(identity.ID)
	if err != nil {
		return nil, denied()
	}
	return binary("$ne", "$"+f.Path, literal(encoded)), nil
}

func permissionExpression(schema mutation.Schema, policy Policy, i Identity, rules []PermissionRule) (any, error) {
	if len(rules) == 0 {
		if policy.HasABAC {
			return nil, denied()
		}
		return literal(true), nil
	}
	var alternatives []any
	for _, rule := range rules {
		if rule.Unsupported {
			continue
		}
		if rule.Role == "" {
			// An actor-only grant can use the authenticated actor ID,
			// never a role attribute without a specific role binding.
			if len(rule.Attributes) == 0 {
				continue
			}
			if grant, ok := grantExpression(schema, policy.Model, i, RoleGrant{}, rule); ok {
				alternatives = append(alternatives, grant)
			}
			continue
		}
		for _, role := range i.Roles {
			if role.Role != rule.Role {
				continue
			}
			if len(rule.Attributes) == 0 {
				return literal(true), nil
			}
			if grant, ok := grantExpression(schema, policy.Model, i, role, rule); ok {
				alternatives = append(alternatives, grant)
			}
		}
	}
	if len(alternatives) == 0 {
		return nil, denied()
	}
	return or(alternatives...), nil
}

func grantExpression(schema mutation.Schema, model string, i Identity, role RoleGrant, rule PermissionRule) (any, bool) {
	var terms []any
	for _, attribute := range rule.Attributes {
		value := role.Attributes[attribute.Attribute]
		if attribute.Attribute == "ActorId" {
			value = i.ID
		}
		if value == "" {
			return nil, false
		}
		f, err := schema.Resolve(model, attribute.Field)
		if err != nil || f.Array || f.Object || f.Encode == nil || (f.BSONType != "string" && f.BSONType != "objectId") {
			return nil, false
		}
		encoded, err := f.Encode(value)
		if err != nil {
			return nil, false
		}
		// Unlike Mongo query equality, aggregation equality cannot match
		// an array containing the allowed scalar ownership value.
		path := "$" + f.Path
		terms = append(terms, cond(compatible(path, f.BSONType), binary("$eq", path, literal(encoded)), literal(false)))
	}
	return and(terms...), true
}
