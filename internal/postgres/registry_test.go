package postgres

import (
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/types"
)

func TestPostgresValidatedRegistryDDL(t *testing.T) {
	registry := validatedNamedRegistry(t, types.Index{Name: "by_label", Unique: true, Fields: []types.IndexField{{Name: "label"}}})
	event, found := registry.Get("Event")
	if !found || len(event.Indexes) != 5 {
		t.Fatalf("logical Event indexes = %+v", event.Indexes)
	}
	for _, index := range event.Indexes {
		if !index.IsMongoOnly() {
			t.Fatalf("Event index %q lost its MongoDB storage scope", index.Name)
		}
	}
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 2 || stores[0].Store != "audit" || len(stores[0].Statements) != 1 ||
		stores[1].Store != "work" || len(stores[1].Statements) != 2 {
		t.Fatalf("DDL = %+v, err = %v", stores, err)
	}
	runSchemaFixture(t, stores[0].Statements[0], `
DO $assert$
BEGIN
  IF to_regclass('notes') IS NOT NULL THEN RAISE EXCEPTION 'Note was routed to the Event store'; END IF;
  IF (SELECT count(*) FROM pg_index WHERE indrelid = 'events'::regclass) <> 1 THEN
    RAISE EXCEPTION 'Event should have only its primary index in this schema';
  END IF;
  INSERT INTO events (id, type, subjects) VALUES ('0123456789abcdef01234567', 'NoteCreated', '[{"subjectType":"Note","subjectId":"0123456789abcdef01234568"}]');
  IF (SELECT subjects -> 0 ->> 'subjectType' FROM events) IS DISTINCT FROM 'Note' THEN RAISE EXCEPTION 'Event subject changed'; END IF;
END
$assert$;
`)
	runSchemaFixture(t, strings.Join(stores[1].Statements, "\n"), `
DO $assert$
BEGIN
  IF to_regclass('events') IS NOT NULL THEN RAISE EXCEPTION 'Event was routed to the Note store'; END IF;
  IF (SELECT count(*) FROM pg_index WHERE indrelid = 'notes'::regclass) <> 2 THEN
    RAISE EXCEPTION 'Note should have its primary and declared unique indexes';
  END IF;
  INSERT INTO notes (id, label) VALUES ('0123456789abcdef01234568', 'first');
  BEGIN
    INSERT INTO notes (id, label) VALUES ('0123456789abcdef01234569', 'first');
    RAISE EXCEPTION 'declared unique index did not reject a duplicate';
  EXCEPTION WHEN unique_violation THEN NULL;
  END;
END
$assert$;
`)
}

func TestRenderDDLRejectsExplicitNestedIndexesInValidatedRegistry(t *testing.T) {
	registry := validatedNamedRegistry(t, types.Index{Name: "by_creation", Fields: []types.IndexField{{Name: "created.at"}}})
	if stores, err := RenderDDL(registry); err == nil || !strings.Contains(err.Error(), `index "by_creation": key "created.at" must name a top-level scalar column`) || stores != nil {
		t.Fatalf("DDL = %+v, err = %v", stores, err)
	}
}

func TestRenderDDLRejectsAnUnvalidatedStoreBinding(t *testing.T) {
	registry := schemaRegistry(t)
	if err := registry.RegisterObject(postgresModel("Note", "unconfigured", "notes", nil)); err != nil {
		t.Fatal(err)
	}
	if stores, err := RenderDDL(registry); err == nil || !strings.Contains(err.Error(), `collection "notes" does not match configured store "unconfigured"`) || stores != nil {
		t.Fatalf("DDL = %+v, err = %v", stores, err)
	}
}

func validatedNamedRegistry(t *testing.T, index types.Index) types.Registry {
	t.Helper()
	topology := types.PersistenceTopology{
		Stores:     map[string]types.StoreEngine{"work": types.StorePostgres, "audit": types.StorePostgres},
		EventStore: "audit",
	}
	note := types.Object{
		Name:       "Note",
		Fields:     []types.Field{{Name: "label", Type: "string", Required: true}},
		Collection: []types.Collection{{Name: "notes", Store: "work"}},
		Indexes:    []types.Index{index},
	}
	bindings, err := topology.ResolveBindings([]types.Object{note})
	if err != nil {
		t.Fatal(err)
	}
	byModel := make(map[string]types.Collection, len(bindings))
	for _, binding := range bindings {
		byModel[binding.Model] = binding.Collection
	}
	registry := types.NewRegistryWithStores("", "", topology.Stores)
	actorRole := types.Object{Name: "ActorRole", Fields: []types.Field{{Name: "role", Type: "Role"}}}
	if err := registry.RegisterPermissions(&actorRole, types.PermissionsDef{Rbac: []types.PermissionsRbacDef{{Name: "User"}}}); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterEvent("NoteCreated"); err != nil {
		t.Fatal(err)
	}
	for _, enum := range append(registry.GetEventEnums(), types.Enum{Name: "Model", Type: types.FieldTypeString, Values: []string{"Note"}}) {
		if err := registry.RegisterEnum(enum); err != nil {
			t.Fatal(err)
		}
	}
	eventPermissions := types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "User"}}}
	for _, obj := range append(registry.GetEventObjects(&eventPermissions), note, actorRole) {
		if binding, ok := byModel[obj.Name]; ok {
			obj.Collection = []types.Collection{binding}
		}
		if err := registry.RegisterObject(obj); err != nil {
			t.Fatal(err)
		}
	}
	if err := registry.BuildRefs(); err != nil {
		t.Fatal(err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	return registry
}
