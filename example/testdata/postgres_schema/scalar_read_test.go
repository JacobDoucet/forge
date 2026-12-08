package create_record_api

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/create_record"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_binding"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAuthorizedScalarReadByID(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	probe := &scalarReadProbe{}
	store := createFixtureStore(t, ctx, probe)
	id := insertPatchFixture(t, ctx, store)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	project := []string{"label", "writeOnly", "occurredAt", "label", "id"}
	row, selected, err := record.ReadScalarByID(ctx, store, actor, strings.ToUpper(id), project)
	if err != nil || row.Id != id || row.Label == nil || *row.Label != "original" || row.OccurredAt != nil ||
		row.WriteOnly != nil || row.TenantId != nil || !slices.Equal(selected, []string{"label", "occurredAt"}) {
		t.Fatalf("projected read returned %+v, %v and %v", row, selected, err)
	}
	reads := probe.Queries()
	if len(reads) != 1 || !strings.Contains(reads[0], "AS MATERIALIZED") || strings.Contains(reads[0], `"writeOnly"`) || !strings.Contains(reads[0], `candidate."label"`) ||
		!strings.Contains(reads[0], `candidate."occurredAt"`) || strings.Contains(reads[0], id) {
		t.Fatalf("unexpected projected SELECT: %v", reads)
	}

	zero := time.Time{}
	if _, err := store.Executor().Exec(ctx, "UPDATE "+store.Table(record.TableName)+` SET "occurredAt"=$1 WHERE id=$2`, zero, id); err != nil {
		t.Fatal(err)
	}
	row, selected, err = record.ReadScalarByID(ctx, store, actor, id, []string{"occurredAt"})
	if err != nil || row.Id != id || row.Label != nil || row.OccurredAt == nil || !row.OccurredAt.IsZero() ||
		!slices.Equal(selected, []string{"occurredAt"}) {
		t.Fatalf("present zero and unselected required fields returned %+v, %v and %v", row, selected, err)
	}
	row, selected, err = record.ReadScalarByID(ctx, store, actor, id, []string{"writeOnly"})
	if err != nil || row != (record.Row{Id: id}) || len(selected) != 0 {
		t.Fatalf("filtered projection returned %+v, %v and %v", row, selected, err)
	}

	for _, tc := range []struct {
		name    string
		store   postgres_binding.Store
		actor   *fixtureActor
		id      string
		fields  []string
		err     error
		queries int
	}{
		{"missing", store, actor, "000000000000000000000000", project, postgres_read.ErrNotFound, 1},
		{"out of scope", store, &fixtureActor{role: enum_role.TenantUser, tenant: "not alpha"}, id, project, postgres_read.ErrNotFound, 1},
		{"write grant without read", store, &fixtureActor{role: enum_role.CreateOnly, tenant: "alpha"}, id, project, mutation.ErrUnauthorized, 0},
		{"unknown projection", store, actor, id, []string{"unsupported.path"}, mutation.ErrInvalid, 0},
		{"invalid id", store, actor, "invalid", project, mutation.ErrInvalid, 0},
		{"unbound store", postgres_binding.Store{}, actor, id, project, mutation.ErrInvalid, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prior := len(probe.Queries())
			got, projection, err := record.ReadScalarByID(ctx, tc.store, tc.actor, tc.id, tc.fields)
			if got != (record.Row{}) || projection != nil || !errors.Is(err, tc.err) || len(probe.Queries())-prior != tc.queries {
				t.Fatalf("got %+v, %v, %v, queries=%d", got, projection, err, len(probe.Queries())-prior)
			}
		})
	}
}

func TestAuthoritativeScalarReadRejectsReplica(t *testing.T) {
	rawPort := os.Getenv("FORGE_TEST_SCHEMA_POSTGRES_REPLICA_PORT")
	if rawPort == "" {
		t.Skip("set FORGE_TEST_SCHEMA_POSTGRES_REPLICA_PORT to the disposable streaming standby")
	}
	port, err := strconv.ParseUint(rawPort, 10, 16)
	if err != nil || port == 0 {
		t.Fatal("expected the disposable loopback standby port")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	stores, primary := createFixtureStores(t, ctx)
	store := stores["work"]
	id := insertPatchFixture(t, ctx, store)
	replica := make(map[string]postgres_binding.Binding, len(primary))
	for name, binding := range primary {
		config := binding.Pool.Config()
		config.ConnConfig.Port = uint16(port)
		pool, err := pgxpool.NewWithConfig(ctx, config)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		replica[name] = postgres_binding.Binding{Pool: pool, Schema: binding.Schema}
	}
	var recovering bool
	if err := replica["work"].Pool.QueryRow(ctx, "SELECT pg_catalog.pg_is_in_recovery()").Scan(&recovering); err != nil || !recovering {
		t.Fatalf("fixture is not a streaming standby: recovering=%t err=%v", recovering, err)
	}
	query := "SELECT label FROM " + store.Table(record.TableName) + " WHERE id=$1"
	for {
		var label string
		err := replica["work"].Pool.QueryRow(ctx, query, id).Scan(&label)
		if err == nil {
			if label != "original" {
				t.Fatalf("standby row label is %q", label)
			}
			break
		}
		var pgErr *pgconn.PgError
		if !errors.Is(err, pgx.ErrNoRows) && (!errors.As(err, &pgErr) || pgErr.Code != "42P01") {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
			t.Fatal("fixture write did not reach the standby")
		case <-time.After(25 * time.Millisecond):
		}
	}
	replicaStores, err := postgres_binding.Resolve(ctx, replica)
	if err != nil {
		t.Fatal(err)
	}
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	got, selected, err := record.ReadScalarByID(ctx, replicaStores["work"], actor, id, []string{"label"})
	if got != (record.Row{}) || selected != nil || !errors.Is(err, postgres_read.ErrReadReplica) {
		t.Fatalf("authoritative lookup against a replicated record returned %+v, %v and %v", got, selected, err)
	}

	for _, searchID := range []string{id, "000000000000000000000001"} {
		rows, projection, err := readPostgresSearchPage(ctx, replicaStores["work"], actor, create_record.WhereClause{IdEq: &searchID}, NewProjection(true), create_record.SortParams{}, postgres_read.PageBounds{Limit: 2})
		if rows.Data != nil || rows.Total != 0 || rows.Skip != 0 || projection != (Projection{}) || !errors.Is(err, postgres_read.ErrReadReplica) {
			t.Fatalf("authoritative search on standby returned %+v, %+v and %v", rows, projection, err)
		}
	}

	rows, projection, err := readPostgresSearchOptions(ctx, replicaStores["work"], actor, create_record.WhereClause{IdEq: &id}, QueryOptions{Limit: 2, Skip: 1})
	if rows.Data != nil || rows.Total != 0 || rows.Skip != 0 || projection != (Projection{}) || !errors.Is(err, postgres_read.ErrReadReplica) {
		t.Fatalf("offset masked standby: %+v, %+v, %v", rows, projection, err)
	}

	vetoCalls := 0
	client, err := newPostgresMutationClient(replicaStores["work"], MutationHooks{}, Hooks{
		OnDelete: func(context.Context, permissions.Actor, string, error) error {
			vetoCalls++
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	err = client.Delete(ctx, actor, id)
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || vetoCalls != 0 {
		t.Fatalf("replica preflight let a legacy veto run: err=%v calls=%d", err, vetoCalls)
	}

	searchCalls := 0
	reader, err := newPostgresMutationClient(replicaStores["work"], MutationHooks{}, Hooks{
		OnSearch: func(_ context.Context, _ permissions.Actor, query QueryResult, _ Projection, err error) error {
			searchCalls++
			if len(query.Data) != 0 || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected {
				t.Fatalf("replica supplied an unauthorized read result: %+v and %v", query, err)
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	value, projection, err := reader.SelectById(ctx, actor, create_record.SelectByIdQuery{Id: id}, NewProjection(true))
	if value != (Model{}) || projection != (Projection{}) || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || searchCalls != 1 {
		t.Fatalf("authoritative client on standby returned %+v, %+v and %v, hooks=%d", value, projection, err, searchCalls)
	}
}

type scalarReadProbe struct {
	mu      sync.Mutex
	queries []string
}

func (probe *scalarReadProbe) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "pg_catalog.pg_is_in_recovery") {
		probe.mu.Lock()
		probe.queries = append(probe.queries, data.SQL)
		probe.mu.Unlock()
	}
	return ctx
}

func (*scalarReadProbe) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (probe *scalarReadProbe) Queries() []string {
	probe.mu.Lock()
	defer probe.mu.Unlock()
	return slices.Clone(probe.queries)
}
