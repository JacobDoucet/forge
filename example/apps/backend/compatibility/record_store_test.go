package compatibility

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/mongorecord"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/record_fixture"
	repo "github.com/JacobDoucet/forge/example/apps/backend/generated/record_fixture_mongo"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func fixtureRecord(key string, version int64) record_fixture.MongoRecord {
	return record_fixture.MongoRecord{ExternalKey: &key, Version: &version}
}

func TestTransactionReplicaRecords(t *testing.T) {
	f := replica(t)
	ctx := context.Background()
	db := f.db
	records, fields := repo.Records(db), repo.Fields()
	coll := db.Collection(repo.CollectionName)
	// Adopt an existing index in place while retaining the generated lookup name.
	for range 2 {
		if err := repo.CreateIndexes(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	indexes, err := coll.Indexes().ListSpecifications(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, idx := range indexes {
		if idx.Name == "priorKey" && idx.Unique != nil && *idx.Unique {
			t.Fatal("legacy lookup unexpectedly changed")
		}
		if idx.Name == "existingUniqueKey" && idx.Unique != nil && *idx.Unique {
			found = true
		}
	}
	if !found {
		t.Fatal("missing unique index")
	}
	if _, err := coll.InsertOne(ctx, bson.M{"externalKey": nil}); err != nil {
		t.Fatal(err)
	}
	if _, err := coll.InsertOne(ctx, bson.M{}); !mongo.IsDuplicateKeyError(err) {
		t.Fatal("includeNull must reserve missing and null", err)
	}
	if _, err := repo.Create(ctx, db, fixtureRecord("one", 1)); err != nil {
		t.Fatal(err)
	}
	one := records.Where(fields.ExternalKey.Eq("one"))
	if _, err := one.Update(ctx, fields.ExternalKey.Set("other")); err == nil {
		t.Fatal("immutable patch")
	}
	if _, err := records.Where().DeleteAll(ctx); err == nil {
		t.Fatal("empty destructive operation")
	}
	if _, err := one.Update(ctx, fields.Version.Set(2), fields.Version.Increment(1)); err == nil {
		t.Fatal("conflicting changes")
	}
	if _, err := records.InsertMissing(ctx, []record_fixture.MongoRecord{fixtureRecord("two", 1), fixtureRecord("two", 2)}); err == nil {
		t.Fatal("accepted duplicate batch")
	}
	if _, err := records.InsertMissing(ctx, []record_fixture.MongoRecord{fixtureRecord("two", 1), {}}); err == nil {
		t.Fatal("accepted missing key")
	}
	if r, err := one.Replace(ctx, fixtureRecord("different", 1), false); err != nil || r.MatchedCount != 0 {
		t.Fatal("immutable replacement", r, err)
	}
	rollback := errors.New("rollback")
	work := func(sc mongo.SessionContext) error {
		if err := mongorecord.Transaction(sc, db, func(mongo.SessionContext) error { return nil }); !errors.Is(err, mutation.ErrUnsupported) {
			t.Fatal("nested session", err)
		}
		var r record_fixture.MongoRecord
		if err := one.Project(record_fixture.Projection{Version: true}).One(sc, &r); err != nil || r.Version == nil || *r.Version != 1 || r.ExternalKey != nil {
			t.Fatal(r, err)
		}
		got, err := records.InsertMissing(sc, []record_fixture.MongoRecord{fixtureRecord("one", 99), fixtureRecord("two", 2)})
		if err != nil || len(got) != 1 || got[1].IsZero() {
			t.Fatal("insert-only batch", got, err)
		}
		guard := records.Where(fields.ExternalKey.Eq("one"), fields.Version.Eq(1))
		if res, err := guard.Replace(sc, fixtureRecord("one", 2), false); err != nil || res.MatchedCount != 1 {
			t.Fatal(res, err)
		}
		if res, err := guard.Replace(sc, fixtureRecord("one", 3), false); err != nil || res.MatchedCount != 0 {
			t.Fatal(res, err)
		}
		if res, err := records.Where(fields.ExternalKey.Eq("two")).Delete(sc); err != nil || res.DeletedCount != 1 {
			t.Fatal(res, err)
		}
		if _, err := repo.Create(sc, db, fixtureRecord("three", 3)); err != nil {
			return err
		}
		return nil
	}
	if err := mongorecord.Transaction(ctx, db, func(sc mongo.SessionContext) error {
		if err := work(sc); err != nil {
			return err
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if err := mongorecord.Transaction(ctx, db, work); err != nil {
		t.Fatal(err)
	}
	if n, err := coll.CountDocuments(ctx, bson.M{}); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	later := now.Add(time.Minute)
	row := fixtureRecord("history", 1)
	row.Comments = &[]task_comment.MongoRecord{{CreatedAt: &now}, {CreatedAt: &later}}
	if res, err := records.Where(fields.ExternalKey.Eq("history")).Replace(ctx, row, true); err != nil || res.UpsertedCount != 1 {
		t.Fatal(res, err)
	}
	if res, err := records.Where(fields.CommentsCreatedAt.Lte(now)).UpdateAll(ctx, fields.CommentsCreatedAt.PullThrough(now)); err != nil || res.ModifiedCount != 1 {
		t.Fatal(res, err)
	}
	var out record_fixture.MongoRecord
	if err := records.Where(fields.ExternalKey.Eq("history")).One(ctx, &out); err != nil || out.Comments == nil || len(*out.Comments) != 1 || !(*out.Comments)[0].CreatedAt.Equal(later) {
		t.Fatal(out, err)
	}
}
