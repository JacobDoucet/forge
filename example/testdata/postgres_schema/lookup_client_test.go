package create_record_api

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/create_record"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestGeneratedPostgresSelectByID(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	probe := &scalarReadProbe{}
	store := createFixtureStore(t, ctx, probe)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	actor.Name = "Fixture Writer"
	create := newPostgresCreateClient(store)
	seed, _, err := create.Create(ctx, actor, create_record.Model{
		Label: "persisted label", TenantId: "alpha", WriteOnly: "hidden",
	}, create_record.Projection{Label: true, TenantId: true, WriteOnly: true})
	if err != nil {
		t.Fatal(err)
	}

	var order []string
	mode := ""
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnBeforeSelectById: func(_ context.Context, _ permissions.Actor, query create_record.SelectByIdQuery, projection Projection) (create_record.SelectByIdQuery, Projection, error) {
			order = append(order, "before id")
			switch mode {
			case "rewrite":
				query.Id = strings.ToUpper(seed.Id)
			case "changed actor before":
				actor.tenant = "beta"
			}
			return query, projection, nil
		},
		OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where create_record.WhereClause, options QueryOptions) (create_record.WhereClause, QueryOptions, error) {
			order = append(order, "before search")
			if where.IdEq == nil || options.Limit != 1 {
				t.Fatalf("unexpected ID hook query: %+v and %+v", where, options)
			}
			if mode == "broadened query" {
				label := "persisted label"
				where.LabelEq = &label
			}
			if mode == "pagination rewrite" {
				options.Skip = 1
			}
			return where, options, nil
		},
		OnSearch: func(_ context.Context, _ permissions.Actor, observation QueryResult, selection Projection, err error) error {
			order = append(order, "after search")
			if mode == "corrupt audit" || mode == "corrupt audit and changed actor" {
				if coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || len(observation.Data) != 0 {
					t.Fatalf("read error erased before search hook: %+v and %v", observation, err)
				}
				if mode == "corrupt audit and changed actor" {
					actor.tenant = "beta"
				}
				return nil
			}
			if mode == "missing" {
				if err != nil || len(observation.Data) != 0 || observation.Total != 0 {
					t.Fatalf("no match was treated as a search failure: %+v and %v", observation, err)
				}
				return nil
			}
			if err != nil || len(observation.Data) != 1 || observation.Total != 1 || selection.WriteOnly || observation.Data[0].WriteOnly != "" {
				t.Fatalf("search hook saw an unauthorized observation: %+v, %+v and %v", observation, selection, err)
			}
			observation.Data[0].WriteOnly = "attempted output substitution"
			if mode == "changed actor after" {
				actor.tenant = "beta"
			}
			return nil
		},
		OnSelectById: func(_ context.Context, _ permissions.Actor, row Model, selection Projection, err error) error {
			order = append(order, "after id")
			if err != nil || row.Id != seed.Id || row.WriteOnly != "" || selection.WriteOnly {
				t.Fatalf("ID hook saw the wrong read result: %+v, %+v and %v", row, selection, err)
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	projection := NewProjection(false)
	projection.Label = true
	projection.WriteOnly = true
	projection.Created = true
	projection.CreatedFields.ActorId = true
	mode = "rewrite"
	got, visibility, err := client.SelectById(ctx, actor, create_record.SelectByIdQuery{Id: "fixture alias"}, projection)
	wantOrder := []string{"before id", "before search", "after search", "after id"}
	if err != nil || !slices.Equal(order, wantOrder) || got.Id != seed.Id || got.Label != "persisted label" || got.WriteOnly != "" ||
		got.TenantId != "" || got.Created.ActorId != actor.GetActorId() || got.Created.ActorName != "" || got.Created.ActorType != "" ||
		!got.Created.At.IsZero() || !visibility.Label || visibility.WriteOnly || !visibility.Created || visibility.CreatedFields != projection.CreatedFields {
		t.Fatalf("projected ID client returned %+v, %+v and %v, hooks=%v", got, visibility, err, order)
	}
	reads := probe.Queries()
	if len(reads) != 1 || strings.Contains(reads[0], `"writeOnly"`) || !strings.Contains(reads[0], `candidate."created"`) {
		t.Fatalf("expected approved SQL projection, got %v", reads)
	}

	for _, tc := range []struct {
		mode    string
		actor   *fixtureActor
		code    coded_error.Code
		order   []string
		queries int
	}{
		{"denied actor", &fixtureActor{role: enum_role.CreateOnly, tenant: "alpha"}, coded_error.CodeUnauthorized, nil, 0},
		{"changed actor before", actor, coded_error.CodeUnauthorized, []string{"before id"}, 0},
		{"broadened query", actor, coded_error.CodeInvalidRequest, []string{"before id", "before search"}, 0},
		{"pagination rewrite", actor, coded_error.CodeInvalidRequest, []string{"before id", "before search"}, 0},
		{"changed actor after", actor, coded_error.CodeUnauthorized, []string{"before id", "before search", "after search"}, 1},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			mode, order = tc.mode, nil
			actor.tenant = "alpha"
			prior := len(probe.Queries())
			row, selected, err := client.SelectById(ctx, tc.actor, create_record.SelectByIdQuery{Id: seed.Id}, projection)
			if row != (Model{}) || selected != (Projection{}) || coded_error.ResolveErrorCode(err) != tc.code ||
				!slices.Equal(order, tc.order) || len(probe.Queries())-prior != tc.queries {
				t.Fatalf("got %+v, %+v and %v, hooks=%v queries=%d", row, selected, err, order, len(probe.Queries())-prior)
			}
			if (tc.mode == "broadened query" || tc.mode == "pagination rewrite") && !errors.Is(err, mutation.ErrUnsupported) {
				t.Fatalf("unsupported search rewrite lost its error: %v", err)
			}
		})
	}
	actor.tenant = "alpha"

	const nonexistent = "000000000000000000000099"
	mode, order = "missing", nil
	_, _, absent := client.SelectById(ctx, actor, create_record.SelectByIdQuery{Id: nonexistent}, projection)
	if coded_error.ResolveErrorCode(absent) != coded_error.CodeNotFound || !slices.Equal(order, wantOrder[:3]) {
		t.Fatalf("missing result returned %v, hooks=%v", absent, order)
	}
	order = nil
	_, _, denied := client.SelectById(ctx, &fixtureActor{role: enum_role.TenantUser, tenant: "beta"}, create_record.SelectByIdQuery{Id: seed.Id}, projection)
	if denied == nil || denied.Error() != absent.Error() || !slices.Equal(order, wantOrder[:3]) {
		t.Fatalf("denied ID differed from absence: %v, hooks=%v", denied, order)
	}

	if _, err := store.Executor().Exec(ctx, "UPDATE "+store.Table(record.TableName)+` SET "updated"='{}'::jsonb WHERE id=$1`, seed.Id); err != nil {
		t.Fatal(err)
	}
	projection = NewProjection(false)
	projection.Updated = true
	projection.UpdatedFields.ActorId = true
	mode, order = "corrupt audit", nil
	row, selected, err := client.SelectById(ctx, actor, create_record.SelectByIdQuery{Id: seed.Id}, projection)
	if row != (Model{}) || selected != (Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected ||
		strings.Contains(err.Error(), "actorType") || !slices.Equal(order, wantOrder[:3]) {
		t.Fatalf("search hook masked or exposed a stored error: %+v, %+v and %v, hooks=%v", row, selected, err, order)
	}
	mode, order = "corrupt audit and changed actor", nil
	row, selected, err = client.SelectById(ctx, actor, create_record.SelectByIdQuery{Id: seed.Id}, projection)
	if row != (Model{}) || selected != (Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected ||
		!slices.Equal(order, wantOrder[:3]) {
		t.Fatalf("a changed actor erased the storage failure: %+v, %+v and %v, hooks=%v", row, selected, err, order)
	}
}
