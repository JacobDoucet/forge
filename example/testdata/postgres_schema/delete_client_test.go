package create_record_api

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_binding"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestGeneratedPostgresDeleteClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	id := insertPatchFixture(t, ctx, store)
	const other = "abcdef000000000000000098"
	const missing = "abcdef000000000000000097"
	table := store.Table(record.TableName)
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,label,"tenantId") VALUES ($1,'other','beta')`, other); err != nil {
		t.Fatal(err)
	}

	allowed := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	writeOnly := &fixtureActor{role: enum_role.CreateOnly, tenant: "alpha"}
	veto := errors.New("fixture veto")
	var mode string
	var before, beforeSecond, onDelete int
	client, err := newPostgresMutationClient(store, MutationHooks{},
		Hooks{
			OnBeforeDelete: func(_ context.Context, _ permissions.Actor, proposed string) (string, error) {
				before++
				switch mode {
				case "rewrite":
					return strings.ToUpper(id), nil
				case "forbidden rewrite":
					return other, nil
				case "actor changed before delete":
					allowed.tenant = "beta"
				}
				return proposed, nil
			},
			OnDelete: func(callbackCtx context.Context, _ permissions.Actor, canonical string, err error) error {
				onDelete++
				if err != nil || canonical != id {
					t.Fatalf("veto hook was called with %q and %v", canonical, err)
				}
				switch mode {
				case "veto":
					return veto
				case "actor changed in veto":
					allowed.tenant = "beta"
				case "row moved after preflight":
					_, err = store.Executor().Exec(callbackCtx, "UPDATE "+table+` SET "tenantId"='beta' WHERE id=$1`, id)
					return err
				}
				return nil
			},
		},
		Hooks{OnBeforeDelete: func(_ context.Context, _ permissions.Actor, proposed string) (string, error) {
			beforeSecond++
			return proposed, nil
		}},
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := client.Delete(ctx, writeOnly, id); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized ||
		before != 0 || beforeSecond != 0 || onDelete != 0 {
		t.Fatalf("unapproved actor reached delete hooks: %v, %d/%d/%d", err, before, beforeSecond, onDelete)
	}

	notFound := client.Delete(ctx, allowed, missing)
	if coded_error.ResolveErrorCode(notFound) != coded_error.CodeNotFound || onDelete != 0 {
		t.Fatalf("missing delete returned %v, veto calls=%d", notFound, onDelete)
	}
	mode = "forbidden rewrite"
	if err := client.Delete(ctx, allowed, id); err == nil || err.Error() != notFound.Error() || onDelete != 0 {
		t.Fatalf("forbidden rewrite differed from absence: %v, veto calls=%d", err, onDelete)
	}
	mode = "actor changed before delete"
	second := beforeSecond
	if err := client.Delete(ctx, allowed, id); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || beforeSecond != second || onDelete != 0 {
		t.Fatalf("changed actor reached later hooks: %v, %d/%d", err, beforeSecond, onDelete)
	}
	allowed.tenant = "alpha"

	mode = "veto"
	if err := client.Delete(ctx, allowed, id); !errors.Is(err, veto) || onDelete != 1 {
		t.Fatalf("legacy veto was not preserved: %v, veto calls=%d", err, onDelete)
	}
	assertClientDeletePresence(t, ctx, store, id, true)
	mode = "actor changed in veto"
	if err := client.Delete(ctx, allowed, id); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || onDelete != 2 {
		t.Fatalf("actor change during veto returned %v, veto calls=%d", err, onDelete)
	}
	allowed.tenant = "alpha"
	assertClientDeletePresence(t, ctx, store, id, true)

	mode = "row moved after preflight"
	if err := client.Delete(ctx, allowed, id); err == nil || err.Error() != notFound.Error() || onDelete != 3 {
		t.Fatalf("post-preflight scope change returned %v, veto calls=%d", err, onDelete)
	}
	assertClientDeletePresence(t, ctx, store, id, true)
	if _, err := store.Executor().Exec(ctx, "UPDATE "+table+` SET "tenantId"='alpha' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}

	mode = "rewrite"
	if err := client.Delete(ctx, allowed, "alias for fixture"); err != nil || onDelete != 4 {
		t.Fatalf("canonical rewritten delete returned %v, veto calls=%d", err, onDelete)
	}
	assertClientDeletePresence(t, ctx, store, id, false)
	assertClientDeletePresence(t, ctx, store, other, true)
}

func TestGeneratedDeleteClientSanitizesStorageErrors(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	id := insertPatchFixture(t, ctx, store)
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	if err := client.Delete(ctx, actor, "invalid"); coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
		t.Fatalf("invalid ID returned %v", err)
	}

	table := store.Table(record.TableName)
	relation := store.Table("hidden_reference")
	create := "CREATE TABLE " + relation + " (target text COLLATE pg_catalog.\"C\" REFERENCES " + table + " (id) ON DELETE RESTRICT)"
	if _, err := store.Executor().Exec(ctx, create); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+relation+" (target) VALUES ($1)", id); err != nil {
		t.Fatal(err)
	}
	err = client.Delete(ctx, actor, id)
	if err == nil || coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || strings.Contains(err.Error(), "hidden_reference") ||
		strings.Contains(err.Error(), "23503") || strings.Contains(err.Error(), id) {
		t.Fatalf("referential storage error exposed raw details: %v", err)
	}
	assertClientDeletePresence(t, ctx, store, id, true)
}

func TestGeneratedDeleteClientChecksScopeBeforeEachVeto(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	id := insertPatchFixture(t, ctx, store)
	table := store.Table(record.TableName)
	var first, second int
	client, err := newPostgresMutationClient(store, MutationHooks{},
		Hooks{OnDelete: func(ctx context.Context, _ permissions.Actor, _ string, _ error) error {
			first++
			_, err := store.Executor().Exec(ctx, "UPDATE "+table+` SET "tenantId"='beta' WHERE id=$1`, id)
			return err
		}},
		Hooks{OnDelete: func(context.Context, permissions.Actor, string, error) error {
			second++
			return nil
		}},
	)
	if err != nil {
		t.Fatal(err)
	}
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	if err := client.Delete(ctx, actor, id); coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound || first != 1 || second != 0 {
		t.Fatalf("a later veto used a stale scope observation: %v, calls=%d/%d", err, first, second)
	}
	assertClientDeletePresence(t, ctx, store, id, true)
}

func TestGeneratedDeleteClientReportsUnknownCommit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	commitCtx, cancelCommit := context.WithCancel(ctx)
	defer cancelCommit()
	tracer := &patchCommitProbe{cancel: cancelCommit}
	store := createFixtureStore(t, ctx, tracer)
	id := insertPatchFixture(t, ctx, store)
	var vetoCalls int
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnDelete: func(context.Context, permissions.Actor, string, error) error {
			vetoCalls++
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	tracer.active.Store(true)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	if err := client.Delete(commitCtx, actor, id); !errors.Is(err, mutation.ErrUnknownOutcome) ||
		coded_error.ResolveErrorCode(err) != coded_error.CodeUnexpected || vetoCalls != 1 {
		t.Fatalf("unknown deletion returned %v, veto calls=%d", err, vetoCalls)
	}
}

func assertClientDeletePresence(t *testing.T, ctx context.Context, store postgres_binding.Store, id string, want bool) {
	t.Helper()
	query := "SELECT EXISTS(SELECT FROM " + store.Table(record.TableName) + " WHERE id=$1)"
	var present bool
	if err := store.Executor().QueryRow(ctx, query, id).Scan(&present); err != nil || present != want {
		t.Fatalf("storage presence for %q = %t, want %t, err=%v", id, present, want, err)
	}
}
