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
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestGeneratedPostgresUniqueScalarLookup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "unique_lookup", trace)[record.StoreName]
	table := store.Table(record.TableName)
	const own = "000000000000000000000001"
	const other = "000000000000000000000002"
	const key = "quoted ' $7"
	const secret = "private key"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+`
        (id,label,"tenantId","privateKey","counter32") VALUES ($1,$3,'alpha',$4,17), ($2,'other tenant','beta',NULL,22)`,
		own, other, key, secret)
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,label,"tenantId") VALUES ($1,$2,'beta')`,
		"000000000000000000000003", key)
	var constraint *pgconn.PgError
	if !errors.As(err, &constraint) || constraint.Code != "23505" {
		t.Fatalf("expected actual unique constraint to reject duplicate: %v", err)
	}

	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	projection := NewProjection(false)
	projection.Id, projection.PrivateKey, projection.Counter32 = true, true, true
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	got, visible, err := client.SelectByByLabel(ctx, actor, create_record.SelectByByLabelQuery{Label: key}, projection)
	if err != nil || got.Id != own || got.Counter32 != 17 || got.Label != "" || got.PrivateKey != "" ||
		!visible.Id || !visible.Counter32 || visible.Label || visible.PrivateKey ||
		strings.Contains(trace.Statement, key) || strings.Contains(trace.Statement, "privateKey") ||
		!slices.Contains(trace.Arguments, any(key)) {
		t.Fatalf("unique lookup returned %+v, %+v, %v, args %v", got, visible, err, trace.Arguments)
	}

	var miss error
	for _, missingKey := range []string{"never inserted", "other tenant"} {
		row, selected, err := client.SelectByByLabel(ctx, actor, create_record.SelectByByLabelQuery{Label: missingKey}, projection)
		if row != (Model{}) || selected != (Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
			t.Fatalf("lookup miss returned %+v, %+v, %v", row, selected, err)
		}
		if miss != nil && miss.Error() != err.Error() {
			t.Fatalf("out-of-scope lookup disclosed a different result: %v and %v", miss, err)
		}
		miss = err
	}

	secretQuery := create_record.SelectByByPrivateKeyQuery{PrivateKey: secret}
	row, selected, err := client.SelectByByPrivateKey(ctx, permissions.NewSuperActor(), secretQuery, projection)
	if err != nil || row.Id != own || row.PrivateKey != secret || !selected.PrivateKey {
		t.Fatalf("readable private key returned %+v, %+v, %v", row, selected, err)
	}
	trace.Statement = ""
	row, selected, err = client.SelectByByPrivateKey(ctx, actor, secretQuery, projection)
	if row != (Model{}) || selected != (Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || trace.Statement != "" {
		t.Fatalf("unreadable key returned %+v, %+v, %v, query %q", row, selected, err, trace.Statement)
	}

	var calls []string
	mode := ""
	veto := errors.New("lookup veto")
	client, err = newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnBeforeSelectByByLabel: func(_ context.Context, _ permissions.Actor, query create_record.SelectByByLabelQuery, projection Projection) (create_record.SelectByByLabelQuery, Projection, error) {
			calls = append(calls, "before lookup")
			if mode == "veto" {
				return query, projection, veto
			}
			if mode == "changed actor" {
				actor.tenant = "beta"
			}
			query.Label = "intermediate key"
			return query, projection, nil
		},
	}, Hooks{
		OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where create_record.WhereClause, options QueryOptions) (create_record.WhereClause, QueryOptions, error) {
			calls = append(calls, "before search")
			if where.LabelEq == nil || *where.LabelEq != "intermediate key" || options.Limit != 1 {
				t.Fatalf("lookup hooks did not reach Search in order: %+v, %+v", where, options)
			}
			final := key
			where.LabelEq = &final
			if mode == "broaden" {
				where.LabelEq = nil
			}
			if mode == "offset" {
				options.Skip = 1
			}
			return where, options, nil
		},
		OnSearch: func(_ context.Context, _ permissions.Actor, page QueryResult, visible Projection, err error) error {
			calls = append(calls, "after search")
			if err != nil || page.Total != 1 || len(page.Data) != 1 || page.Data[0].Id != own || visible.PrivateKey {
				t.Fatalf("Search hook saw %+v, %+v, %v", page, visible, err)
			}
			page.Data[0].Counter32 = -1
			return nil
		},
	}, Hooks{
		OnSelectByByLabel: func(_ context.Context, _ permissions.Actor, row Model, visible Projection, err error) error {
			calls = append(calls, "after lookup")
			if err != nil || row.Id != own || row.Counter32 != 17 || visible.PrivateKey {
				t.Fatalf("lookup hook saw %+v, %+v, %v", row, visible, err)
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	alias := create_record.SelectByByLabelQuery{Label: "alias"}
	got, _, err = client.SelectByByLabel(ctx, actor, alias, projection)
	if err != nil || got.Id != own || got.Counter32 != 17 ||
		!slices.Equal(calls, []string{"before lookup", "before search", "after search", "after lookup"}) {
		t.Fatalf("rewritten lookup returned %+v, %v, hook order %v", got, err, calls)
	}
	for _, tc := range []struct {
		mode string
		err  error
		want []string
	}{
		{"veto", veto, []string{"before lookup"}},
		{"broaden", mutation.ErrUnsupported, []string{"before lookup", "before search"}},
		{"offset", mutation.ErrUnsupported, []string{"before lookup", "before search"}},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			mode, calls, trace.Statement = tc.mode, nil, ""
			row, selected, err := client.SelectByByLabel(ctx, actor, alias, projection)
			if row != (Model{}) || selected != (Projection{}) || !errors.Is(err, tc.err) ||
				!slices.Equal(calls, tc.want) || trace.Statement != "" {
				t.Fatalf("rejected lookup returned %+v, %+v, %v, hooks %v, query %q", row, selected, err, calls, trace.Statement)
			}
		})
	}

	mode, calls, trace.Statement = "changed actor", nil, ""
	row, selected, err = client.SelectByByLabel(ctx, actor, alias, projection)
	if row != (Model{}) || selected != (Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized ||
		!slices.Equal(calls, []string{"before lookup"}) || trace.Statement != "" {
		t.Fatalf("lookup hook changed authority: %+v, %+v, %v, hooks %v, query %q", row, selected, err, calls, trace.Statement)
	}
}

func TestGeneratedPostgresUniqueLookupRejectsUnexpectedCardinality(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	source := postgres_search_fixture.Stores(t, ctx, "unique_source")[record.StoreName]
	store := postgres_search_fixture.EmptyStores(t, ctx, "unique_drift")[record.StoreName]
	table := store.Table(record.TableName)
	if _, err := store.Executor().Exec(ctx, "CREATE TABLE "+table+" (LIKE "+source.Table(record.TableName)+" INCLUDING CONSTRAINTS)"); err != nil {
		t.Fatal(err)
	}
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,label,"tenantId")
        VALUES ('000000000000000000000001','duplicate','alpha'), ('000000000000000000000002','duplicate','alpha')`)
	if err != nil {
		t.Fatal(err)
	}
	afterSearch := false
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, page QueryResult, visible Projection, err error) error {
			afterSearch = true
			if page.Data != nil || page.Total != 0 || visible != (Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected {
				t.Fatalf("wrong duplicate observation: %+v, %+v, %v", page, visible, err)
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	row, visible, err := client.SelectByByLabel(ctx, actor, create_record.SelectByByLabelQuery{Label: "duplicate"}, NewProjection(false))
	if row != (Model{}) || visible != (Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || !afterSearch {
		t.Fatalf("unexpected cardinality returned %+v, %+v, %v, hook=%v", row, visible, err, afterSearch)
	}
}
