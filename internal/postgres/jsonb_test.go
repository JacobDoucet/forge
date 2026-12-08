package postgres

import (
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/types"
)

func TestRenderDDLRejectsUnsupportedEmbeddedShapes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		typeName string
		want     string
	}{
		{name: "cycle", typeName: "List<Profile>", want: `Profile.details: recursive embedded object "Profile"`},
		{name: "reference", typeName: "List<ParentRef<Document>>", want: `Profile.details: reference type`},
		{name: "persisted object", typeName: "Document", want: `Profile.details: object "Document" has a collection`},
		{name: "nested map wrapper", typeName: "KeyVal<List<string>>", want: `Profile.details: unsupported PostgreSQL storage type`},
		{name: "map cycle", typeName: "KeyVal<Profile>", want: `Profile.details: recursive embedded object "Profile"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := schemaRegistry(t)
			if err := registry.RegisterObject(types.Object{
				Name: "Profile", Fields: []types.Field{{Name: "details", Type: tc.typeName}},
			}); err != nil {
				t.Fatal(err)
			}
			if err := registry.RegisterObject(postgresModel("Document", "work", "documents", []types.Field{
				{Name: "profiles", Type: "List<Profile>"},
			})); err != nil {
				t.Fatal(err)
			}
			stores, err := RenderDDL(registry)
			if err == nil || !strings.Contains(err.Error(), `model "Document": field "profiles": `+tc.want) || stores != nil {
				t.Fatalf("DDL = %+v, err = %v, want %q", stores, err, tc.want)
			}
		})
	}
}

func TestPostgresJSONBDDL(t *testing.T) {
	registry := schemaRegistry(t)
	for _, obj := range []types.Object{
		{Name: "Note", Fields: []types.Field{{Name: "text", Type: "string"}}},
		{Name: "Profile", Fields: []types.Field{
			{Name: "name", Type: "string"},
			{Name: "notes", Type: "List<Note>"},
			{Name: "pinnedNote", Type: "Note"},
		}},
		postgresModel("Document", "work", "documents", []types.Field{
			{Name: "profile", Type: "Profile"},
			{Name: "profiles", Type: "List<Profile>"},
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
  IF columns IS DISTINCT FROM ARRAY['profile:jsonb', 'profiles:jsonb', 'created:jsonb', 'updated:jsonb'] THEN
    RAISE EXCEPTION 'unexpected JSONB column definitions: %', columns;
  END IF;

  INSERT INTO documents (id) VALUES ('0123456789abcdef01234567');
  INSERT INTO documents (id, profile, profiles) VALUES ('0123456789abcdef01234568', '{}', '[]');
  INSERT INTO documents (id, profile, profiles) VALUES ('0123456789abcdef01234569',
    '{"pinnedNote":null,"notes":[{"text":"first"},{"text":"second"}]}', '[{"name":"b"},{"name":"a"},{"name":"a"}]');

  IF NOT EXISTS (SELECT 1 FROM documents WHERE id = '0123456789abcdef01234567' AND profile IS NULL AND profiles IS NULL) OR
     NOT EXISTS (SELECT 1 FROM documents WHERE id = '0123456789abcdef01234568' AND NOT (profile ? 'pinnedNote') AND jsonb_array_length(profiles) = 0) OR
     NOT EXISTS (SELECT 1 FROM documents WHERE id = '0123456789abcdef01234569' AND profile ? 'pinnedNote'
       AND jsonb_typeof(profile -> 'pinnedNote') = 'null' AND profile -> 'notes' -> 1 ->> 'text' = 'second'
       AND profiles = '[{"name":"b"},{"name":"a"},{"name":"a"}]'::jsonb) THEN
    RAISE EXCEPTION 'JSONB presence or list order changed';
  END IF;

  BEGIN
    UPDATE documents SET profile = '[]'::jsonb;
    RAISE EXCEPTION 'non-object profile accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    UPDATE documents SET profile = 'null'::jsonb;
    RAISE EXCEPTION 'top-level JSON null accepted as an object';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    UPDATE documents SET profiles = '{}'::jsonb;
    RAISE EXCEPTION 'non-array profiles accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    UPDATE documents SET profiles = '[{"name":"valid"}, []]'::jsonb;
    RAISE EXCEPTION 'nested array accepted as an object list element';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    UPDATE documents SET profiles = '[null]'::jsonb;
    RAISE EXCEPTION 'null object list element accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
END
$assert$;
`)
}
