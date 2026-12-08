package postgres

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/types"
)

func TestRenderDDLPartitionsStoresAndDetectsRelationConflicts(t *testing.T) {
	registry := schemaRegistry(t)
	for _, model := range []types.Object{
		postgresModel("LiveTask", "work", "tasks", nil),
		postgresModel("ArchiveTask", "archive", "tasks", nil),
	} {
		if err := registry.RegisterObject(model); err != nil {
			t.Fatal(err)
		}
	}
	stores, err := RenderDDL(registry)
	if err != nil {
		t.Fatal(err)
	}
	if len(stores) != 2 || stores[0].Store != "archive" || stores[1].Store != "work" ||
		len(stores[0].Statements) != 1 || !reflect.DeepEqual(stores[0].Statements, stores[1].Statements) {
		t.Fatalf("unexpected store DDL: %+v", stores)
	}
	repeated, err := RenderDDL(registry)
	if err != nil || !reflect.DeepEqual(repeated, stores) {
		t.Fatalf("rendering was not deterministic: %+v, %v", repeated, err)
	}
	primaryIndex := constraintName("pk", Identifier{name: "tasks"}, Identifier{name: "id"})
	if err := registry.RegisterObject(postgresModel("Conflict", "work", primaryIndex.name, nil)); err != nil {
		t.Fatal(err)
	}
	if stores, err := RenderDDL(registry); err == nil || !strings.Contains(err.Error(), "collides with relation") || stores != nil {
		t.Fatalf("DDL with a conflicting relation = %+v, err = %v", stores, err)
	}
}

func TestRenderDDLIncludesGeneratedColumnsInLimit(t *testing.T) {
	registry := schemaRegistry(t)
	fields := make([]types.Field, maxTableColumns-2)
	for i := range fields {
		fields[i] = types.Field{Name: fmt.Sprintf("field_%d", i), Type: "string"}
	}
	if err := registry.RegisterObject(postgresModel("TooWide", "work", "too_wide", fields)); err != nil {
		t.Fatal(err)
	}
	if stores, err := RenderDDL(registry); err == nil || !strings.Contains(err.Error(), "1601 columns, exceeding the 1600-column limit") || stores != nil {
		t.Fatalf("DDL for an oversized table = %+v, err = %v", stores, err)
	}
}

func TestPostgresScalarDDL(t *testing.T) {
	registry := schemaRegistry(t)
	if err := registry.RegisterEnum(types.Enum{
		Name: "State", Type: types.FieldTypeString, Values: []string{"active", `owner's\queue`},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterObject(postgresModel("Task", "work", `Task"Queue`, []types.Field{
		{Name: "label", Type: "string", Required: true},
		{Name: "queued", Type: "bool"},
		{Name: "priority", Type: "int32"},
		{Name: "ordinal", Type: "int64"},
		{Name: "startedAt", Type: "timestamp"},
		{Name: "state", Type: "State"},
	})); err != nil {
		t.Fatal(err)
	}
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 1 || len(stores[0].Statements) != 1 {
		t.Fatalf("DDL = %+v, err = %v", stores, err)
	}
	ddl := stores[0].Statements[0]
	assertions := `
DO $assert$
DECLARE
  relation oid := '"Task""Queue"'::regclass;
  columns text[];
BEGIN
  SELECT array_agg(a.attname || ':' || format_type(a.atttypid, a.atttypmod) || ':' || a.attnotnull || ':' || coalesce(c.collname, '-') ORDER BY a.attnum)
    INTO columns
    FROM pg_attribute AS a LEFT JOIN pg_collation AS c ON c.oid = a.attcollation
    WHERE a.attrelid = relation AND a.attnum > 0;
  IF columns IS DISTINCT FROM ARRAY[
    'id:text:true:C', 'label:text:true:C', 'queued:boolean:false:-', 'priority:integer:false:-',
    'ordinal:bigint:false:-', 'startedAt:timestamp with time zone:false:-', 'state:text:false:C',
    'created:jsonb:false:-', 'updated:jsonb:false:-'
  ] THEN
    RAISE EXCEPTION 'unexpected column definitions: %', columns;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = relation AND contype = 'p' AND conkey = ARRAY[1]::smallint[]) THEN
    RAISE EXCEPTION 'id primary key missing';
  END IF;

  INSERT INTO "Task""Queue" (id, label, queued, priority, ordinal, "startedAt", state, created)
  VALUES ('0123456789abcdef01234567', 'first', false, -2147483648, 9223372036854775807,
          '2026-12-08T10:11:12.123Z', E'owner''s\\queue', '{}'::jsonb);
  IF NOT EXISTS (SELECT 1 FROM "Task""Queue" WHERE state = E'owner''s\\queue' AND "startedAt" = '2026-12-08T10:11:12.123Z') THEN
    RAISE EXCEPTION 'enum or millisecond timestamp changed';
  END IF;
  INSERT INTO "Task""Queue" (id, label) VALUES ('0123456789abcdef01234568', 'optional nulls');

  BEGIN
    INSERT INTO "Task""Queue" (id, label) VALUES ('0123456789ABCDEF01234569', 'bad id');
    RAISE EXCEPTION 'uppercase id accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    INSERT INTO "Task""Queue" (id, label) VALUES ('0123456789abcdef01234567', 'duplicate');
    RAISE EXCEPTION 'duplicate id accepted';
  EXCEPTION WHEN unique_violation THEN NULL;
  END;
  BEGIN
    INSERT INTO "Task""Queue" (id) VALUES ('0123456789abcdef01234569');
    RAISE EXCEPTION 'missing label accepted';
  EXCEPTION WHEN not_null_violation THEN NULL;
  END;
  BEGIN
    UPDATE "Task""Queue" SET state = 'Active';
    RAISE EXCEPTION 'unknown enum value accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    UPDATE "Task""Queue" SET "startedAt" = '2026-12-08T10:11:12.123456Z';
    RAISE EXCEPTION 'sub-millisecond timestamp accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    UPDATE "Task""Queue" SET "startedAt" = 'infinity';
    RAISE EXCEPTION 'infinite timestamp accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    UPDATE "Task""Queue" SET updated = 'null'::jsonb;
    RAISE EXCEPTION 'non-object actor trace accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    EXECUTE ` + quoteText(ddl) + `;
    RAISE EXCEPTION 'existing table accepted as verified';
  EXCEPTION WHEN duplicate_table THEN NULL;
  END;
END
$assert$;
`
	runSchemaFixture(t, ddl, assertions)
}

func TestPostgresArrayDDL(t *testing.T) {
	registry := schemaRegistry(t)
	if err := registry.RegisterObject(postgresModel("ListRecord", "work", "array_records", []types.Field{
		{Name: "labels", Type: "List<string>"},
		{Name: "flags", Type: "List<bool>", Required: true},
		{Name: "priorities", Type: "List<int32>"},
		{Name: "counts", Type: "List<int>"},
		{Name: "ordinals", Type: "List<int64>"},
	})); err != nil {
		t.Fatal(err)
	}
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 1 || len(stores[0].Statements) != 1 {
		t.Fatalf("DDL = %+v, err = %v", stores, err)
	}
	runSchemaFixture(t, stores[0].Statements[0], `
DO $assert$
DECLARE
  columns text[];
BEGIN
  SELECT array_agg(a.attname || ':' || format_type(a.atttypid, a.atttypmod) || ':' || a.attnotnull || ':' || coalesce(c.collname, '-') ORDER BY a.attnum)
    INTO columns
    FROM pg_attribute AS a LEFT JOIN pg_collation AS c ON c.oid = a.attcollation
    WHERE a.attrelid = 'array_records'::regclass AND a.attnum BETWEEN 2 AND 6;
  IF columns IS DISTINCT FROM ARRAY['labels:text[]:false:C', 'flags:boolean[]:true:-',
       'priorities:integer[]:false:-', 'counts:bigint[]:false:-', 'ordinals:bigint[]:false:-'] THEN
    RAISE EXCEPTION 'unexpected array column definitions: %', columns;
  END IF;

  INSERT INTO array_records (id, flags) VALUES ('0123456789abcdef01234567', ARRAY[true]);
  INSERT INTO array_records (id, labels, flags) VALUES ('0123456789abcdef01234568', ARRAY[]::text[], ARRAY[false]);
  INSERT INTO array_records (id, labels, flags, priorities, counts, ordinals)
    VALUES ('0123456789abcdef01234569', ARRAY['b', 'a', 'a'], ARRAY[false, false, true],
            ARRAY[-2147483648, 2147483647], ARRAY[7, 8], ARRAY[9223372036854775807]);
  IF NOT EXISTS (SELECT 1 FROM array_records WHERE id = '0123456789abcdef01234567' AND labels IS NULL) OR
     NOT EXISTS (SELECT 1 FROM array_records WHERE id = '0123456789abcdef01234568' AND cardinality(labels) = 0) OR
     NOT EXISTS (SELECT 1 FROM array_records WHERE id = '0123456789abcdef01234569' AND labels = ARRAY['b', 'a', 'a']
       AND flags = ARRAY[false, false, true] AND priorities = ARRAY[-2147483648, 2147483647]
       AND counts = ARRAY[7, 8]::bigint[] AND ordinals = ARRAY[9223372036854775807]) THEN
    RAISE EXCEPTION 'array presence, order or duplicates were lost';
  END IF;

  BEGIN
    INSERT INTO array_records (id) VALUES ('0123456789abcdef01234570');
    RAISE EXCEPTION 'absent required array accepted';
  EXCEPTION WHEN not_null_violation THEN NULL;
  END;
  BEGIN
    UPDATE array_records SET labels = '[0:1]={x,y}'::text[];
    RAISE EXCEPTION 'zero-based array accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    UPDATE array_records SET labels = ARRAY[['x', 'y'], ['z', 'w']];
    RAISE EXCEPTION 'two-dimensional array accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    UPDATE array_records SET ordinals = ARRAY[1, NULL];
    RAISE EXCEPTION 'null array element accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
END
$assert$;
`)
}

func runSchemaFixture(t *testing.T, ddl, assertions string) {
	t.Helper()
	script := `BEGIN;
CREATE TEMP TABLE forge_temp_anchor ();
SET LOCAL search_path = pg_temp;
SET LOCAL standard_conforming_strings = off;
` + ddl + "\n" + assertions + "\nROLLBACK;\n"
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := schemaPSQL(t, ctx)
	cmd.Stdin = strings.NewReader(script)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("executing PostgreSQL schema fixture: %v\n%s\n%s", err, output, ddl)
	}
}

func schemaPSQL(t *testing.T, ctx context.Context, options ...string) *exec.Cmd {
	t.Helper()
	port := os.Getenv("FORGE_TEST_SCHEMA_POSTGRES_PORT")
	if port == "" {
		t.Skip("run task test:postgres with the disposable database")
	}
	if number, err := strconv.ParseUint(port, 10, 16); err != nil || number == 0 {
		t.Fatalf("invalid PostgreSQL fixture port %q", port)
	}
	conn := fmt.Sprintf("host=127.0.0.1 hostaddr=127.0.0.1 port=%s user=forge_test dbname=forge_test connect_timeout=5 sslmode=disable", port)
	args := append([]string{"-X", "-w", "-v", "ON_ERROR_STOP=1", "--dbname=" + conn}, options...)
	cmd := exec.CommandContext(ctx, "psql", args...)
	for _, env := range os.Environ() {
		if !strings.HasPrefix(env, "PG") {
			cmd.Env = append(cmd.Env, env)
		}
	}
	cmd.Env = append(cmd.Env, "PGPASSWORD=forge_test", "PGPASSFILE=/dev/null")
	return cmd
}
