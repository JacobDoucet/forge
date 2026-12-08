package compatibility

import (
	"context"
	"maps"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/coded_error"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_task_priority"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_reservation"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func scalarSearchValue[T any](value T) *T { return &value }

func TestLegacyMongoScalarSearchFilter(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	col := db.Collection("tasks")
	const first = "00000000000000000000000a"
	const second = "00000000000000000000000b"
	const empty = "00000000000000000000000c"
	const missing = "00000000000000000000000d"
	const explicitNull = "00000000000000000000000e"
	const text = "O'Reilly $1"
	start := time.Date(2026, time.December, 8, 9, 14, 2, 123000000, time.FixedZone("fixture", -5*60*60))
	end := start.Add(time.Millisecond)

	fixtures := []any{
		bson.M{"_id": searchObjectID(t, first), "description": text, "counter32": int32(2), "dueDate": start},
		bson.M{"_id": searchObjectID(t, second), "description": strings.ToLower(text), "counter32": int32(2), "dueDate": end},
		bson.M{"_id": searchObjectID(t, empty), "description": "", "counter32": int32(0)},
		bson.M{"_id": searchObjectID(t, missing)},
		bson.M{"_id": searchObjectID(t, explicitNull), "description": nil, "counter32": nil, "dueDate": nil},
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

		{"canonical ID exists", task.WhereClause{IdExists: scalarSearchValue(true)}, []string{first, second, empty, missing, explicitNull}},
		{"canonical ID missing", task.WhereClause{IdExists: scalarSearchValue(false)}, nil},
		{"canonical ID membership", task.WhereClause{IdIn: scalarSearchValue([]string{strings.ToUpper(first), missing})}, []string{first, missing}},
		{"inequality includes absence", task.WhereClause{DescriptionNe: scalarSearchValue(text)}, []string{second, empty, missing, explicitNull}},
		{"zero inequality", task.WhereClause{Counter32Ne: scalarSearchValue(int32(0))}, []string{first, second, missing, explicitNull}},
		{"negative membership", task.WhereClause{DescriptionNin: scalarSearchValue([]string{text, ""})}, []string{second, missing, explicitNull}},
		{"empty negative membership", task.WhereClause{DescriptionNin: scalarSearchValue([]string{})}, []string{first, second, empty, missing, explicitNull}},
		{"nil slice negative membership", task.WhereClause{DescriptionNin: &nilMembers}, []string{first, second, empty, missing, explicitNull}},
		{"canonical ID negative membership", task.WhereClause{IdNin: scalarSearchValue([]string{strings.ToUpper(first), missing})}, []string{second, empty, explicitNull}},
		{"negative conjunction on one field", task.WhereClause{DescriptionNe: scalarSearchValue(text), DescriptionIn: scalarSearchValue([]string{text, ""})}, []string{empty}},

		{"inclusive zero and exclusive upper bound", task.WhereClause{Counter32Gte: scalarSearchValue(int32(0)), Counter32Lt: scalarSearchValue(int32(2))}, []string{empty}},
		{"exclusive zero and inclusive upper bound", task.WhereClause{Counter32Gt: scalarSearchValue(int32(0)), Counter32Lte: scalarSearchValue(int32(2))}, []string{first, second}},
		{"binary text order", task.WhereClause{DescriptionGt: scalarSearchValue(""), DescriptionLt: scalarSearchValue("o'")}, []string{first}},
		{"normalized timestamp range", task.WhereClause{DueDateGt: scalarSearchValue(start.Add(900 * time.Microsecond)), DueDateLte: scalarSearchValue(end.Add(900 * time.Microsecond))}, []string{second}},
		{"same field conjunction", task.WhereClause{DescriptionEq: scalarSearchValue(text), DescriptionIn: scalarSearchValue([]string{""})}, nil},
		{"conjunction", task.WhereClause{DescriptionIn: scalarSearchValue([]string{text, ""}), Counter32Eq: scalarSearchValue(int32(0))}, []string{empty}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := searchMongoFixtureIDs(t, ctx, col, tc.where)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func searchMongoFixtureIDs(t *testing.T, ctx context.Context, col *mongo.Collection, where task.WhereClause) []string {
	t.Helper()

	mongoWhere, err := where.ToMongoWhereClause()
	if err != nil {
		t.Fatal(err)
	}
	query, err := mongoWhere.GetLookupQuery()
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
	return got
}

func searchObjectID(t *testing.T, value string) primitive.ObjectID {
	t.Helper()
	id, err := primitive.ObjectIDFromHex(value)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func scalarSearchMongoFixture(t *testing.T, ctx context.Context) *mongo.Database {
	t.Helper()
	uri := os.Getenv("FORGE_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("FORGE_TEST_MONGO_URI not configured")
	}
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
	return db
}

func TestLegacyMongoScalarSearchOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	const missing = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const lowTitle = "000000000000000000000004"
	const highTitle = "000000000000000000000005"
	const last = "000000000000000000000006"
	fixtures := []any{
		bson.M{"_id": searchObjectID(t, last), "title": "last", "status": "pending", "assigneeId": "z"},
		bson.M{"_id": searchObjectID(t, highTitle), "title": "Zulu", "status": "pending", "assigneeId": "A"},
		bson.M{"_id": searchObjectID(t, lowTitle), "title": "Alpha", "status": "pending", "assigneeId": "A"},
		bson.M{"_id": searchObjectID(t, empty), "title": "empty", "status": "pending", "assigneeId": ""},
		bson.M{"_id": searchObjectID(t, missing), "title": "missing", "status": "pending"},
	}
	if _, err := db.Collection("tasks").InsertMany(ctx, fixtures); err != nil {
		t.Fatal(err)
	}

	client := task_api.NewMongoBackedClient(db)
	projection := task_api.NewProjection(false)
	projection.Id = true
	projection.AssigneeId = true
	projection.Title = true
	actor := permissions.NewSuperActor()
	for _, tc := range []struct {
		name               string
		sort               task.SortParams
		limit, skip, total int
		where              task.WhereClause
		want               []string
	}{
		{"ascending then descending", task.SortParams{AssigneeId: 2, Title: -3}, 5, 0, 5, task.WhereClause{}, []string{missing, empty, highTitle, lowTitle, last}},
		{"descending then ascending", task.SortParams{AssigneeId: -2, Title: 3}, 5, 0, 5, task.WhereClause{}, []string{last, lowTitle, highTitle, empty, missing}},
		{"offset in ascending order", task.SortParams{AssigneeId: 2, Title: -3}, 2, 2, 5, task.WhereClause{}, []string{highTitle, lowTitle}},
		{"offset in descending order", task.SortParams{AssigneeId: -2, Title: 3}, 2, 1, 5, task.WhereClause{}, []string{lowTitle, highTitle}},
		{"offset past matching rows", task.SortParams{AssigneeId: 2, Title: -3}, 2, 5, 5, task.WhereClause{}, nil},
		{"filtered count before offset", task.SortParams{AssigneeId: 2, Title: -3}, 1, 1, 2, task.WhereClause{AssigneeIdEq: scalarSearchValue("A")}, []string{lowTitle}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, _, err := client.Search(ctx, actor, tc.where, task_api.QueryOptions{Projection: &projection, Sort: tc.sort, Limit: tc.limit, Skip: tc.skip})
			if err != nil {
				t.Fatal(err)
			}
			ids := make([]string, 0, len(page.Data))
			for _, row := range page.Data {
				ids = append(ids, row.Id)
			}
			if !slices.Equal(ids, tc.want) || page.Total != tc.total || page.Skip != tc.skip {
				t.Fatalf("ordered row IDs %v, total=%d, skip=%d, want %v, %d, %d", ids, page.Total, page.Skip, tc.want, tc.total, tc.skip)
			}
		})
	}
}

func TestLegacyMongoNestedTextFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	col := scalarSearchMongoFixture(t, ctx).Collection("tasks")

	const missingDocument = "000000000000000000000001"
	const missingLeaf = "000000000000000000000002"
	const explicitNull = "000000000000000000000003"
	const emptyText = "000000000000000000000004"
	const match = "000000000000000000000005"
	const other = "000000000000000000000006"
	const nullAncestor = "000000000000000000000007"
	const literal = "O'Reilly $3"
	embedded := func(value any) bson.M {
		return bson.M{"detail": bson.M{"text": value}}
	}
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, missingDocument)},
		bson.M{"_id": searchObjectID(t, missingLeaf), "reservation": bson.M{"detail": bson.M{}}},
		bson.M{"_id": searchObjectID(t, explicitNull), "reservation": embedded(nil)},
		bson.M{"_id": searchObjectID(t, emptyText), "reservation": embedded("")},
		bson.M{"_id": searchObjectID(t, match), "reservation": embedded(literal)},
		bson.M{"_id": searchObjectID(t, other), "reservation": embedded(strings.ToLower(literal))},
		bson.M{"_id": searchObjectID(t, nullAncestor), "reservation": bson.M{"detail": nil}},
	}); err != nil {
		t.Fatal(err)
	}

	nested := func(leaf task_comment.WhereClause) task.WhereClause {
		return task.WhereClause{Reservation: &task_reservation.WhereClause{Detail: &leaf}}
	}
	var nilList []string
	rootAndNested := nested(task_comment.WhereClause{TextIn: scalarSearchValue([]string{literal, ""})})
	rootAndNested.IdEq = scalarSearchValue(emptyText)
	for _, tc := range []struct {
		name  string
		where task.WhereClause
		want  []string
	}{
		{"empty embedded clause", task.WhereClause{Reservation: &task_reservation.WhereClause{}}, []string{missingDocument, missingLeaf, explicitNull, emptyText, match, other, nullAncestor}},
		{"equality", nested(task_comment.WhereClause{TextEq: scalarSearchValue(literal)}), []string{match}},
		{"membership", nested(task_comment.WhereClause{TextIn: scalarSearchValue([]string{literal, ""})}), []string{emptyText, match}},
		{"same-leaf conjunction", nested(task_comment.WhereClause{TextEq: scalarSearchValue(literal), TextIn: scalarSearchValue([]string{literal, ""})}), []string{match}},
		{"contradictory same-leaf conjunction", nested(task_comment.WhereClause{TextEq: scalarSearchValue(literal), TextIn: scalarSearchValue([]string{""})}), nil},
		{"empty list", nested(task_comment.WhereClause{TextIn: scalarSearchValue([]string{})}), nil},
		{"nil list", nested(task_comment.WhereClause{TextIn: &nilList}), nil},

		{"inequality includes absent and null", nested(task_comment.WhereClause{TextNe: scalarSearchValue(literal)}), []string{missingDocument, missingLeaf, explicitNull, emptyText, other, nullAncestor}},
		{"negative membership", nested(task_comment.WhereClause{TextNin: scalarSearchValue([]string{literal, ""})}), []string{missingDocument, missingLeaf, explicitNull, other, nullAncestor}},
		{"nil negative membership", nested(task_comment.WhereClause{TextNin: &nilList}), []string{missingDocument, missingLeaf, explicitNull, emptyText, match, other, nullAncestor}},
		{"empty negative membership", nested(task_comment.WhereClause{TextNin: scalarSearchValue([]string{})}), []string{missingDocument, missingLeaf, explicitNull, emptyText, match, other, nullAncestor}},
		{"binary lower bound", nested(task_comment.WhereClause{TextGt: scalarSearchValue(literal)}), []string{other}},
		{"inclusive lower bound", nested(task_comment.WhereClause{TextGte: scalarSearchValue(literal)}), []string{match, other}},
		{"binary upper bound includes empty text", nested(task_comment.WhereClause{TextLt: scalarSearchValue(literal)}), []string{emptyText}},
		{"inclusive upper bound", nested(task_comment.WhereClause{TextLte: scalarSearchValue(literal)}), []string{emptyText, match}},
		{"conjunctive range", nested(task_comment.WhereClause{TextGt: scalarSearchValue(""), TextLte: scalarSearchValue(literal)}), []string{match}},
		{"range and negative membership", nested(task_comment.WhereClause{TextGte: scalarSearchValue(literal), TextNin: scalarSearchValue([]string{literal})}), []string{other}},
		{"contradictory range", nested(task_comment.WhereClause{TextGt: scalarSearchValue(literal), TextLte: scalarSearchValue(literal)}), nil},

		{"present includes explicit null", nested(task_comment.WhereClause{TextExists: scalarSearchValue(true)}), []string{explicitNull, emptyText, match, other}},
		{"missing excludes explicit null", nested(task_comment.WhereClause{TextExists: scalarSearchValue(false)}), []string{missingDocument, missingLeaf, nullAncestor}},
		{"present and equal", nested(task_comment.WhereClause{TextExists: scalarSearchValue(true), TextEq: scalarSearchValue(literal)}), []string{match}},
		{"missing and equal", nested(task_comment.WhereClause{TextExists: scalarSearchValue(false), TextEq: scalarSearchValue(literal)}), nil},
		{"root and nested conjunction", rootAndNested, []string{emptyText}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := searchMongoFixtureIDs(t, ctx, col, tc.where)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLegacyMongoNativeArrayFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	col := scalarSearchMongoFixture(t, ctx).Collection("tasks")
	const missing = "000000000000000000000001"
	const explicitNull = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const zero = "000000000000000000000004"
	const repeated = "000000000000000000000005"
	const nonempty = "000000000000000000000006"
	const literal = "O'Reilly $2"
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, missing), "requiredTags": bson.A{}},
		bson.M{"_id": searchObjectID(t, explicitNull), "requiredTags": bson.A{""}, "tags": nil},
		bson.M{"_id": searchObjectID(t, empty), "requiredTags": bson.A{""}, "tags": bson.A{}},
		bson.M{"_id": searchObjectID(t, zero), "requiredTags": bson.A{}, "tags": bson.A{""}},
		bson.M{"_id": searchObjectID(t, repeated), "requiredTags": bson.A{""}, "tags": bson.A{"same", "same"}},
		bson.M{"_id": searchObjectID(t, nonempty), "requiredTags": bson.A{"value"}, "tags": bson.A{literal, "zulu"}},
	}); err != nil {
		t.Fatal(err)
	}

	var nilList []string
	for _, tc := range []struct {
		name  string
		where task.WhereClause
		want  []string
	}{
		{"optional empty", task.WhereClause{TagsEmpty: scalarSearchValue(true)}, []string{missing, explicitNull, empty}},
		{"optional nonempty", task.WhereClause{TagsEmpty: scalarSearchValue(false)}, []string{zero, repeated, nonempty}},
		{"required empty", task.WhereClause{RequiredTagsEmpty: scalarSearchValue(true)}, []string{missing, zero}},
		{"required nonempty", task.WhereClause{RequiredTagsEmpty: scalarSearchValue(false)}, []string{explicitNull, empty, repeated, nonempty}},
		{"combined", task.WhereClause{RequiredTagsEmpty: scalarSearchValue(false), TagsEmpty: scalarSearchValue(true)}, []string{explicitNull, empty}},

		{"literal text equality", task.WhereClause{TagsEq: scalarSearchValue(literal)}, []string{nonempty}},
		{"case differs", task.WhereClause{TagsEq: scalarSearchValue(strings.ToLower(literal))}, nil},
		{"empty string is an element", task.WhereClause{TagsEq: scalarSearchValue("")}, []string{zero}},
		{"duplicates still match once", task.WhereClause{TagsEq: scalarSearchValue("same")}, []string{repeated}},
		{"negative includes absent and empty", task.WhereClause{TagsNe: scalarSearchValue("same")}, []string{missing, explicitNull, empty, zero, nonempty}},
		{"same field equality and inequality", task.WhereClause{TagsEq: scalarSearchValue(literal), TagsNe: scalarSearchValue("same")}, []string{nonempty}},
		{"same field contradiction", task.WhereClause{TagsEq: scalarSearchValue("same"), TagsNe: scalarSearchValue("same")}, nil},

		{"array overlap", task.WhereClause{TagsIn: scalarSearchValue([]string{"same", literal})}, []string{repeated, nonempty}},
		{"negative array overlap", task.WhereClause{TagsNin: scalarSearchValue([]string{"same", literal})}, []string{missing, explicitNull, empty, zero}},
		{"duplicate membership operands", task.WhereClause{TagsIn: scalarSearchValue([]string{"same", "same"})}, []string{repeated}},
		{"empty string membership", task.WhereClause{TagsIn: scalarSearchValue([]string{""})}, []string{zero}},
		{"membership remains case-sensitive", task.WhereClause{TagsIn: scalarSearchValue([]string{strings.ToLower(literal)})}, nil},
		{"empty membership", task.WhereClause{TagsIn: scalarSearchValue([]string{})}, nil},
		{"nil membership", task.WhereClause{TagsIn: &nilList}, nil},
		{"empty negative membership", task.WhereClause{TagsNin: scalarSearchValue([]string{})}, []string{missing, explicitNull, empty, zero, repeated, nonempty}},
		{"nil negative membership", task.WhereClause{TagsNin: &nilList}, []string{missing, explicitNull, empty, zero, repeated, nonempty}},
		{"negative membership with emptiness", task.WhereClause{TagsEmpty: scalarSearchValue(true), TagsNin: scalarSearchValue([]string{"same"})}, []string{missing, explicitNull, empty}},
		{"contradictory membership", task.WhereClause{TagsIn: scalarSearchValue([]string{"same"}), TagsNin: scalarSearchValue([]string{"same"})}, nil},

		{"separate text bounds match different elements", task.WhereClause{TagsGt: scalarSearchValue("y"), TagsLt: scalarSearchValue("a")}, []string{nonempty}},
		{"inclusive text zero bounds", task.WhereClause{TagsGte: scalarSearchValue(""), TagsLte: scalarSearchValue("")}, []string{zero}},
		{"binary text order excludes lowercase", task.WhereClause{TagsGt: scalarSearchValue(""), TagsLt: scalarSearchValue("a")}, []string{nonempty}},
		{"array bound with equality", task.WhereClause{TagsGte: scalarSearchValue("zulu"), TagsEq: scalarSearchValue(literal)}, []string{nonempty}},
		{"ID outside list filter", task.WhereClause{IdEq: scalarSearchValue(zero), TagsEmpty: scalarSearchValue(true)}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := searchMongoFixtureIDs(t, ctx, col, tc.where)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLegacyMongoEmbeddedListEmptiness(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	col := scalarSearchMongoFixture(t, ctx).Collection("tasks")
	const missing = "000000000000000000000001"
	const null = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const single = "000000000000000000000004"
	const repeated = "000000000000000000000005"
	comment := bson.M{"text": "", "authorId": "worker"}
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, missing)},
		bson.M{"_id": searchObjectID(t, null), "comments": nil},
		bson.M{"_id": searchObjectID(t, empty), "comments": bson.A{}},
		bson.M{"_id": searchObjectID(t, single), "comments": bson.A{comment}},
		bson.M{"_id": searchObjectID(t, repeated), "comments": bson.A{comment, comment}},
	}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		where task.WhereClause
		want  []string
	}{
		{"empty includes absence", task.WhereClause{CommentsEmpty: scalarSearchValue(true)}, []string{missing, null, empty}},
		{"nonempty includes repeated documents", task.WhereClause{CommentsEmpty: scalarSearchValue(false)}, []string{single, repeated}},
		{"root and empty", task.WhereClause{IdEq: scalarSearchValue(empty), CommentsEmpty: scalarSearchValue(true)}, []string{empty}},
		{"contradictory root and empty", task.WhereClause{IdEq: scalarSearchValue(single), CommentsEmpty: scalarSearchValue(true)}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := searchMongoFixtureIDs(t, ctx, col, tc.where)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLegacyMongoNestedBooleanFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	col := scalarSearchMongoFixture(t, ctx).Collection("tasks")
	const absent = "000000000000000000000001"
	const missing = "000000000000000000000002"
	const explicitNull = "000000000000000000000003"
	const falseValue = "000000000000000000000004"
	const trueValue = "000000000000000000000005"
	const wrongType = "000000000000000000000006"
	const nullAncestor = "000000000000000000000007"
	embedded := func(value any) bson.M {
		return bson.M{"detail": bson.M{"reviewed": value}}
	}
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, missing), "reservation": bson.M{"detail": bson.M{}}},
		bson.M{"_id": searchObjectID(t, explicitNull), "reservation": embedded(nil)},
		bson.M{"_id": searchObjectID(t, falseValue), "reservation": embedded(false)},
		bson.M{"_id": searchObjectID(t, trueValue), "reservation": embedded(true)},
		bson.M{"_id": searchObjectID(t, wrongType), "reservation": embedded("true")},
		bson.M{"_id": searchObjectID(t, nullAncestor), "reservation": bson.M{"detail": nil}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		leaf task_comment.WhereClause
		want []string
	}{
		{"equal false", task_comment.WhereClause{ReviewedEq: scalarSearchValue(false)}, []string{falseValue}},
		{"equal true", task_comment.WhereClause{ReviewedEq: scalarSearchValue(true)}, []string{trueValue}},
		{"not equal true", task_comment.WhereClause{ReviewedNe: scalarSearchValue(true)}, []string{absent, missing, explicitNull, falseValue, wrongType, nullAncestor}},
		{"membership", task_comment.WhereClause{ReviewedIn: scalarSearchValue([]bool{false, true})}, []string{falseValue, trueValue}},
		{"negative membership", task_comment.WhereClause{ReviewedNin: scalarSearchValue([]bool{false, true})}, []string{absent, missing, explicitNull, wrongType, nullAncestor}},
		{"empty membership", task_comment.WhereClause{ReviewedIn: scalarSearchValue([]bool{})}, nil},
		{"empty negative membership", task_comment.WhereClause{ReviewedNin: scalarSearchValue([]bool{})}, []string{absent, missing, explicitNull, falseValue, trueValue, wrongType, nullAncestor}},
		{"greater", task_comment.WhereClause{ReviewedGt: scalarSearchValue(false)}, []string{trueValue}},
		{"less", task_comment.WhereClause{ReviewedLt: scalarSearchValue(true)}, []string{falseValue}},
		{"combined inclusive bounds", task_comment.WhereClause{ReviewedGte: scalarSearchValue(false), ReviewedLte: scalarSearchValue(false)}, []string{falseValue}},
		{"presence includes null and wrong type", task_comment.WhereClause{ReviewedExists: scalarSearchValue(true)}, []string{explicitNull, falseValue, trueValue, wrongType}},
		{"missing excludes null and wrong type", task_comment.WhereClause{ReviewedExists: scalarSearchValue(false)}, []string{absent, missing, nullAncestor}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := task.WhereClause{Reservation: &task_reservation.WhereClause{Detail: &tc.leaf}}
			got := searchMongoFixtureIDs(t, ctx, col, where)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLegacyMongoNestedIntegerFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	col := scalarSearchMongoFixture(t, ctx).Collection("tasks")
	const absent = "000000000000000000000001"
	const missing = "000000000000000000000002"
	const explicitNull = "000000000000000000000003"
	const zero = "000000000000000000000004"
	const precise = "000000000000000000000005"
	const adjacent = "000000000000000000000006"
	const wrongType = "000000000000000000000007"
	const maximum = "000000000000000000000008"
	const minimum = "000000000000000000000009"
	const exact = int64(9007199254740993)
	embedded := func(fields bson.M) bson.M { return bson.M{"detail": fields} }
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, missing), "reservation": embedded(bson.M{})},
		bson.M{"_id": searchObjectID(t, explicitNull), "reservation": embedded(bson.M{"sequence": nil, "signedRank": nil})},
		bson.M{"_id": searchObjectID(t, zero), "reservation": embedded(bson.M{"sequence": int64(0), "signedRank": int32(-1 << 31)})},
		bson.M{"_id": searchObjectID(t, precise), "reservation": embedded(bson.M{"sequence": exact, "signedRank": int32(1<<31 - 1)})},
		bson.M{"_id": searchObjectID(t, adjacent), "reservation": embedded(bson.M{"sequence": exact - 1, "signedRank": int32(0)})},
		bson.M{"_id": searchObjectID(t, wrongType), "reservation": embedded(bson.M{"sequence": "0", "signedRank": "0"})},
		bson.M{"_id": searchObjectID(t, maximum), "reservation": embedded(bson.M{"sequence": int64(1<<63 - 1)})},
		bson.M{"_id": searchObjectID(t, minimum), "reservation": embedded(bson.M{"sequence": int64(-1 << 63)})},
	}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		leaf task_comment.WhereClause
		want []string
	}{
		{"exact above float precision", task_comment.WhereClause{SequenceEq: scalarSearchValue(exact)}, []string{precise}},
		{"zero rejects a string", task_comment.WhereClause{SequenceEq: scalarSearchValue(int64(0))}, []string{zero}},
		{"signed int64 minimum", task_comment.WhereClause{SequenceEq: scalarSearchValue(int64(-1 << 63))}, []string{minimum}},
		{"signed int64 maximum", task_comment.WhereClause{SequenceEq: scalarSearchValue(int64(1<<63 - 1))}, []string{maximum}},
		{"exclusive comparison preserves precision", task_comment.WhereClause{SequenceGt: scalarSearchValue(exact - 1), SequenceLte: scalarSearchValue(exact)}, []string{precise}},
		{"negative membership includes absences", task_comment.WhereClause{SequenceNin: scalarSearchValue([]int64{0, exact})}, []string{absent, missing, explicitNull, adjacent, wrongType, maximum, minimum}},
		{"int32 signed bounds", task_comment.WhereClause{SignedRankIn: scalarSearchValue([]int32{-1 << 31, 1<<31 - 1})}, []string{zero, precise}},
		{"int32 upper bound excludes missing", task_comment.WhereClause{SignedRankLt: scalarSearchValue(int32(1))}, []string{zero, adjacent}},
		{"raw presence includes null and wrong type", task_comment.WhereClause{SequenceExists: scalarSearchValue(true)}, []string{explicitNull, zero, precise, adjacent, wrongType, maximum, minimum}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := task.WhereClause{Reservation: &task_reservation.WhereClause{Detail: &tc.leaf}}
			got := searchMongoFixtureIDs(t, ctx, col, where)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLegacyMongoNestedEnumFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	col := scalarSearchMongoFixture(t, ctx).Collection("tasks")
	const noRoot = "000000000000000000000001"
	const noLeaf = "000000000000000000000002"
	const null = "000000000000000000000003"
	const lower = "000000000000000000000004"
	const higher = "000000000000000000000005"
	const wrongType = "000000000000000000000006"
	embedded := func(value any) bson.M { return bson.M{"detail": bson.M{"reviewPriority": value}} }
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, noRoot)},
		bson.M{"_id": searchObjectID(t, noLeaf), "reservation": bson.M{"detail": bson.M{}}},
		bson.M{"_id": searchObjectID(t, null), "reservation": embedded(nil)},
		bson.M{"_id": searchObjectID(t, lower), "reservation": embedded(enum_task_priority.Low)},
		bson.M{"_id": searchObjectID(t, higher), "reservation": embedded(enum_task_priority.Medium)},
		bson.M{"_id": searchObjectID(t, wrongType), "reservation": embedded(42)},
	}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		leaf task_comment.WhereClause
		want []string
	}{
		{"equality", task_comment.WhereClause{ReviewPriorityEq: scalarSearchValue(enum_task_priority.Low)}, []string{lower}},
		{"inequality", task_comment.WhereClause{ReviewPriorityNe: scalarSearchValue(enum_task_priority.Low)}, []string{noRoot, noLeaf, null, higher, wrongType}},
		{"membership", task_comment.WhereClause{ReviewPriorityIn: scalarSearchValue([]enum_task_priority.Value{enum_task_priority.Medium, enum_task_priority.Low})}, []string{lower, higher}},
		{"negative membership", task_comment.WhereClause{ReviewPriorityNin: scalarSearchValue([]enum_task_priority.Value{enum_task_priority.Medium, enum_task_priority.Low})}, []string{noRoot, noLeaf, null, wrongType}},
		{"empty negative membership", task_comment.WhereClause{ReviewPriorityNin: scalarSearchValue([]enum_task_priority.Value{})}, []string{noRoot, noLeaf, null, lower, higher, wrongType}},
		{"ordered greater", task_comment.WhereClause{ReviewPriorityGt: scalarSearchValue(enum_task_priority.Low)}, []string{higher}},
		{"ordered less", task_comment.WhereClause{ReviewPriorityLt: scalarSearchValue(enum_task_priority.Medium)}, []string{lower}},
		{"inclusive bounds", task_comment.WhereClause{ReviewPriorityGte: scalarSearchValue(enum_task_priority.Low), ReviewPriorityLte: scalarSearchValue(enum_task_priority.Low)}, []string{lower}},
		{"raw presence", task_comment.WhereClause{ReviewPriorityExists: scalarSearchValue(true)}, []string{null, lower, higher, wrongType}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := task.WhereClause{Reservation: &task_reservation.WhereClause{Detail: &tc.leaf}}
			got := searchMongoFixtureIDs(t, ctx, col, where)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLegacyMongoNestedTimestampFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	col := scalarSearchMongoFixture(t, ctx).Collection("tasks")
	const absent = "000000000000000000000001"
	const missing = "000000000000000000000002"
	const explicitNull = "000000000000000000000003"
	const before = "000000000000000000000004"
	const epoch = "000000000000000000000005"
	const after = "000000000000000000000006"
	const wrongType = "000000000000000000000007"
	const leap = "000000000000000000000008"
	beforeTime := time.Unix(-1, 999999999).In(time.FixedZone("west", -5*3600))
	epochTime := time.UnixMilli(0).UTC()
	afterTime := time.UnixMilli(1).UTC()
	leapTime := time.Date(2000, 2, 29, 0, 0, 0, 0, time.UTC)
	embedded := func(value any) bson.M { return bson.M{"detail": bson.M{"createdAt": value}} }
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, missing), "reservation": bson.M{"detail": bson.M{}}},
		bson.M{"_id": searchObjectID(t, explicitNull), "reservation": embedded(nil)},
		bson.M{"_id": searchObjectID(t, before), "reservation": embedded(beforeTime)},
		bson.M{"_id": searchObjectID(t, epoch), "reservation": embedded(epochTime)},
		bson.M{"_id": searchObjectID(t, after), "reservation": embedded(afterTime)},
		bson.M{"_id": searchObjectID(t, wrongType), "reservation": embedded(0)},
		bson.M{"_id": searchObjectID(t, leap), "reservation": embedded(leapTime)},
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		leaf task_comment.WhereClause
		want []string
	}{
		{"offset and truncation before epoch", task_comment.WhereClause{CreatedAtEq: scalarSearchValue(beforeTime)}, []string{before}},
		{"numeric value does not match epoch", task_comment.WhereClause{CreatedAtEq: scalarSearchValue(epochTime)}, []string{epoch}},
		{"leap date", task_comment.WhereClause{CreatedAtEq: scalarSearchValue(leapTime)}, []string{leap}},
		{"exclusive upper limit", task_comment.WhereClause{CreatedAtLt: scalarSearchValue(epochTime)}, []string{before}},
		{"conjunctive bounds", task_comment.WhereClause{CreatedAtGte: scalarSearchValue(epochTime), CreatedAtLt: scalarSearchValue(afterTime)}, []string{epoch}},
		{"membership", task_comment.WhereClause{CreatedAtIn: scalarSearchValue([]time.Time{beforeTime, afterTime})}, []string{before, after}},
		{"negative membership", task_comment.WhereClause{CreatedAtNin: scalarSearchValue([]time.Time{beforeTime, afterTime})}, []string{absent, missing, explicitNull, epoch, wrongType, leap}},
		{"raw presence", task_comment.WhereClause{CreatedAtExists: scalarSearchValue(true)}, []string{explicitNull, before, epoch, after, wrongType, leap}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := task.WhereClause{Reservation: &task_reservation.WhereClause{Detail: &tc.leaf}}
			got := searchMongoFixtureIDs(t, ctx, col, where)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLegacyMongoScalarMapSearchProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const populated = "000000000000000000000003"
	const exact = int64(9007199254740993)
	if _, err := db.Collection("tasks").InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, empty), "countersByName": bson.M{}},
		bson.M{"_id": searchObjectID(t, populated), "countersByName": bson.M{"null": nil, "exact": exact}},
	}); err != nil {
		t.Fatal(err)
	}
	client := task_api.NewMongoBackedClient(db)
	actor := permissions.NewSuperActor()
	projection := task_api.NewProjection(false)
	projection.Id, projection.CountersByName = true, true
	result, visible, err := client.Search(ctx, actor, task.WhereClause{}, task_api.QueryOptions{Projection: &projection})
	if err != nil || result.Total != 3 || len(result.Data) != 3 || !visible.CountersByName {
		t.Fatalf("map Search returned %+v, %+v, %v", result, visible, err)
	}
	byID := make(map[string]map[string]int64, len(result.Data))
	for _, row := range result.Data {
		byID[row.Id] = row.CountersByName
	}
	if _, ok := byID[absent]; !ok || byID[absent] != nil || byID[empty] == nil || len(byID[empty]) != 0 ||
		!maps.Equal(byID[populated], map[string]int64{"null": 0, "exact": exact}) {
		t.Fatalf("unexpected scalar map shape: %+v", byID)
	}
}

func TestLegacyMongoDirectDocumentSearchProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	const absent = "000000000000000000000001"
	const explicitNull = "000000000000000000000002"
	const present = "000000000000000000000003"
	if _, err := db.Collection("tasks").InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, explicitNull), "reservation": bson.M{"attemptId": nil}},
		bson.M{"_id": searchObjectID(t, present), "reservation": bson.M{"attemptId": "attempt", "detail": bson.M{"text": "unselected"}}},
	}); err != nil {
		t.Fatal(err)
	}
	client := task_api.NewMongoBackedClient(db)
	projection := task_api.NewProjection(false)
	projection.Id, projection.Reservation, projection.ReservationFields.AttemptId = true, true, true
	result, visible, err := client.Search(ctx, permissions.NewSuperActor(), task.WhereClause{}, task_api.QueryOptions{Projection: &projection})
	if err != nil || result.Total != 3 || len(result.Data) != 3 || !visible.Reservation ||
		!visible.ReservationFields.AttemptId || visible.ReservationFields.Detail {
		t.Fatalf("document Search returned %+v, %+v, %v", result, visible, err)
	}
	byID := make(map[string]string, len(result.Data))
	for _, row := range result.Data {
		byID[row.Id] = row.Reservation.AttemptId
		if row.Reservation.Detail.Text != "" {
			t.Fatalf("unselected nested member appeared in result: %+v", row.Reservation)
		}
	}
	if value, ok := byID[absent]; !ok || value != "" {
		t.Fatalf("absent document has wrong public value: %+v", byID)
	}
	if value, ok := byID[explicitNull]; !ok || value != "" || byID[present] != "attempt" {
		t.Fatalf("projected document values changed: %+v", byID)
	}
}

func TestLegacyMongoNestedDocumentSearchProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	const missing = "000000000000000000000001"
	const nullParent = "000000000000000000000002"
	const present = "000000000000000000000003"
	if _, err := db.Collection("tasks").InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, missing)},
		bson.M{"_id": searchObjectID(t, nullParent), "reservation": bson.M{"detail": nil}},
		bson.M{"_id": searchObjectID(t, present), "reservation": bson.M{"attemptId": "unselected", "detail": bson.M{"text": "visible"}}},
	}); err != nil {
		t.Fatal(err)
	}
	projection := task_api.NewProjection(false)
	projection.Id, projection.Reservation, projection.ReservationFields.Detail = true, true, true
	projection.ReservationFields.DetailFields.Text = true
	client := task_api.NewMongoBackedClient(db)
	result, visible, err := client.Search(ctx, permissions.NewSuperActor(), task.WhereClause{}, task_api.QueryOptions{Projection: &projection})
	if err != nil || result.Total != 3 || len(result.Data) != 3 || visible != projection {
		t.Fatalf("nested MongoDB Search returned %+v, %+v, %v", result, visible, err)
	}
	want := map[string]string{missing: "", nullParent: "", present: "visible"}
	for _, row := range result.Data {
		if text, ok := want[row.Id]; !ok || row.Reservation.Detail.Text != text || row.Reservation.AttemptId != "" {
			t.Fatalf("nested MongoDB Search returned wrong projected values: %+v", row)
		}
		delete(want, row.Id)
	}
}

func TestLegacyMongoNestedListEmptiness(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	col := scalarSearchMongoFixture(t, ctx).Collection("tasks")
	const missingParent = "000000000000000000000001"
	const nullParent = "000000000000000000000002"
	const missingList = "000000000000000000000003"
	const nullList = "000000000000000000000004"
	const emptyList = "000000000000000000000005"
	const populated = "000000000000000000000006"
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, missingParent)},
		bson.M{"_id": searchObjectID(t, nullParent), "reservation": nil},
		bson.M{"_id": searchObjectID(t, missingList), "reservation": bson.M{}},
		bson.M{"_id": searchObjectID(t, nullList), "reservation": bson.M{"labels": nil, "comments": nil}},
		bson.M{"_id": searchObjectID(t, emptyList), "reservation": bson.M{"labels": bson.A{}, "comments": bson.A{}}},
		bson.M{"_id": searchObjectID(t, populated), "reservation": bson.M{"labels": bson.A{"", ""}, "comments": bson.A{bson.M{"text": "value"}}}},
	}); err != nil {
		t.Fatal(err)
	}
	empty := []string{missingParent, nullParent, missingList, nullList, emptyList}
	for _, tc := range []struct {
		name        string
		reservation task_reservation.WhereClause
		want        []string
	}{
		{"scalar empty", task_reservation.WhereClause{LabelsEmpty: scalarSearchValue(true)}, empty},
		{"scalar nonempty", task_reservation.WhereClause{LabelsEmpty: scalarSearchValue(false)}, []string{populated}},
		{"document empty", task_reservation.WhereClause{CommentsEmpty: scalarSearchValue(true)}, empty},
		{"document nonempty", task_reservation.WhereClause{CommentsEmpty: scalarSearchValue(false)}, []string{populated}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := searchMongoFixtureIDs(t, ctx, col, task.WhereClause{Reservation: &tc.reservation})
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLegacyMongoNestedScalarCollectionProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	const absent = "000000000000000000000001"
	const null = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const present = "000000000000000000000004"
	const exact = int64(9007199254740993)
	if _, err := db.Collection("tasks").InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, null), "reservation": bson.M{"labels": nil, "countersByName": nil}},
		bson.M{"_id": searchObjectID(t, empty), "reservation": bson.M{"labels": bson.A{}, "countersByName": bson.M{}}},
		bson.M{"_id": searchObjectID(t, present), "reservation": bson.M{"attemptId": "unselected",
			"labels": bson.A{"same", "same", "last"}, "countersByName": bson.M{"exact": exact, "null": nil}}},
	}); err != nil {
		t.Fatal(err)
	}
	projection := task_api.NewProjection(false)
	projection.Id, projection.Reservation = true, true
	projection.ReservationFields.Labels, projection.ReservationFields.CountersByName = true, true
	client := task_api.NewMongoBackedClient(db)
	result, visible, err := client.Search(ctx, permissions.NewSuperActor(), task.WhereClause{}, task_api.QueryOptions{Projection: &projection})
	if err != nil || result.Total != 4 || len(result.Data) != 4 || visible != projection {
		t.Fatalf("nested collection MongoDB Search returned %+v, %+v, %v", result, visible, err)
	}
	rows := make(map[string]task_reservation.Model, len(result.Data))
	for _, row := range result.Data {
		rows[row.Id] = row.Reservation
		if row.Reservation.AttemptId != "" {
			t.Fatalf("unselected sibling appeared: %+v", row)
		}
	}
	for _, id := range []string{absent, null} {
		if row, ok := rows[id]; !ok || row.Labels != nil || row.CountersByName != nil {
			t.Fatalf("missing or null collection value changed at %s: %+v", id, row)
		}
	}
	if row := rows[empty]; row.Labels == nil || row.CountersByName == nil || len(row.Labels)+len(row.CountersByName) != 0 {
		t.Fatalf("empty collection value changed: %+v", row)
	}
	if row := rows[present]; !slices.Equal(row.Labels, []string{"same", "same", "last"}) ||
		!maps.Equal(row.CountersByName, map[string]int64{"exact": exact, "null": 0}) {
		t.Fatalf("populated collection value changed: %+v", row)
	}
}

func TestLegacyMongoDocumentListMemberProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	const absent = "000000000000000000000001"
	const null = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const present = "000000000000000000000004"
	const exact = int64(9007199254740993)
	first := bson.M{"text": "first", "sequence": exact, "authorId": "unselected"}
	if _, err := db.Collection("tasks").InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, null), "comments": nil},
		bson.M{"_id": searchObjectID(t, empty), "comments": bson.A{}},
		bson.M{"_id": searchObjectID(t, present), "comments": bson.A{first, bson.M{"sequence": nil, "authorId": "unselected"}, first}},
	}); err != nil {
		t.Fatal(err)
	}
	projection := task_api.NewProjection(false)
	projection.Id, projection.Comments = true, true
	projection.CommentsFields.Text, projection.CommentsFields.Sequence = true, true
	client := task_api.NewMongoBackedClient(db)
	result, visible, err := client.Search(ctx, permissions.NewSuperActor(), task.WhereClause{}, task_api.QueryOptions{Projection: &projection})
	if err != nil || result.Total != 4 || len(result.Data) != 4 || visible != projection {
		t.Fatalf("document list MongoDB Search returned %+v, %+v, %v", result, visible, err)
	}
	rows := make(map[string][]task_comment.Model, len(result.Data))
	for _, row := range result.Data {
		rows[row.Id] = row.Comments
	}
	for _, id := range []string{absent, null} {
		if list, ok := rows[id]; !ok || list != nil {
			t.Fatalf("missing or null document list changed at %s: %+v", id, list)
		}
	}
	if list := rows[empty]; list == nil || len(list) != 0 {
		t.Fatalf("empty document list changed: %+v", list)
	}
	want := []task_comment.Model{{Text: "first", Sequence: exact}, {}, {Text: "first", Sequence: exact}}
	if !slices.Equal(rows[present], want) {
		t.Fatalf("projected document list changed order or values: %+v", rows[present])
	}
}

func TestLegacyMongoNestedTextListFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	col := scalarSearchMongoFixture(t, ctx).Collection("tasks")
	const absent = "000000000000000000000001"
	const null = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const zero = "000000000000000000000004"
	const present = "000000000000000000000005"
	const differentCase = "000000000000000000000006"
	const wide = "000000000000000000000007"
	const literal = "O'Reilly $3"
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, null), "reservation": bson.M{"labels": nil}},
		bson.M{"_id": searchObjectID(t, empty), "reservation": bson.M{"labels": bson.A{}}},
		bson.M{"_id": searchObjectID(t, zero), "reservation": bson.M{"labels": bson.A{""}}},
		bson.M{"_id": searchObjectID(t, present), "reservation": bson.M{"labels": bson.A{literal, literal}}},
		bson.M{"_id": searchObjectID(t, differentCase), "reservation": bson.M{"labels": bson.A{strings.ToLower(literal)}}},
		bson.M{"_id": searchObjectID(t, wide), "reservation": bson.M{"labels": bson.A{"A", "z"}}},
	}); err != nil {
		t.Fatal(err)
	}
	all := []string{absent, null, empty, zero, present, differentCase, wide}
	var nilList []string
	for _, tc := range []struct {
		name  string
		where task_reservation.WhereClause
		want  []string
	}{
		{"equal duplicates", task_reservation.WhereClause{LabelsEq: scalarSearchValue(literal)}, []string{present}},
		{"equal empty text", task_reservation.WhereClause{LabelsEq: scalarSearchValue("")}, []string{zero}},
		{"binary match", task_reservation.WhereClause{LabelsEq: scalarSearchValue(strings.ToLower(literal))}, []string{differentCase}},
		{"negative equality", task_reservation.WhereClause{LabelsNe: scalarSearchValue(literal)}, []string{absent, null, empty, zero, differentCase, wide}},
		{"membership", task_reservation.WhereClause{LabelsIn: scalarSearchValue([]string{literal, ""})}, []string{zero, present}},
		{"negative membership", task_reservation.WhereClause{LabelsNin: scalarSearchValue([]string{literal, ""})}, []string{absent, null, empty, differentCase, wide}},
		{"empty membership", task_reservation.WhereClause{LabelsIn: scalarSearchValue([]string{})}, nil},
		{"nil membership", task_reservation.WhereClause{LabelsIn: &nilList}, nil},
		{"empty negative membership", task_reservation.WhereClause{LabelsNin: scalarSearchValue([]string{})}, all},
		{"nil negative membership", task_reservation.WhereClause{LabelsNin: &nilList}, all},
		{"exclusive lower bound", task_reservation.WhereClause{LabelsGt: scalarSearchValue(literal)}, []string{differentCase, wide}},
		{"inclusive lower bound", task_reservation.WhereClause{LabelsGte: scalarSearchValue(literal)}, []string{present, differentCase, wide}},
		{"exclusive upper bound", task_reservation.WhereClause{LabelsLt: scalarSearchValue(literal)}, []string{zero, wide}},
		{"inclusive upper bound", task_reservation.WhereClause{LabelsLte: scalarSearchValue(literal)}, []string{zero, present, wide}},
		{"separate elements satisfy exclusive bounds", task_reservation.WhereClause{LabelsGt: scalarSearchValue(literal), LabelsLt: scalarSearchValue(literal)}, []string{wide}},
		{"inclusive bounds also match one element", task_reservation.WhereClause{LabelsGte: scalarSearchValue(literal), LabelsLte: scalarSearchValue(literal)}, []string{present, wide}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := searchMongoFixtureIDs(t, ctx, col, task.WhereClause{Reservation: &tc.where})
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLegacyMongoNestedIntegerListFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	col := scalarSearchMongoFixture(t, ctx).Collection("tasks")
	const absent = "000000000000000000000001"
	const null = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const limits = "000000000000000000000004"
	const rounded = "000000000000000000000005"
	const exact = int64(9007199254740993)
	const min64 int64 = math.MinInt64
	const max64 int64 = math.MaxInt64
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, null), "reservation": bson.M{"scores": nil}},
		bson.M{"_id": searchObjectID(t, empty), "reservation": bson.M{"scores": bson.A{}}},
		bson.M{"_id": searchObjectID(t, limits), "reservation": bson.M{"scores": bson.A{min64, exact, max64}}},
		bson.M{"_id": searchObjectID(t, rounded), "reservation": bson.M{"scores": bson.A{exact - 1}}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		where task_reservation.WhereClause
		want  []string
	}{
		{"exact", task_reservation.WhereClause{ScoresEq: scalarSearchValue(exact)}, []string{limits}},
		{"adjacent", task_reservation.WhereClause{ScoresEq: scalarSearchValue(exact - 1)}, []string{rounded}},
		{"minimum", task_reservation.WhereClause{ScoresEq: scalarSearchValue(min64)}, []string{limits}},
		{"maximum", task_reservation.WhereClause{ScoresEq: scalarSearchValue(max64)}, []string{limits}},
		{"negative equality", task_reservation.WhereClause{ScoresNe: scalarSearchValue(exact)}, []string{absent, null, empty, rounded}},
		{"membership", task_reservation.WhereClause{ScoresIn: scalarSearchValue([]int64{min64, exact - 1})}, []string{limits, rounded}},
		{"negative membership", task_reservation.WhereClause{ScoresNin: scalarSearchValue([]int64{exact})}, []string{absent, null, empty, rounded}},
		{"separate bounds", task_reservation.WhereClause{ScoresGt: scalarSearchValue(exact), ScoresLt: scalarSearchValue(exact)}, []string{limits}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := searchMongoFixtureIDs(t, ctx, col, task.WhereClause{Reservation: &tc.where})
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLegacyMongoNestedBooleanAndTimestampListFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	col := scalarSearchMongoFixture(t, ctx).Collection("tasks")
	const absent = "000000000000000000000001"
	const null = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const first = "000000000000000000000004"
	const second = "000000000000000000000005"
	const wide = "000000000000000000000006"
	middle := time.Date(2026, time.December, 8, 17, 0, 0, 123000000, time.UTC)
	earlier := middle.Add(-time.Millisecond)
	later := middle.Add(time.Millisecond)
	offsetOperand := middle.Add(700 * time.Microsecond).In(time.FixedZone("offset fixture", 2*60*60))
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, null), "reservation": bson.M{"checks": nil, "reviewedTimes": nil}},
		bson.M{"_id": searchObjectID(t, empty), "reservation": bson.M{"checks": bson.A{}, "reviewedTimes": bson.A{}}},
		bson.M{"_id": searchObjectID(t, first), "reservation": bson.M{"checks": bson.A{false, false}, "reviewedTimes": bson.A{offsetOperand, middle}}},
		bson.M{"_id": searchObjectID(t, second), "reservation": bson.M{"checks": bson.A{true}, "reviewedTimes": bson.A{later}}},
		bson.M{"_id": searchObjectID(t, wide), "reservation": bson.M{"checks": bson.A{false, true}, "reviewedTimes": bson.A{earlier, later}}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		where task_reservation.WhereClause
		want  []string
	}{
		{"false is a value", task_reservation.WhereClause{ChecksEq: scalarSearchValue(false)}, []string{first, wide}},
		{"true is a value", task_reservation.WhereClause{ChecksEq: scalarSearchValue(true)}, []string{second, wide}},
		{"boolean inequality", task_reservation.WhereClause{ChecksNe: scalarSearchValue(true)}, []string{absent, null, empty, first}},
		{"boolean membership", task_reservation.WhereClause{ChecksIn: scalarSearchValue([]bool{true, false})}, []string{first, second, wide}},
		{"boolean negative membership", task_reservation.WhereClause{ChecksNin: scalarSearchValue([]bool{false})}, []string{absent, null, empty, second}},
		{"boolean separate bounds", task_reservation.WhereClause{ChecksGt: scalarSearchValue(false), ChecksLt: scalarSearchValue(true)}, []string{wide}},
		{"timestamp millisecond equality", task_reservation.WhereClause{ReviewedTimesEq: &offsetOperand}, []string{first}},
		{"timestamp inequality", task_reservation.WhereClause{ReviewedTimesNe: &middle}, []string{absent, null, empty, second, wide}},
		{"timestamp membership", task_reservation.WhereClause{ReviewedTimesIn: scalarSearchValue([]time.Time{offsetOperand, later})}, []string{first, second, wide}},
		{"timestamp negative membership", task_reservation.WhereClause{ReviewedTimesNin: scalarSearchValue([]time.Time{later})}, []string{absent, null, empty, first}},
		{"timestamp separate bounds", task_reservation.WhereClause{ReviewedTimesGt: &middle, ReviewedTimesLt: &middle}, []string{wide}},
		{"timestamp inclusive bounds", task_reservation.WhereClause{ReviewedTimesGte: &middle, ReviewedTimesLte: &middle}, []string{first, wide}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := searchMongoFixtureIDs(t, ctx, col, task.WhereClause{Reservation: &tc.where})
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLegacyMongoNestedEnumListFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	col := scalarSearchMongoFixture(t, ctx).Collection("tasks")
	const absent = "000000000000000000000001"
	const null = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const lower = "000000000000000000000004"
	const upper = "000000000000000000000005"
	const wide = "000000000000000000000006"
	low, medium := enum_task_priority.Low, enum_task_priority.Medium
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, null), "reservation": bson.M{"priorities": nil}},
		bson.M{"_id": searchObjectID(t, empty), "reservation": bson.M{"priorities": bson.A{}}},
		bson.M{"_id": searchObjectID(t, lower), "reservation": bson.M{"priorities": bson.A{low, low}}},
		bson.M{"_id": searchObjectID(t, upper), "reservation": bson.M{"priorities": bson.A{medium}}},
		bson.M{"_id": searchObjectID(t, wide), "reservation": bson.M{"priorities": bson.A{enum_task_priority.High, enum_task_priority.Urgent}}},
	}); err != nil {
		t.Fatal(err)
	}
	var nilList []enum_task_priority.Value
	for _, tc := range []struct {
		name  string
		where task_reservation.WhereClause
		want  []string
	}{
		{"equality", task_reservation.WhereClause{PrioritiesEq: &low}, []string{lower}},
		{"inequality", task_reservation.WhereClause{PrioritiesNe: &low}, []string{absent, null, empty, upper, wide}},
		{"membership", task_reservation.WhereClause{PrioritiesIn: scalarSearchValue([]enum_task_priority.Value{low, medium})}, []string{lower, upper}},
		{"negative membership", task_reservation.WhereClause{PrioritiesNin: scalarSearchValue([]enum_task_priority.Value{low, medium})}, []string{absent, null, empty, wide}},
		{"separate bounds", task_reservation.WhereClause{PrioritiesGt: &low, PrioritiesLt: &low}, []string{wide}},
		{"inclusive bounds", task_reservation.WhereClause{PrioritiesGte: &low, PrioritiesLte: &low}, []string{lower, wide}},
		{"nil membership", task_reservation.WhereClause{PrioritiesIn: &nilList}, nil},
		{"nil negative membership", task_reservation.WhereClause{PrioritiesNin: &nilList}, []string{absent, null, empty, lower, upper, wide}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := searchMongoFixtureIDs(t, ctx, col, task.WhereClause{Reservation: &tc.where})
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLegacyMongoNestedCollectionPresence(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	col := db.Collection("tasks")
	const absent = "000000000000000000000001"
	const nullParent = "000000000000000000000002"
	const missingLeaf = "000000000000000000000003"
	const explicitNull = "000000000000000000000004"
	const empty = "000000000000000000000005"
	const populated = "000000000000000000000006"
	const wrongType = "000000000000000000000007"
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, nullParent), "reservation": nil},
		bson.M{"_id": searchObjectID(t, missingLeaf), "reservation": bson.M{}},
		bson.M{"_id": searchObjectID(t, explicitNull), "reservation": bson.M{"labels": nil, "priorities": nil, "countersByName": nil}},
		bson.M{"_id": searchObjectID(t, empty), "reservation": bson.M{"labels": bson.A{}, "priorities": bson.A{}, "countersByName": bson.M{}}},
		bson.M{"_id": searchObjectID(t, populated), "reservation": bson.M{"labels": bson.A{"match"}, "priorities": bson.A{enum_task_priority.Low}, "countersByName": bson.M{"literal.key": nil}}},
		bson.M{"_id": searchObjectID(t, wrongType), "reservation": bson.M{"labels": bson.M{"wrongType": true}, "countersByName": false}},
	}); err != nil {
		t.Fatal(err)
	}
	client := task_api.NewMongoBackedClient(db)
	actor := &user.Model{
		Id:         "0000000000000000000000fa",
		ActorRoles: []actor_role.Model{{Role: enum_role.Guest}},
	}
	projection := task_api.Projection{Projection: task.Projection{Id: true}}
	for _, tc := range []struct {
		name  string
		where task_reservation.WhereClause
		want  []string
	}{
		{"present", task_reservation.WhereClause{LabelsExists: scalarSearchValue(true)}, []string{explicitNull, empty, populated, wrongType}},
		{"missing", task_reservation.WhereClause{LabelsExists: scalarSearchValue(false)}, []string{absent, nullParent, missingLeaf}},
		{"present and empty", task_reservation.WhereClause{LabelsExists: scalarSearchValue(true), LabelsEmpty: scalarSearchValue(true)}, []string{explicitNull, empty}},
		{"missing and empty", task_reservation.WhereClause{LabelsExists: scalarSearchValue(false), LabelsEmpty: scalarSearchValue(true)}, []string{absent, nullParent, missingLeaf}},
		{"membership and presence", task_reservation.WhereClause{LabelsIn: scalarSearchValue([]string{"match"}), LabelsExists: scalarSearchValue(true)}, []string{populated}},
		{"map present", task_reservation.WhereClause{CountersByNameExists: scalarSearchValue(true)}, []string{explicitNull, empty, populated, wrongType}},
		{"map missing", task_reservation.WhereClause{CountersByNameExists: scalarSearchValue(false)}, []string{absent, nullParent, missingLeaf}},
		{"enum list presence", task_reservation.WhereClause{PrioritiesExists: scalarSearchValue(true)}, []string{explicitNull, empty, populated}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := task.WhereClause{Reservation: &tc.where}
			got := searchMongoFixtureIDs(t, ctx, col, where)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("generated BSON matched %v, want %v", got, tc.want)
			}

			options := task_api.QueryOptions{Projection: &projection, Limit: len(tc.want)}
			result, visible, err := client.Search(ctx, actor, where, options)
			if err != nil || result.Total != len(tc.want) || visible.Projection != projection.Projection {
				t.Fatalf("authorized Search returned %+v, %+v, %v", result, visible, err)
			}
			ids := make([]string, 0, len(result.Data))
			for _, row := range result.Data {
				ids = append(ids, row.Id)
			}
			slices.Sort(ids)
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("authorized Search matched %v, want %v", ids, tc.want)
			}
			if len(tc.want) > 1 {
				options.Limit = 1
				page, _, err := client.Search(ctx, actor, where, options)
				if err != nil || page.Total != len(tc.want) || len(page.Data) != 1 || !slices.Contains(tc.want, page.Data[0].Id) {
					t.Fatalf("authorized limited Search returned %+v, %v", page, err)
				}
			}
		})
	}
}

func TestLegacyMongoDocumentListTextFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	col := db.Collection("tasks")
	const literal = "Quoted ' $3"
	const emptyText = "000000000000000000000005"
	const repeated = "000000000000000000000006"
	const oneMatch = "000000000000000000000007"
	if _, err := col.InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, "000000000000000000000001")},
		bson.M{"_id": searchObjectID(t, "000000000000000000000002"), "comments": nil},
		bson.M{"_id": searchObjectID(t, "000000000000000000000003"), "comments": bson.A{}},
		bson.M{"_id": searchObjectID(t, "000000000000000000000004"), "comments": bson.A{bson.M{"text": nil}, bson.M{}}},
		bson.M{"_id": searchObjectID(t, emptyText), "comments": bson.A{bson.M{"text": ""}}},
		bson.M{"_id": searchObjectID(t, repeated), "comments": bson.A{bson.M{"text": literal, "privateText": "protected"}, bson.M{"text": literal}}},
		bson.M{"_id": searchObjectID(t, oneMatch), "comments": bson.A{bson.M{"text": strings.ToLower(literal)}, bson.M{"text": literal}}},
	}); err != nil {
		t.Fatal(err)
	}
	client := task_api.NewMongoBackedClient(db)
	actor := &user.Model{Id: "0000000000000000000000fa", ActorRoles: []actor_role.Model{{Role: enum_role.Guest}}}
	projection := task_api.Projection{Projection: task.Projection{Id: true}}
	operands := []string{"", literal}
	var noOperands []string
	withoutText := []string{"000000000000000000000001", "000000000000000000000002", "000000000000000000000003", "000000000000000000000004"}
	for _, tc := range []struct {
		name  string
		where task_comment.WhereClause
		want  []string
	}{
		{"matching repeated and distinct elements", task_comment.WhereClause{TextEq: scalarSearchValue(literal)}, []string{repeated, oneMatch}},
		{"case sensitive equality", task_comment.WhereClause{TextEq: scalarSearchValue(strings.ToLower(literal))}, []string{oneMatch}},
		{"empty text", task_comment.WhereClause{TextEq: scalarSearchValue("")}, []string{emptyText}},
		{"missing operand", task_comment.WhereClause{TextEq: scalarSearchValue("never inserted")}, nil},
		{"membership", task_comment.WhereClause{TextIn: &operands}, []string{emptyText, repeated, oneMatch}},
		{"inequality", task_comment.WhereClause{TextNe: scalarSearchValue(literal)}, slices.Concat(withoutText, []string{emptyText})},
		{"negative membership", task_comment.WhereClause{TextNin: &operands}, withoutText},
		{"empty positive membership", task_comment.WhereClause{TextIn: &noOperands}, nil},
		{"empty negative membership", task_comment.WhereClause{TextNin: &noOperands}, slices.Concat(withoutText, []string{emptyText, repeated, oneMatch})},
		{"exclusive lower bound", task_comment.WhereClause{TextGt: scalarSearchValue(literal)}, []string{oneMatch}},
		{"inclusive lower bound", task_comment.WhereClause{TextGte: scalarSearchValue(literal)}, []string{repeated, oneMatch}},
		{"exclusive upper bound", task_comment.WhereClause{TextLt: scalarSearchValue(literal)}, []string{emptyText}},
		{"inclusive upper bound", task_comment.WhereClause{TextLte: scalarSearchValue(literal)}, []string{emptyText, repeated, oneMatch}},
		{"different elements satisfy the bounds", task_comment.WhereClause{TextGt: scalarSearchValue("middle"), TextLt: scalarSearchValue("middle")}, []string{oneMatch}},
	} {
		where := task.WhereClause{Comments: &tc.where}
		result, visible, err := client.Search(ctx, actor, where, task_api.QueryOptions{Projection: &projection, Limit: len(tc.want) + 1})
		if err != nil || result.Total != len(tc.want) || visible.Projection != projection.Projection {
			t.Fatalf("authorized document-list filter %q returned %+v, %+v, %v", tc.name, result, visible, err)
		}
		var ids []string
		for _, row := range result.Data {
			ids = append(ids, row.Id)
		}
		slices.Sort(ids)
		if !slices.Equal(ids, tc.want) {
			t.Fatalf("document-list filter %q matched %v, want %v", tc.name, ids, tc.want)
		}
	}

	protected := task.WhereClause{Comments: &task_comment.WhereClause{PrivateTextGt: scalarSearchValue("")}}
	admin := &user.Model{Id: actor.Id, ActorRoles: []actor_role.Model{{Role: enum_role.Admin}}}
	result, _, err := client.Search(ctx, admin, protected, task_api.QueryOptions{Projection: &projection})
	if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Id != repeated {
		t.Fatalf("permitted protected member bound returned %+v, %v", result, err)
	}
	result, _, err = client.Search(ctx, actor, protected, task_api.QueryOptions{Projection: &projection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Total != 0 || result.Data != nil {
		t.Fatalf("denied protected member bound returned %+v, %v", result, err)
	}
}

func TestLegacyMongoDocumentListIntegerFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const nullOrOmitted = "000000000000000000000003"
	const exact = "000000000000000000000004"
	const adjacent = "000000000000000000000005"
	const mixed = "000000000000000000000006"
	const wide int64 = 9007199254740993
	if _, err := db.Collection("tasks").InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, empty), "comments": bson.A{}},
		bson.M{"_id": searchObjectID(t, nullOrOmitted), "comments": bson.A{bson.M{"sequence": nil}, bson.M{}}},
		bson.M{"_id": searchObjectID(t, exact), "comments": bson.A{bson.M{"sequence": wide, "signedRank": int32(-2147483648), "privateSequence": int64(11)}, bson.M{"sequence": wide}}},
		bson.M{"_id": searchObjectID(t, adjacent), "comments": bson.A{bson.M{"sequence": wide - 1, "signedRank": int32(2147483647)}}},
		bson.M{"_id": searchObjectID(t, mixed), "comments": bson.A{bson.M{"sequence": int64(0)}, bson.M{"sequence": wide + 1}}},
	}); err != nil {
		t.Fatal(err)
	}
	client := task_api.NewMongoBackedClient(db)
	guest := &user.Model{Id: "0000000000000000000000fa", ActorRoles: []actor_role.Model{{Role: enum_role.Guest}}}
	projection := task_api.Projection{Projection: task.Projection{Id: true}}
	operands := []int64{0, wide}
	var noOperands []int64
	for _, tc := range []struct {
		name  string
		where task_comment.WhereClause
		want  []string
	}{
		{"exact int64", task_comment.WhereClause{SequenceEq: scalarSearchValue(wide)}, []string{exact}},
		{"membership", task_comment.WhereClause{SequenceIn: &operands}, []string{exact, mixed}},
		{"inequality", task_comment.WhereClause{SequenceNe: scalarSearchValue(wide)}, []string{absent, empty, nullOrOmitted, adjacent, mixed}},
		{"negative membership", task_comment.WhereClause{SequenceNin: &operands}, []string{absent, empty, nullOrOmitted, adjacent}},
		{"distinct elements satisfy bounds", task_comment.WhereClause{SequenceGt: scalarSearchValue(wide), SequenceLt: scalarSearchValue(wide)}, []string{mixed}},
		{"ordered int32", task_comment.WhereClause{SignedRankGt: scalarSearchValue(int32(0))}, []string{adjacent}},
		{"minimum int32", task_comment.WhereClause{SignedRankEq: scalarSearchValue(int32(-2147483648))}, []string{exact}},
		{"empty membership", task_comment.WhereClause{SequenceIn: &noOperands}, nil},
		{"empty negative membership", task_comment.WhereClause{SequenceNin: &noOperands}, []string{absent, empty, nullOrOmitted, exact, adjacent, mixed}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := task.WhereClause{Comments: &tc.where}
			result, visible, err := client.Search(ctx, guest, where, task_api.QueryOptions{Projection: &projection, Limit: len(tc.want) + 1})
			if err != nil || result.Total != len(tc.want) || visible.Projection != projection.Projection {
				t.Fatalf("integer member filter returned %+v, %+v, %v", result, visible, err)
			}
			var ids []string
			for _, row := range result.Data {
				ids = append(ids, row.Id)
			}
			slices.Sort(ids)
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("integer member filter returned %v, want %v", ids, tc.want)
			}
		})
	}

	protected := task.WhereClause{Comments: &task_comment.WhereClause{PrivateSequenceGt: scalarSearchValue(int64(0))}}
	admin := &user.Model{Id: guest.Id, ActorRoles: []actor_role.Model{{Role: enum_role.Admin}}}
	result, _, err := client.Search(ctx, admin, protected, task_api.QueryOptions{Projection: &projection})
	if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Id != exact {
		t.Fatalf("readable protected integer returned %+v, %v", result, err)
	}
	result, _, err = client.Search(ctx, guest, protected, task_api.QueryOptions{Projection: &projection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Total != 0 || result.Data != nil {
		t.Fatalf("denied integer filter returned %+v, %v", result, err)
	}
}

func TestLegacyMongoDocumentListBooleanFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const nullOrOmitted = "000000000000000000000003"
	const falseOnly = "000000000000000000000004"
	const trueOnly = "000000000000000000000005"
	const mixed = "000000000000000000000006"
	if _, err := db.Collection("tasks").InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, empty), "comments": bson.A{}},
		bson.M{"_id": searchObjectID(t, nullOrOmitted), "comments": bson.A{bson.M{"reviewed": nil}, bson.M{}}},
		bson.M{"_id": searchObjectID(t, falseOnly), "comments": bson.A{bson.M{"reviewed": false, "privateReviewed": false}, bson.M{"reviewed": false}}},
		bson.M{"_id": searchObjectID(t, trueOnly), "comments": bson.A{bson.M{"reviewed": true}}},
		bson.M{"_id": searchObjectID(t, mixed), "comments": bson.A{bson.M{"reviewed": false}, bson.M{"reviewed": true}}},
	}); err != nil {
		t.Fatal(err)
	}
	client := task_api.NewMongoBackedClient(db)
	guest := &user.Model{Id: "0000000000000000000000fa", ActorRoles: []actor_role.Model{{Role: enum_role.Guest}}}
	projection := task_api.Projection{Projection: task.Projection{Id: true}}
	yes, no := true, false
	both, onlyFalse := []bool{false, true}, []bool{false}
	var noOperands []bool
	for _, tc := range []struct {
		name  string
		where task_comment.WhereClause
		want  []string
	}{
		{"false equals", task_comment.WhereClause{ReviewedEq: &no}, []string{falseOnly, mixed}},
		{"true equals", task_comment.WhereClause{ReviewedEq: &yes}, []string{trueOnly, mixed}},
		{"membership", task_comment.WhereClause{ReviewedIn: &both}, []string{falseOnly, trueOnly, mixed}},
		{"inequality", task_comment.WhereClause{ReviewedNe: &yes}, []string{absent, empty, nullOrOmitted, falseOnly}},
		{"negative membership", task_comment.WhereClause{ReviewedNin: &onlyFalse}, []string{absent, empty, nullOrOmitted, trueOnly}},
		{"lower bound", task_comment.WhereClause{ReviewedGt: &no}, []string{trueOnly, mixed}},
		{"upper bound", task_comment.WhereClause{ReviewedLt: &yes}, []string{falseOnly, mixed}},
		{"inclusive bound", task_comment.WhereClause{ReviewedLte: &no}, []string{falseOnly, mixed}},
		{"separate elements satisfy bounds", task_comment.WhereClause{ReviewedGt: &no, ReviewedLt: &yes}, []string{mixed}},
		{"empty membership", task_comment.WhereClause{ReviewedIn: &noOperands}, nil},
		{"empty negative membership", task_comment.WhereClause{ReviewedNin: &noOperands}, []string{absent, empty, nullOrOmitted, falseOnly, trueOnly, mixed}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := task.WhereClause{Comments: &tc.where}
			result, visible, err := client.Search(ctx, guest, where, task_api.QueryOptions{Projection: &projection, Limit: len(tc.want) + 1})
			if err != nil || result.Total != len(tc.want) || visible.Projection != projection.Projection {
				t.Fatalf("Boolean member filter returned %+v, %+v, %v", result, visible, err)
			}
			var ids []string
			for _, row := range result.Data {
				ids = append(ids, row.Id)
			}
			slices.Sort(ids)
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("Boolean member filter returned %v, want %v", ids, tc.want)
			}
		})
	}

	protected := task.WhereClause{Comments: &task_comment.WhereClause{PrivateReviewedEq: &no}}
	admin := &user.Model{Id: guest.Id, ActorRoles: []actor_role.Model{{Role: enum_role.Admin}}}
	result, _, err := client.Search(ctx, admin, protected, task_api.QueryOptions{Projection: &projection})
	if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Id != falseOnly {
		t.Fatalf("readable protected Boolean returned %+v, %v", result, err)
	}
	result, _, err = client.Search(ctx, guest, protected, task_api.QueryOptions{Projection: &projection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Total != 0 || result.Data != nil {
		t.Fatalf("denied Boolean filter returned %+v, %v", result, err)
	}
}

func TestLegacyMongoDocumentListTimestampFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const nullOrOmitted = "000000000000000000000003"
	const exact = "000000000000000000000004"
	const adjacent = "000000000000000000000005"
	const mixed = "000000000000000000000006"
	base := time.Date(2026, time.December, 8, 4, 14, 2, 123999999, time.FixedZone("fixture", -5*60*60))
	normalized := base.UTC().Truncate(time.Millisecond)
	if _, err := db.Collection("tasks").InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, empty), "comments": bson.A{}},
		bson.M{"_id": searchObjectID(t, nullOrOmitted), "comments": bson.A{bson.M{"createdAt": nil}, bson.M{}}},
		bson.M{"_id": searchObjectID(t, exact), "comments": bson.A{bson.M{"createdAt": base, "privateObservedAt": normalized}, bson.M{"createdAt": normalized}}},
		bson.M{"_id": searchObjectID(t, adjacent), "comments": bson.A{bson.M{"createdAt": base.Add(time.Millisecond)}}},
		bson.M{"_id": searchObjectID(t, mixed), "comments": bson.A{bson.M{"createdAt": normalized.Add(-time.Millisecond)}, bson.M{"createdAt": normalized.Add(2 * time.Millisecond)}}},
	}); err != nil {
		t.Fatal(err)
	}
	client := task_api.NewMongoBackedClient(db)
	guest := &user.Model{Id: "0000000000000000000000fa", ActorRoles: []actor_role.Model{{Role: enum_role.Guest}}}
	projection := task_api.Projection{Projection: task.Projection{Id: true}}
	operands := []time.Time{base, base.Add(time.Millisecond)}
	var noOperands []time.Time
	for _, tc := range []struct {
		name  string
		where task_comment.WhereClause
		want  []string
	}{
		{"equivalent offsets and truncated fractions", task_comment.WhereClause{CreatedAtEq: &base}, []string{exact}},
		{"normalized membership", task_comment.WhereClause{CreatedAtIn: &operands}, []string{exact, adjacent}},
		{"inequality", task_comment.WhereClause{CreatedAtNe: &base}, []string{absent, empty, nullOrOmitted, adjacent, mixed}},
		{"negative membership", task_comment.WhereClause{CreatedAtNin: &operands}, []string{absent, empty, nullOrOmitted, mixed}},
		{"exclusive lower bound", task_comment.WhereClause{CreatedAtGt: &base}, []string{adjacent, mixed}},
		{"inclusive lower bound", task_comment.WhereClause{CreatedAtGte: &base}, []string{exact, adjacent, mixed}},
		{"exclusive upper bound", task_comment.WhereClause{CreatedAtLt: &base}, []string{mixed}},
		{"separate elements satisfy bounds", task_comment.WhereClause{CreatedAtGt: &base, CreatedAtLt: &base}, []string{mixed}},
		{"empty membership", task_comment.WhereClause{CreatedAtIn: &noOperands}, nil},
		{"empty negative membership", task_comment.WhereClause{CreatedAtNin: &noOperands}, []string{absent, empty, nullOrOmitted, exact, adjacent, mixed}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := task.WhereClause{Comments: &tc.where}
			result, visible, err := client.Search(ctx, guest, where, task_api.QueryOptions{Projection: &projection, Limit: len(tc.want) + 1})
			if err != nil || result.Total != len(tc.want) || visible.Projection != projection.Projection {
				t.Fatalf("timestamp member filter returned %+v, %+v, %v", result, visible, err)
			}
			var ids []string
			for _, row := range result.Data {
				ids = append(ids, row.Id)
			}
			slices.Sort(ids)
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("timestamp member filter returned %v, want %v", ids, tc.want)
			}
		})
	}

	protected := task.WhereClause{Comments: &task_comment.WhereClause{PrivateObservedAtEq: &base}}
	admin := &user.Model{Id: guest.Id, ActorRoles: []actor_role.Model{{Role: enum_role.Admin}}}
	result, _, err := client.Search(ctx, admin, protected, task_api.QueryOptions{Projection: &projection})
	if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Id != exact {
		t.Fatalf("readable protected timestamp returned %+v, %v", result, err)
	}
	result, _, err = client.Search(ctx, guest, protected, task_api.QueryOptions{Projection: &projection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Total != 0 || result.Data != nil {
		t.Fatalf("denied timestamp filter returned %+v, %v", result, err)
	}
}

func TestLegacyMongoDocumentListEnumFilters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const nullOrOmitted = "000000000000000000000003"
	const lower = "000000000000000000000004"
	const upper = "000000000000000000000005"
	const mixed = "000000000000000000000006"
	// Binary order places "high" before "low" despite the declaration order.
	high, low := enum_task_priority.High, enum_task_priority.Low
	if _, err := db.Collection("tasks").InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, empty), "comments": bson.A{}},
		bson.M{"_id": searchObjectID(t, nullOrOmitted), "comments": bson.A{bson.M{"reviewPriority": nil}, bson.M{}}},
		bson.M{"_id": searchObjectID(t, lower), "comments": bson.A{bson.M{"reviewPriority": high, "privatePriority": high}, bson.M{"reviewPriority": high}}},
		bson.M{"_id": searchObjectID(t, upper), "comments": bson.A{bson.M{"reviewPriority": low}}},
		bson.M{"_id": searchObjectID(t, mixed), "comments": bson.A{bson.M{"reviewPriority": high}, bson.M{"reviewPriority": low}}},
	}); err != nil {
		t.Fatal(err)
	}
	client := task_api.NewMongoBackedClient(db)
	guest := &user.Model{Id: "0000000000000000000000fa", ActorRoles: []actor_role.Model{{Role: enum_role.Guest}}}
	projection := task_api.Projection{Projection: task.Projection{Id: true}}
	both, onlyLow := []enum_task_priority.Value{high, low}, []enum_task_priority.Value{low}
	var noOperands []enum_task_priority.Value
	for _, tc := range []struct {
		name  string
		where task_comment.WhereClause
		want  []string
	}{
		{"equality", task_comment.WhereClause{ReviewPriorityEq: &high}, []string{lower, mixed}},
		{"membership", task_comment.WhereClause{ReviewPriorityIn: &both}, []string{lower, upper, mixed}},
		{"inequality", task_comment.WhereClause{ReviewPriorityNe: &high}, []string{absent, empty, nullOrOmitted, upper}},
		{"negative membership", task_comment.WhereClause{ReviewPriorityNin: &onlyLow}, []string{absent, empty, nullOrOmitted, lower}},
		{"lower bound", task_comment.WhereClause{ReviewPriorityGt: &high}, []string{upper, mixed}},
		{"upper bound", task_comment.WhereClause{ReviewPriorityLt: &low}, []string{lower, mixed}},
		{"separate elements satisfy bounds", task_comment.WhereClause{ReviewPriorityGt: &high, ReviewPriorityLt: &low}, []string{mixed}},
		{"empty membership", task_comment.WhereClause{ReviewPriorityIn: &noOperands}, nil},
		{"empty negative membership", task_comment.WhereClause{ReviewPriorityNin: &noOperands}, []string{absent, empty, nullOrOmitted, lower, upper, mixed}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := task.WhereClause{Comments: &tc.where}
			result, visible, err := client.Search(ctx, guest, where, task_api.QueryOptions{Projection: &projection, Limit: len(tc.want) + 1})
			if err != nil || result.Total != len(tc.want) || visible.Projection != projection.Projection {
				t.Fatalf("enum member filter returned %+v, %+v, %v", result, visible, err)
			}
			var ids []string
			for _, row := range result.Data {
				ids = append(ids, row.Id)
			}
			slices.Sort(ids)
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("enum member filter returned %v, want %v", ids, tc.want)
			}
		})
	}

	protected := task.WhereClause{Comments: &task_comment.WhereClause{PrivatePriorityEq: &high}}
	admin := &user.Model{Id: guest.Id, ActorRoles: []actor_role.Model{{Role: enum_role.Admin}}}
	result, _, err := client.Search(ctx, admin, protected, task_api.QueryOptions{Projection: &projection})
	if err != nil || result.Total != 1 || len(result.Data) != 1 || result.Data[0].Id != lower {
		t.Fatalf("readable protected enum returned %+v, %v", result, err)
	}
	result, _, err = client.Search(ctx, guest, protected, task_api.QueryOptions{Projection: &projection})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Total != 0 || result.Data != nil {
		t.Fatalf("denied enum filter returned %+v, %v", result, err)
	}
}

func TestLegacyMongoDocumentListMemberPresence(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const omitted = "000000000000000000000003"
	const explicitNull = "000000000000000000000004"
	const present = "000000000000000000000005"
	const mixed = "000000000000000000000006"
	const nullList = "000000000000000000000007"
	if _, err := db.Collection("tasks").InsertMany(ctx, []any{
		bson.M{"_id": searchObjectID(t, absent)},
		bson.M{"_id": searchObjectID(t, empty), "comments": bson.A{}},
		bson.M{"_id": searchObjectID(t, omitted), "comments": bson.A{bson.M{}}},
		bson.M{"_id": searchObjectID(t, explicitNull), "comments": bson.A{bson.M{"reviewPriority": nil}}},
		bson.M{"_id": searchObjectID(t, present), "comments": bson.A{bson.M{"reviewPriority": enum_task_priority.High}}},
		bson.M{"_id": searchObjectID(t, mixed), "comments": bson.A{bson.M{}, bson.M{"reviewPriority": enum_task_priority.Low, "privatePriority": nil}, bson.M{}}},
		bson.M{"_id": searchObjectID(t, nullList), "comments": nil},
	}); err != nil {
		t.Fatal(err)
	}

	client := task_api.NewMongoBackedClient(db)
	guest := &user.Model{Id: "0000000000000000000000fa", ActorRoles: []actor_role.Model{{Role: enum_role.Guest}}}
	admin := &user.Model{Id: guest.Id, ActorRoles: []actor_role.Model{{Role: enum_role.Admin}}}
	projection := task_api.Projection{Projection: task.Projection{Id: true}}
	for _, tc := range []struct {
		name   string
		exists bool
		want   []string
	}{
		{"present", true, []string{explicitNull, present, mixed}},
		{"missing", false, []string{absent, empty, omitted, nullList}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := task.WhereClause{Comments: &task_comment.WhereClause{ReviewPriorityExists: &tc.exists}}
			result, visible, err := client.Search(ctx, guest, where, task_api.QueryOptions{Projection: &projection, Limit: 1})
			if err != nil || result.Total != len(tc.want) || visible.Projection != projection.Projection || len(result.Data) != 1 ||
				!slices.Contains(tc.want, result.Data[0].Id) {
				t.Fatalf("presence page returned %+v, %+v, %v", result, visible, err)
			}
			result, _, err = client.Search(ctx, guest, where, task_api.QueryOptions{Projection: &projection, Limit: len(tc.want) + 1})
			var ids []string
			for _, row := range result.Data {
				ids = append(ids, row.Id)
			}
			slices.Sort(ids)
			if err != nil || result.Total != len(tc.want) || !slices.Equal(ids, tc.want) {
				t.Fatalf("presence results returned %v and total %d, want %v: %v", ids, result.Total, tc.want, err)
			}

			protected := task.WhereClause{Comments: &task_comment.WhereClause{PrivatePriorityExists: &tc.exists}}
			result, _, err = client.Search(ctx, admin, protected, task_api.QueryOptions{Projection: &projection})
			wantTotal := 6
			if tc.exists {
				wantTotal = 1
			}
			if err != nil || result.Total != wantTotal || (tc.exists && (len(result.Data) != 1 || result.Data[0].Id != mixed)) {
				t.Fatalf("authorized protected member presence returned %+v, %v", result, err)
			}
			result, visible, err = client.Search(ctx, guest, protected, task_api.QueryOptions{Projection: &projection})
			if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || result.Total != 0 || result.Data != nil ||
				visible != (task_api.Projection{}) {
				t.Fatalf("denied presence returned %+v, %+v, %v", result, visible, err)
			}
		})
	}
}
