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

func TestGeneratedPostgresCompoundUniqueLookup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "compound_lookup", trace)[record.StoreName]
	table := store.Table(record.TableName)
	const first = "000000000000000000000001"
	const second = "000000000000000000000002"
	const foreign = "000000000000000000000003"
	const wide int64 = 9007199254740993
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+`
        (id,label,"tenantId","counter32","counter64","privateKey") VALUES
        ($1,'first','alpha',7,$4,'protected'),
        ($2,'second','alpha',7,-1,NULL),
        ($3,'foreign','beta',7,8,NULL),
        ('000000000000000000000004','null first','alpha',7,NULL,NULL),
        ('000000000000000000000005','null second','alpha',7,NULL,NULL)`, first, second, foreign, wide)
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,label,"tenantId","counter32","counter64") VALUES
        ('000000000000000000000006','distinct label','beta',7,$1)`, wide)
	var constraint *pgconn.PgError
	if !errors.As(err, &constraint) || constraint.Code != "23505" {
		t.Fatalf("compound key constraint did not reject the repeated tuple: %v", err)
	}
	var indexKeys []string
	err = store.Executor().QueryRow(ctx, `SELECT pg_catalog.array_agg(a.attname::pg_catalog.text ORDER BY k.ordinality)
        FROM pg_catalog.pg_index i
        JOIN pg_catalog.pg_class c ON c.oid = i.indexrelid
        CROSS JOIN LATERAL pg_catalog.unnest(i.indkey::pg_catalog.int2[]) WITH ORDINALITY k(attnum, ordinality)
        JOIN pg_catalog.pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum
        WHERE i.indrelid = pg_catalog.to_regclass($1) AND c.relname = $2 AND i.indisunique`,
		table, constraint.ConstraintName).Scan(&indexKeys)
	if err != nil || !slices.Equal(indexKeys, []string{"counter32", "counter64"}) {
		t.Fatalf("duplicate was rejected by an unexpected index with keys %v: %v", indexKeys, err)
	}

	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	projection := NewProjection(false)
	projection.Id, projection.Label = true, true
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		suffix int64
		id     string
		label  string
	}{
		{wide, first, "first"},
		{-1, second, "second"},
	} {
		query := create_record.SelectByByCountersQuery{Counter32: 7, Counter64: tc.suffix}
		row, selected, err := client.SelectByByCounters(ctx, actor, query, projection)
		if err != nil || row.Id != tc.id || row.Label != tc.label || row.Counter32 != 0 || row.Counter64 != 0 ||
			selected != projection || !slices.Equal(trace.Arguments, []any{1, int64(0), "alpha", int32(7), tc.suffix}) {
			t.Fatalf("compound query %+v returned %+v, %+v, %v, values %v", query, row, selected, err, trace.Arguments)
		}
	}
	for _, suffix := range []int64{0, 8} {
		query := create_record.SelectByByCountersQuery{Counter32: 7, Counter64: suffix}
		row, selected, err := client.SelectByByCounters(ctx, actor, query, projection)
		if row != (Model{}) || selected != (Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
			t.Fatalf("unmatched compound query %+v returned %+v, %+v, %v", query, row, selected, err)
		}
	}

	protectedQuery := create_record.SelectByByLabelAndPrivateKeyQuery{Label: "first", PrivateKey: "protected"}
	row, selected, err := client.SelectByByLabelAndPrivateKey(ctx, permissions.NewSuperActor(), protectedQuery, projection)
	if err != nil || row.Id != first || selected != projection {
		t.Fatalf("authorized compound key returned %+v, %+v, %v", row, selected, err)
	}
	for _, label := range []string{"first", "never inserted"} {
		trace.Statement = ""
		protectedQuery.Label = label
		row, selected, err := client.SelectByByLabelAndPrivateKey(ctx, actor, protectedQuery, projection)
		if row != (Model{}) || selected != (Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || trace.Statement != "" {
			t.Fatalf("unreadable compound key returned %+v, %+v, %v, query %q", row, selected, err, trace.Statement)
		}
	}

	rewrite := ""
	client, err = newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where create_record.WhereClause, options QueryOptions) (create_record.WhereClause, QueryOptions, error) {
			if where.Counter32Eq == nil || where.Counter64Eq == nil || *where.Counter32Eq != 6 || *where.Counter64Eq != 5 {
				t.Fatalf("lookup hook received incomplete typed keys: %+v", where)
			}
			prefix, suffix := int32(7), int64(-1)
			where.Counter32Eq, where.Counter64Eq = &prefix, &suffix
			switch rewrite {
			case "missing prefix":
				where.Counter32Eq = nil
			case "missing suffix":
				where.Counter64Eq = nil
			case "extra key":
				label := "second"
				where.LabelEq = &label
			}
			return where, options, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	alias := create_record.SelectByByCountersQuery{Counter32: 6, Counter64: 5}
	row, selected, err = client.SelectByByCounters(ctx, actor, alias, projection)
	if err != nil || row.Id != second || selected != projection {
		t.Fatalf("compound value rewrite returned %+v, %+v, %v", row, selected, err)
	}
	for _, name := range []string{"missing prefix", "missing suffix", "extra key"} {
		t.Run(name, func(t *testing.T) {
			rewrite, trace.Statement = name, ""
			row, selected, err := client.SelectByByCounters(ctx, actor, alias, projection)
			if row != (Model{}) || selected != (Projection{}) || !errors.Is(err, mutation.ErrUnsupported) || trace.Statement != "" {
				t.Fatalf("invalid compound rewrite returned %+v, %+v, %v, query %q", row, selected, err, trace.Statement)
			}
		})
	}
}

func TestGeneratedPostgresPresenceScopedUniqueLookup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "presence_lookup", trace)[record.StoreName]
	table := store.Table(record.TableName)
	const present = "000000000000000000000001"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+`
        (id,label,"tenantId","lookupCode","counter32") VALUES
        ($1,'present','alpha','',0),
        ('000000000000000000000002','missing code','alpha',NULL,0),
        ('000000000000000000000003','missing counter','alpha','',NULL),
        ('000000000000000000000004','other counter','alpha','',1),
        ('000000000000000000000005','another missing code','alpha',NULL,0)`, present)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,label,"tenantId","lookupCode","counter32") VALUES
        ('000000000000000000000006','duplicate','beta','',0)`)
	var violation *pgconn.PgError
	if !errors.As(err, &violation) || violation.Code != "23505" {
		t.Fatalf("expected partial unique constraint to reject the repeated present key: %v", err)
	}
	var predicate string
	err = store.Executor().QueryRow(ctx, `SELECT pg_catalog.pg_get_expr(i.indpred, i.indrelid)
        FROM pg_catalog.pg_index i JOIN pg_catalog.pg_class c ON c.oid = i.indexrelid
        WHERE i.indrelid = pg_catalog.to_regclass($1) AND c.relname = $2 AND i.indisunique`,
		table, violation.ConstraintName).Scan(&predicate)
	if err != nil || strings.ReplaceAll(predicate, `"`, "") != "((lookupCode IS NOT NULL) AND (counter32 IS NOT NULL))" {
		t.Fatalf("unexpected partial uniqueness predicate: %s, %v", predicate, err)
	}

	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	projection := NewProjection(false)
	projection.Id, projection.Label = true, true
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	query := create_record.SelectByByPresentLookupCodeQuery{LookupCode: "", Counter32: 0}
	row, selected, err := client.SelectByByPresentLookupCode(ctx, actor, query, projection)
	if err != nil || row.Id != present || row.Label != "present" || selected != projection ||
		!slices.Equal(trace.Arguments, []any{1, int64(0), "alpha", int32(0), ""}) {
		t.Fatalf("present lookup returned %+v, %+v, %v, args %v", row, selected, err, trace.Arguments)
	}
	query.LookupCode = "missing"
	row, selected, err = client.SelectByByPresentLookupCode(ctx, actor, query, projection)
	if row != (Model{}) || selected != (Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
		t.Fatalf("missing lookup returned %+v, %+v, %v", row, selected, err)
	}

	client, err = newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where create_record.WhereClause, options QueryOptions) (create_record.WhereClause, QueryOptions, error) {
			empty := ""
			where.LookupCodeEq = &empty
			return where, options, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	row, selected, err = client.SelectByByPresentLookupCode(ctx, actor, query, projection)
	if err != nil || row.Id != present || selected != projection {
		t.Fatalf("rewritten present lookup returned %+v, %+v, %v", row, selected, err)
	}
}
