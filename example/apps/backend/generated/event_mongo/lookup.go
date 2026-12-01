package event_mongo

import (
	"context"
	"errors"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/event"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

type LookupOptions struct {
	Projection event.Projection
	Sort       event.MongoSortParams
	Limit      int
	Skip       int
}

func (lo *LookupOptions) limit() int {
	if lo.Limit > 0 {
		return lo.Limit
	}
	return 100
}

type WhereClause struct {
	Event event.MongoWhereClause
}

func aggregateWithRefs(ctx context.Context, where WhereClause, collection *mongo.Collection, lookupOptions LookupOptions) (QueryResult, error) {
	whereEvent, err := where.Event.GetLookupQuery()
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
	if lookupOptions.Sort.SubjectsSubjectId != 0 {
		nestedSort = true
	}
	if lookupOptions.Sort.SubjectsSubjectId > 0 {
		sortStage = append(sortStage, bson.E{Key: "subjects.subjectId", Value: 1})
	} else if lookupOptions.Sort.SubjectsSubjectId < 0 {
		sortStage = append(sortStage, bson.E{Key: "subjects.subjectId", Value: -1})
	}
	if lookupOptions.Sort.Type > 0 {
		sortStage = append(sortStage, bson.E{Key: "type", Value: 1})
	} else if lookupOptions.Sort.Type < 0 {
		sortStage = append(sortStage, bson.E{Key: "type", Value: -1})
	}
	if lookupOptions.Sort.UpdatedAt != 0 {
		nestedSort = true
	}
	if lookupOptions.Sort.UpdatedAt > 0 {
		sortStage = append(sortStage, bson.E{Key: "updated.at", Value: 1})
	} else if lookupOptions.Sort.UpdatedAt < 0 {
		sortStage = append(sortStage, bson.E{Key: "updated.at", Value: -1})
	}

	dataPipeline := mongo.Pipeline{
		{
			{Key: "$match", Value: whereEvent},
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
							Value: whereEvent,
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
