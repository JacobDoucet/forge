package postgres

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/types"
)

func TestRenderDDLRejectsUnsupportedIndexes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		indexes []types.Index
		want    string
	}{
		{name: "missing keys", indexes: []types.Index{{Name: "by_key"}}, want: "require between 1 and 32 keys"},
		{name: "too many keys", indexes: []types.Index{{Name: "by_key", Fields: make([]types.IndexField, 33)}}, want: "require between 1 and 32 keys"},
		{name: "unknown key", indexes: []types.Index{{Name: "by_key", Fields: []types.IndexField{{Name: "unknown"}}}}, want: `key "unknown" must name a top-level scalar column`},
		{name: "nested key", indexes: []types.Index{{Name: "by_key", Fields: []types.IndexField{{Name: "created.at"}}}}, want: `key "created.at" must name a top-level scalar column`},
		{name: "array key", indexes: []types.Index{{Name: "by_key", Fields: []types.IndexField{{Name: "tags"}}}}, want: `key "tags" must name a top-level scalar column`},
		{name: "object key", indexes: []types.Index{{Name: "by_key", Fields: []types.IndexField{{Name: "created"}}}}, want: `key "created" must name a top-level scalar column`},
		{name: "duplicate key", indexes: []types.Index{{Name: "by_key", Fields: []types.IndexField{{Name: "label"}, {Name: "label"}}}}, want: `key "label" is repeated`},
		{name: "direction", indexes: []types.Index{{Name: "by_key", Fields: []types.IndexField{{Name: "label", Order: 2}}}}, want: "invalid index direction"},
		{name: "expiration", indexes: []types.Index{{Name: "by_key", Expiration: true}}, want: "unsupported MongoDB expiration or null options"},
		{name: "include null", indexes: []types.Index{{Name: "by_key", IncludeNull: true}}, want: "unsupported MongoDB expiration or null options"},
		{name: "case collision", indexes: []types.Index{
			{Name: "by_key", Fields: []types.IndexField{{Name: "id"}}},
			{Name: "By_Key", Fields: []types.IndexField{{Name: "id"}}},
		}, want: `index "By_Key" collides with index "by_key"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := schemaRegistry(t)
			model := postgresModel("Task", "work", "tasks", []types.Field{
				{Name: "label", Type: "string"}, {Name: "tags", Type: "List<string>"},
			})
			model.Indexes = tc.indexes
			if err := registry.RegisterObject(model); err != nil {
				t.Fatal(err)
			}
			stores, err := RenderDDL(registry)
			if err == nil || !strings.Contains(err.Error(), `model "Task": index `) || !strings.Contains(err.Error(), tc.want) || stores != nil {
				t.Fatalf("DDL = %+v, err = %v, want %q", stores, err, tc.want)
			}
		})
	}
}

func TestRenderDDLIndexNamesAreStoreScopedAndDeterministic(t *testing.T) {
	registry := schemaRegistry(t)
	archive := indexedTask("ArchiveTask", "archive", "tasks")
	slices.Reverse(archive.Indexes)
	for _, model := range []types.Object{
		indexedTask("LiveTask", "work", "tasks"), archive,
	} {
		if err := registry.RegisterObject(model); err != nil {
			t.Fatal(err)
		}
	}
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 2 || len(stores[0].Statements) != 3 || !reflect.DeepEqual(stores[0].Statements, stores[1].Statements) {
		t.Fatalf("DDL = %+v, err = %v", stores, err)
	}
	repeated, err := RenderDDL(registry)
	if err != nil || !reflect.DeepEqual(stores, repeated) {
		t.Fatalf("repeated DDL = %+v, err = %v", repeated, err)
	}
	name := constraintName("idx", Identifier{name: "tasks"}, Identifier{name: "by_key"})
	if err := registry.RegisterObject(postgresModel("Conflict", "work", name.name, nil)); err != nil {
		t.Fatal(err)
	}
	if stores, err := RenderDDL(registry); err == nil || !strings.Contains(err.Error(), `index "by_key" collides with relation`) || stores != nil {
		t.Fatalf("DDL with conflicting relation = %+v, err = %v", stores, err)
	}
}

func TestPostgresIndexDDL(t *testing.T) {
	registry := schemaRegistry(t)
	if err := registry.RegisterObject(indexedTask("Task", "work", `task"queue`)); err != nil {
		t.Fatal(err)
	}
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 1 || len(stores[0].Statements) != 3 {
		t.Fatalf("DDL = %+v, err = %v", stores, err)
	}
	uniqueName := constraintName("idx", Identifier{name: `task"queue`}, Identifier{name: "by_key"})
	ordinaryName := constraintName("idx", Identifier{name: `task"queue`}, Identifier{name: "by_account"})
	runSchemaFixture(t, strings.Join(stores[0].Statements, "\n"), `
DO $assert$
DECLARE
  relation oid := '"task""queue"'::regclass;
  keys text[];
  rejected_by text;
BEGIN
  SELECT array_agg(a.attname || ':' || (i.indoption[(k.ordinality-1)::int] & 1) ORDER BY k.ordinality)
    INTO keys
    FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
    CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS k(attnum, ordinality)
    JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum
    WHERE i.indrelid = relation AND c.relname = `+quoteText(uniqueName.name)+`
      AND i.indisunique AND NOT i.indisprimary AND NOT i.indnullsnotdistinct AND i.indpred IS NULL;
  IF keys IS DISTINCT FROM ARRAY['key:1', 'account:0'] THEN
    RAISE EXCEPTION 'unexpected unique index keys or options: %', keys;
  END IF;
  SELECT array_agg(a.attname || ':' || (i.indoption[(k.ordinality-1)::int] & 1) ORDER BY k.ordinality)
    INTO keys
    FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
    CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS k(attnum, ordinality)
    JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum
    WHERE i.indrelid = relation AND c.relname = `+quoteText(ordinaryName.name)+` AND NOT i.indisunique AND i.indpred IS NULL;
  IF keys IS DISTINCT FROM ARRAY['account:0'] THEN
    RAISE EXCEPTION 'unexpected ordinary index keys or options: %', keys;
  END IF;

  INSERT INTO "task""queue" (id, account, key) VALUES
    ('0123456789abcdef01234567', 'one', 'a'),
    ('0123456789abcdef01234568', 'one', 'b'),
    ('0123456789abcdef01234569', 'two', 'a'),
    ('0123456789abcdef01234570', 'one', NULL),
    ('0123456789abcdef01234571', 'one', NULL);
  BEGIN
    INSERT INTO "task""queue" (id, account, key) VALUES ('0123456789abcdef01234572', 'one', 'a');
    RAISE EXCEPTION 'duplicate composite key accepted';
  EXCEPTION WHEN unique_violation THEN
    GET STACKED DIAGNOSTICS rejected_by = CONSTRAINT_NAME;
    IF rejected_by IS DISTINCT FROM `+quoteText(uniqueName.name)+` THEN
      RAISE EXCEPTION 'composite tuple rejected by unexpected index: %', rejected_by;
    END IF;
  END;
END
$assert$;
`)
}

func indexedTask(model, store, table string) types.Object {
	obj := postgresModel(model, store, table, []types.Field{
		{Name: "account", Type: "string", Required: true},
		{Name: "key", Type: "string"},
	})
	obj.Indexes = []types.Index{
		{Name: "by_key", Unique: true, Fields: []types.IndexField{{Name: "key", Order: -1}, {Name: "account", Order: 1}}},
		{Name: "by_account", Fields: []types.IndexField{{Name: "account"}}},
	}
	return obj
}
