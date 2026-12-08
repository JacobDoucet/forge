package bootstrap_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_trace"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_trace"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
)

func TestGeneratedActorTraceValidation(t *testing.T) {
	if data, err := postgres_trace.Encode(nil); data != nil || err != nil {
		t.Fatalf("absent trace encoded as %q, err=%v", data, err)
	}
	if trace, err := postgres_trace.Decode(nil); trace != nil || err != nil {
		t.Fatalf("SQL NULL decoded as %+v, err=%v", trace, err)
	}
	for _, data := range []string{
		`null`, `[]`, `{}`, `{"ActorType":"Worker","actorName":"","actorId":"","at":"2026-01-01T00:00:00Z"}`,
		`{"actorType":"Worker","actorName":null,"actorId":"","at":"2026-01-01T00:00:00Z"}`,
		`{"actorType":"Worker","actorName":"","actorId":1,"at":"2026-01-01T00:00:00Z"}`,
		`{"actorType":"Worker","actorName":"","actorId":"","at":"not-a-date"}`,
		`{"actorType":"Worker","actorName":"","actorId":"\u0000","at":"2026-01-01T00:00:00Z"}`,
		"\xff",
	} {
		if trace, err := postgres_trace.Decode([]byte(data)); trace != nil || err == nil {
			t.Errorf("invalid payload %q produced trace=%+v err=%v", data, trace, err)
		}
	}
	if data, err := postgres_trace.Encode(&actor_trace.Model{ActorId: "\x00"}); data != nil || err == nil || !strings.Contains(err.Error(), "actorId") {
		t.Fatalf("invalid ID text produced %q, err=%v", data, err)
	}
	if data, err := postgres_trace.Encode(&actor_trace.Model{At: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}); data != nil || err == nil || !strings.Contains(err.Error(), "at") {
		t.Fatalf("invalid timestamp produced %q, err=%v", data, err)
	}
	data := []byte(`{"actorType":"Worker","actorName":"","actorId":"service:run-29","ActorId":"other","at":"2026-01-01T00:00:00Z","extension":true}`)
	checkTrace(t, data, actor_trace.Model{
		ActorType: "Worker", ActorId: "service:run-29", At: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	})
}

func TestGeneratedActorTraceRoundTripOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, "actor_traces")
	audit := createStore(t, ctx, admin, dsn, "actor_trace_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"work": work, "audit": audit}); err != nil {
		t.Fatal(err)
	}

	created := actor_trace.Model{
		ActorId: "service:run-29", ActorName: "Service 水", ActorType: "Worker",
		At: time.Date(2026, 3, 1, 1, 2, 3, 456789000, time.FixedZone("west", -5*3600)),
	}
	updated := actor_trace.Model{ActorType: "Worker", ActorId: "EXTERNAL-ACTOR", At: time.Unix(10, 0).UTC()}
	var zero actor_trace.Model
	const insert = `INSERT INTO notes (id, label, created, updated, "updatedByWorker") VALUES ($1, $2, $3, $4, $5)`
	if _, err := work.Pool.Exec(ctx, insert, "000000000000000000000001", "new", encodeTrace(t, &created), encodeTrace(t, nil), encodeTrace(t, nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := work.Pool.Exec(ctx, insert, "000000000000000000000002", "updated", encodeTrace(t, &zero), encodeTrace(t, &updated), encodeTrace(t, &updated)); err != nil {
		t.Fatal(err)
	}
	const query = `SELECT created, updated, "updatedByWorker", created ->> 'actorId', created ->> 'at' FROM notes WHERE id = $1`
	var createdJSON, updatedJSON, actorJSON []byte
	var actorID, timestamp string
	if err := work.Pool.QueryRow(ctx, query, "000000000000000000000001").Scan(&createdJSON, &updatedJSON, &actorJSON, &actorID, &timestamp); err != nil {
		t.Fatal(err)
	}
	if actorID != created.ActorId || timestamp != "2026-03-01T06:02:03.456Z" || updatedJSON != nil || actorJSON != nil {
		t.Fatalf("unexpected stored trace values: actorId=%q timestamp=%q updated=%s actor=%s", actorID, timestamp, updatedJSON, actorJSON)
	}
	created.At = created.At.UTC().Truncate(time.Millisecond)
	checkTrace(t, createdJSON, created)
	if err := work.Pool.QueryRow(ctx, query, "000000000000000000000002").Scan(&createdJSON, &updatedJSON, &actorJSON, &actorID, &timestamp); err != nil {
		t.Fatal(err)
	}
	checkTrace(t, createdJSON, zero)
	checkTrace(t, updatedJSON, updated)
	checkTrace(t, actorJSON, updated)
	const malformed = `SELECT jsonb_set(created, '{actorId}', '7'::jsonb) FROM notes WHERE id = $1`
	if err := work.Pool.QueryRow(ctx, malformed, "000000000000000000000001").Scan(&createdJSON); err != nil {
		t.Fatal(err)
	}
	if trace, err := postgres_trace.Decode(createdJSON); trace != nil || err == nil || !strings.Contains(err.Error(), "actorId") {
		t.Fatalf("malformed PostgreSQL trace produced %+v, err=%v", trace, err)
	}
}

func encodeTrace(t *testing.T, trace *actor_trace.Model) []byte {
	t.Helper()
	data, err := postgres_trace.Encode(trace)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func checkTrace(t *testing.T, data []byte, want actor_trace.Model) {
	t.Helper()
	trace, err := postgres_trace.Decode(data)
	if err != nil || trace == nil || *trace != want {
		t.Fatalf("trace=%+v, want=%+v, err=%v", trace, want, err)
	}
}
