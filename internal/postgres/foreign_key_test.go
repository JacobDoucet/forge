package postgres

import (
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/types"
)

func TestRenderDDLRejectsUnsupportedReferenceTargets(t *testing.T) {
	for _, tc := range []struct {
		name   string
		field  string
		target types.Object
		want   string
	}{
		{name: "cross store", field: "Ref<Parent>", target: postgresModel("Parent", "archive", "parents", nil), want: `belongs to store "archive", expected "work"`},
		{name: "unknown store", field: "Ref<Parent>", target: postgresModel("Parent", "unconfigured", "parents", nil), want: `does not match configured store "unconfigured"`},
		{name: "custom backend", field: "ParentRef<Parent>", target: types.Object{
			Name: "Parent", Collection: []types.Collection{{Name: "parents", Type: "custom"}},
		}, want: `reference target "Parent": requires one named PostgreSQL collection`},
		{name: "Mongo backend", field: "Ref<Parent>", target: types.Object{
			Name: "Parent", Collection: []types.Collection{{Name: "parents", Type: "mongo"}},
		}, want: `reference target "Parent": requires one named PostgreSQL collection`},
		{name: "parent reference list", field: "List<ParentRef<Parent>>", target: postgresModel("Parent", "work", "parents", nil), want: `unsupported PostgreSQL storage type "List<ParentRef<Parent>>"`},
		{name: "embedded reference map", field: "KeyVal<Ref<Parent>>", target: postgresModel("Parent", "work", "parents", nil), want: `unsupported PostgreSQL storage type "KeyVal<Ref<Parent>>"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := schemaRegistry(t)
			for _, model := range []types.Object{
				postgresModel("Child", "work", "children", []types.Field{{Name: "parentId", Type: tc.field}}),
				tc.target,
			} {
				if err := registry.RegisterObject(model); err != nil {
					t.Fatal(err)
				}
			}
			stores, err := RenderDDL(registry)
			if err == nil || !strings.Contains(err.Error(), `model "Child": field "parentId": `) || !strings.Contains(err.Error(), tc.want) || stores != nil {
				t.Fatalf("DDL = %+v, err = %v, want %q", stores, err, tc.want)
			}
		})
	}
}

func TestPostgresForeignKeyDDL(t *testing.T) {
	registry := schemaRegistry(t)
	for _, model := range []types.Object{
		postgresModel("Child", "work", "children", []types.Field{
			{Name: "parentId", Type: "ParentRef<ZParent>", Required: true},
		}),
		postgresModel("Reviewer", "work", "reviewers", []types.Field{
			{Name: "childId", Type: "Ref<Child>"},
		}),
		postgresModel("ZParent", "work", `parent"records`, []types.Field{
			{Name: "reviewerId", Type: "Ref<Reviewer>"},
		}),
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
	if err != nil || len(stores) != 1 || len(stores[0].Statements) != 6 {
		t.Fatalf("DDL = %+v, err = %v", stores, err)
	}
	runSchemaFixture(t, strings.Join(stores[0].Statements, "\n"), `
DO $assert$
DECLARE
  links text[];
BEGIN
  SELECT array_agg(source.relname || '.' || key.attname || '->' || target.relname ORDER BY source.relname, key.attname)
    INTO links FROM pg_constraint c
    JOIN pg_class source ON source.oid = c.conrelid
    JOIN pg_class target ON target.oid = c.confrelid
    JOIN pg_attribute key ON key.attrelid = c.conrelid AND key.attnum = c.conkey[1]
    WHERE c.contype = 'f' AND c.conrelid IN ('children'::regclass, '"parent""records"'::regclass, 'reviewers'::regclass)
      AND c.confkey = ARRAY[1]::smallint[] AND c.confdeltype = 'r' AND c.convalidated;
  IF links IS DISTINCT FROM ARRAY['children.parentId->parent"records', 'parent"records.reviewerId->reviewers', 'reviewers.childId->children'] THEN
    RAISE EXCEPTION 'unexpected restrictive foreign keys: %', links;
  END IF;

  INSERT INTO "parent""records" (id) VALUES ('0123456789abcdef01234567');
  INSERT INTO reviewers (id) VALUES ('0123456789abcdef01234568');
  INSERT INTO children (id, "parentId") VALUES ('0123456789abcdef01234569', '0123456789abcdef01234567');
  IF NOT EXISTS (SELECT 1 FROM "parent""records" WHERE "reviewerId" IS NULL) THEN RAISE EXCEPTION 'optional reference did not preserve NULL'; END IF;
  UPDATE "parent""records" SET "reviewerId" = '0123456789abcdef01234568';
  UPDATE reviewers SET "childId" = '0123456789abcdef01234569';

  BEGIN
    INSERT INTO children (id) VALUES ('0123456789abcdef01234570');
    RAISE EXCEPTION 'missing required reference accepted';
  EXCEPTION WHEN not_null_violation THEN NULL;
  END;
  BEGIN
    UPDATE "parent""records" SET "reviewerId" = '0123456789abcdef01234571';
    RAISE EXCEPTION 'reference to a missing target accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL;
  END;
  BEGIN
    UPDATE "parent""records" SET "reviewerId" = 'invalid';
    RAISE EXCEPTION 'malformed reference ID accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
  BEGIN
    DELETE FROM "parent""records" WHERE id = '0123456789abcdef01234567';
    RAISE EXCEPTION 'referenced parent was deleted';
  EXCEPTION WHEN foreign_key_violation THEN NULL;
  END;
  BEGIN
    DELETE FROM reviewers WHERE id = '0123456789abcdef01234568';
    RAISE EXCEPTION 'referenced target was deleted';
  EXCEPTION WHEN foreign_key_violation THEN NULL;
  END;
END
$assert$;
`)
}
