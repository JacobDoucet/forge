package user

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_trace"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/capability_ceiling"
	"go.mongodb.org/mongo-driver/bson"
)

type Projection struct {
	Id                  bool `json:"id"`
	AccountId           bool
	ActorRoles          bool                          `json:"actorRoles"`
	ActorRolesFields    actor_role.Projection         `json:"actorRolesFields,omitempty"`
	AllowedScopes       bool                          `json:"allowedScopes"`
	AuthorityRevision   bool                          `json:"authorityRevision"`
	Ceiling             bool                          `json:"ceiling"`
	CeilingFields       capability_ceiling.Projection `json:"ceilingFields,omitempty"`
	Created             bool                          `json:"created"`
	CreatedFields       actor_trace.Projection        `json:"createdFields,omitempty"`
	Email               bool                          `json:"email"`
	FirstName           bool                          `json:"firstName"`
	GroupId             bool
	Language            bool                   `json:"language"`
	LastName            bool                   `json:"lastName"`
	Role                bool                   `json:"role"`
	TenantId            bool                   `json:"tenantId"`
	Updated             bool                   `json:"updated"`
	UpdatedFields       actor_trace.Projection `json:"updatedFields,omitempty"`
	UpdatedByUser       bool                   `json:"updatedByUser"`
	UpdatedByUserFields actor_trace.Projection `json:"updatedByUserFields,omitempty"`
}

func NewProjection(defaultVal bool) Projection {
	return Projection{
		Id:                  defaultVal,
		AccountId:           defaultVal,
		ActorRoles:          defaultVal,
		ActorRolesFields:    actor_role.NewProjection(defaultVal),
		AllowedScopes:       defaultVal,
		AuthorityRevision:   defaultVal,
		Ceiling:             defaultVal,
		CeilingFields:       capability_ceiling.NewProjection(defaultVal),
		Created:             defaultVal,
		CreatedFields:       actor_trace.NewProjection(defaultVal),
		Email:               defaultVal,
		FirstName:           defaultVal,
		GroupId:             defaultVal,
		Language:            defaultVal,
		LastName:            defaultVal,
		Role:                defaultVal,
		TenantId:            defaultVal,
		Updated:             defaultVal,
		UpdatedFields:       actor_trace.NewProjection(defaultVal),
		UpdatedByUser:       defaultVal,
		UpdatedByUserFields: actor_trace.NewProjection(defaultVal),
	}
}

func (p Projection) ToBson() bson.M {
	projection := bson.M{}
	projection["_id"] = 1
	if p.AccountId {
		projection["accountId"] = 1
	}
	if p.ActorRoles {
		if p.ActorRolesFields.Role {
			projection["actorRoles.role"] = 1
		}
		if p.ActorRolesFields.TenantId {
			projection["actorRoles.tenantId"] = 1
		}
	}
	if p.AllowedScopes {
		projection["allowedScopes"] = 1
	}
	if p.AuthorityRevision {
		projection["authorityRevision"] = 1
	}
	if p.Ceiling {
		if p.CeilingFields.Label {
			projection["ceiling.label"] = 1
		}
		if p.CeilingFields.MaxLevel {
			projection["ceiling.maxLevel"] = 1
		}
		if p.CeilingFields.Regions {
			projection["ceiling.regions"] = 1
		}
	}
	if p.Created {
		if p.CreatedFields.ActorId {
			projection["created.actorId"] = 1
		}
		if p.CreatedFields.ActorName {
			projection["created.actorName"] = 1
		}
		if p.CreatedFields.ActorType {
			projection["created.actorType"] = 1
		}
		if p.CreatedFields.At {
			projection["created.at"] = 1
		}
	}
	if p.Email {
		projection["email"] = 1
	}
	if p.FirstName {
		projection["firstName"] = 1
	}
	if p.GroupId {
		projection["groupId"] = 1
	}
	if p.Language {
		projection["language"] = 1
	}
	if p.LastName {
		projection["lastName"] = 1
	}
	if p.Role {
		projection["role"] = 1
	}
	if p.TenantId {
		projection["tenantId"] = 1
	}
	if p.Updated {
		if p.UpdatedFields.ActorId {
			projection["updated.actorId"] = 1
		}
		if p.UpdatedFields.ActorName {
			projection["updated.actorName"] = 1
		}
		if p.UpdatedFields.ActorType {
			projection["updated.actorType"] = 1
		}
		if p.UpdatedFields.At {
			projection["updated.at"] = 1
		}
	}
	if p.UpdatedByUser {
		if p.UpdatedByUserFields.ActorId {
			projection["updatedByUser.actorId"] = 1
		}
		if p.UpdatedByUserFields.ActorName {
			projection["updatedByUser.actorName"] = 1
		}
		if p.UpdatedByUserFields.ActorType {
			projection["updatedByUser.actorType"] = 1
		}
		if p.UpdatedByUserFields.At {
			projection["updatedByUser.at"] = 1
		}
	}
	return projection
}
