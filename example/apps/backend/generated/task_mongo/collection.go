package task_mongo

import (
	"context"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const CollectionName = "tasks"

func CreateIndexes(ctx context.Context, db *mongo.Database) error {
	if err := createAssigneeStatusIdxIndex(ctx, db); err != nil {
		return err
	}
	if err := createCreatedAtIndex(ctx, db); err != nil {
		return err
	}
	if err := createCreatorTitleIndex(ctx, db); err != nil {
		return err
	}
	if err := createCreatorTitleStatusIndex(ctx, db); err != nil {
		return err
	}
	if err := createStatusIdxIndex(ctx, db); err != nil {
		return err
	}
	if err := createUpdatedAtIndex(ctx, db); err != nil {
		return err
	}
	return nil
}

func createAssigneeStatusIdxIndex(ctx context.Context, db *mongo.Database) error {
	collection := db.Collection(CollectionName)

	_, err := collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "assigneeId", Value: 1},
			{Key: "status", Value: 1},
		},
		Options: options.Index().SetName("assignee_status_idx"),
	})
	return err
}

func createCreatedAtIndex(ctx context.Context, db *mongo.Database) error {
	collection := db.Collection(CollectionName)

	_, err := collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "created.at", Value: -1},
		},
		Options: options.Index().SetName("createdAt"),
	})
	return err
}

func createCreatorTitleIndex(ctx context.Context, db *mongo.Database) error {
	collection := db.Collection(CollectionName)

	_, err := collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "created.actorId", Value: 1},
			{Key: "created.actorType", Value: 1},
			{Key: "title", Value: 1},
		},
		Options: options.Index().SetName("creator_title").SetUnique(true).
			SetPartialFilterExpression(bson.D{{Key: "created.actorId", Value: bson.D{{Key: "$exists", Value: true}}}, {Key: "created.actorType", Value: bson.D{{Key: "$exists", Value: true}}}, {Key: "title", Value: bson.D{{Key: "$exists", Value: true}}}}),
	})
	return err
}

func createCreatorTitleStatusIndex(ctx context.Context, db *mongo.Database) error {
	collection := db.Collection(CollectionName)

	_, err := collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "created.actorId", Value: 1},
			{Key: "created.actorType", Value: 1},
			{Key: "title", Value: 1},
			{Key: "status", Value: 1},
		},
		Options: options.Index().SetName("creator_title_status").SetUnique(true).
			SetPartialFilterExpression(bson.D{{Key: "created.actorId", Value: bson.D{{Key: "$exists", Value: true}}}, {Key: "created.actorType", Value: bson.D{{Key: "$exists", Value: true}}}, {Key: "title", Value: bson.D{{Key: "$exists", Value: true}}}, {Key: "status", Value: bson.D{{Key: "$exists", Value: true}}}}),
	})
	return err
}

func createStatusIdxIndex(ctx context.Context, db *mongo.Database) error {
	collection := db.Collection(CollectionName)

	_, err := collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "status", Value: 1},
		},
		Options: options.Index().SetName("status_idx"),
	})
	return err
}

func createUpdatedAtIndex(ctx context.Context, db *mongo.Database) error {
	collection := db.Collection(CollectionName)

	_, err := collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "updated.at", Value: -1},
		},
		Options: options.Index().SetName("updatedAt"),
	})
	return err
}
