package compatibility

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/coded_error"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user_api"
	"go.mongodb.org/mongo-driver/bson"
)

func TestLegacyMongoScalarUniqueLookupHooks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	const id = "000000000000000000000001"
	const email = "lookup@example.test"
	_, err := db.Collection("users").InsertOne(ctx, bson.M{"_id": searchObjectID(t, id), "email": email, "firstName": "Fixture"})
	if err != nil {
		t.Fatal(err)
	}
	var hooks []string
	client := user_api.NewMongoBackedClient(db, user_api.Hooks{
		OnBeforeSelectByEmailIdx: func(_ context.Context, _ permissions.Actor, query user.SelectByEmailIdxQuery, projection user_api.Projection) (user.SelectByEmailIdxQuery, user_api.Projection, error) {
			hooks = append(hooks, "before lookup")
			query.Email = email
			return query, projection, nil
		},
		OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where user.WhereClause, options user_api.QueryOptions) (user.WhereClause, user_api.QueryOptions, error) {
			hooks = append(hooks, "before search")
			if where.EmailEq == nil || *where.EmailEq != email || options.Limit != 1 {
				t.Fatalf("unexpected legacy lookup Search request: %+v, %+v", where, options)
			}
			return where, options, nil
		},
		OnSearch: func(_ context.Context, _ permissions.Actor, page user_api.QueryResult, visible user_api.Projection, err error) error {
			hooks = append(hooks, "after search")
			if err != nil || page.Total != 1 || len(page.Data) != 1 || page.Data[0].Id != id || visible.Email {
				t.Fatalf("unexpected legacy Search result: %+v, %+v, %v", page, visible, err)
			}
			return nil
		},
		OnSelectByEmailIdx: func(_ context.Context, _ permissions.Actor, row user_api.Model, visible user_api.Projection, err error) error {
			hooks = append(hooks, "after lookup")
			if err != nil || row.Id != id || visible.Email {
				t.Fatalf("unexpected legacy lookup result: %+v, %+v, %v", row, visible, err)
			}
			return nil
		},
	})
	actor := permissions.NewSuperActor()
	projection := user_api.NewProjection(false)
	projection.Id, projection.FirstName = true, true
	row, visible, err := client.SelectByEmailIdx(ctx, actor, user.SelectByEmailIdxQuery{Email: "alias"}, projection)
	if err != nil || row.Id != id || row.FirstName != "Fixture" || row.Email != "" || visible != projection ||
		!slices.Equal(hooks, []string{"before lookup", "before search", "after search", "after lookup"}) {
		t.Fatalf("legacy lookup returned %+v, %+v, %v, hooks %v", row, visible, err, hooks)
	}
	plain := user_api.NewMongoBackedClient(db)
	_, _, err = plain.SelectByEmailIdx(ctx, actor, user.SelectByEmailIdxQuery{Email: "missing"}, projection)
	if coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
		t.Fatalf("legacy lookup miss returned %v", err)
	}
}
