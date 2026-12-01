package mongocompiler

import (
	"context"
	"errors"
	"fmt"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/core"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/writeconcern"
)

// Execute is a trusted persistence boundary, not an application-facing API.
// Authorization must be built independently by generated permission code.
// The plan must originate from Compile (and trusted audit augmentation).
// A match is never interpreted as proof of authorization for another write.
func Execute(ctx context.Context, collection *mongo.Collection, plan Plan, authorization bson.D) (mutation.Result, error) {
	rejected := mutation.Result{Outcome: mutation.OutcomeRejected}
	if ctx == nil || collection == nil || len(authorization) == 0 || len(plan.Filter) == 0 || len(plan.Pipeline) != 1 {
		return rejected, fmt.Errorf("%w: incomplete persistence arguments", mutation.ErrInvalid)
	}
	if len(plan.Pipeline[0]) != 1 || plan.Pipeline[0][0].Key != "$set" {
		return rejected, fmt.Errorf("%w: mutation must use a single set stage", mutation.ErrInvalid)
	}
	if err := ctx.Err(); err != nil {
		return rejected, err
	}
	// A transaction can override collection write concern, and its individual
	// operation result is not evidence of a durable commit. V1 deliberately
	// excludes explicit session contexts until transaction semantics exist.
	if mongo.SessionFromContext(ctx) != nil {
		return rejected, fmt.Errorf("%w: explicit Mongo sessions are not supported", mutation.ErrUnsupported)
	}
	// Never inherit w:0 (or weaker durability) from a caller's collection.
	// This dedicated handle does not alter legacy operations or the client.
	durable, err := collection.Clone(options.Collection().SetWriteConcern(
		writeconcern.New(writeconcern.WMajority(), writeconcern.J(true)),
	))
	if err != nil {
		return rejected, err
	}
	filter := bson.D{{Key: "$and", Value: bson.A{plan.Filter, authorization}}}
	// Encode locally before submission, separating invalid BSON from an
	// ambiguous error returned after the driver has begun executing.
	if _, err := bson.Marshal(filter); err != nil {
		return rejected, fmt.Errorf("%w: filter encoding: %v", mutation.ErrInvalid, err)
	}
	if _, err := bson.Marshal(bson.D{{Key: "pipeline", Value: plan.Pipeline}}); err != nil {
		return rejected, fmt.Errorf("%w: pipeline encoding: %v", mutation.ErrInvalid, err)
	}
	if err := ctx.Err(); err != nil {
		return rejected, err
	}
	result, err := durable.UpdateOne(ctx, filter, plan.Pipeline, options.Update().SetUpsert(false).SetCollation(&options.Collation{Locale: "simple"}))
	return classify(result, err)
}

// classify deliberately treats every driver error after submission as unknown.
// Even an error accompanying counts cannot establish durable acknowledgement.
// No application-level retry is performed; the driver may use retryable writes.
func classify(result *mongo.UpdateResult, err error) (mutation.Result, error) {
	unknown := mutation.Result{Outcome: mutation.OutcomeUnknown}
	if err != nil {
		return unknown, errors.Join(mutation.ErrUnknownOutcome, err)
	}
	if result == nil || result.UpsertedCount != 0 || result.UpsertedID != nil {
		return unknown, mutation.ErrUnknownOutcome
	}
	return mutation.Acknowledged(result.MatchedCount, result.ModifiedCount)
}
