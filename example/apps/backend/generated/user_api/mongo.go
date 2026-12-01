package user_api

import (
	"context"
	"errors"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user_mongo"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

func NewMongoBackedClient(db *mongo.Database, hooks ...Hooks) Client {
	return New(&mongoClient{db: db}, hooks...)
}

type mongoClient struct {
	db *mongo.Database
}

func (m *mongoClient) Search(ctx context.Context, where WhereClause, options QueryOptions) (QueryResult, error) {
	projection := options.GetProjection()
	mongoWhereClause, err := where.User.ToMongoWhereClause()
	if err != nil {
		return QueryResult{}, err
	}
	mongoWhereClauseAccount, err := where.Account.ToMongoWhereClause()
	if err != nil {
		return QueryResult{}, err
	}
	mongoWhereClauseGroup, err := where.Group.ToMongoWhereClause()
	if err != nil {
		return QueryResult{}, err
	}

	searchResult, err := user_mongo.Search(
		ctx,
		m.db,
		user_mongo.WhereClause{
			User:    mongoWhereClause,
			Account: mongoWhereClauseAccount,
			Group:   mongoWhereClauseGroup,
		},
		user_mongo.LookupOptions{
			Projection:        projection.Projection,
			Sort:              options.Sort.ToMongoSortParams(),
			AccountProjection: projection.Account,
			GroupProjection:   projection.Group,
			Limit:             options.Limit,
			Skip:              options.Skip,
		},
	)
	if err != nil {
		return QueryResult{}, err
	}

	modelRecords, err := FromMongoQueryResultDataList(searchResult.Data)
	if err != nil {
		return QueryResult{}, err
	}

	return QueryResult{
		Data:  modelRecords,
		Total: searchResult.Count,
		Skip:  options.Skip,
	}, nil
}

func (m *mongoClient) Create(ctx context.Context, obj user.Model, projection user.Projection) (user.Model, error) {

	createRecord, err := obj.ToMongoRecord(projection)
	if err != nil {
		return user.Model{}, err
	}
	var id primitive.ObjectID
	id, err = user_mongo.Create(ctx, m.db, createRecord)
	if err != nil {
		return user.Model{}, err
	}
	createRecord.Id = &id
	return createRecord.ToModel()
}

func (m *mongoClient) Update(ctx context.Context, obj user.Model, where user.WhereClause, projection user.Projection) (user.Model, error) {
	mongoWhereClause, err := where.ToMongoWhereClause()
	if err != nil {
		return user.Model{}, err
	}

	updateRecord, err := obj.ToMongoRecord(projection)
	if err != nil {
		return user.Model{}, err
	}

	err = user_mongo.Update(ctx, m.db, updateRecord, mongoWhereClause)
	if err != nil {
		return user.Model{}, err
	}

	return updateRecord.ToModel()
}

func (m *mongoClient) Delete(ctx context.Context, id string) error {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return errors.Join(errors.New("invalid id"), err)
	}
	err = user_mongo.Delete(ctx, m.db, oid)
	if err != nil {
		return err
	}
	return nil
}

func FromMongoQueryResultData(r user_mongo.Model) (Model, error) {
	m := Model{}
	var err error
	m.Model, err = r.ToModel()
	if r.Account != nil {
		val, toModelErr := r.Account.ToModel()
		if toModelErr != nil {
			err = errors.Join(err, toModelErr)
		}
		m.Account = &val
	}
	if r.Group != nil {
		val, toModelErr := r.Group.ToModel()
		if toModelErr != nil {
			err = errors.Join(err, toModelErr)
		}
		m.Group = &val
	}
	return m, err
}

func FromMongoQueryResultDataList(dbRecords []user_mongo.Model) ([]Model, error) {
	ms := make([]Model, len(dbRecords))
	var err error
	for i, r := range dbRecords {
		var iErr error
		ms[i], iErr = FromMongoQueryResultData(r)
		if iErr != nil {
			err = errors.Join(err, iErr)
		}
	}
	return ms, err
}

func (m *mongoClient) Aggregate(ctx context.Context, where WhereClause, options AggregateOptions) (AggregateResult, error) {
	mongoWhereClause, err := where.User.ToMongoWhereClause()
	if err != nil {
		return AggregateResult{}, err
	}

	// Convert API aggregate options to mongo aggregate options
	mongoAggFields := make([]user_mongo.AggregateFieldSpec, len(options.Fields))
	for i, f := range options.Fields {
		mongoAggFields[i] = user_mongo.AggregateFieldSpec{
			Field:  string(f.Field),
			Method: user_mongo.AggregateMethod(f.Method),
			Alias:  f.Alias,
		}
	}

	// Convert group-by fields to strings
	mongoGroupBy := make([]string, len(options.GroupBy))
	for i, g := range options.GroupBy {
		mongoGroupBy[i] = string(g)
	}

	mongoAggOptions := user_mongo.AggregateOptions{
		Fields:            mongoAggFields,
		GroupBy:           mongoGroupBy,
		AccountProjection: options.AccountProjection,
		GroupProjection:   options.GroupProjection,
	}

	result, err := user_mongo.Aggregate(
		ctx,
		m.db,
		user_mongo.WhereClause{
			User: mongoWhereClause,
		},
		mongoAggOptions,
	)
	if err != nil {
		return AggregateResult{}, err
	}

	// Convert mongo result to API result
	apiResults := make([]AggregateResultRow, len(result.Data))
	for i, r := range result.Data {
		row := AggregateResultRow{
			// Copy metadata
			GroupKeys:     r.GroupKeys,
			AggregateKeys: r.AggregateKeys,
		}
		// Copy group-by fields (with type conversion for refs)
		if r.AccountId != nil {
			s := r.AccountId.Hex()
			row.AccountId = &s
		}
		row.AuthorityRevision = r.AuthorityRevision
		row.Email = r.Email
		row.FirstName = r.FirstName
		if r.GroupId != nil {
			s := r.GroupId.Hex()
			row.GroupId = &s
		}
		row.Language = r.Language
		row.LastName = r.LastName
		row.TenantId = r.TenantId
		// Copy aggregate fields (only those not in group-by)
		// Copy ref field Account
		if r.Account != nil {
			val, toModelErr := r.Account.ToModel()
			if toModelErr != nil {
				err = errors.Join(err, toModelErr)
			}
			row.Account = &val
		}
		// Copy ref field Group
		if r.Group != nil {
			val, toModelErr := r.Group.ToModel()
			if toModelErr != nil {
				err = errors.Join(err, toModelErr)
			}
			row.Group = &val
		}
		apiResults[i] = row
	}

	return AggregateResult{
		Data:  apiResults,
		Total: result.Total,
	}, nil
}
