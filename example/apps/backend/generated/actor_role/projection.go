package actor_role

import (
	"go.mongodb.org/mongo-driver/bson"
)

type Projection struct {
	Role     bool `json:"role"`
	TenantId bool `json:"tenantId"`
}

func NewProjection(defaultVal bool) Projection {
	return Projection{
		Role:     defaultVal,
		TenantId: defaultVal,
	}
}

func (p Projection) ToBson() bson.M {
	projection := bson.M{}
	if p.Role {
		projection["role"] = 1
	}
	if p.TenantId {
		projection["tenantId"] = 1
	}
	return projection
}
