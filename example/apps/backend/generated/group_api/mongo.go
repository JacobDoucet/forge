package group_api

import (
	"context"
	"errors"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/group"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/group_mongo"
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
	mongoWhereClause, err := where.Group.ToMongoWhereClause()
	if err != nil {
		return QueryResult{}, err
	}
	mongoWhereClauseUsers, err := where.Users.ToMongoWhereClause()
	if err != nil {
		return QueryResult{}, err
	}

	searchResult, err := group_mongo.Search(
		ctx,
		m.db,
		group_mongo.WhereClause{
			Group: mongoWhereClause,
			Users: mongoWhereClauseUsers,
		},
		group_mongo.LookupOptions{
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

func (m *mongoClient) Create(ctx context.Context, obj group.Model, projection group.Projection) (group.Model, error) {

	createRecord, err := obj.ToMongoRecord(projection)
	if err != nil {
		return group.Model{}, err
	}
	var id primitive.ObjectID
	id, err = group_mongo.Create(ctx, m.db, createRecord)
	if err != nil {
		return group.Model{}, err
	}
	createRecord.Id = &id
	return createRecord.ToModel()
}

func (m *mongoClient) Update(ctx context.Context, obj group.Model, where group.WhereClause, projection group.Projection) (group.Model, error) {
	mongoWhereClause, err := where.ToMongoWhereClause()
	if err != nil {
		return group.Model{}, err
	}

	updateRecord, err := obj.ToMongoRecord(projection)
	if err != nil {
		return group.Model{}, err
	}

	err = group_mongo.Update(ctx, m.db, updateRecord, mongoWhereClause)
	if err != nil {
		return group.Model{}, err
	}

	return updateRecord.ToModel()
}

func (m *mongoClient) Delete(ctx context.Context, id string) error {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return errors.Join(errors.New("invalid id"), err)
	}
	err = group_mongo.Delete(ctx, m.db, oid)
	if err != nil {
		return err
	}
	return nil
}

func FromMongoQueryResultData(r group_mongo.Model) (Model, error) {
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

func FromMongoQueryResultDataList(dbRecords []group_mongo.Model) ([]Model, error) {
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
