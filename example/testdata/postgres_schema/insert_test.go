package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_trace"
	"example.com/forge-bootstrap-fixture/generated/enum_state"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_binding"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_embedded/collection_members"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/junction_owner"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_collection_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/note"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_trace"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestGeneratedInsertOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, `Work-"Insert`)
	audit := createStore(t, ctx, admin, dsn, "insert_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"work": work, "audit": audit}); err != nil {
		t.Fatal(err)
	}
	stores, err := postgres_binding.Resolve(ctx, map[string]postgres_binding.Binding{
		"work": postgres_binding.Binding(work), "audit": postgres_binding.Binding(audit),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !nested_collection_record.SupportsInsert || note.SupportsInsert || junction_owner.SupportsInsert {
		t.Fatal("insert capability does not reflect complete schema coverage")
	}
	primary := stores[nested_collection_record.StoreName]
	wrong := stores["audit"]
	name := nested_collection_record.TableName
	primaryTable, wrongTable := primary.Table(name), wrong.Table(name)
	if _, err := wrong.Executor().Exec(ctx, "CREATE TABLE "+wrongTable+" (LIKE "+primaryTable+" INCLUDING ALL)"); err != nil {
		t.Fatal(err)
	}
	if _, err := primary.Executor().Exec(ctx, "SET search_path TO "+pgx.Identifier{audit.Schema}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	if result, err := nested_collection_record.Insert(ctx, wrong, nested_collection_record.FullRow{}); result != (nested_collection_record.InsertResult{}) ||
		err == nil || !strings.Contains(err.Error(), `requires store "work"`) {
		t.Fatalf("wrong store returned result=%+v err=%v", result, err)
	}
	if result, err := note.Insert(ctx, primary, note.FullRow{}); result != (note.InsertResult{}) || !errors.Is(err, postgres_binding.ErrUnsupportedInsert) {
		t.Fatalf("incomplete model returned result=%+v err=%v", result, err)
	}
	if result, err := junction_owner.Insert(ctx, primary, junction_owner.FullRow{}); result != (junction_owner.InsertResult{}) || !errors.Is(err, postgres_binding.ErrUnsupportedInsert) {
		t.Fatalf("junction-backed model returned result=%+v err=%v", result, err)
	}
	badID := nested_collection_record.FullRow{Row: nested_collection_record.Row{Id: "bad"}}
	if result, err := nested_collection_record.Insert(ctx, primary, badID); result != (nested_collection_record.InsertResult{}) || !errors.Is(err, postgres_value.ErrInvalidID) {
		t.Fatalf("invalid ID returned result=%+v err=%v", result, err)
	}
	invalidBody := nested_collection_record.FullRow{Row: nested_collection_record.Row{Body: &postgres_embedded_collection_members.Record{}}}
	if result, err := nested_collection_record.Insert(ctx, primary, invalidBody); result != (nested_collection_record.InsertResult{}) ||
		err == nil || !strings.Contains(err.Error(), `field "states"`) {
		t.Fatalf("invalid record returned result=%+v err=%v", result, err)
	}
	assertInsertCount(t, ctx, primary, primaryTable, 0)
	assertInsertCount(t, ctx, wrong, wrongTable, 0)

	profile := &postgres_embedded_collection_members.Record{
		States: postgres_document.Present(pointer([]enum_state.Value{enum_state.Ready})),
		Labels: postgres_document.Present(pointer([]string{"a'quoted; label"})),
	}
	created := actor_trace.Model{ActorType: "Worker", ActorId: "external:actor", At: time.UnixMilli(237).UTC()}
	row := nested_collection_record.FullRow{
		Row:   nested_collection_record.Row{Body: profile},
		Audit: postgres_trace.Audit{Created: &created},
	}
	result, err := nested_collection_record.Insert(ctx, primary, row)
	if err != nil || result.AffectedRows != 1 {
		t.Fatalf("insert with generated ID returned result=%+v err=%v", result, err)
	}
	if id, err := postgres_value.NormalizeID(result.Id); err != nil || result.Id != id {
		t.Fatalf("noncanonical generated identifier %q: %v", result.Id, err)
	}
	want := row
	want.Id = result.Id
	const selection = "SELECT " + nested_collection_record.ColumnsWithAudit + " FROM "
	stored, err := nested_collection_record.ScanWithAudit(primary.Executor().QueryRow(ctx, selection+primaryTable+" WHERE id = $1", result.Id))
	if err != nil || !reflect.DeepEqual(stored, want) {
		t.Fatalf("stored row=%+v want=%+v err=%v", stored, want, err)
	}

	const upperID = "0123456789ABCDEF01234567"
	const lowerID = "0123456789abcdef01234567"
	empty := nested_collection_record.FullRow{Row: nested_collection_record.Row{Id: upperID}}
	explicit, err := nested_collection_record.Insert(ctx, primary, empty)
	if err != nil || explicit != (nested_collection_record.InsertResult{Id: lowerID, AffectedRows: 1}) {
		t.Fatalf("insert with explicit ID returned result=%+v err=%v", explicit, err)
	}
	wantEmpty := empty
	wantEmpty.Id = lowerID
	readEmpty, err := nested_collection_record.ScanWithAudit(primary.Executor().QueryRow(ctx, selection+primaryTable+" WHERE id = $1", lowerID))
	if err != nil || !reflect.DeepEqual(readEmpty, wantEmpty) {
		t.Fatalf("stored row without values=%+v want=%+v err=%v", readEmpty, wantEmpty, err)
	}
	row.Id = upperID
	var pgErr *pgconn.PgError
	if result, err := nested_collection_record.Insert(ctx, primary, row); result != (nested_collection_record.InsertResult{}) ||
		!errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("duplicate insert returned result=%+v err=%v", result, err)
	}
	assertInsertCount(t, ctx, primary, primaryTable, 2)
	assertInsertCount(t, ctx, wrong, wrongTable, 0)

	if _, err := primary.Executor().Exec(ctx, "CREATE RULE skip_insert AS ON INSERT TO "+primaryTable+" DO INSTEAD NOTHING"); err != nil {
		t.Fatal(err)
	}
	if result, err := nested_collection_record.Insert(ctx, primary, nested_collection_record.FullRow{}); result != (nested_collection_record.InsertResult{}) ||
		!errors.Is(err, postgres_binding.ErrInsertCount) {
		t.Fatalf("suppressed insert returned result=%+v err=%v", result, err)
	}
	assertInsertCount(t, ctx, primary, primaryTable, 2)
}

func assertInsertCount(t *testing.T, ctx context.Context, store postgres_binding.Store, table string, want int) {
	t.Helper()
	var count int
	if err := store.Executor().QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != want {
		t.Fatalf("table %s contains %d rows, want %d, err=%v", table, count, want, err)
	}
}
