package compatibility

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	pf "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/project"
	tf "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/task"
	tenantfields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/tenant_record"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/project_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/tenant_record_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/event"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/writeconcern"
)

type batchFixture struct {
	db               *mongo.Database
	tasks            task_api.MutationClient
	projects         project_api.MutationClient
	task             task_api.MutationRequest
	project          project_api.MutationRequest
	actor            *user.Model
	commits, updates atomic.Int32
	cancelOnUpdate   context.CancelFunc
}

func replica(t testing.TB) *batchFixture {
	t.Helper()
	socket := os.Getenv("FORGE_TEST_REPLICA_SOCKET")
	if socket == "" {
		t.Skip("run scripts/test-mongo-replica.sh with the regenerated example")
	}
	if !strings.HasPrefix(socket, "/tmp/forge-rs-") || !strings.HasSuffix(socket, "/socket/mongodb-27017.sock") {
		t.Fatal("expected disposable local socket")
	}
	f := new(batchFixture)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	monitor := &event.CommandMonitor{Started: func(_ context.Context, e *event.CommandStartedEvent) {
		switch e.CommandName {
		case "commitTransaction":
			f.commits.Add(1)
			wc := e.Command.Lookup("writeConcern")
			if wc.Document().Lookup("w").StringValue() != "majority" || !wc.Document().Lookup("j").Boolean() {
				t.Errorf("weak commit: %v", wc)
			}
		case "update":
			f.updates.Add(1)
			if _, err := e.Command.LookupErr("autocommit"); err == nil {
				if _, err := e.Command.LookupErr("writeConcern"); err == nil {
					t.Error("transaction applied per-operation concern")
				}
				if _, err := e.Command.LookupErr("startTransaction"); err == nil && e.Command.Lookup("readConcern", "level").StringValue() != "snapshot" {
					t.Error("missing snapshot")
				}
			}
		}
	}, Succeeded: func(_ context.Context, e *event.CommandSucceededEvent) {
		if e.CommandName == "update" && f.cancelOnUpdate != nil {
			f.cancelOnUpdate()
		}
	}}
	client, err := mongo.Connect(ctx, options.Client().SetHosts([]string{socket}).SetDirect(true).SetReplicaSet("forgeTest").SetMonitor(monitor))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Disconnect(context.Background()) })
	db := client.Database("forge_batch_" + primitive.NewObjectID().Hex())
	t.Cleanup(func() { db.Drop(context.Background()) })
	f.db = db
	id := primitive.NewObjectID()
	for _, name := range []string{"tasks", "projects"} {
		_, err = db.Collection(name).InsertOne(ctx, bson.M{"_id": id, "counter32": int32(0), "name": "old"})
		if err != nil {
			t.Fatal(err)
		}
	}
	// An application can pass clients with weaker inherited write concerns.
	// Only the transaction's majority+journaled concern may govern the batch.
	weakDB := client.Database(db.Name(), options.Database().SetWriteConcern(writeconcern.New(writeconcern.W(0))))
	f.tasks, err = task_api.NewMongoMutationClient(weakDB, task_api.MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	f.projects, err = project_api.NewMongoMutationClient(db, project_api.MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	f.task = task_api.MutationRequest{ID: id.Hex(), Operations: mutation.New(tf.Field_Counter32().Increment(1))}
	f.project = project_api.MutationRequest{ID: id.Hex(), Operations: mutation.New(pf.Field_Name().Set("new"))}
	f.actor = &user.Model{Id: primitive.NewObjectID().Hex(), ActorRoles: []actor_role.Model{{Role: enum_role.Admin}}}
	return f
}
func (f *batchFixture) steps() []mutation.Step {
	return []mutation.Step{task_api.TransactionStep(f.tasks, f.actor, f.task), project_api.TransactionStep(f.projects, f.actor, f.project)}
}
func (f *batchFixture) read(t testing.TB, collection string) bson.Raw {
	t.Helper()
	raw, err := f.db.Collection(collection).FindOne(context.Background(), bson.M{}).Raw()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func (f *batchFixture) counter(t testing.TB) int64 {
	return f.read(t, "tasks").Lookup("counter32").AsInt64()
}

func TestTransactionReplicaCommit(t *testing.T) {
	f := replica(t)
	r, err := mutation.Commit(context.Background(), f.steps()...)
	if err != nil || r.Outcome != mutation.TransactionCommitted || len(r.Results) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	for _, v := range r.Results {
		if !v.CountsKnown || v.ModifiedCount != 1 || v.MatchedCount != 1 {
			t.Fatal(v)
		}
	}
	if f.counter(t) != 1 || f.read(t, "projects").Lookup("name").StringValue() != "new" {
		t.Fatal("missing updates")
	}
	for _, name := range []string{"tasks", "projects"} {
		raw := f.read(t, name)
		if raw.Lookup("updated", "actorId").StringValue() != f.actor.Id || raw.Lookup("updatedByUser", "actorId").StringValue() != f.actor.Id {
			t.Fatal("missing attribution")
		}
	}
	r, err = mutation.Commit(context.Background(), f.steps()...)
	if err != nil || r.Results[1].Outcome != mutation.OutcomeUnchanged {
		t.Fatalf("unchanged is a match: %+v %v", r, err)
	}
}
func TestTransactionReplicaRollback(t *testing.T) {
	f := replica(t)
	ctx := context.Background()
	after := 0
	hooked, err := task_api.NewMongoMutationClient(f.db, task_api.MutationHooks{After: func(context.Context, permissions.Actor, task_api.MutationRequest, mutation.Result, error) error {
		after++
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	f.tasks = hooked
	f.project.Where = mutation.Where(pf.Field_Name().Eq("wrong"))
	r, err := mutation.Commit(ctx, f.steps()...)
	if !errors.Is(err, mutation.ErrNotMatched) || r.Outcome != mutation.TransactionAborted || r.Results != nil || f.updates.Load() != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	f.project.Where = nil
	if _, err := f.db.Collection("projects").Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "name", Value: 1}}, Options: options.Index().SetUnique(true)}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Collection("projects").InsertOne(ctx, bson.M{"name": "new"}); err != nil {
		t.Fatal(err)
	}
	r, err = mutation.Commit(ctx, f.steps()...)
	if !mongo.IsDuplicateKeyError(err) || r.Outcome != mutation.TransactionAborted || r.Results != nil || after != 0 || f.counter(t) != 0 {
		t.Fatalf("partial write or notification %+v %v", r, err)
	}
}
func TestTransactionReplicaReject(t *testing.T) {
	f := replica(t)
	ctx := context.Background()
	check := func(c context.Context, want error, steps ...mutation.Step) {
		t.Helper()
		r, err := mutation.Commit(c, steps...)
		if !errors.Is(err, want) || r.Outcome != mutation.TransactionRejected || len(r.Results) != 0 {
			t.Fatalf("want %v, got %+v %v", want, r, err)
		}
	}
	check(ctx, mutation.ErrInvalid)
	check(ctx, mutation.ErrInvalid, task_api.TransactionStep(nil, f.actor, f.task))
	check(ctx, mutation.ErrInvalid, make([]mutation.Step, 101)...)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	check(cancelled, context.Canceled, f.steps()...)
	other := replica(t)
	check(ctx, mutation.ErrUnsupported, f.steps()[0], other.steps()[1])
	session, err := f.db.Client().StartSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.EndSession(ctx)
	check(mongo.NewSessionContext(ctx, session), mutation.ErrUnsupported, f.steps()...)
	if err := session.StartTransaction(); err != nil {
		t.Fatal(err)
	}
	check(mongo.NewSessionContext(ctx, session), mutation.ErrUnsupported, f.steps()...)
	f.actor.ActorRoles[0].Role = enum_role.User
	check(ctx, mutation.ErrUnauthorized, f.steps()...)
	hooked, err := task_api.NewMongoMutationClient(f.db, task_api.MutationHooks{Before: func(_ context.Context, _ permissions.Actor, r task_api.MutationRequest) (task_api.MutationRequest, error) {
		r.Operations = mutation.New(tf.Field_RestrictedNote().Set("denied"))
		return r, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	check(ctx, mutation.ErrUnauthorized, task_api.TransactionStep(hooked, f.actor, f.task))
	if f.updates.Load() != 0 || f.counter(t) != 0 {
		t.Fatal("rejected transaction reached write path")
	}
}

func TestTransactionReplicaTenantGuard(t *testing.T) {
	f := replica(t)
	ctx := context.Background()
	id := primitive.NewObjectID()
	if _, err := f.db.Collection("tenant_records").InsertOne(ctx, bson.M{"_id": id, "tenantId": "a", "name": "old"}); err != nil {
		t.Fatal(err)
	}
	client, err := tenant_record_api.NewMongoMutationClient(f.db, tenant_record_api.MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	req := tenant_record_api.MutationRequest{ID: id.Hex(), Operations: mutation.New(tenantfields.Field_Name().Set("new"))}
	member := &user.Model{Id: primitive.NewObjectID().Hex(), ActorRoles: []actor_role.Model{{Role: enum_role.TenantMember, TenantId: "b"}}}
	commit := func() (mutation.TransactionResult, error) {
		return mutation.Commit(ctx, f.steps()[0], tenant_record_api.TransactionStep(client, member, req))
	}
	result, err := commit()
	if result.Outcome != mutation.TransactionAborted || !errors.Is(err, mutation.ErrNotMatched) || result.Results != nil || f.counter(t) != 0 || f.read(t, "tenant_records").Lookup("name").StringValue() != "old" {
		t.Fatalf("scope mismatch must roll back both writes: %+v %v", result, err)
	}
	member.ActorRoles[0].TenantId = "a"
	result, err = commit()
	if err != nil || result.Outcome != mutation.TransactionCommitted || f.counter(t) != 1 || f.read(t, "tenant_records").Lookup("updated", "actorId").StringValue() != member.Id {
		t.Fatalf("matching tenant: %+v %v", result, err)
	}
}

func TestTransactionReplicaNestedWriteFromBefore(t *testing.T) {
	f := replica(t)
	for _, batch := range []bool{true, false} {
		t.Run(fmt.Sprintf("batch=%t", batch), func(t *testing.T) {
			hooked, err := task_api.NewMongoMutationClient(f.db, task_api.MutationHooks{
				Before: func(ctx context.Context, _ permissions.Actor, r task_api.MutationRequest) (task_api.MutationRequest, error) {
					// Use a derived context, as a helper inside a hook might.
					inner, cancel := context.WithTimeout(ctx, 3*time.Second)
					defer cancel()
					if batch {
						_, err := mutation.Commit(inner, f.steps()[0])
						return r, err
					}
					_, err := f.tasks.Mutate(inner, f.actor, f.task)
					return r, err
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			stale := f.project
			stale.Where = mutation.Where(pf.Field_Name().Eq("not-current"))
			r, err := mutation.Commit(context.Background(), task_api.TransactionStep(hooked, f.actor, f.task), project_api.TransactionStep(f.projects, f.actor, stale))
			if !errors.Is(err, mutation.ErrUnsupported) || r.Outcome != mutation.TransactionRejected || f.counter(t) != 0 || f.updates.Load() != 0 {
				t.Fatalf("nested operation escaped preflight: %+v %v, counter=%d", r, err, f.counter(t))
			}
		})
	}
}

func TestTransactionReplicaCancelAfterWrite(t *testing.T) {
	f := replica(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.cancelOnUpdate = cancel
	r, err := mutation.Commit(ctx, f.steps()...)
	if !errors.Is(err, context.Canceled) || r.Outcome != mutation.TransactionAborted || r.Results != nil || f.commits.Load() != 0 || f.counter(t) != 0 {
		t.Fatalf("cancelled batch %+v %v", r, err)
	}
}

func TestTransactionReplicaConcurrentCAS(t *testing.T) {
	f := replica(t)
	f.project.Where = mutation.Where(pf.Field_Name().Eq("old"))
	const count = 8
	outcomes := make(chan error, count)
	start := make(chan struct{})
	for i := 0; i < count; i++ {
		go func() { <-start; _, err := mutation.Commit(context.Background(), f.steps()...); outcomes <- err }()
	}
	close(start)
	winners := 0
	for i := 0; i < count; i++ {
		if err := <-outcomes; err == nil {
			winners++
		} else if !errors.Is(err, mutation.ErrNotMatched) {
			t.Errorf("unexpected loser %v", err)
		}
	}
	if winners != 1 || f.counter(t) != 1 {
		t.Fatal("expected exactly one committed increment", winners)
	}
}

// Only the private, single-node test server launched by the fixture script has
// test commands enabled. Never target a shared database with failCommand.
func (f *batchFixture) fail(t *testing.T, n int, cmd string, options bson.M) {
	t.Helper()
	options["failCommands"] = bson.A{cmd}
	set := func(mode any) error {
		return f.db.Client().Database("admin").RunCommand(context.Background(), bson.D{
			{Key: "configureFailPoint", Value: "failCommand"}, {Key: "mode", Value: mode}, {Key: "data", Value: options},
		}).Err()
	}
	if err := set(bson.M{"times": n}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := set("off"); err != nil {
			t.Error(err)
		}
	})
}

func TestTransactionReplicaRetries(t *testing.T) {
	for _, tc := range []struct {
		name, cmd string
		times     int
		opts      bson.M
		want      mutation.TransactionOutcome
	}{
		{"transient", "update", 1, bson.M{"errorCode": 112, "errorLabels": bson.A{"TransientTransactionError"}}, mutation.TransactionCommitted},
		{"bounded", "update", 10, bson.M{"errorCode": 112, "errorLabels": bson.A{"TransientTransactionError"}}, mutation.TransactionAborted},
		{"commit_only", "commitTransaction", 1, bson.M{"writeConcernError": bson.M{"code": 64, "errmsg": "test ambiguous acknowledgement"}, "errorLabels": bson.A{"UnknownTransactionCommitResult"}}, mutation.TransactionCommitted},
		{"unknown", "commitTransaction", 20, bson.M{"writeConcernError": bson.M{"code": 64, "errmsg": "test ambiguous acknowledgement"}, "errorLabels": bson.A{"UnknownTransactionCommitResult"}}, mutation.TransactionUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := replica(t)
			before, after := 0, 0
			post := errors.New("test post commit")
			var err error
			f.tasks, err = task_api.NewMongoMutationClient(f.db, task_api.MutationHooks{
				Before: func(_ context.Context, _ permissions.Actor, r task_api.MutationRequest) (task_api.MutationRequest, error) {
					before++
					return r, nil
				},
				After: func(ctx context.Context, _ permissions.Actor, _ task_api.MutationRequest, r mutation.Result, opErr error) error {
					if mongo.SessionFromContext(ctx) != nil || !r.CountsKnown || opErr != nil || f.counter(t) != 1 {
						t.Error("premature callback")
					}
					after++
					return post
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			f.fail(t, tc.times, tc.cmd, tc.opts)
			r, err := mutation.Commit(context.Background(), f.steps()...)
			if before != 1 || r.Outcome != tc.want {
				t.Fatalf("before=%d %+v %v", before, r, err)
			}
			if tc.cmd == "commitTransaction" && (f.updates.Load() != 2 || f.commits.Load() < 2) {
				t.Fatal("must retry only commit", f.updates.Load(), f.commits.Load())
			}
			switch tc.want {
			case mutation.TransactionCommitted:
				var hookErr *mutation.PostCommitError
				if after != 1 || !errors.Is(err, post) || !errors.As(err, &hookErr) || len(r.Results) != 2 || f.counter(t) != 1 {
					t.Fatalf("after=%d %+v %v", after, r, err)
				}
			case mutation.TransactionUnknown:
				if !errors.Is(err, mutation.ErrUnknownOutcome) || r.Results != nil || after != 0 || f.counter(t) != 1 {
					t.Fatalf("unconfirmed commit %+v %v", r, err)
				}
			case mutation.TransactionAborted:
				if err == nil || r.Results != nil || after != 0 || f.counter(t) != 0 || f.updates.Load() != 8 {
					t.Fatalf("aborted %+v %v", r, err)
				}
			}
		})
	}
}

func TestTransactionStandalone(t *testing.T) {
	uri := os.Getenv("FORGE_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("standalone URI missing")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	mc, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	defer mc.Disconnect(context.Background())
	var h bson.M
	if err := mc.Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&h); err != nil {
		t.Fatal(err)
	}
	if h["setName"] != nil || h["msg"] == "isdbgrid" {
		t.Skip("standalone only")
	}
	c, err := task_api.NewMongoMutationClient(mc.Database("forge_standalone"), task_api.MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := mutation.Commit(ctx, task_api.TransactionStep(c, permissions.NewSuperActor(), task_api.MutationRequest{}))
	if r.Outcome != mutation.TransactionRejected || !errors.Is(err, mutation.ErrUnsupported) {
		t.Fatalf("%+v %v", r, err)
	}
}

func BenchmarkTransaction(b *testing.B) {
	for _, batch := range []bool{false, true} {
		b.Run(fmt.Sprintf("batch=%t", batch), func(b *testing.B) {
			f := replica(b)
			ctx := context.Background()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if batch {
					if _, err := mutation.Commit(ctx, f.steps()...); err != nil {
						b.Fatal(err)
					}
				} else {
					if _, err := f.tasks.Mutate(ctx, f.actor, f.task); err != nil {
						b.Fatal(err)
					}
					if _, err := f.projects.Mutate(ctx, f.actor, f.project); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}
