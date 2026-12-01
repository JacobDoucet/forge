package account_api

import (
	"context"
	"errors"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/account"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/account_mongo"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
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
	mongoWhereClause, err := where.Account.ToMongoWhereClause()
	if err != nil {
		return QueryResult{}, err
	}
	mongoWhereClauseUsers, err := where.Users.ToMongoWhereClause()
	if err != nil {
		return QueryResult{}, err
	}

	searchResult, err := account_mongo.Search(
		ctx,
		m.db,
		account_mongo.WhereClause{
			Account: mongoWhereClause,
			Users:   mongoWhereClauseUsers,
		},
		account_mongo.LookupOptions{
			Projection:      projection.Projection,
			Sort:            options.Sort.ToMongoSortParams(),
			UsersProjection: projection.Users,
			Limit:           options.Limit,
			Skip:            options.Skip,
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

func (m *mongoClient) Create(ctx context.Context, obj account.Model, projection account.Projection) (account.Model, error) {

	createRecord, err := obj.ToMongoRecord(projection)
	if err != nil {
		return account.Model{}, err
	}
	var id primitive.ObjectID
	id, err = account_mongo.Create(ctx, m.db, createRecord)
	if err != nil {
		return account.Model{}, err
	}
	createRecord.Id = &id
	return createRecord.ToModel()
}

func (m *mongoClient) Update(ctx context.Context, obj account.Model, where account.WhereClause, projection account.Projection) (account.Model, error) {
	mongoWhereClause, err := where.ToMongoWhereClause()
	if err != nil {
		return account.Model{}, err
	}

	updateRecord, err := obj.ToMongoRecord(projection)
	if err != nil {
		return account.Model{}, err
	}

	err = account_mongo.Update(ctx, m.db, updateRecord, mongoWhereClause)
	if err != nil {
		return account.Model{}, err
	}

	return updateRecord.ToModel()
}

func (m *mongoClient) Delete(ctx context.Context, id string) error {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return errors.Join(errors.New("invalid id"), err)
	}
	err = account_mongo.Delete(ctx, m.db, oid)
	if err != nil {
		return err
	}
	return nil
}

func FromMongoQueryResultData(r account_mongo.Model) (Model, error) {
	m := Model{}
	var err error
	m.Model, err = r.ToModel()
	if r.Users != nil {
		val := make([]user.Model, 0)
		var err error
		for _, rr := range *r.Users {
			nextVal, nextErr := rr.ToModel()
			if nextErr != nil {
				err = errors.Join(err, nextErr)
			}
			val = append(val, nextVal)
		}
		m.Users = &val
	}
	return m, err
}

func FromMongoQueryResultDataList(dbRecords []account_mongo.Model) ([]Model, error) {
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
