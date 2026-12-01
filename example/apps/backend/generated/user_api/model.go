package user_api

import (
	"context"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/account"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/group"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
)

type Client interface {
	Search(ctx context.Context, actor permissions.Actor, query user.WhereClause, options QueryOptions) (QueryResult, Projection, error)
	SelectById(ctx context.Context, actor permissions.Actor, query user.SelectByIdQuery, projection Projection) (Model, Projection, error)
	SelectByEmailIdx(ctx context.Context, actor permissions.Actor, query user.SelectByEmailIdxQuery, projection Projection) (Model, Projection, error)
	Create(ctx context.Context, actor permissions.Actor, obj user.Model, projection user.Projection) (user.Model, user.Projection, error)
	Update(ctx context.Context, actor permissions.Actor, obj user.Model, projection user.Projection) (user.Model, user.Projection, error)
	Delete(ctx context.Context, actor permissions.Actor, id string) error
	PaginateAll(ctx context.Context, actor permissions.Actor, query user.WhereClause, options PaginationOptions) (<-chan Model, <-chan error)
	Aggregate(ctx context.Context, actor permissions.Actor, query user.WhereClause, options AggregateOptions) (AggregateResult, error)
}

type clientImpl interface {
	Search(ctx context.Context, query WhereClause, options QueryOptions) (QueryResult, error)
	Create(ctx context.Context, obj user.Model, projection user.Projection) (user.Model, error)
	Update(ctx context.Context, obj user.Model, where user.WhereClause, projection user.Projection) (user.Model, error)
	Delete(ctx context.Context, id string) error
	Aggregate(ctx context.Context, query WhereClause, options AggregateOptions) (AggregateResult, error)
}

type QueryResult struct {
	Data  []Model
	Total int
	Skip  int
}

type Model struct {
	user.Model
	Account *account.Model
	Group   *group.Model
}

type WhereClause struct {
	User    user.WhereClause
	Account account.WhereClause
	Group   group.WhereClause
}

type QueryOptions struct {
	Projection *Projection
	Sort       user.SortParams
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
	Sort       user.SortParams
	BatchSize  int
}

func (qo *PaginationOptions) GetProjection() Projection {
	if qo.Projection == nil {
		return NewProjection(true)
	}
	return *qo.Projection
}

type Projection struct {
	user.Projection `json:",inline"`
	Account         *account.Projection `json:"Account,omitempty"`
	Group           *group.Projection   `json:"Group,omitempty"`
}

func NewProjection(defaultVal bool) Projection {
	accountProjection := account.NewProjection(defaultVal)
	groupProjection := group.NewProjection(defaultVal)
	return Projection{
		Projection: user.NewProjection(defaultVal),
		Account:    &accountProjection,
		Group:      &groupProjection,
	}
}

func projectReadPermissions(actor permissions.Actor, projection Projection) Projection {
	projection.Projection = user.ProjectReadPermissions(projection.Projection, actor)
	if projection.Account != nil {
		accountProjection := account.ProjectReadPermissions(*projection.Account, actor)
		projection.Account = &accountProjection
	}
	if projection.Group != nil {
		groupProjection := group.ProjectReadPermissions(*projection.Group, actor)
		projection.Group = &groupProjection
	}

	return projection
}

func (m *Model) GetAccount() account.Model {
	if m.Account == nil {
		return account.Model{}
	}
	return *m.Account
}
func (m *Model) GetGroup() group.Model {
	if m.Group == nil {
		return group.Model{}
	}
	return *m.Group
}

// AggregateMethod represents the type of aggregation operation
type AggregateMethod string

const (
	AggregateSum   AggregateMethod = "sum"
	AggregateAvg   AggregateMethod = "avg"
	AggregateMin   AggregateMethod = "min"
	AggregateMax   AggregateMethod = "max"
	AggregateCount AggregateMethod = "count"
	AggregateFirst AggregateMethod = "first"
	AggregateLast  AggregateMethod = "last"
)

// AggregateField represents a field that can be aggregated
type AggregateField string

// Valid aggregatable fields for User
const (
	AggregateFieldAuthorityRevision AggregateField = "authorityRevision"
)

// ValidAggregateFields returns all valid aggregatable fields
func ValidAggregateFields() []AggregateField {
	return []AggregateField{
		AggregateFieldAuthorityRevision,
	}
}

// GroupByField represents a field that can be used for grouping
type GroupByField string

// Valid group-by fields for User
const (
	GroupByFieldAccountId         GroupByField = "accountId"
	GroupByFieldAuthorityRevision GroupByField = "authorityRevision"
	GroupByFieldEmail             GroupByField = "email"
	GroupByFieldFirstName         GroupByField = "firstName"
	GroupByFieldGroupId           GroupByField = "groupId"
	GroupByFieldLanguage          GroupByField = "language"
	GroupByFieldLastName          GroupByField = "lastName"
	GroupByFieldTenantId          GroupByField = "tenantId"
)

// ValidGroupByFields returns all valid group-by fields
func ValidGroupByFields() []GroupByField {
	return []GroupByField{
		GroupByFieldAccountId,
		GroupByFieldAuthorityRevision,
		GroupByFieldEmail,
		GroupByFieldFirstName,
		GroupByFieldGroupId,
		GroupByFieldLanguage,
		GroupByFieldLastName,
		GroupByFieldTenantId,
	}
}

// AggregateFieldSpec specifies which field to aggregate and how
type AggregateFieldSpec struct {
	Field  AggregateField  `json:"field"`
	Method AggregateMethod `json:"method"`
	Alias  string          `json:"alias,omitempty"`
}

// Sum creates an aggregation spec for summing this field
func (f AggregateField) Sum() AggregateFieldSpec {
	return AggregateFieldSpec{Field: f, Method: AggregateSum}
}

// Avg creates an aggregation spec for averaging this field
func (f AggregateField) Avg() AggregateFieldSpec {
	return AggregateFieldSpec{Field: f, Method: AggregateAvg}
}

// Min creates an aggregation spec for finding the minimum of this field
func (f AggregateField) Min() AggregateFieldSpec {
	return AggregateFieldSpec{Field: f, Method: AggregateMin}
}

// Max creates an aggregation spec for finding the maximum of this field
func (f AggregateField) Max() AggregateFieldSpec {
	return AggregateFieldSpec{Field: f, Method: AggregateMax}
}

// Count creates an aggregation spec for counting records
func (f AggregateField) Count() AggregateFieldSpec {
	return AggregateFieldSpec{Field: f, Method: AggregateCount}
}

// First creates an aggregation spec for getting the first value
func (f AggregateField) First() AggregateFieldSpec {
	return AggregateFieldSpec{Field: f, Method: AggregateFirst}
}

// Last creates an aggregation spec for getting the last value
func (f AggregateField) Last() AggregateFieldSpec {
	return AggregateFieldSpec{Field: f, Method: AggregateLast}
}

// WithAlias sets a custom alias for the aggregation result
func (a AggregateFieldSpec) WithAlias(alias string) AggregateFieldSpec {
	a.Alias = alias
	return a
}

// AggregateOptions defines the aggregation query options
type AggregateOptions struct {
	// Fields to aggregate with their methods
	Fields []AggregateFieldSpec `json:"fields"`
	// Fields to group by
	GroupBy []GroupByField `json:"groupBy"`
	// Projection for Account ref field
	AccountProjection *account.Projection `json:"accountProjection,omitempty"`
	// Projection for Group ref field
	GroupProjection *group.Projection `json:"groupProjection,omitempty"`
}

// AggregateResultRow holds a single aggregation result row with a partial model structure
type AggregateResultRow struct {
	// Group-by fields (original types)
	AccountId         *string `json:"accountId,omitempty"`
	AuthorityRevision *int64  `json:"authorityRevision,omitempty"`
	Email             *string `json:"email,omitempty"`
	FirstName         *string `json:"firstName,omitempty"`
	GroupId           *string `json:"groupId,omitempty"`
	Language          *string `json:"language,omitempty"`
	LastName          *string `json:"lastName,omitempty"`
	TenantId          *string `json:"tenantId,omitempty"`
	// Aggregate fields - always float64 since they're results of sum/avg/etc
	// Ref field Account
	Account *account.Model `json:"account,omitempty"`
	// Ref field Group
	Group *group.Model `json:"group,omitempty"`
	// Metadata fields indicating which fields are populated
	GroupKeys     []string `json:"__groupKeys"`
	AggregateKeys []string `json:"__aggregateKeys"`
}

// AggregateResult holds the full aggregation query result
type AggregateResult struct {
	Data  []AggregateResultRow `json:"data"`
	Total int                  `json:"total"`
}
