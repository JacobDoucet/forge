package tenant_record_api

import (
	"context"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/tenant_record"
)

type Client interface {
	Search(ctx context.Context, actor permissions.Actor, query tenant_record.WhereClause, options QueryOptions) (QueryResult, Projection, error)
	SelectById(ctx context.Context, actor permissions.Actor, query tenant_record.SelectByIdQuery, projection Projection) (Model, Projection, error)
	Create(ctx context.Context, actor permissions.Actor, obj tenant_record.Model, projection tenant_record.Projection) (tenant_record.Model, tenant_record.Projection, error)
	Update(ctx context.Context, actor permissions.Actor, obj tenant_record.Model, projection tenant_record.Projection) (tenant_record.Model, tenant_record.Projection, error)
	Delete(ctx context.Context, actor permissions.Actor, id string) error
	PaginateAll(ctx context.Context, actor permissions.Actor, query tenant_record.WhereClause, options PaginationOptions) (<-chan Model, <-chan error)
}

type clientImpl interface {
	Search(ctx context.Context, query WhereClause, options QueryOptions) (QueryResult, error)
	Create(ctx context.Context, obj tenant_record.Model, projection tenant_record.Projection) (tenant_record.Model, error)
	Update(ctx context.Context, obj tenant_record.Model, where tenant_record.WhereClause, projection tenant_record.Projection) (tenant_record.Model, error)
	Delete(ctx context.Context, id string) error
}

type QueryResult struct {
	Data  []Model
	Total int
	Skip  int
}

type Model struct {
	tenant_record.Model
}

type WhereClause struct {
	TenantRecord tenant_record.WhereClause
}

type QueryOptions struct {
	Projection *Projection
	Sort       tenant_record.SortParams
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
	Sort       tenant_record.SortParams
	BatchSize  int
}

func (qo *PaginationOptions) GetProjection() Projection {
	if qo.Projection == nil {
		return NewProjection(true)
	}
	return *qo.Projection
}

type Projection struct {
	tenant_record.Projection `json:",inline"`
}

func NewProjection(defaultVal bool) Projection {
	return Projection{
		Projection: tenant_record.NewProjection(defaultVal),
	}
}

func projectReadPermissions(actor permissions.Actor, projection Projection) Projection {
	projection.Projection = tenant_record.ProjectReadPermissions(projection.Projection, actor)

	return projection
}
