package api_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/event"
	"example.com/forge-bootstrap-fixture/generated/event_api"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
)

func TestPostgresEventAuditSort(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	bindings := postgres_search_fixture.Bindings(t, ctx, "event_sort")
	if err := postgres_schema.CreateStoreSchemas(ctx, bindings); err != nil {
		t.Fatal(err)
	}
	root, err := api.NewPostgresBackedClient(ctx, bindings, api.PostgresClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	audit := bindings["audit"]
	table := pgx.Identifier{audit.Schema, "events"}.Sanitize()
	trace := func(at string) *string {
		if at == "" {
			return nil
		}
		t.Helper()
		data, err := json.Marshal(map[string]string{"at": at, "actorId": "fixture", "actorType": "Worker", "actorName": "Fixture"})
		if err != nil {
			t.Fatal(err)
		}
		value := string(data)
		return &value
	}
	insert := func(id, created, updated string) {
		t.Helper()
		if _, err := audit.Pool.Exec(ctx, "INSERT INTO "+table+` (id,created,updated) VALUES ($1,$2::jsonb,$3::jsonb)`,
			id, trace(created), trace(updated)); err != nil {
			t.Fatal(err)
		}
	}
	const firstTie = "000000000000000000000001"
	const secondTie = "000000000000000000000002"
	const whole = "000000000000000000000003"
	const ancient = "000000000000000000000004"
	const absent = "000000000000000000000005"
	const newest = "000000000000000000000006"
	const malformed = "000000000000000000000007"
	const wholeTime = "2026-01-02T03:04:05Z"
	const fractionTime = "2026-01-02T03:04:05.001Z"
	const ancientTime = "0000-02-29T03:04:05Z"
	const newestTime = "9999-12-31T23:59:59.999Z"
	insert(secondTie, fractionTime, ancientTime)
	insert(newest, newestTime, wholeTime)
	insert(absent, "", fractionTime)
	insert(whole, wholeTime, "")
	insert(ancient, ancientTime, newestTime)
	insert(firstTie, fractionTime, fractionTime)
	reader := &eventActor{role: enum_role.EventReader}
	projection := event_api.NewProjection(false)
	projection.Id = true
	for _, tc := range []struct {
		name        string
		sort        event.SortParams
		limit, skip int
		want        []string
	}{
		{"created ascending", event.SortParams{CreatedAt: 1}, 6, 0, []string{absent, ancient, whole, firstTie, secondTie, newest}},
		{"created descending", event.SortParams{CreatedAt: -1}, 6, 0, []string{newest, firstTie, secondTie, whole, ancient, absent}},
		{"created ties across pages", event.SortParams{CreatedAt: 1}, 2, 3, []string{firstTie, secondTie}},
		{"updated ascending", event.SortParams{UpdatedAt: 1}, 6, 0, []string{whole, secondTie, newest, firstTie, absent, ancient}},
		{"updated descending page", event.SortParams{UpdatedAt: -1}, 2, 2, []string{absent, newest}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, visible, err := root.Event().Search(ctx, reader, event.WhereClause{}, event_api.QueryOptions{
				Projection: &projection, Sort: tc.sort, Limit: tc.limit, Skip: tc.skip,
			})
			if err != nil || page.Total != 6 || page.Skip != tc.skip || visible != projection {
				t.Fatalf("audit sort page returned %+v, %+v, %v", page, visible, err)
			}
			var ids []string
			for _, record := range page.Data {
				ids = append(ids, record.Id)
				if !record.Created.At.IsZero() || !record.Updated.At.IsZero() {
					t.Fatal("unselected audit sort fields were returned")
				}
			}
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("audit sort returned %v, want %v", ids, tc.want)
			}
		})
	}

	denied := &postgres_search_fixture.Worker{}
	if _, _, err := root.Event().Search(ctx, denied, event.WhereClause{}, event_api.QueryOptions{
		Projection: &projection, Sort: event.SortParams{CreatedAt: 1},
	}); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("denied audit sort returned %v", err)
	}
	if _, _, err := root.Event().Search(ctx, reader, event.WhereClause{}, event_api.QueryOptions{
		Projection: &projection, Sort: event.SortParams{SubjectsSubjectId: 1},
	}); coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
		t.Fatalf("unsupported subject list sort returned %v", err)
	}
	// PostgreSQL's generic timestamp cast accepts a date with no time. A
	// stored Forge trace must still supply a full canonical UTC timestamp.
	const invalidTimestamp = "2026-04-06"
	insert(malformed, invalidTimestamp, "")
	page, _, err := root.Event().Search(ctx, reader, event.WhereClause{}, event_api.QueryOptions{
		Projection: &projection, Sort: event.SortParams{CreatedAt: 1},
	})
	if err == nil || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected ||
		strings.Contains(err.Error(), invalidTimestamp) || len(page.Data) != 0 || page.Total != 0 {
		t.Fatalf("malformed audit sort returned %+v, %v", page, err)
	}
}
