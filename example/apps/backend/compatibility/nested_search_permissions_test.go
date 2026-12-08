package compatibility

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/coded_error"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_task_status"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_reservation"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_search_restricted"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
	"go.mongodb.org/mongo-driver/bson"
)

func TestLegacyMongoNestedSearchReadPermissions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := scalarSearchMongoFixture(t, ctx)
	const first = "000000000000000000000001"
	const second = "000000000000000000000002"
	const public = "alpha"
	const secret = "protected detail"
	const listSecret = "protected array member"
	const ancestorSecret = "protected ancestor"
	const conditionalSecret = "conditional grant"
	_, err := db.Collection("tasks").InsertMany(ctx, []any{
		bson.M{
			"_id": searchObjectID(t, first), "title": "first", "status": enum_task_status.Pending,
			"reservation": bson.M{
				"detail":        bson.M{"text": public, "authorId": "owner", "privateText": secret},
				"privateDetail": bson.M{"text": ancestorSecret, "authorId": "owner"},
			},
			"comments":         bson.A{bson.M{"text": "visible comment", "authorId": "owner", "privateText": listSecret}},
			"searchRestricted": bson.M{"tenantId": "alpha", "conditionalText": conditionalSecret},
		},
		bson.M{
			"_id": searchObjectID(t, second), "title": "second", "status": enum_task_status.Pending,
			"reservation": bson.M{"detail": bson.M{"text": "bravo", "authorId": "owner", "privateText": "other protected detail"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	actorWithRole := func(role enum_role.Value) *user.Model {
		return &user.Model{Id: "0000000000000000000000fa", ActorRoles: []actor_role.Model{{Role: role, TenantId: "alpha"}}}
	}
	admin, guest := actorWithRole(enum_role.Admin), actorWithRole(enum_role.Guest)
	var observed int
	client := task_api.NewMongoBackedClient(db, task_api.Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, _ task_api.QueryResult, _ task_api.Projection, _ error) error {
			observed++
			return nil
		},
	})
	where := task.WhereClause{IdEq: scalarSearchValue(first)}
	full := task_api.NewProjection(true)
	got, visible, err := client.Search(ctx, admin, where, task_api.QueryOptions{Projection: &full})
	if err != nil || got.Total != 1 || len(got.Data) != 1 || !visible.ReservationFields.DetailFields.PrivateText ||
		!visible.ReservationFields.PrivateDetail || !visible.CommentsFields.PrivateText ||
		got.Data[0].Reservation.Detail.PrivateText != secret || got.Data[0].Reservation.PrivateDetail.Text != ancestorSecret ||
		len(got.Data[0].Comments) != 1 || got.Data[0].Comments[0].PrivateText != listSecret ||
		visible.SearchRestrictedFields.ConditionalText || got.Data[0].SearchRestricted.ConditionalText != "" ||
		got.Data[0].SearchRestricted.TenantId != "alpha" {
		t.Fatalf("admin Search returned %+v, %+v, %v", got, visible, err)
	}
	got, visible, err = client.Search(ctx, permissions.NewSuperActor(), where, task_api.QueryOptions{Projection: &full})
	if err != nil || len(got.Data) != 1 || !visible.SearchRestrictedFields.ConditionalText ||
		got.Data[0].SearchRestricted.ConditionalText != conditionalSecret {
		t.Fatalf("super Search returned %+v, %+v, %v", got, visible, err)
	}
	got, visible, err = client.Search(ctx, guest, where, task_api.QueryOptions{Projection: &full})
	if err != nil || got.Total != 1 || len(got.Data) != 1 || !visible.ReservationFields.DetailFields.Text ||
		visible.ReservationFields.DetailFields.PrivateText || visible.SearchRestrictedFields.ConditionalText ||
		visible.ReservationFields.PrivateDetail || visible.ReservationFields.PrivateDetailFields.Text ||
		visible.CommentsFields.PrivateText || !visible.CommentsFields.Text {
		t.Fatalf("guest Search returned %+v, %+v, %v", got, visible, err)
	}
	row := got.Data[0]
	if row.Reservation.Detail.Text != public || row.Reservation.Detail.PrivateText != "" ||
		row.SearchRestricted.ConditionalText != "" || row.Reservation.PrivateDetail.Text != "" ||
		len(row.Comments) != 1 || row.Comments[0].Text != "visible comment" || row.Comments[0].PrivateText != "" {
		t.Fatalf("guest projection lost permitted siblings or exposed protected fields: %+v", row)
	}
	httpRecord, err := row.Model.ToHTTPRecord(visible.Projection)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(httpRecord)
	if err != nil || strings.Contains(string(payload), secret) || strings.Contains(string(payload), listSecret) ||
		strings.Contains(string(payload), ancestorSecret) || strings.Contains(string(payload), conditionalSecret) {
		t.Fatalf("guest HTTP record returned %s, %v", payload, err)
	}

	partial := task_api.NewProjection(false)
	partial.Id, partial.Reservation, partial.ReservationFields.Detail = true, true, true
	partial.ReservationFields.DetailFields.Text, partial.ReservationFields.DetailFields.PrivateText = true, true
	lookup, selected, err := client.SelectById(ctx, guest, task.SelectByIdQuery{Id: first}, partial)
	if err != nil || lookup.Id != first || lookup.Reservation.Detail.Text != public ||
		lookup.Reservation.Detail.PrivateText != "" || !selected.ReservationFields.DetailFields.Text ||
		selected.ReservationFields.DetailFields.PrivateText || !partial.ReservationFields.DetailFields.PrivateText {
		t.Fatalf("guest partial lookup returned %+v, %+v, %v", lookup, selected, err)
	}

	idOnly := task_api.Projection{Projection: task.Projection{Id: true}}
	permitted := task.WhereClause{Reservation: &task_reservation.WhereClause{Detail: &task_comment.WhereClause{TextEq: scalarSearchValue(public)}}}
	got, _, err = client.Search(ctx, guest, permitted, task_api.QueryOptions{Projection: &idOnly, Limit: 1})
	if err != nil || got.Total != 1 || len(got.Data) != 1 || got.Data[0].Id != first {
		t.Fatalf("permitted nested predicate returned %+v, %v", got, err)
	}
	got, _, err = client.Search(ctx, guest, task.WhereClause{}, task_api.QueryOptions{Projection: &idOnly, Sort: task.SortParams{ReservationDetailText: -1}})
	var ids []string
	for _, result := range got.Data {
		ids = append(ids, result.Id)
	}
	if err != nil || got.Total != 2 || !slices.Equal(ids, []string{second, first}) {
		t.Fatalf("permitted nested sort returned %v, %v", ids, err)
	}

	protected := task.WhereClause{Reservation: &task_reservation.WhereClause{
		Detail: &task_comment.WhereClause{PrivateTextEq: scalarSearchValue(secret)},
	}}
	got, _, err = client.Search(ctx, admin, protected, task_api.QueryOptions{Projection: &idOnly})
	if err != nil || got.Total != 1 || len(got.Data) != 1 || got.Data[0].Id != first {
		t.Fatalf("admin nested predicate returned %+v, %v", got, err)
	}
	var empty []string
	for _, tc := range []struct {
		name  string
		where task.WhereClause
		sort  task.SortParams
	}{
		{name: "object field", where: protected},
		{name: "list field", where: task.WhereClause{Comments: &task_comment.WhereClause{PrivateTextEq: scalarSearchValue(listSecret)}}},
		{name: "ancestor", where: task.WhereClause{Reservation: &task_reservation.WhereClause{PrivateDetail: &task_comment.WhereClause{TextEq: scalarSearchValue(ancestorSecret)}}}},
		{name: "empty operand", where: task.WhereClause{Comments: &task_comment.WhereClause{PrivateTextNin: &empty}}},
		{name: "nested sort", sort: task.SortParams{ReservationDetailPrivateText: 1}},
		{name: "whole nested object sort", sort: task.SortParams{ReservationDetail: 1}},
		{name: "whole root object sort", sort: task.SortParams{Reservation: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := observed
			got, _, err := client.Search(ctx, guest, tc.where, task_api.QueryOptions{Projection: &idOnly, Sort: tc.sort})
			if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || got.Data != nil || got.Total != 0 || observed != before {
				t.Fatalf("restricted Search reached data or callback: %+v, %v, calls %d", got, err, observed-before)
			}
		})
	}

	conditional := task.WhereClause{
		SearchRestricted: &task_search_restricted.WhereClause{ConditionalTextEq: scalarSearchValue(conditionalSecret)},
	}
	before := observed
	got, _, err = client.Search(ctx, admin, conditional, task_api.QueryOptions{Projection: &idOnly})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || got.Data != nil || got.Total != 0 || observed != before {
		t.Fatalf("value-dependent filter reached data or callback: %+v, %v, calls %d", got, err, observed-before)
	}

	wholeObjectSort := task_api.QueryOptions{Projection: &idOnly, Sort: task.SortParams{ReservationDetail: 1}}
	got, _, err = client.Search(ctx, permissions.NewSuperActor(), where, wholeObjectSort)
	if err != nil || got.Total != 1 || len(got.Data) != 1 || got.Data[0].Id != first {
		t.Fatalf("permitted whole-object sort returned %+v, %v", got, err)
	}

	rewritten := task_api.NewMongoBackedClient(db, task_api.Hooks{
		OnBeforeSearch: func(_ context.Context, _ permissions.Actor, _ task.WhereClause, options task_api.QueryOptions) (task.WhereClause, task_api.QueryOptions, error) {
			return protected, options, nil
		},
	})
	got, _, err = rewritten.Search(ctx, guest, permitted, task_api.QueryOptions{Projection: &idOnly})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || got.Data != nil || got.Total != 0 {
		t.Fatalf("rewrite bypassed nested field authorization: %+v, %v", got, err)
	}
}
