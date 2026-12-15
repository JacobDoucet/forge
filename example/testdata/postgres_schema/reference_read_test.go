package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_binding"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/reference_agent"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/reference_task"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_reference"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/mutation/core"
	"github.com/jackc/pgx/v5"
)

type referenceActor struct {
	postgres_search_fixture.Worker
	role   enum_role.Value
	tenant string
}

func (actor *referenceActor) GetActorRoles() []actor_role.Model {
	return []actor_role.Model{{Role: actor.role, TenantId: actor.tenant}}
}

type referenceTrace struct {
	postgres_search_fixture.QueryTrace
	calls int
}

func (trace *referenceTrace) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	trace.calls++
	return trace.QueryTrace.TraceQueryStart(ctx, conn, data)
}

func TestPostgresAuthorizedToOneReference(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &referenceTrace{}
	stores := postgres_search_fixture.Stores(t, ctx, "to_one_reference", trace)
	work := stores["work"]
	execute := func(statement string, args ...any) {
		t.Helper()
		if _, err := work.Executor().Exec(ctx, statement, args...); err != nil {
			t.Fatal(err)
		}
	}
	id := func(value int) string { return fmt.Sprintf("%024x", value) }
	agent := func(key int, tenant string) string {
		t.Helper()
		execute("INSERT INTO "+work.Table("reference_agents")+` (id,"tenantId",label,"privateNote") VALUES ($1,$2,$3,$4)`, id(key), tenant, "assigned", "restricted")
		return id(key)
	}
	task := func(key int, tenant string, delegate any) string {
		t.Helper()
		execute("INSERT INTO "+work.Table(reference_task.TableName)+` (id,"tenantId",label,"delegateId") VALUES ($1,$2,$3,$4)`, id(key), tenant, "review", delegate)
		return id(key)
	}
	alphaAgent, betaAgent := agent(1, "alpha"), agent(2, "beta")
	alphaTask := task(10, "alpha", alphaAgent)
	foreignSource := task(11, "beta", alphaAgent)
	foreignTarget := task(12, "alpha", betaAgent)
	unassigned := task(13, "alpha", nil)
	execute("INSERT INTO "+work.Table("reference_attempts")+` (id,"tenantId","taskKey") VALUES ($1,$2,$3)`, id(14), "alpha", alphaTask)
	execute("INSERT INTO "+work.Table("reference_attempts")+` (id,"tenantId","taskKey") VALUES ($1,$2,$3)`, id(15), "alpha", foreignSource)

	actor := &referenceActor{role: enum_role.TenantUser, tenant: "alpha"}
	before := trace.calls
	row, selected, err := postgres_reference.LookupReferenceTask_DelegateId(ctx, work, actor, strings.ToUpper(alphaTask), []string{"label", "privateNote"})
	if err != nil || row.Id != alphaAgent || row.Label == nil || *row.Label != "assigned" || row.PrivateNote != nil || !slices.Equal(selected, []string{"label"}) {
		t.Fatalf("to-one projection returned %+v, %v, %v", row, selected, err)
	}
	if trace.calls != before+1 || !strings.Contains(trace.Statement, `SELECT "delegateId"`) ||
		!strings.Contains(trace.Statement, "AS MATERIALIZED") || strings.Contains(trace.Statement, "privateNote") ||
		strings.Contains(trace.Statement, alphaTask) || !reflect.DeepEqual(trace.Arguments, []any{alphaTask, "alpha", "alpha"}) {
		t.Fatalf("unexpected authorized read statement %s, args %v", trace.Statement, trace.Arguments)
	}

	before = trace.calls
	parent, selected, err := postgres_reference.LookupReferenceAttempt_TaskKey(ctx, work, actor, id(14), []string{"label"})
	if err != nil || parent.Id != alphaTask || parent.Label == nil || *parent.Label != "review" ||
		!slices.Equal(selected, []string{"label"}) || trace.calls != before+1 || !strings.Contains(trace.Statement, `SELECT "taskKey"`) {
		t.Fatalf("aliased parent lookup returned %+v, %v, %v, SQL %s", parent, selected, err, trace.Statement)
	}
	parent, selected, err = postgres_reference.LookupReferenceAttempt_TaskKey(ctx, work, actor, id(15), []string{"label"})
	if err != postgres_read.ErrNotFound || parent.Id != "" || selected != nil {
		t.Fatalf("parent outside target scope returned %+v, %v, %v", parent, selected, err)
	}

	// Both endpoints must be readable so only the link grant can deny this lookup.
	noLink := &referenceActor{role: enum_role.User}
	if task, _, err := reference_task.ReadScalarByID(ctx, work, noLink, alphaTask, nil); err != nil || task.Id != alphaTask {
		t.Fatalf("denied-link actor cannot read source: %+v, %v", task, err)
	}
	if agent, _, err := reference_agent.ReadScalarByID(ctx, work, noLink, alphaAgent, nil); err != nil || agent.Id != alphaAgent {
		t.Fatalf("denied-link actor cannot read target: %+v, %v", agent, err)
	}

	for _, tc := range []struct {
		name       string
		store      postgres_binding.Store
		actor      *referenceActor
		id         string
		err        error
		statements int
	}{
		{"missing source", work, actor, id(99), postgres_read.ErrNotFound, 1},
		{"source row denied", work, actor, foreignSource, postgres_read.ErrNotFound, 1},
		{"target row denied", work, actor, foreignTarget, postgres_read.ErrNotFound, 1},
		{"absent link", work, actor, unassigned, postgres_read.ErrNotFound, 1},
		{"source grant denied", work, &referenceActor{}, alphaTask, postgres_read.ErrNotFound, 0},
		{"field grant denied", work, noLink, alphaTask, postgres_read.ErrNotFound, 0},
		{"target grant denied", work, &referenceActor{role: enum_role.CreateOnly}, alphaTask, postgres_read.ErrNotFound, 0},
		{"different logical store", stores["audit"], actor, alphaTask, mutation.ErrInvalid, 0},
		{"invalid source ID", work, actor, "invalid", mutation.ErrInvalid, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := trace.calls
			got, visible, err := postgres_reference.LookupReferenceTask_DelegateId(ctx, tc.store, tc.actor, tc.id, []string{"label"})
			if !errors.Is(err, tc.err) || got.Id != "" || got.Label != nil || visible != nil || trace.calls != before+tc.statements {
				t.Fatalf("lookup returned %+v, %v, %v after %d statements", got, visible, err, trace.calls-before)
			}
			if tc.err == postgres_read.ErrNotFound && err != postgres_read.ErrNotFound {
				t.Fatalf("missing reference returned nonuniform error %v", err)
			}
		})
	}

	canceled, stop := context.WithCancel(ctx)
	stop()
	before = trace.calls
	if _, _, err := postgres_reference.LookupReferenceTask_DelegateId(canceled, work, actor, alphaTask, nil); !errors.Is(err, context.Canceled) || trace.calls != before {
		t.Fatalf("canceled reference lookup returned %v after %d statements", err, trace.calls-before)
	}
}
