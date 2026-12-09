package postgres

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/types"
	"gopkg.in/yaml.v3"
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

func TestPlanEmbeddedInt64IndexScope(t *testing.T) {
	for _, tc := range []struct {
		name string
		spec types.Index
	}{
		{"compound unique", types.Index{Unique: true, Fields: []types.IndexField{{Name: "metadata.nested.rank"}, {Name: "id"}}}},
		{"partial unique", types.Index{Unique: true, Where: yaml.Node{Kind: yaml.SequenceNode}, Fields: []types.IndexField{{Name: "metadata.nested.rank"}}}},
		{"partial", types.Index{Where: yaml.Node{Kind: yaml.SequenceNode}, Fields: []types.IndexField{{Name: "metadata.nested.rank"}}}},
		{"compound", types.Index{Fields: []types.IndexField{{Name: "metadata.nested.rank"}, {Name: "id"}}}},
		{"timestamp leaf", types.Index{Fields: []types.IndexField{{Name: "metadata.nested.observedAt"}}}},
		{"missing leaf", types.Index{Fields: []types.IndexField{{Name: "metadata.nested.missing"}}}},
		{"invalid direction", types.Index{Fields: []types.IndexField{{Name: "metadata.nested.rank", Order: 2}}}},
		{"array ancestor", types.Index{Fields: []types.IndexField{{Name: "metadata.history.rank"}}}},
		{"map ancestor", types.Index{Fields: []types.IndexField{{Name: "metadata.entries.rank"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.spec.Name = "by_nested"
			if tables, err := Plan(embeddedIndexRegistry(t, tc.spec)); err == nil || tables != nil || !strings.Contains(err.Error(), `index "by_nested"`) {
				t.Fatalf("unsupported embedded index planned: %+v, %v", tables, err)
			}
		})
	}
}

func TestPostgresEmbeddedInt64IndexDDL(t *testing.T) {
	registry := embeddedIndexRegistry(t,
		types.Index{Name: "ascending_rank", Fields: []types.IndexField{{Name: "metadata.nested.rank", Order: 1}}},
		types.Index{Name: "descending_rank", Fields: []types.IndexField{{Name: "metadata.nested.rank", Order: -1}}},
	)
	tables, err := Plan(registry)
	if err != nil || len(tables) != 1 || len(tables[0].Indexes) != 2 {
		t.Fatalf("index plan = %+v, %v", tables, err)
	}
	asc, desc := tables[0].Indexes[0], tables[0].Indexes[1]
	key := asc.Keys[0]
	if key.Column.name != "metadata" || !slices.Equal(key.JSONPath, []string{"nested", "rank"}) ||
		key.Descending || !desc.Keys[0].Descending || key.SQL() != desc.Keys[0].SQL() {
		t.Fatalf("unexpected embedded index keys: %+v, %+v", key, desc.Keys[0])
	}
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 1 || len(stores[0].Statements) != 3 {
		t.Fatalf("DDL = %+v, %v", stores, err)
	}
	if !strings.Contains(stores[0].Statements[1], key.SQL()+" ASC NULLS FIRST") ||
		!strings.Contains(stores[0].Statements[2], key.SQL()+" DESC NULLS LAST") {
		t.Fatalf("index direction or null ordering changed: %+v", stores[0].Statements)
	}

	runSchemaFixture(t, strings.Join(stores[0].Statements, "\n"), `
DO $assert$
DECLARE
  relation oid := 'ranked_records'::regclass;
  definitions integer;
  ascending text[];
  descending text[];
BEGIN
  SELECT count(*) INTO definitions
    FROM pg_index ix
    JOIN pg_class c ON c.oid = ix.indexrelid
    JOIN pg_opclass op ON op.oid = ix.indclass[0]
    WHERE ix.indrelid = relation AND NOT ix.indisunique AND ix.indpred IS NULL
      AND ix.indnkeyatts = 1 AND ix.indkey[0] = 0 AND op.opcname = 'int8_ops'
      AND pg_get_indexdef(ix.indexrelid, 1, false) LIKE '%nested%rank%'
      AND ((c.relname = `+quoteText(asc.Name.name)+` AND ix.indoption[0] = 2)
        OR (c.relname = `+quoteText(desc.Name.name)+` AND ix.indoption[0] = 1));
  IF definitions <> 2 THEN
    RAISE EXCEPTION 'unexpected embedded index definitions: %', definitions;
  END IF;

  INSERT INTO ranked_records (id, metadata) VALUES
    ('000000000000000000000001', '{"nested":{"rank":9007199254740993}}'),
    ('000000000000000000000002', '{"nested":{"rank":9007199254740992}}'),
    ('000000000000000000000003', '{"nested":{"rank":-7}}'),
    ('000000000000000000000004', '{"nested":{"rank":null}}'),
    ('000000000000000000000005', '{"nested":{}}'),
    ('000000000000000000000006', NULL);
  SELECT array_agg(right(id, 1) ORDER BY `+key.SQL()+` ASC NULLS FIRST, id)
    INTO ascending FROM ranked_records;
  SELECT array_agg(right(id, 1) ORDER BY `+key.SQL()+` DESC NULLS LAST, id)
    INTO descending FROM ranked_records;
  IF ascending IS DISTINCT FROM ARRAY['4','5','6','3','2','1'] OR
     descending IS DISTINCT FROM ARRAY['1','2','3','4','5','6'] THEN
    RAISE EXCEPTION 'embedded integer ordering changed: %, %', ascending, descending;
  END IF;

  BEGIN
    INSERT INTO ranked_records (id, metadata) VALUES ('000000000000000000000007', '{"nested":{"rank":"42"}}');
    RAISE EXCEPTION 'numeric string accepted by integer index';
  EXCEPTION WHEN invalid_text_representation THEN NULL;
  END;
  BEGIN
    INSERT INTO ranked_records (id, metadata) VALUES ('000000000000000000000008', '{"nested":{"rank":1.5}}');
    RAISE EXCEPTION 'fraction accepted by integer index';
  EXCEPTION WHEN invalid_text_representation THEN NULL;
  END;
END
$assert$;
`)
}

func TestPostgresEmbeddedIntegerWidthIndexes(t *testing.T) {
	registry := embeddedIndexRegistry(t,
		types.Index{Name: "by_rank32", Fields: []types.IndexField{{Name: "metadata.nested.rank32"}}},
		types.Index{Name: "by_size", Fields: []types.IndexField{{Name: "metadata.nested.size"}}},
	)
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 1 || len(stores[0].Statements) != 3 {
		t.Fatalf("DDL = %+v, %v", stores, err)
	}
	if !strings.Contains(stores[0].Statements[1], "::pg_catalog.int4) ASC NULLS FIRST") ||
		!strings.Contains(stores[0].Statements[2], "::pg_catalog.int8) ASC NULLS FIRST") {
		t.Fatalf("embedded integer width changed: %+v", stores[0].Statements)
	}
	runSchemaFixture(t, strings.Join(stores[0].Statements, "\n"), `
DO $assert$
DECLARE
  matching integer;
BEGIN
  SELECT count(*) INTO matching
    FROM pg_index ix JOIN pg_opclass op ON op.oid = ix.indclass[0]
    WHERE ix.indrelid = 'ranked_records'::regclass AND ix.indkey[0] = 0
      AND ((op.opcname = 'int4_ops' AND pg_get_indexdef(ix.indexrelid, 1, false) LIKE '%rank32%')
        OR (op.opcname = 'int8_ops' AND pg_get_indexdef(ix.indexrelid, 1, false) LIKE '%size%'));
  IF matching <> 2 THEN
    RAISE EXCEPTION 'unexpected embedded integer operator classes: %', matching;
  END IF;

  INSERT INTO ranked_records (id, metadata) VALUES
    ('000000000000000000000001', '{"nested":{"rank32":-2147483648,"size":9007199254740993}}'),
    ('000000000000000000000002', '{"nested":{"rank32":2147483647,"size":-9007199254740993}}');
  BEGIN
    INSERT INTO ranked_records (id, metadata) VALUES ('000000000000000000000003', '{"nested":{"rank32":2147483648}}');
    RAISE EXCEPTION 'int32 overflow accepted';
  EXCEPTION WHEN numeric_value_out_of_range THEN NULL;
  END;
END
$assert$;
`)
}

func TestPostgresEmbeddedBoolIndexDDL(t *testing.T) {
	registry := embeddedIndexRegistry(t, types.Index{
		Name: "by_active", Fields: []types.IndexField{{Name: "metadata.nested.active", Order: -1}},
	})
	tables, err := Plan(registry)
	if err != nil || len(tables) != 1 || len(tables[0].Indexes) != 1 {
		t.Fatalf("index plan = %+v, %v", tables, err)
	}
	index := tables[0].Indexes[0]
	key := index.Keys[0]
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 1 || len(stores[0].Statements) != 2 {
		t.Fatalf("DDL = %+v, %v", stores, err)
	}
	if !strings.Contains(stores[0].Statements[1], "::pg_catalog.bool) DESC NULLS LAST") {
		t.Fatalf("expected an ordered boolean expression index: %s", stores[0].Statements[1])
	}
	runSchemaFixture(t, strings.Join(stores[0].Statements, "\n"), `
DO $assert$
DECLARE
  keys integer;
  ordered text[];
BEGIN
  SELECT count(*) INTO keys
    FROM pg_index ix
    JOIN pg_class c ON c.oid = ix.indexrelid
    JOIN pg_opclass op ON op.oid = ix.indclass[0]
    WHERE ix.indrelid = 'ranked_records'::regclass AND c.relname = `+quoteText(index.Name.name)+`
      AND ix.indnkeyatts = 1 AND ix.indkey[0] = 0 AND ix.indoption[0] = 1 AND op.opcname = 'bool_ops';
  IF keys <> 1 THEN
    RAISE EXCEPTION 'unexpected embedded Boolean index definition';
  END IF;

  INSERT INTO ranked_records (id, metadata) VALUES
    ('000000000000000000000001', '{"nested":{"active":null}}'),
    ('000000000000000000000002', '{"nested":{"active":false}}'),
    ('000000000000000000000003', '{"nested":{"active":true}}'),
    ('000000000000000000000004', '{"nested":{}}');
  SELECT array_agg(right(id, 1) ORDER BY `+key.SQL()+` DESC NULLS LAST, id) INTO ordered FROM ranked_records;
  IF ordered IS DISTINCT FROM ARRAY['3','2','1','4'] THEN
    RAISE EXCEPTION 'embedded Boolean ordering changed: %', ordered;
  END IF;

  BEGIN
    INSERT INTO ranked_records (id, metadata) VALUES ('000000000000000000000005', '{"nested":{"active":"false"}}');
    RAISE EXCEPTION 'JSON string accepted by Boolean index';
  EXCEPTION WHEN invalid_parameter_value THEN NULL;
  END;
  BEGIN
    INSERT INTO ranked_records (id, metadata) VALUES ('000000000000000000000006', '{"nested":{"active":1}}');
    RAISE EXCEPTION 'JSON number accepted by Boolean index';
  EXCEPTION WHEN invalid_parameter_value THEN NULL;
  END;
END
$assert$;
`)
}

func TestPostgresEmbeddedStringIndexDDL(t *testing.T) {
	registry := embeddedIndexRegistry(t,
		types.Index{Name: "ascending_title", Fields: []types.IndexField{{Name: "metadata.nested.title"}}},
		types.Index{Name: "descending_title", Fields: []types.IndexField{{Name: "metadata.nested.title", Order: -1}}},
	)
	tables, err := Plan(registry)
	if err != nil || len(tables) != 1 || len(tables[0].Indexes) != 2 {
		t.Fatalf("index plan = %+v, %v", tables, err)
	}
	asc, desc := tables[0].Indexes[0], tables[0].Indexes[1]
	key := asc.Keys[0]
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 1 || len(stores[0].Statements) != 3 {
		t.Fatalf("DDL = %+v, %v", stores, err)
	}
	runSchemaFixture(t, strings.Join(stores[0].Statements, "\n"), `
DO $assert$
DECLARE
  relation oid := 'ranked_records'::regclass;
  keys integer;
  checks integer;
  ascending text[];
  descending text[];
  rejected_by text;
BEGIN
  SELECT count(*) INTO keys
    FROM pg_index ix
    JOIN pg_class c ON c.oid = ix.indexrelid
    JOIN pg_opclass op ON op.oid = ix.indclass[0]
    WHERE ix.indrelid = relation AND NOT ix.indisunique AND ix.indpred IS NULL
      AND ix.indnkeyatts = 1 AND ix.indkey[0] = 0 AND op.opcname = 'text_ops'
      AND ix.indcollation[0] = 'pg_catalog."C"'::regcollation
      AND ((c.relname = `+quoteText(asc.Name.name)+` AND ix.indoption[0] = 2)
        OR (c.relname = `+quoteText(desc.Name.name)+` AND ix.indoption[0] = 1));
  SELECT count(*) INTO checks FROM pg_constraint
    WHERE conrelid = relation AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%nested%title%';
  IF keys <> 2 OR checks <> 1 THEN
    RAISE EXCEPTION 'unexpected string index keys or type checks: %, %', keys, checks;
  END IF;

  INSERT INTO ranked_records (id, metadata) VALUES
    ('000000000000000000000001', '{"nested":{"title":"a","unindexedTitle":false}}'),
    ('000000000000000000000002', '{"nested":{"title":"Z"}}'),
    ('000000000000000000000003', '{"nested":{"title":""}}'),
    ('000000000000000000000004', '{"nested":{"title":null}}'),
    ('000000000000000000000005', '{"nested":{}}'),
    ('000000000000000000000006', NULL);
  SELECT array_agg(right(id, 1) ORDER BY `+key.SQL()+` ASC NULLS FIRST, id) INTO ascending FROM ranked_records;
  SELECT array_agg(right(id, 1) ORDER BY `+key.SQL()+` DESC NULLS LAST, id) INTO descending FROM ranked_records;
  IF ascending IS DISTINCT FROM ARRAY['4','5','6','3','2','1'] OR
     descending IS DISTINCT FROM ARRAY['1','2','3','4','5','6'] THEN
    RAISE EXCEPTION 'embedded string ordering changed: %, %', ascending, descending;
  END IF;

  BEGIN
    INSERT INTO ranked_records (id, metadata) VALUES ('000000000000000000000007', '{"nested":{"title":1}}');
    RAISE EXCEPTION 'JSON number accepted for indexed string';
  EXCEPTION WHEN check_violation THEN
    GET STACKED DIAGNOSTICS rejected_by = CONSTRAINT_NAME;
    IF rejected_by <> `+quoteText(constraintName("ck", tables[0].Name, Identifier{name: "metadata.nested.title"}).name)+` THEN
      RAISE EXCEPTION 'unexpected constraint: %', rejected_by;
    END IF;
  END;
  BEGIN
    UPDATE ranked_records SET metadata = '{"nested":{"title":false}}' WHERE id = '000000000000000000000001';
    RAISE EXCEPTION 'JSON Boolean accepted for indexed string';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
END
$assert$;
`)
}

func TestPostgresEmbeddedUniqueIndexDDL(t *testing.T) {
	for _, tc := range []struct {
		leaf, opclass, first, second, operand, malformed, rejection string
	}{
		{"rank", "int8_ops", `9007199254740993`, `9007199254740992`, `9007199254740993::pg_catalog.int8`, `"42"`, "invalid_text_representation"},
		{"title", "text_ops", `"Title"`, `"title"`, `'Title'::pg_catalog.text`, `42`, "check_violation"},
		{"active", "bool_ops", `true`, `false`, `true::pg_catalog.bool`, `"true"`, "invalid_parameter_value"},
	} {
		t.Run(tc.leaf, func(t *testing.T) {
			registry := embeddedIndexRegistry(t, types.Index{
				Name: "by_nested", Unique: true,
				Fields: []types.IndexField{{Name: "metadata.nested." + tc.leaf}},
			})
			tables, err := Plan(registry)
			if err != nil || len(tables) != 1 || len(tables[0].Indexes) != 1 {
				t.Fatalf("embedded unique plan = %+v, %v", tables, err)
			}
			index := tables[0].Indexes[0]
			if !index.Unique || len(index.Keys) != 1 || !slices.Equal(index.Keys[0].JSONPath, []string{"nested", tc.leaf}) {
				t.Fatalf("embedded unique index = %+v", index)
			}
			stores, err := RenderDDL(registry)
			if err != nil || len(stores) != 1 || len(stores[0].Statements) != 2 ||
				!strings.Contains(stores[0].Statements[1], "CREATE UNIQUE INDEX ") || !strings.HasSuffix(stores[0].Statements[1], " NULLS DISTINCT;") {
				t.Fatalf("embedded unique DDL = %+v, %v", stores, err)
			}
			jsonValue := func(value string) string {
				return quoteText(`{"nested":{"` + tc.leaf + `":` + value + `}}`)
			}
			runSchemaFixture(t, strings.Join(stores[0].Statements, "\n"), `
DO $assert$
DECLARE
  indexes integer;
  matched text[];
  rejected_by text;
BEGIN
  SELECT count(*) INTO indexes
    FROM pg_index ix
    JOIN pg_class c ON c.oid = ix.indexrelid
    JOIN pg_opclass op ON op.oid = ix.indclass[0]
    WHERE ix.indrelid = 'ranked_records'::regclass AND c.relname = `+quoteText(index.Name.name)+`
      AND ix.indisunique AND NOT ix.indnullsnotdistinct AND ix.indpred IS NULL
      AND ix.indnkeyatts = 1 AND ix.indkey[0] = 0 AND op.opcname = `+quoteText(tc.opclass)+`;
  IF indexes <> 1 THEN
    RAISE EXCEPTION 'unexpected embedded unique index definition';
  END IF;

  INSERT INTO ranked_records (id, metadata) VALUES
    ('000000000000000000000001', `+jsonValue(tc.first)+`),
    ('000000000000000000000002', `+jsonValue(tc.second)+`),
    ('000000000000000000000003', `+jsonValue("null")+`),
    ('000000000000000000000004', `+jsonValue("null")+`),
    ('000000000000000000000005', '{"nested":{}}'),
    ('000000000000000000000006', NULL);
  SELECT array_agg(id ORDER BY id) INTO matched FROM ranked_records WHERE `+index.Keys[0].SQL()+` = `+tc.operand+`;
  IF matched IS DISTINCT FROM ARRAY['000000000000000000000001'] THEN
    RAISE EXCEPTION 'embedded unique expression matched %', matched;
  END IF;

  BEGIN
    INSERT INTO ranked_records (id, metadata) VALUES ('000000000000000000000007', `+jsonValue(tc.first)+`);
    RAISE EXCEPTION 'embedded unique index accepted a duplicate';
  EXCEPTION WHEN unique_violation THEN
    GET STACKED DIAGNOSTICS rejected_by = CONSTRAINT_NAME;
    IF rejected_by <> `+quoteText(index.Name.name)+` THEN
      RAISE EXCEPTION 'unexpected unique index: %', rejected_by;
    END IF;
  END;
  BEGIN
    INSERT INTO ranked_records (id, metadata) VALUES ('000000000000000000000008', `+jsonValue(tc.malformed)+`);
    RAISE EXCEPTION 'embedded unique index accepted a malformed value';
  EXCEPTION WHEN `+tc.rejection+` THEN NULL;
  END;
END
$assert$;
`)
		})
	}
}

func embeddedIndexRegistry(t *testing.T, indexes ...types.Index) types.Registry {
	t.Helper()
	registry := schemaRegistry(t)
	model := postgresModel("RankedRecord", "work", "ranked_records", []types.Field{{Name: "metadata", Type: "IndexMetadata"}})
	model.Indexes = indexes
	for _, object := range []types.Object{
		{Name: "IndexScore", Fields: []types.Field{
			{Name: "rank", Type: "int64"}, {Name: "rank32", Type: "int32"},
			{Name: "size", Type: "int"}, {Name: "title", Type: "string"}, {Name: "active", Type: "bool"},
			{Name: "unindexedTitle", Type: "string"}, {Name: "observedAt", Type: "timestamp"},
		}},
		{Name: "IndexMetadata", Fields: []types.Field{
			{Name: "nested", Type: "IndexScore"},
			{Name: "history", Type: "List<IndexScore>"},
			{Name: "entries", Type: "KeyVal<IndexScore>"},
		}},
		model,
	} {
		if err := registry.RegisterObject(object); err != nil {
			t.Fatal(err)
		}
	}
	return registry
}
