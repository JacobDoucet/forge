package postgres

import (
	"fmt"
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/types"
)

func TestRenderDDLRejectsJunctionNameCollisions(t *testing.T) {
	owner := Identifier{name: "albums"}
	field := Identifier{name: "tracks"}
	junction := Junction{Name: constraintName("junction", owner, field)}
	for _, name := range []Identifier{junction.Name, junctionPrimaryKey(junction)} {
		t.Run(name.name, func(t *testing.T) {
			registry := schemaRegistry(t)
			for _, model := range []types.Object{
				postgresModel("Album", "work", owner.name, []types.Field{{Name: field.name, Type: "List<Ref<Track>>"}}),
				postgresModel("Track", "work", "tracks", nil),
				postgresModel("Collision", "work", name.name, nil),
			} {
				if err := registry.RegisterObject(model); err != nil {
					t.Fatal(err)
				}
			}
			if stores, err := RenderDDL(registry); err == nil || !strings.Contains(err.Error(), `junction for "tracks"`) || !strings.Contains(err.Error(), "collides with relation") || stores != nil {
				t.Fatalf("DDL with a conflicting junction relation = %+v, err = %v", stores, err)
			}
		})
	}
	t.Run("presence marker", func(t *testing.T) {
		registry := schemaRegistry(t)
		marker := constraintName("present", owner, field)
		for _, model := range []types.Object{
			postgresModel("Album", "work", owner.name, []types.Field{{Name: marker.name, Type: "bool"}, {Name: field.name, Type: "List<Ref<Track>>"}}),
			postgresModel("Track", "work", "tracks", nil),
		} {
			if err := registry.RegisterObject(model); err != nil {
				t.Fatal(err)
			}
		}
		if stores, err := RenderDDL(registry); err == nil || !strings.Contains(err.Error(), "junction presence column") || stores != nil {
			t.Fatalf("DDL with a conflicting marker = %+v, err = %v", stores, err)
		}
	})
}

func TestRenderDDLRejectsJunctionOutsideItsStore(t *testing.T) {
	registry := schemaRegistry(t)
	for _, model := range []types.Object{
		postgresModel("Album", "work", "albums", []types.Field{{Name: "tracks", Type: "List<Ref<Track>>"}}),
		postgresModel("Track", "archive", "tracks", nil),
	} {
		if err := registry.RegisterObject(model); err != nil {
			t.Fatal(err)
		}
	}
	if stores, err := RenderDDL(registry); err == nil || !strings.Contains(err.Error(), `field "tracks": reference target "Track" belongs to store "archive", expected "work"`) || stores != nil {
		t.Fatalf("DDL with a cross-store junction = %+v, err = %v", stores, err)
	}
}

func TestPostgresJunctionDDL(t *testing.T) {
	registry := schemaRegistry(t)
	for _, model := range []types.Object{
		postgresModel("Album", "work", "albums", []types.Field{{Name: "tracks", Type: "List<Ref<Track>>"}}),
		postgresModel("Playlist", "work", "playlists", []types.Field{{Name: "tracks", Type: "List<Ref<Track>>", Required: true}}),
		postgresModel("Track", "work", "tracks", nil),
	} {
		if err := registry.RegisterObject(model); err != nil {
			t.Fatal(err)
		}
	}
	if err := registry.BuildRefs(); err != nil {
		t.Fatal(err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 1 || len(stores[0].Statements) != 5 {
		t.Fatalf("DDL = %+v, err = %v", stores, err)
	}
	field := Identifier{name: "tracks"}
	albumTable := Identifier{name: "albums"}
	playlistTable := Identifier{name: "playlists"}
	junctionName := constraintName("junction", albumTable, field)
	presence := constraintName("present", albumTable, field)
	unsupportedPresence := constraintName("present", playlistTable, field)
	assertions := fmt.Sprintf(`
DO $assert$
DECLARE
  targets text[];
  rules text[];
BEGIN
  SELECT array_agg(target.relname || ':' || c.confdeltype::text ORDER BY target.relname)
    INTO rules FROM pg_constraint c JOIN pg_class target ON target.oid = c.confrelid
    WHERE c.conrelid = %[3]s::regclass AND c.contype = 'f' AND c.convalidated;
  IF rules IS DISTINCT FROM ARRAY['albums:c', 'tracks:r'] THEN
    RAISE EXCEPTION 'unexpected junction delete rules: %%', rules;
  END IF;
  IF EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid = 'playlists'::regclass AND attname = %[4]s) THEN
    RAISE EXCEPTION 'required list unexpectedly has a presence marker';
  END IF;

  INSERT INTO albums (id) VALUES ('0123456789abcdef01234567'), ('0123456789abcdef01234568'),
    ('0123456789abcdef01234569'), ('0123456789abcdef01234572');
  INSERT INTO tracks (id) VALUES ('0123456789abcdef01234570'), ('0123456789abcdef01234571');
  UPDATE albums SET %[2]s = true WHERE id IN ('0123456789abcdef01234568', '0123456789abcdef01234569', '0123456789abcdef01234572');
  INSERT INTO %[1]s (owner_id, ordinal, target_id) VALUES
    ('0123456789abcdef01234569', 2, '0123456789abcdef01234571'),
    ('0123456789abcdef01234569', 0, '0123456789abcdef01234571'),
    ('0123456789abcdef01234569', 1, '0123456789abcdef01234570'),
    ('0123456789abcdef01234572', 0, '0123456789abcdef01234571');
  IF NOT EXISTS (SELECT 1 FROM albums WHERE id = '0123456789abcdef01234567' AND NOT %[2]s) OR
     NOT EXISTS (SELECT 1 FROM albums WHERE id = '0123456789abcdef01234568' AND %[2]s) OR
     EXISTS (SELECT 1 FROM %[1]s WHERE owner_id IN ('0123456789abcdef01234567', '0123456789abcdef01234568')) THEN
    RAISE EXCEPTION 'absent and present-empty storage are indistinguishable';
  END IF;
  SELECT array_agg(target_id ORDER BY ordinal) INTO targets FROM %[1]s WHERE owner_id = '0123456789abcdef01234569';
  IF targets IS DISTINCT FROM ARRAY['0123456789abcdef01234571', '0123456789abcdef01234570', '0123456789abcdef01234571'] THEN
    RAISE EXCEPTION 'junction lost order or duplicate targets: %%', targets;
  END IF;

  BEGIN
    INSERT INTO %[1]s (owner_id, ordinal, target_id) VALUES ('0123456789abcdef01234569', 0, '0123456789abcdef01234570');
    RAISE EXCEPTION 'duplicate ordinal accepted';
  EXCEPTION WHEN unique_violation THEN NULL;
  END;
  BEGIN
    INSERT INTO %[1]s (owner_id, ordinal, target_id) VALUES ('0123456789abcdef01234569', -1, '0123456789abcdef01234570');
    RAISE EXCEPTION 'negative ordinal accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    INSERT INTO %[1]s (owner_id, ordinal, target_id) VALUES ('0123456789abcdef01234569', 3, 'invalid');
    RAISE EXCEPTION 'malformed target accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL;
  END;
  BEGIN
    DELETE FROM tracks WHERE id = '0123456789abcdef01234570';
    RAISE EXCEPTION 'referenced target was deleted';
  EXCEPTION WHEN foreign_key_violation THEN NULL;
  END;
  DELETE FROM albums WHERE id = '0123456789abcdef01234569';
  IF EXISTS (SELECT 1 FROM %[1]s WHERE owner_id = '0123456789abcdef01234569') OR
     (SELECT target_id FROM %[1]s WHERE owner_id = '0123456789abcdef01234572' AND ordinal = 0) IS DISTINCT FROM '0123456789abcdef01234571' OR
     (SELECT count(*) FROM tracks) <> 2 THEN
    RAISE EXCEPTION 'owner deletion must remove only its association rows';
  END IF;
END
$assert$;
`, junctionName.SQL(), presence.SQL(), quoteText(junctionName.SQL()), quoteText(unsupportedPresence.name))
	runSchemaFixture(t, strings.Join(stores[0].Statements, "\n"), assertions)
}
