package create_record_api

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/create_record"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestPostgresSearchClientHooks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	probe := &scalarReadProbe{}
	store := createFixtureStore(t, ctx, probe)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	const first = "000000000000000000000001"
	const second = "000000000000000000000002"
	const foreign = "000000000000000000000003"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,label,"tenantId","writeOnly",created)
        VALUES ($1,'first','alpha','private',NULL),
               ($2,'second','alpha','private',NULL),
               ($3,'foreign','beta','private','{}'::jsonb)`, first, second, foreign)
	if err != nil {
		t.Fatal(err)
	}
	expectedHookError := errors.New("after hook failed")
	var calls []string
	mode := ""
	client, err := newPostgresMutationClient(store, MutationHooks{},
		Hooks{
			OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where create_record.WhereClause, options QueryOptions) (create_record.WhereClause, QueryOptions, error) {
				calls = append(calls, "before 1")
				switch mode {
				case "rewrite":
					options.Sort = create_record.SortParams{Label: -1}
					options.Limit, options.Skip = 1, 1
					where.IdIn = searchValue([]string{first, second, foreign})
				case "wrong actor before":
					actor.tenant = "beta"
				case "hidden rewrite":
					where.WriteOnlyEq = searchValue("private")
				case "invalid rewrite":
					options.Limit = 1001
				}
				return where, options, nil
			},
			OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, err error) error {
				calls = append(calls, "after 1")
				if mode == "read failure" || mode == "read and hook failures" {
					if coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || result.Data != nil || visible != (Projection{}) {
						t.Fatalf("hook got a partial result or lost storage failure: %+v, %+v, %v", result, visible, err)
					}
					if mode == "read and hook failures" {
						return expectedHookError
					}
					return nil
				}
				if err != nil || visible.WriteOnly || result.Data == nil {
					t.Fatalf("hook observed the wrong projection or error: %+v, %+v, %v", result, visible, err)
				}
				for i := range result.Data {
					if result.Data[i].WriteOnly != "" {
						t.Fatal("hook received an unreadable field")
					}
					result.Data[i].Label = "hook changed result"
					result.Data[i].WriteOnly = "hook injected result"
				}
				if mode == "wrong actor after" {
					actor.tenant = "beta"
				}
				return nil
			},
		}, Hooks{
			OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where create_record.WhereClause, options QueryOptions) (create_record.WhereClause, QueryOptions, error) {
				calls = append(calls, "before 2")
				if mode == "rewrite" && (where.IdIn == nil || options.Limit != 1 || options.Skip != 1 || options.Sort.Label != -1) {
					t.Fatal("second before hook missed the first hook's rewrite")
				}
				return where, options, nil
			},
			OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, _ Projection, _ error) error {
				calls = append(calls, "after 2")
				for _, row := range result.Data {
					if row.Label == "hook changed result" || row.WriteOnly != "" {
						t.Fatal("after hooks shared mutable result rows")
					}
				}
				return nil
			},
		})
	if err != nil {
		t.Fatal(err)
	}

	projection := NewProjection(false)
	projection.Label, projection.WriteOnly, projection.Created = true, true, true
	options := QueryOptions{Projection: &projection, Skip: -3}
	allHooks := []string{"before 1", "before 2", "after 1", "after 2"}
	for _, tc := range []struct {
		mode  string
		where create_record.WhereClause
		id    string
		total int
		skip  int
	}{
		{mode: "rewrite", id: first, total: 2, skip: 1},
		{mode: "empty", where: create_record.WhereClause{IdEq: searchValue(foreign)}, skip: -3},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			mode, calls = tc.mode, nil
			before := len(probe.Queries())
			result, visible, err := client.Search(ctx, actor, tc.where, options)
			if err != nil || result.Data == nil || result.Total != tc.total || result.Skip != tc.skip ||
				visible.WriteOnly || !visible.Label || !slices.Equal(calls, allHooks) || len(probe.Queries()) != before+1 {
				t.Fatalf("unexpected search: %+v, %+v, %v, hooks %v", result, visible, err, calls)
			}
			if tc.id == "" && len(result.Data) != 0 || tc.id != "" &&
				(len(result.Data) != 1 || result.Data[0].Id != tc.id || result.Data[0].Label != "first" || result.Data[0].WriteOnly != "") {
				t.Fatalf("incorrect result data: %+v", result.Data)
			}
		})
	}

	for _, tc := range []struct {
		mode    string
		where   create_record.WhereClause
		code    coded_error.Code
		hooks   []string
		queries int
	}{
		{mode: "unsupported initial", where: create_record.WhereClause{LabelLike: searchValue("first")}, code: coded_error.CodeInvalidRequest},
		{mode: "hidden initial", where: create_record.WhereClause{WriteOnlyEq: searchValue("private")}, code: coded_error.CodeUnauthorized},
		{mode: "wrong actor before", code: coded_error.CodeUnauthorized, hooks: allHooks[:1]},
		{mode: "hidden rewrite", code: coded_error.CodeUnauthorized, hooks: allHooks[:1]},
		{mode: "invalid rewrite", code: coded_error.CodeInvalidRequest, hooks: allHooks[:1]},
		{mode: "wrong actor after", code: coded_error.CodeUnauthorized, hooks: allHooks[:3], queries: 1},
		{mode: "read failure", where: create_record.WhereClause{IdEq: searchValue(foreign)}, code: coded_error.CodeUnexpected, hooks: allHooks, queries: 1},
		{mode: "read and hook failures", where: create_record.WhereClause{IdEq: searchValue(foreign)}, code: coded_error.CodeUnexpected, hooks: allHooks[:3], queries: 1},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			mode, calls, actor.tenant = tc.mode, nil, "alpha"
			if tc.code == coded_error.CodeUnexpected {
				actor.tenant = "beta"
			}
			before := len(probe.Queries())
			result, visible, err := client.Search(ctx, actor, tc.where, options)
			if result.Data != nil || result.Total != 0 || result.Skip != 0 || visible != (Projection{}) ||
				coded_error.ResolveErrorCode(err) != tc.code || !slices.Equal(calls, tc.hooks) || len(probe.Queries()) != before+tc.queries ||
				errors.Is(err, expectedHookError) != (tc.mode == "read and hook failures") ||
				errors.Is(err, mutation.ErrUnsupported) != (tc.mode == "unsupported initial") {
				t.Fatalf("failed search returned %+v, %+v, %v, hooks %v, queries %d", result, visible, err, calls, len(probe.Queries())-before)
			}
		})
	}
}
