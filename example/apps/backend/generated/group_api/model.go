package group_api

import (
	"context"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/group"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
)

type Client interface {
	Search(ctx context.Context, actor permissions.Actor, query group.WhereClause, options QueryOptions) (QueryResult, Projection, error)
	SelectById(ctx context.Context, actor permissions.Actor, query group.SelectByIdQuery, projection Projection) (Model, Projection, error)
	Create(ctx context.Context, actor permissions.Actor, obj group.Model, projection group.Projection) (group.Model, group.Projection, error)
	Update(ctx context.Context, actor permissions.Actor, obj group.Model, projection group.Projection) (group.Model, group.Projection, error)
	Delete(ctx context.Context, actor permissions.Actor, id string) error
	PaginateAll(ctx context.Context, actor permissions.Actor, query group.WhereClause, options PaginationOptions) (<-chan Model, <-chan error)
}

type clientImpl interface {
	Search(ctx context.Context, query WhereClause, options QueryOptions) (QueryResult, error)
	Create(ctx context.Context, obj group.Model, projection group.Projection) (group.Model, error)
	Update(ctx context.Context, obj group.Model, where group.WhereClause, projection group.Projection) (group.Model, error)
	Delete(ctx context.Context, id string) error
}

type QueryResult struct {
	Data  []Model
	Total int
	Skip  int
}

type Model struct {
	group.Model
	Users *[]user.Model
}

type WhereClause struct {
	Group group.WhereClause
	Users user.WhereClause
}

type QueryOptions struct {
	Projection *Projection
	Sort       group.SortParams
	Limit      int
	Skip       int
}

func (qo *QueryOptions) GetProjection() Projection {
	if qo.Projection == nil {
		return NewProjection(true)
	}
	return *qo.Projection
}

type PaginationOptions struct {
	Projection *Projection
	Sort       group.SortParams
	BatchSize  int
}

func (qo *PaginationOptions) GetProjection() Projection {
	if qo.Projection == nil {
		return NewProjection(true)
	}
	return *qo.Projection
}

type Projection struct {
	group.Projection `json:",inline"`
	Users            *user.Projection `json:"Users,omitempty"`
}

func NewProjection(defaultVal bool) Projection {
	usersProjection := user.NewProjection(defaultVal)
	return Projection{
		Projection: group.NewProjection(defaultVal),
		Users:      &usersProjection,
	}
}

func projectReadPermissions(actor permissions.Actor, projection Projection) Projection {
	projection.Projection = group.ProjectReadPermissions(projection.Projection, actor)
	if projection.Users != nil {
		usersProjection := user.ProjectReadPermissions(*projection.Users, actor)
		projection.Users = &usersProjection
	}

	return projection
}

func (m *Model) GetUsers() []user.Model {
	if m.Users == nil {
		return []user.Model{}
	}
	return *m.Users
}
