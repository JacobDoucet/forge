package postgres

import (
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/types"
)

func TestRenderDDLRejectsUnsupportedMapValues(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  string
	}{
		{value: "Ref<Document>", want: `unsupported PostgreSQL storage type "KeyVal<Ref<Document>>"`},
		{value: "List<string>", want: `map value: unsupported PostgreSQL storage type "List<string>"`},
		{value: "Unknown", want: `map value: unsupported PostgreSQL storage type "Unknown"`},
		{value: "Document", want: `map value: object "Document" has a collection`},
	} {
		t.Run(tc.value, func(t *testing.T) {
			registry := schemaRegistry(t)
			if err := registry.RegisterObject(postgresModel("Document", "work", "documents", []types.Field{
				{Name: "entries", Type: "KeyVal<" + tc.value + ">"},
			})); err != nil {
				t.Fatal(err)
			}
			stores, err := RenderDDL(registry)
			if err == nil || !strings.Contains(err.Error(), `model "Document": field "entries": `+tc.want) || stores != nil {
				t.Fatalf("DDL = %+v, err = %v, want %q", stores, err, tc.want)
			}
		})
	}
}

func TestPostgresJSONBMapDDL(t *testing.T) {
	registry := schemaRegistry(t)
	if err := registry.RegisterEnum(types.Enum{Name: "State", Type: types.FieldTypeString, Values: []string{"active", "complete"}}); err != nil {
		t.Fatal(err)
	}
	for _, obj := range []types.Object{
		{Name: "Note", Fields: []types.Field{
			{Name: "text", Type: "string"},
			{Name: "details", Type: "KeyVal<string>"},
		}},
		postgresModel("Document", "work", "documents", []types.Field{
			{Name: "labels", Type: "KeyVal<string>"},
			{Name: "counts", Type: "KeyVal<int64>"},
			{Name: "notes", Type: "KeyVal<Note>"},
			{Name: "states", Type: "KeyVal<State>"},
		}),
	} {
		if err := registry.RegisterObject(obj); err != nil {
			t.Fatal(err)
		}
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
  SELECT array_agg(attname || ':' || format_type(atttypid, atttypmod) ORDER BY attnum)
    INTO columns FROM pg_attribute WHERE attrelid = 'documents'::regclass AND attnum BETWEEN 2 AND 5;
  IF columns IS DISTINCT FROM ARRAY['labels:jsonb', 'counts:jsonb', 'notes:jsonb', 'states:jsonb'] THEN
    RAISE EXCEPTION 'unexpected map column definitions: %', columns;
  END IF;

  INSERT INTO documents (id) VALUES ('0123456789abcdef01234567');
  INSERT INTO documents (id, labels, counts, notes, states) VALUES ('0123456789abcdef01234568', '{}', '{}', '{}', '{}');
  INSERT INTO documents (id, labels, counts, notes, states) VALUES ('0123456789abcdef01234569',
    $map${"dot.key":"label","quote'key":null}$map$, '{"maximum":9223372036854775807}',
    '{"pinned":{"text":"note","details":{"category":"work"}}}', '{"first":"active"}');

  IF NOT EXISTS (SELECT 1 FROM documents WHERE id = '0123456789abcdef01234567' AND labels IS NULL AND counts IS NULL AND notes IS NULL AND states IS NULL) OR
     NOT EXISTS (SELECT 1 FROM documents WHERE id = '0123456789abcdef01234568' AND labels = '{}'::jsonb AND NOT (labels ? 'quote''key')) OR
     NOT EXISTS (SELECT 1 FROM documents WHERE id = '0123456789abcdef01234569' AND labels ->> 'dot.key' = 'label'
       AND labels ? 'quote''key' AND jsonb_typeof(labels -> 'quote''key') = 'null'
       AND counts ->> 'maximum' = '9223372036854775807'
       AND notes -> 'pinned' -> 'details' ->> 'category' = 'work' AND states ->> 'first' = 'active') THEN
    RAISE EXCEPTION 'JSONB map presence, keys, or values changed';
  END IF;

  BEGIN
    UPDATE documents SET labels = '[]'::jsonb;
    RAISE EXCEPTION 'array accepted as a map';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    UPDATE documents SET counts = '1'::jsonb;
    RAISE EXCEPTION 'scalar accepted as a map';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    UPDATE documents SET notes = 'null'::jsonb;
    RAISE EXCEPTION 'JSON null accepted as a map';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
END
$assert$;
`)
}
