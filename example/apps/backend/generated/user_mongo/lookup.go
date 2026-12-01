package user_mongo

import (
	"context"
	"errors"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/account"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/group"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

type LookupOptions struct {
	Projection        user.Projection
	Sort              user.MongoSortParams
	AccountProjection *account.Projection
	GroupProjection   *group.Projection
	Limit             int
	Skip              int
}

func (lo *LookupOptions) limit() int {
	if lo.Limit > 0 {
		return lo.Limit
	}
	return 100
}

type WhereClause struct {
	User    user.MongoWhereClause
	Account account.MongoWhereClause
	Group   group.MongoWhereClause
}

func aggregateWithRefs(ctx context.Context, where WhereClause, collection *mongo.Collection, lookupOptions LookupOptions) (QueryResult, error) {
	whereUser, err := where.User.GetLookupQuery()
	if err != nil {
		return QueryResult{}, err
	}

	sortStage := bson.D{}
	nestedSort := false

	if lookupOptions.Sort.CreatedAt != 0 {
		nestedSort = true
	}
	if lookupOptions.Sort.CreatedAt > 0 {
		sortStage = append(sortStage, bson.E{Key: "created.at", Value: 1})
	} else if lookupOptions.Sort.CreatedAt < 0 {
		sortStage = append(sortStage, bson.E{Key: "created.at", Value: -1})
	}
	if lookupOptions.Sort.Email > 0 {
		sortStage = append(sortStage, bson.E{Key: "email", Value: 1})
	} else if lookupOptions.Sort.Email < 0 {
		sortStage = append(sortStage, bson.E{Key: "email", Value: -1})
	}
	if lookupOptions.Sort.UpdatedAt != 0 {
		nestedSort = true
	}
	if lookupOptions.Sort.UpdatedAt > 0 {
		sortStage = append(sortStage, bson.E{Key: "updated.at", Value: 1})
	} else if lookupOptions.Sort.UpdatedAt < 0 {
		sortStage = append(sortStage, bson.E{Key: "updated.at", Value: -1})
	}

	if lookupOptions.AccountProjection != nil {
		lookupOptions.Projection.AccountId = true
	}
	if lookupOptions.GroupProjection != nil {
		lookupOptions.Projection.GroupId = true
	}

	dataPipeline := mongo.Pipeline{
		{
			{Key: "$match", Value: whereUser},
		},
	}

	// Nested sort keys must remain available even when not projected.
	if nestedSort {
		dataPipeline = append(dataPipeline, bson.D{{Key: "$sort", Value: sortStage}})
	}
	dataPipeline = append(dataPipeline, bson.D{{Key: "$project", Value: lookupOptions.Projection.ToBson()}})

	if len(sortStage) > 0 && !nestedSort {
		dataPipeline = append(dataPipeline, bson.D{
			{Key: "$sort", Value: sortStage},
		})
	}

	if lookupOptions.Skip > 0 {
		dataPipeline = append(dataPipeline, bson.D{
			{Key: "$skip", Value: lookupOptions.Skip},
		})
	}

	dataPipeline = append(dataPipeline, bson.D{
		{Key: "$limit", Value: lookupOptions.limit()},
	})

	// Add $lookup stage for Account
	if lookupOptions.AccountProjection != nil {
		// whereAccountId, err := where.Account.GetLookupQuery()
		// if err != nil {
		//     return QueryResult{}, err
		// }
		objectProject := bson.E{Key: "$project", Value: lookupOptions.AccountProjection.ToBson()}
		objectPipeline := bson.D{objectProject}
		// if len(whereAccountId) > 0 {
		//     objectPipeline = bson.D{
		//         {Key: "$match", Value: whereAccountId},
		//         objectProject,
		//     }
		// }
		dataPipeline = append(dataPipeline, bson.D{
			{Key: "$lookup", Value: bson.D{
				// TODO get actual collection name
				{Key: "from", Value: "accounts"},
				{Key: "localField", Value: "accountId"},
				{Key: "foreignField", Value: "_id"},
				{Key: "as", Value: "Account"},
				{Key: "pipeline", Value: bson.A{objectPipeline}},
			}},
		})

		dataPipeline = append(dataPipeline, bson.D{
			{Key: "$unwind", Value: bson.D{
				{Key: "path", Value: "$Account"},
				{Key: "preserveNullAndEmptyArrays", Value: true},
			}},
		})
	}
	// Add $lookup stage for Group
	if lookupOptions.GroupProjection != nil {
		// whereGroupId, err := where.Group.GetLookupQuery()
		// if err != nil {
		//     return QueryResult{}, err
		// }
		objectProject := bson.E{Key: "$project", Value: lookupOptions.GroupProjection.ToBson()}
		objectPipeline := bson.D{objectProject}
		// if len(whereGroupId) > 0 {
		//     objectPipeline = bson.D{
		//         {Key: "$match", Value: whereGroupId},
		//         objectProject,
		//     }
		// }
		dataPipeline = append(dataPipeline, bson.D{
			{Key: "$lookup", Value: bson.D{
				// TODO get actual collection name
				{Key: "from", Value: "groups"},
				{Key: "localField", Value: "groupId"},
				{Key: "foreignField", Value: "_id"},
				{Key: "as", Value: "Group"},
				{Key: "pipeline", Value: bson.A{objectPipeline}},
			}},
		})

		dataPipeline = append(dataPipeline, bson.D{
			{Key: "$unwind", Value: bson.D{
				{Key: "path", Value: "$Group"},
				{Key: "preserveNullAndEmptyArrays", Value: true},
			}},
		})
	}

	// Add the $facet stage
	pipeline := mongo.Pipeline{
		{{
			Key: "$facet",
			Value: bson.D{
				{Key: "data", Value: dataPipeline},
				{Key: "count", Value: bson.A{
					bson.D{
						{
							Key:   "$match",
							Value: whereUser,
						},
					},
					bson.D{
						{
							Key:   "$count",
							Value: "total",
						},
					},
				}},
			},
		}},
	}

	// Execute the aggregation pipeline
	cur, err := collection.Aggregate(ctx, pipeline)
	if err != nil {
		return QueryResult{}, err
	}

	// Decode the result
	var aggregatedResult []struct {
		Data  []Model `bson:"data"`
		Count []struct {
			Total int `bson:"total"`
		} `bson:"count"`
	}
	if err := cur.All(ctx, &aggregatedResult); err != nil {
		return QueryResult{}, errors.Join(cur.Close(ctx), err)
	}

	var totalCount int
	if len(aggregatedResult) > 0 && len(aggregatedResult[0].Count) > 0 {
		totalCount = aggregatedResult[0].Count[0].Total
	}

	return QueryResult{Data: aggregatedResult[0].Data, Count: totalCount}, cur.Close(ctx)
}
