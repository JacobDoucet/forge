package compatibility

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/task"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func scalarSearchValue[T any](value T) *T { return &value }

func TestLegacyMongoScalarSearchFilter(t *testing.T) {
	uri := os.Getenv("FORGE_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("FORGE_TEST_MONGO_URI not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	db := client.Database("forge_scalar_search_" + primitive.NewObjectID().Hex())
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := db.Drop(cleanup); err != nil {
			t.Errorf("drop fixture: %v", err)
		}
		if err := client.Disconnect(cleanup); err != nil {
			t.Errorf("disconnect fixture: %v", err)
		}
	})
	col := db.Collection("tasks")
	const first = "00000000000000000000000a"
	const second = "00000000000000000000000b"
	const empty = "00000000000000000000000c"
	const missing = "00000000000000000000000d"
	const explicitNull = "00000000000000000000000e"
	const text = "O'Reilly $1"
	fixtures := []any{
		bson.M{"_id": searchObjectID(t, first), "description": text, "counter32": int32(2)},
		bson.M{"_id": searchObjectID(t, second), "description": strings.ToLower(text), "counter32": int32(2)},
		bson.M{"_id": searchObjectID(t, empty), "description": "", "counter32": int32(0)},
		bson.M{"_id": searchObjectID(t, missing)},
		bson.M{"_id": searchObjectID(t, explicitNull), "description": nil, "counter32": nil},
	}
	if _, err := col.InsertMany(ctx, fixtures); err != nil {
		t.Fatal(err)
	}

	var nilMembers []string
	for _, tc := range []struct {
		name  string
		where task.WhereClause
		want  []string
	}{
		{"no filter", task.WhereClause{}, []string{first, second, empty, missing, explicitNull}},
		{"exact text", task.WhereClause{DescriptionEq: scalarSearchValue(text)}, []string{first}},
		{"empty string", task.WhereClause{DescriptionEq: scalarSearchValue("")}, []string{empty}},
		{"zero", task.WhereClause{Counter32Eq: scalarSearchValue(int32(0))}, []string{empty}},
		{"membership", task.WhereClause{DescriptionIn: scalarSearchValue([]string{text, ""})}, []string{first, empty}},
		{"empty membership", task.WhereClause{DescriptionIn: scalarSearchValue([]string{})}, nil},
		{"nil slice membership", task.WhereClause{DescriptionIn: &nilMembers}, nil},
		{"canonical ID", task.WhereClause{IdEq: scalarSearchValue(strings.ToUpper(first))}, []string{first}},
		{"canonical ID membership", task.WhereClause{IdIn: scalarSearchValue([]string{strings.ToUpper(first), missing})}, []string{first, missing}},
		{"same field conjunction", task.WhereClause{DescriptionEq: scalarSearchValue(text), DescriptionIn: scalarSearchValue([]string{""})}, nil},
		{"conjunction", task.WhereClause{DescriptionIn: scalarSearchValue([]string{text, ""}), Counter32Eq: scalarSearchValue(int32(0))}, []string{empty}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where, err := tc.where.ToMongoWhereClause()
			if err != nil {
				t.Fatal(err)
			}
			query, err := where.GetLookupQuery()
			if err != nil {
				t.Fatal(err)
			}
			cursor, err := col.Find(ctx, query, options.Find().SetProjection(bson.M{"_id": 1}).SetSort(bson.D{{Key: "_id", Value: 1}}))
			if err != nil {
				t.Fatal(err)
			}
			var rows []struct {
				ID primitive.ObjectID `bson:"_id"`
			}
			if err := cursor.All(ctx, &rows); err != nil {
				t.Fatal(err)
			}
			got := make([]string, 0, len(rows))
			for _, row := range rows {
				got = append(got, row.ID.Hex())
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func searchObjectID(t *testing.T, value string) primitive.ObjectID {
	t.Helper()
	id, err := primitive.ObjectIDFromHex(value)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
