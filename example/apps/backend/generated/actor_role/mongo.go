package actor_role

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_role"
	"go.mongodb.org/mongo-driver/bson"
)

type MongoRecord struct {
	Role     *enum_role.Value `bson:"role,omitempty"`
	TenantId *string          `bson:"tenantId,omitempty"`
}

func (r *MongoRecord) ToModel() (Model, error) {
	m := Model{}
	if r.Role != nil {
		elemrole0 := r.Role
		m.Role = *elemrole0
	}
	if r.TenantId != nil {
		elemtenantId0 := r.TenantId
		m.TenantId = *elemtenantId0
	}
	return m, nil
}

type MongoWhereClause struct {
	// role (Role) search options
	RoleEq     *enum_role.Value
	RoleNe     *enum_role.Value
	RoleGt     *enum_role.Value
	RoleGte    *enum_role.Value
	RoleLt     *enum_role.Value
	RoleLte    *enum_role.Value
	RoleIn     *[]enum_role.Value
	RoleNin    *[]enum_role.Value
	RoleExists *bool
	// tenantId (string) search options
	TenantIdEq     *string
	TenantIdNe     *string
	TenantIdGt     *string
	TenantIdGte    *string
	TenantIdLt     *string
	TenantIdLte    *string
	TenantIdIn     *[]string
	TenantIdNin    *[]string
	TenantIdExists *bool
	TenantIdLike   *string
	TenantIdNlike  *string
}

type MongoLookup interface {
	GetQueryParts() (bson.A, error)
	GetLookupQuery() (bson.M, error)
}

func (o MongoWhereClause) GetLookupQuery() (bson.M, error) {
	query := bson.M{}
	and, err := o.GetQueryParts()
	if err != nil {
		return nil, err
	}
	if len(and) > 0 {
		query["$and"] = and
	}
	return query, nil
}

func (o MongoWhereClause) GetQueryParts() (bson.A, error) {
	and := bson.A{}
	if o.RoleEq != nil {
		query := bson.M{}
		query["role"] = o.RoleEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleNe != nil {
		query := bson.M{}
		query["role"] = bson.M{"$ne": o.RoleNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleGt != nil {
		query := bson.M{}
		query["role"] = bson.M{"$gt": o.RoleGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleGte != nil {
		query := bson.M{}
		query["role"] = bson.M{"$gte": o.RoleGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleLt != nil {
		query := bson.M{}
		query["role"] = bson.M{"$lt": o.RoleLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleLte != nil {
		query := bson.M{}
		query["role"] = bson.M{"$lte": o.RoleLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleIn != nil {
		query := bson.M{}
		query["role"] = bson.M{"$in": o.RoleIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleNin != nil {
		query := bson.M{}
		query["role"] = bson.M{"$nin": o.RoleNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleExists != nil {
		query := bson.M{}
		query["role"] = bson.M{"$exists": *o.RoleExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdEq != nil {
		query := bson.M{}
		query["tenantId"] = o.TenantIdEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdNe != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$ne": o.TenantIdNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdGt != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$gt": o.TenantIdGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdGte != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$gte": o.TenantIdGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdLt != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$lt": o.TenantIdLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdLte != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$lte": o.TenantIdLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdIn != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$in": o.TenantIdIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdNin != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$nin": o.TenantIdNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdExists != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$exists": *o.TenantIdExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdLike != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$regex": o.TenantIdLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdNlike != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$not": bson.M{"$regex": o.TenantIdNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	return and, nil
}

// prefixNestedQuery preserves independent predicates on the same leaf and
// recursively prefixes logical clauses, never the operators themselves.
func prefixNestedQuery(prefix string, query bson.M) bson.M {
	result := bson.M{}
	for key, value := range query {
		switch key {
		case "$and", "$or", "$nor":
			if clauses, ok := value.(bson.A); ok {
				next := bson.A{}
				for _, clause := range clauses {
					if item, ok := clause.(bson.M); ok {
						next = append(next, prefixNestedQuery(prefix, item))
					}
				}
				result[key] = next
			}
		default:
			result[prefix+key] = value
		}
	}
	return result
}

type MongoSortParams struct {
}
