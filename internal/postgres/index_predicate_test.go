package postgres

import (
	"fmt"
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/types"
	"gopkg.in/yaml.v3"
)

func TestRenderDDLRejectsUnsupportedIndexPredicates(t *testing.T) {
	for _, tc := range []struct {
		name  string
		where string
		want  string
	}{
		{name: "empty", where: "[]", want: "where must be a nonempty list"},
		{name: "null", where: "null", want: "where must be a nonempty list"},
		{name: "raw SQL", where: `'enabled = true'`, want: "where must be a nonempty list"},
		{name: "null term", where: "[null]", want: "where term 1 must be a mapping"},
		{name: "unknown key", where: "[{field: enabled, op: eq, values: [true]}]", want: `unknown field "values"`},
		{name: "missing field", where: "[{op: eq, value: true}]", want: "requires field and op"},
		{name: "coerced field", where: "[{field: true, op: eq, value: true}]", want: `"field" must be a string`},
		{name: "coerced operator", where: "[{field: enabled, op: 1, value: true}]", want: `"op" must be a string`},
		{name: "unknown column", where: "[{field: abc, op: eq, value: true}]", want: `where field "abc" must name`},
		{name: "nested path", where: "[{field: created.at, op: missing}]", want: `where field "created.at" must name`},
		{name: "array", where: "[{field: tags, op: present}]", want: `where field "tags" must name`},
		{name: "unknown operator", where: "[{field: enabled, op: contains, value: true}]", want: `unsupported predicate operator "contains"`},
		{name: "missing argument", where: "[{field: enabled, op: eq}]", want: "requires a typed scalar value"},
		{name: "boolean ordering", where: "[{field: enabled, op: gt, value: true}]", want: "unsupported for boolean columns"},
		{name: "untyped boolean", where: "[{field: enabled, op: eq, value: 'true'}]", want: "expected a boolean value"},
		{name: "presence argument", where: "[{field: state, op: missing, value: null}]", want: "takes no value"},
		{name: "unknown enum", where: "[{field: state, op: eq, value: running}]", want: "is not a declared enum value"},
		{name: "float", where: "[{field: priority, op: eq, value: 1.2}]", want: "expected an in-range integer value"},
		{name: "int32 overflow", where: "[{field: priority, op: gt, value: 2147483648}]", want: "expected an in-range integer value"},
		{name: "int64 overflow", where: "[{field: counter, op: gt, value: 9223372036854775808}]", want: "expected an in-range integer value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := partialIndexRegistry(t, tc.where)
			ddl, err := RenderDDL(registry)
			if err == nil || !strings.Contains(err.Error(), `model "Task": index "active_work": `) || !strings.Contains(err.Error(), tc.want) || ddl != nil {
				t.Fatalf("DDL = %+v, err = %v, want %q", ddl, err, tc.want)
			}
		})
	}
}

func TestRenderDDLQuotesTypedPredicateLiterals(t *testing.T) {
	registry := partialIndexRegistry(t, `[{field: pauseCode, op: eq, value: "owner's\\queue"}, {field: counter, op: gte, value: -9223372036854775808}]`)
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 1 || len(stores[0].Statements) != 2 {
		t.Fatalf("DDL = %+v, err = %v", stores, err)
	}
	want := `WHERE ("pauseCode" OPERATOR(pg_catalog.=) E'owner''s\\queue') AND ("counter" OPERATOR(pg_catalog.>=) (-9223372036854775808)::pg_catalog.int8)`
	if !strings.Contains(stores[0].Statements[1], want) {
		t.Fatalf("unexpected rendered predicate: %s", stores[0].Statements[1])
	}
}

func TestPostgresPartialIndexDDL(t *testing.T) {
	registry := partialIndexRegistry(t, `[{field: state, op: eq, value: active}, {field: enabled, op: eq, value: true}, {field: priority, op: gte, value: 1}, {field: pauseCode, op: missing}]`)
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 1 || len(stores[0].Statements) != 2 {
		t.Fatalf("DDL = %+v, err = %v", stores, err)
	}
	name := constraintName("idx", Identifier{name: "tasks"}, Identifier{name: "active_work"})
	runSchemaFixture(t, strings.Join(stores[0].Statements, "\n"), `
DO $assert$
DECLARE
  definition text;
  rejected_by text;
BEGIN
  SELECT pg_get_expr(i.indpred, i.indrelid) INTO definition
    FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
    WHERE i.indrelid = 'tasks'::regclass AND c.relname = `+quoteText(name.name)+` AND i.indisunique AND NOT i.indnullsnotdistinct;
  IF definition IS DISTINCT FROM $predicate$((state = 'active'::text) AND (enabled = true) AND (priority >= 1) AND ("pauseCode" IS NULL))$predicate$ THEN
    RAISE EXCEPTION 'unexpected partial index definition: %', definition;
  END IF;

  INSERT INTO tasks (id, account, key, state, enabled, priority, "pauseCode") VALUES
    ('0123456789abcdef01234567', 'one', 'a', 'active', true, 1, NULL),
    ('0123456789abcdef01234568', 'one', 'a', 'complete', true, 1, NULL),
    ('0123456789abcdef01234569', 'one', 'a', 'complete', true, 1, NULL),
    ('0123456789abcdef01234570', 'one', 'a', 'active', false, 1, NULL),
    ('0123456789abcdef01234571', 'one', 'a', 'active', true, 0, NULL),
    ('0123456789abcdef01234572', 'one', 'a', 'active', true, 1, 'paused');
  BEGIN
    INSERT INTO tasks (id, account, key, state, enabled, priority)
      VALUES ('0123456789abcdef01234573', 'one', 'a', 'active', true, 1);
    RAISE EXCEPTION 'duplicate active work accepted';
  EXCEPTION WHEN unique_violation THEN
    GET STACKED DIAGNOSTICS rejected_by = CONSTRAINT_NAME;
    IF rejected_by IS DISTINCT FROM `+quoteText(name.name)+` THEN
      RAISE EXCEPTION 'active work rejected by unexpected index: %', rejected_by;
    END IF;
  END;

  UPDATE tasks SET state = 'complete' WHERE id = '0123456789abcdef01234567';
  INSERT INTO tasks (id, account, key, state, enabled, priority)
    VALUES ('0123456789abcdef01234573', 'one', 'a', 'active', true, 1);
  IF (SELECT count(*) FROM tasks WHERE state = 'complete') <> 3 OR
     (SELECT count(*) FROM tasks WHERE state = 'active' AND enabled AND priority >= 1 AND "pauseCode" IS NULL) <> 1 THEN
    RAISE EXCEPTION 'terminal release or active key reuse failed';
  END IF;
END
$assert$;
`)
}

func partialIndexRegistry(t *testing.T, where string) types.Registry {
	t.Helper()
	registry := schemaRegistry(t)
	if err := registry.RegisterEnum(types.Enum{Name: "State", Type: types.FieldTypeString, Values: []string{"active", "complete"}}); err != nil {
		t.Fatal(err)
	}
	model := postgresModel("Task", "work", "tasks", []types.Field{
		{Name: "account", Type: "string", Required: true},
		{Name: "key", Type: "string", Required: true},
		{Name: "state", Type: "State"},
		{Name: "enabled", Type: "bool"},
		{Name: "priority", Type: "int32"},
		{Name: "counter", Type: "int64"},
		{Name: "pauseCode", Type: "string"},
		{Name: "tags", Type: "List<string>"},
	})
	var index types.Index
	if err := yaml.Unmarshal([]byte(fmt.Sprintf("name: active_work\nunique: true\nfields: [{name: account}, {name: key}]\nwhere: %s\n", where)), &index); err != nil {
		t.Fatal(err)
	}
	model.Indexes = []types.Index{index}
	if err := registry.RegisterObject(model); err != nil {
		t.Fatal(err)
	}
	return registry
}

func TestIndexEqualityOnKeysImpliesPredicate(t *testing.T) {
	first := Identifier{name: "first"}
	second := Identifier{name: "second"}
	other := Identifier{name: "other"}
	for _, tc := range []struct {
		name       string
		predicates []indexPredicate
		want       bool
	}{
		{"unconditional", nil, true},
		{"one key present", []indexPredicate{{Column: first, Operator: opPresent}}, true},
		{"both keys present", []indexPredicate{{Column: first, Operator: opPresent}, {Column: second, Operator: opPresent}}, true},
		{"key missing", []indexPredicate{{Column: first, Operator: opMissing}}, false},
		{"key equals literal", []indexPredicate{{Column: first, Operator: opEqual}}, false},
		{"nonkey present", []indexPredicate{{Column: first, Operator: opPresent}, {Column: other, Operator: opPresent}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			index := Index{Keys: []IndexKey{{Column: first}, {Column: second}}, Predicates: tc.predicates}
			if got := index.EqualityOnKeysImpliesPredicate(); got != tc.want {
				t.Fatalf("got %t, want %t for %+v", got, tc.want, index)
			}
		})
	}
}
