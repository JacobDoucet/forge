package bootstrap_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_trace"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_binding"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_collection_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/note"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_trace"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGeneratedBatchInsertOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, "batch_insert")
	audit := createStore(t, ctx, admin, dsn, "batch_insert_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"work": work, "audit": audit}); err != nil {
		t.Fatal(err)
	}
	bindings := map[string]postgres_binding.Binding{"work": postgres_binding.Binding(work), "audit": postgres_binding.Binding(audit)}
	stores, err := postgres_binding.Resolve(ctx, bindings)
	if err != nil {
		t.Fatal(err)
	}
	primary := stores[nested_collection_record.StoreName]
	table := primary.Table(nested_collection_record.TableName)
	if results, err := nested_collection_record.InsertBatch(ctx, primary, nil); err != nil || results == nil || len(results) != 0 {
		t.Fatalf("empty batch returned results=%+v err=%v", results, err)
	}
	if results, err := note.InsertBatch(ctx, primary, nil); results != nil || !errors.Is(err, postgres_binding.ErrUnsupportedInsert) {
		t.Fatalf("unsupported model returned results=%+v err=%v", results, err)
	}
	const count = 65535/5 + 1 // The fixture has five bound columns per row.
	oversized := make([]nested_collection_record.FullRow, count)
	if results, err := nested_collection_record.InsertBatch(ctx, primary, oversized); results != nil || !errors.Is(err, postgres_binding.ErrInsertBatchLimit) {
		t.Fatalf("oversized batch returned %d results and err=%v", len(results), err)
	}

	const lowerID = "0123456789abcdef01234567"
	const upperID = "0123456789ABCDEF01234567"
	const untouchedID = "000000000000000000000002"
	const suppressedID = "000000000000000000000003"
	const commitFaultID = "000000000000000000000004"
	rowFor := func(id string) nested_collection_record.FullRow {
		return nested_collection_record.FullRow{Row: nested_collection_record.Row{Id: id}}
	}
	if results, err := nested_collection_record.InsertBatch(ctx, primary, []nested_collection_record.FullRow{rowFor(untouchedID), rowFor("invalid")}); results != nil || !errors.Is(err, postgres_value.ErrInvalidID) || !strings.Contains(err.Error(), "batch row 1") {
		t.Fatalf("invalid later row returned results=%+v err=%v", results, err)
	}
	assertInsertCount(t, ctx, primary, table, 0)

	generated := rowFor("")
	generated.Audit = postgres_trace.Audit{Created: &actor_trace.Model{ActorId: "batch:worker", ActorType: "Worker", At: time.UnixMilli(77).UTC()}}
	results, err := nested_collection_record.InsertBatch(ctx, primary, []nested_collection_record.FullRow{rowFor(upperID), generated})
	if err != nil || len(results) != 2 || results[0] != (nested_collection_record.InsertResult{Id: lowerID, AffectedRows: 1}) || results[1].AffectedRows != 1 {
		t.Fatalf("batch returned results=%+v err=%v", results, err)
	}
	if normalized, err := postgres_value.NormalizeID(results[1].Id); err != nil || results[1].Id != normalized || normalized == lowerID {
		t.Fatalf("invalid generated ID %q err=%v", results[1].Id, err)
	}
	var actor string
	if err := primary.Executor().QueryRow(ctx, "SELECT created ->> 'actorId' FROM "+table+" WHERE id = $1", results[1].Id).Scan(&actor); err != nil || actor != "batch:worker" {
		t.Fatalf("returned ID does not identify the expected inserted row: actor=%q err=%v", actor, err)
	}
	var pgErr *pgconn.PgError
	if results, err := nested_collection_record.InsertBatch(ctx, primary, []nested_collection_record.FullRow{rowFor(untouchedID), rowFor(upperID)}); results != nil ||
		!errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("duplicate batch returned results=%+v err=%v", results, err)
	}
	assertInsertCount(t, ctx, primary, table, 2)

	const outcome = " WHERE NEW.id = '" + suppressedID + "' DO INSTEAD NOTHING"
	if _, err := primary.Executor().Exec(ctx, "CREATE RULE skip_one AS ON INSERT TO "+table+outcome); err != nil {
		t.Fatal(err)
	}
	if results, err := nested_collection_record.InsertBatch(ctx, primary, []nested_collection_record.FullRow{rowFor(untouchedID), rowFor(suppressedID)}); results != nil ||
		!errors.Is(err, postgres_binding.ErrInsertCount) || !strings.Contains(err.Error(), "expected 2 rows, got 1") {
		t.Fatalf("partially suppressed batch returned results=%+v err=%v", results, err)
	}
	assertInsertCount(t, ctx, primary, table, 2)

	commitCtx, abortCommit := context.WithCancel(ctx)
	defer abortCommit()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = pgx.Identifier{work.Schema}.Sanitize()
	config.ConnConfig.Tracer = cancelOnCommit{cancel: abortCommit}
	commitPool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(commitPool.Close)
	bindings["work"] = postgres_binding.Binding{Pool: commitPool, Schema: work.Schema}
	faulting, err := postgres_binding.Resolve(ctx, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if results, err := nested_collection_record.InsertBatch(commitCtx, faulting["work"], []nested_collection_record.FullRow{rowFor(commitFaultID)}); results != nil ||
		!errors.Is(err, postgres_binding.ErrInsertCommitUnknown) || !errors.Is(err, context.Canceled) {
		t.Fatalf("unacknowledged commit returned results=%+v err=%v", results, err)
	}
}

type cancelOnCommit struct{ cancel context.CancelFunc }

func (tracer cancelOnCommit) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if data.SQL == "commit" {
		tracer.cancel()
	}
	return ctx
}

func (cancelOnCommit) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}
