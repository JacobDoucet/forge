package account_api

import (
	"context"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/account"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
)

type Client interface {
	Search(ctx context.Context, actor permissions.Actor, query account.WhereClause, options QueryOptions) (QueryResult, Projection, error)
	SelectById(ctx context.Context, actor permissions.Actor, query account.SelectByIdQuery, projection Projection) (Model, Projection, error)
	Create(ctx context.Context, actor permissions.Actor, obj account.Model, projection account.Projection) (account.Model, account.Projection, error)
	Update(ctx context.Context, actor permissions.Actor, obj account.Model, projection account.Projection) (account.Model, account.Projection, error)
	Delete(ctx context.Context, actor permissions.Actor, id string) error
	PaginateAll(ctx context.Context, actor permissions.Actor, query account.WhereClause, options PaginationOptions) (<-chan Model, <-chan error)
}

type clientImpl interface {
	Search(ctx context.Context, query WhereClause, options QueryOptions) (QueryResult, error)
	Create(ctx context.Context, obj account.Model, projection account.Projection) (account.Model, error)
	Update(ctx context.Context, obj account.Model, where account.WhereClause, projection account.Projection) (account.Model, error)
	Delete(ctx context.Context, id string) error
}

type QueryResult struct {
	Data  []Model
	Total int
	Skip  int
}

type Model struct {
	account.Model
	Users *[]user.Model
}

type WhereClause struct {
	Account account.WhereClause
	Users   user.WhereClause
}

type QueryOptions struct {
	Projection *Projection
	Sort       account.SortParams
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
	Sort       account.SortParams
	BatchSize  int
}

func (qo *PaginationOptions) GetProjection() Projection {
	if qo.Projection == nil {
		return NewProjection(true)
	}
	return *qo.Projection
}

type Projection struct {
	account.Projection `json:",inline"`
	Users              *user.Projection `json:"Users,omitempty"`
}

func NewProjection(defaultVal bool) Projection {
	usersProjection := user.NewProjection(defaultVal)
	return Projection{
		Projection: account.NewProjection(defaultVal),
		Users:      &usersProjection,
	}
}

func projectReadPermissions(actor permissions.Actor, projection Projection) Projection {
	projection.Projection = account.ProjectReadPermissions(projection.Projection, actor)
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
