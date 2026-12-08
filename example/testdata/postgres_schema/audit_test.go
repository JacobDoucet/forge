package bootstrap_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_trace"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/note"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_trace"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
)

func TestGeneratedFullRecordsWithAuditOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, "full_records")
	audit := createStore(t, ctx, admin, dsn, "full_record_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"work": work, "audit": audit}); err != nil {
		t.Fatal(err)
	}
	const auditColumns = `"created", "updated", "updatedByWorker"`
	if postgres_trace.Columns != auditColumns || note.ColumnsWithAudit != note.Columns+", "+auditColumns {
		t.Fatalf("unexpected audit column order %s", note.ColumnsWithAudit)
	}

	const absentID = "000000000000000000000001"
	const presentID = "000000000000000000000002"
	created := actor_trace.Model{
		ActorType: "Worker", ActorId: "service:path'worker", ActorName: "operator 水",
		At: time.Date(2026, 1, 1, 1, 2, 3, 456789000, time.FixedZone("east", 3600)),
	}
	updated := actor_trace.Model{ActorType: "Worker", ActorId: "external:case-sensitive", At: time.UnixMilli(37).UTC()}
	present := note.FullRow{
		Row: note.Row{
			Id: presentID, Label: pointer("audited"), Enabled: pointer(false),
			Profile: &postgres_embedded_document.Record{Count: postgres_document.Present(pointer(int64(0)))},
			Tags:    []string{"first", "second"},
		},
		Audit: postgres_trace.Audit{Created: &created, Updated: &updated, UpdatedByWorker: &updated},
	}
	wantPresent := present
	createdUTC := created
	createdUTC.At = created.At.UTC().Truncate(time.Millisecond)
	wantPresent.Audit.Created = &createdUTC
	absent := note.FullRow{Row: note.Row{Id: absentID, Label: pointer("absent traces")}}
	const insert = `INSERT INTO ` + note.Table + ` (` + note.ColumnsWithAudit + `) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`
	const query = `SELECT ` + note.ColumnsWithAudit + ` FROM ` + note.Table + ` WHERE id = $1`
	for _, tc := range []struct {
		input, want note.FullRow
		mode        pgx.QueryExecMode
	}{
		{absent, absent, pgx.QueryExecModeExec},
		{present, wantPresent, pgx.QueryExecModeSimpleProtocol},
	} {
		args, err := note.ArgsWithAudit(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := work.Pool.Exec(ctx, insert, append([]any{tc.mode}, args...)...); err != nil {
			t.Fatalf("insert using %v: %v", tc.mode, err)
		}
		got, err := note.ScanWithAudit(work.Pool.QueryRow(ctx, query, tc.input.Id))
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("full row=%+v, want=%+v, err=%v", got, tc.want, err)
		}
	}
	var opaqueID, timestamp, workerID string
	const selectAudit = `SELECT created ->> 'actorId', created ->> 'at', "updatedByWorker" ->> 'actorId' FROM notes WHERE id = $1`
	if err := work.Pool.QueryRow(ctx, selectAudit, presentID).Scan(&opaqueID, &timestamp, &workerID); err != nil ||
		opaqueID != created.ActorId || timestamp != "2026-01-01T00:02:03.456Z" || workerID != updated.ActorId {
		t.Fatalf("audit storage changed: actorId=%q timestamp=%q workerId=%q err=%v", opaqueID, timestamp, workerID, err)
	}

	bad := present
	bad.Audit.Updated = &actor_trace.Model{ActorId: "\x00"}
	if args, err := note.ArgsWithAudit(bad); args != nil || err == nil || !strings.Contains(err.Error(), `audit field "updated"`) {
		t.Errorf("invalid audit argument returned values=%v err=%v", args, err)
	}
	const malformedAudit = `SELECT ` + note.Columns + `, created, updated, '{}'::jsonb FROM notes WHERE id = $1`
	if got, err := note.ScanWithAudit(work.Pool.QueryRow(ctx, malformedAudit, presentID)); !reflect.DeepEqual(got, note.FullRow{}) ||
		err == nil || !strings.Contains(err.Error(), `audit field "updatedByWorker"`) {
		t.Errorf("malformed audit projection returned row=%+v err=%v", got, err)
	}
}
