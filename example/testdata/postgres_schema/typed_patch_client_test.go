package create_record_api

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/create_record"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_binding"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	"example.com/forge-bootstrap-fixture/generated/mutation"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	field "example.com/forge-bootstrap-fixture/generated/mutation/fields/create_record"
	scopedfield "example.com/forge-bootstrap-fixture/generated/mutation/fields/scoped_patch"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/scoped_patch"
	"github.com/jackc/pgx/v5"
)

var _ mutation.ScalarGuard[create_record.Model, string] = field.Field_TenantId()
var _ mutation.OrderedGuard[scoped_patch.Model, int32] = scopedfield.Field_Value()
var _ mutation.OptionalOrderedPatchField[scoped_patch.Model, int32] = scopedfield.Field_Value()

func TestTypedPostgresMutationClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	id := insertPatchFixture(t, ctx, store)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	createHooksCalled := 0
	legacy := Hooks{
		OnUpdate: func(context.Context, permissions.Actor, create_record.Model, create_record.Projection, error) error {
			return nil
		},
		OnBeforeCreate: func(_ context.Context, _ permissions.Actor, obj create_record.Model, selection create_record.Projection) (create_record.Model, create_record.Projection, error) {
			createHooksCalled++
			obj.Label = "created through hook"
			return obj, selection, nil
		},
	}
	if client, err := newPostgresMutationClient(store, MutationHooks{}, legacy); client != nil || !errors.Is(err, mutation.ErrUnsupported) {
		t.Fatalf("legacy hook required acknowledgement: %v, %v", client, err)
	}
	if client, err := newPostgresMutationClient(postgres_binding.Store{}, MutationHooks{}); client != nil || !errors.Is(err, mutation.ErrInvalid) {
		t.Fatalf("accepted unbound store: %v, %v", client, err)
	}
	if client, err := AsMutationClient(New(&UnimplementedClient{})); client != nil || !errors.Is(err, mutation.ErrUnsupported) {
		t.Fatalf("accepted unsupported client: %v, %v", client, err)
	}
	var invalidClient *postgresMutationClient
	if client, err := AsMutationClient(invalidClient); client != nil || !errors.Is(err, mutation.ErrUnsupported) {
		t.Fatalf("accepted typed nil client: %v, %v", client, err)
	}

	var before, after int
	var mode string
	hookFailure := errors.New("fixture callback error")
	client, err := newPostgresMutationClient(store, MutationHooks{
		AcknowledgeLegacyUpdateHooks: true,
		Before: func(_ context.Context, _ permissions.Actor, input MutationRequest) (MutationRequest, error) {
			before++
			switch mode {
			case "denied guard":
				input.Where = mutation.Where(field.Field_WriteOnly().Eq("hidden"))
			case "bad assignment":
				input.Operations = mutation.New(field.Field_Label().Set(""))
			case "actor changed":
				actor.tenant = "beta"
			case "callback failure":
				return MutationRequest{}, hookFailure
			case "valid rewrite":
				input.Operations = mutation.New(field.Field_Label().Set("rewritten"))
				input.Where = mutation.Where(mutation.And(field.Field_Id().Eq(strings.ToUpper(id)), field.Field_TenantId().Eq("alpha")))
			default:
				t.Fatalf("pre-hook called for invalid input %q", mode)
			}
			return input, nil
		},
		After: func(_ context.Context, _ permissions.Actor, _ MutationRequest, result mutation.Result, err error) error {
			after++
			if err != nil || result.Outcome != mutation.OutcomeModified {
				t.Fatalf("success callback received %+v and %v", result, err)
			}
			return hookFailure
		},
	}, legacy)
	if err != nil {
		t.Fatal(err)
	}
	if capable, err := AsMutationClient(client); err != nil || capable != client {
		t.Fatalf("capability lookup returned %v and %v", capable, err)
	}
	obj := create_record.Model{Id: id, Label: "unselected"}
	if _, _, err := client.Update(ctx, actor, obj, create_record.NewProjection(false)); err == nil {
		t.Fatal("a legacy hook masked an Update with no selected fields")
	}

	rejected := mutation.Result{Outcome: mutation.OutcomeRejected}
	request := MutationRequest{ID: strings.ToUpper(id), Operations: mutation.New(field.Field_Label().Set("submitted"))}
	invalid := request
	invalid.Operations = mutation.New(field.Field_Label().Set(""))
	forged := mutation.NewScalarField[create_record.Model, string](core.FieldSpec{Model: "CreateRecord", Name: "label"})
	unsupported := request
	unsupported.Operations = mutation.New(forged.SetIf(forged.Eq("original"), "not supported"))
	unsupportedGuard := request
	unsupportedGuard.Where = mutation.Where(forged.IsNull())
	for _, input := range []MutationRequest{invalid, unsupported, unsupportedGuard} {
		if got, err := client.Mutate(ctx, actor, input); got != rejected || !errors.Is(err, mutation.ErrInvalid) {
			t.Fatalf("invalid request reached the mutation path: %+v and %v", got, err)
		}
	}
	readDenied := &fixtureActor{role: enum_role.CreateOnly, tenant: "alpha"}
	if got, err := client.Mutate(ctx, readDenied, request); got != rejected || !errors.Is(err, mutation.ErrUnauthorized) || before != 0 || after != 0 {
		t.Fatalf("initial rejection ran hooks: %+v, %v, before=%d after=%d", got, err, before, after)
	}

	for _, tc := range []struct {
		name string
		err  error
	}{
		{"denied guard", mutation.ErrUnauthorized},
		{"bad assignment", mutation.ErrInvalid},
		{"actor changed", mutation.ErrUnauthorized},
		{"callback failure", hookFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mode = tc.name
			actor.tenant = "alpha"
			got, err := client.Mutate(ctx, actor, request)
			if got != rejected || !errors.Is(err, tc.err) || after != 0 {
				t.Fatalf("rejected rewrite returned %+v and %v, after=%d", got, err, after)
			}
		})
	}
	getRow := func() record.FullRow {
		t.Helper()
		query := "SELECT " + record.ColumnsWithAudit + " FROM " + store.Table(record.TableName) + " WHERE id=$1"
		row, err := record.ScanWithAudit(store.Executor().QueryRow(ctx, query, id))
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	if row := getRow(); row.Label == nil || *row.Label != "original" || row.Audit.Updated != nil {
		t.Fatalf("rejected rewrites persisted data: %+v", row)
	}

	mode = "valid rewrite"
	actor.tenant = "alpha"
	got, err := client.Mutate(ctx, actor, request)
	var afterErr *mutation.PostCommitError
	if got != (mutation.Result{Outcome: mutation.OutcomeModified, CountsKnown: true, MatchedCount: 1, ModifiedCount: 1}) ||
		!errors.As(err, &afterErr) || !errors.Is(err, hookFailure) || after != 1 || before != 5 {
		t.Fatalf("after failure masked acknowledged result: %+v and %v, before=%d after=%d", got, err, before, after)
	}
	row := getRow()
	if row.Label == nil || *row.Label != "rewritten" || row.Audit.Updated == nil || row.Audit.Updated.ActorId != actor.GetActorId() ||
		row.Audit.UpdatedByWorker == nil || *row.Audit.Updated != *row.Audit.UpdatedByWorker {
		t.Fatalf("rewritten value or actor trace did not persist: %+v", row)
	}
	created, _, err := client.Create(ctx, actor, create_record.Model{Label: "new", TenantId: "alpha"}, create_record.Projection{Label: true, TenantId: true})
	if err != nil || created.Label != "created through hook" || createHooksCalled != 1 {
		t.Fatalf("supported Create hook returned %+v and %v, calls=%d", created, err, createHooksCalled)
	}
}

func TestTypedPatchSkipsAfterHookOnUnacknowledgedCommit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	commitCtx, cancelCommit := context.WithCancel(ctx)
	defer cancelCommit()
	tracer := &patchCommitProbe{cancel: cancelCommit}
	store := createFixtureStore(t, ctx, tracer)
	id := insertPatchFixture(t, ctx, store)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	var after int
	client, err := newPostgresMutationClient(store, MutationHooks{
		After: func(context.Context, permissions.Actor, MutationRequest, mutation.Result, error) error {
			after++
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	tracer.active.Store(true)
	request := MutationRequest{ID: id, Operations: mutation.New(field.Field_Label().Set("maybe persisted"))}
	got, err := client.Mutate(commitCtx, actor, request)
	if got != (mutation.Result{Outcome: mutation.OutcomeUnknown}) || !errors.Is(err, mutation.ErrUnknownOutcome) ||
		!errors.Is(err, context.Canceled) || after != 0 {
		t.Fatalf("unknown commit notified after hook: %+v and %v, after=%d", got, err, after)
	}
}

type patchCommitProbe struct {
	cancel context.CancelFunc
	active atomic.Bool
}

func (probe *patchCommitProbe) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if probe.active.Load() && data.SQL == "commit" {
		probe.cancel()
	}
	return ctx
}

func (*patchCommitProbe) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func insertPatchFixture(t *testing.T, ctx context.Context, store postgres_binding.Store) string {
	t.Helper()
	const id = "abcdef000000000000000099"
	query := "INSERT INTO " + store.Table(record.TableName) + ` (id,label,"tenantId","writeOnly") VALUES ($1,'original','alpha','hidden')`
	if _, err := store.Executor().Exec(ctx, query, id); err != nil {
		t.Fatal(err)
	}
	return id
}
