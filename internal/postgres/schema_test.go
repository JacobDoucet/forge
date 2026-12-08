package postgres

import (
	"reflect"
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/types"
)

func TestPlanScalarTables(t *testing.T) {
	registry := schemaRegistry(t)
	if err := registry.RegisterEnum(types.Enum{
		Name: "State", Type: types.FieldTypeString, Values: []string{"pending", "active"},
	}); err != nil {
		t.Fatal(err)
	}
	models := []types.Object{
		postgresModel("Task", "work", `Task"Queue`, []types.Field{
			{Name: "label", Type: "string", Required: true},
			{Name: "active", Type: "bool"},
			{Name: "priority", Type: "int32"},
			{Name: "sequence", Type: "int"},
			{Name: "counter", Type: "int64"},
			{Name: "dueAt", Type: "timestamp"},
			{Name: "state", Type: "State", Required: true},
		}),
		postgresModel("ArchivedTask", "archive", `Task"Queue`, nil),
		{Name: "Legacy", Collection: []types.Collection{{Type: "mongo", Name: "tasks"}}},
	}
	for _, model := range models {
		if err := registry.RegisterObject(model); err != nil {
			t.Fatal(err)
		}
	}
	if err := registry.RegisterObject(types.Object{
		Name:   "TaskView",
		Fields: []types.Field{{Name: "taskId", Type: "Ref<Task>"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.BuildRefs(); err != nil {
		t.Fatal(err)
	}
	task, _ := registry.Get("Task")
	if len(task.ListToManyRefFields()) != 1 {
		t.Fatal("fixture did not generate a reverse reference")
	}

	tables, err := Plan(registry)
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 2 || tables[0].Model != "ArchivedTask" || tables[0].Store != "archive" || tables[1].Model != "Task" || tables[1].Store != "work" {
		t.Fatalf("unexpected store plan: %+v", tables)
	}
	if got := tables[1].Name.SQL(); got != `"Task""Queue"` {
		t.Fatalf("quoted table = %s", got)
	}
	want := []Column{
		{Name: Identifier{"id"}, Kind: CanonicalID, Required: true},
		{Name: Identifier{"label"}, Kind: Text, Required: true},
		{Name: Identifier{"active"}, Kind: Boolean},
		{Name: Identifier{"priority"}, Kind: Int32},
		{Name: Identifier{"sequence"}, Kind: Int64},
		{Name: Identifier{"counter"}, Kind: Int64},
		{Name: Identifier{"dueAt"}, Kind: Timestamp},
		{Name: Identifier{"state"}, Kind: TextEnum, Required: true, EnumValues: []string{"pending", "active"}},
		{Name: Identifier{"created"}, Kind: JSONObject},
		{Name: Identifier{"updated"}, Kind: JSONObject},
	}
	if !reflect.DeepEqual(tables[1].Columns, want) {
		t.Fatalf("columns = %+v, want %+v", tables[1].Columns, want)
	}
	tables[1].Columns[7].EnumValues[0] = "changed"
	repeated, err := Plan(registry)
	if err != nil || !reflect.DeepEqual(repeated[1].Columns, want) {
		t.Fatalf("repeat plan = %+v, err = %v", repeated, err)
	}
}

func TestPlanRejectsUnsupportedSchema(t *testing.T) {
	for _, tc := range []struct {
		name  string
		table string
		field types.Field
		want  string
	}{
		{name: "long table", table: strings.Repeat("é", 32), want: "exceeds 63 bytes"},
		{name: "invalid table", table: "ta\x00ble", want: "invalid PostgreSQL identifier"},
		{name: "long column", field: types.Field{Name: strings.Repeat("a", 64), Type: "string"}, want: "exceeds 63 bytes"},
		{name: "ID collision", field: types.Field{Name: "ID", Type: "string"}, want: `collides with PostgreSQL column "id"`},
		{name: "system column", field: types.Field{Name: "ctid", Type: "string"}, want: `collides with PostgreSQL column "ctid"`},
		{name: "case collision", field: types.Field{Name: "STATE", Type: "string"}, want: `collides with PostgreSQL column "state"`},
		{name: "nested array", field: types.Field{Name: "tags", Type: "List<List<string>>"}, want: `field "tags": unsupported PostgreSQL storage type`},
		{name: "timestamp array", field: types.Field{Name: "times", Type: "List<timestamp>"}, want: `field "times": unsupported PostgreSQL storage type`},
		{name: "enum array", field: types.Field{Name: "states", Type: "List<State>"}, want: `field "states": unsupported PostgreSQL storage type`},
		{name: "reference array with missing target", field: types.Field{Name: "ownerIds", Type: "List<Ref<User>>"}, want: `field "ownerIds": unknown reference target "User"`},
		{name: "missing reference target", field: types.Field{Name: "ownerId", Type: "Ref<User>"}, want: `field "ownerId": unknown reference target "User"`},
		{name: "numeric enum", field: types.Field{Name: "priority", Type: "Priority"}, want: `field "priority": unsupported PostgreSQL storage type`},
		{name: "invalid enum", field: types.Field{Name: "state2", Type: "Bad"}, want: `enum "Bad" has an invalid or repeated PostgreSQL value`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := schemaRegistry(t)
			for _, enum := range []types.Enum{
				{Name: "State", Type: types.FieldTypeString, Values: []string{"active"}},
				{Name: "Priority", Type: types.FieldTypeInt32, Values: []string{"1"}},
				{Name: "Bad", Type: types.FieldTypeString, Values: []string{"bad\x00value"}},
			} {
				if err := registry.RegisterEnum(enum); err != nil {
					t.Fatal(err)
				}
			}
			table := tc.table
			if table == "" {
				table = "tasks"
			}
			fields := []types.Field{{Name: "state", Type: "string"}}
			if tc.field.Name != "" {
				fields = append(fields, tc.field)
			}
			if err := registry.RegisterObject(postgresModel("Task", "work", table, fields)); err != nil {
				t.Fatal(err)
			}
			tables, err := Plan(registry)
			if err == nil || !strings.Contains(err.Error(), `model "Task":`) || !strings.Contains(err.Error(), tc.want) || tables != nil {
				t.Fatalf("plan = %+v, err = %v, want %q", tables, err, tc.want)
			}
		})
	}
}

func TestPlanRejectsTableCaseCollisionWithinStore(t *testing.T) {
	registry := schemaRegistry(t)
	for _, model := range []types.Object{
		postgresModel("Task", "work", "tasks", nil),
		postgresModel("OtherTask", "work", "Tasks", nil),
	} {
		if err := registry.RegisterObject(model); err != nil {
			t.Fatal(err)
		}
	}
	if tables, err := Plan(registry); err == nil || !strings.Contains(err.Error(), `table "tasks" for model "Task" collides with model "OtherTask" in store "work"`) || tables != nil {
		t.Fatalf("plan = %+v, err = %v", tables, err)
	}
}

func TestIdentifierFoldMatchesCaseEquivalence(t *testing.T) {
	for _, pair := range [][2]string{{"Tasks", "tasks"}, {"Σ", "ς"}, {"K", "K"}} {
		left := Identifier{pair[0]}
		right := Identifier{pair[1]}
		if left.fold() != right.fold() {
			t.Errorf("%q and %q should collide", pair[0], pair[1])
		}
	}
	if (Identifier{"I"}).fold() == (Identifier{"İ"}).fold() {
		t.Error("I and İ are distinct under Unicode case folding")
	}
}

func schemaRegistry(t *testing.T) types.Registry {
	t.Helper()
	registry := types.NewRegistryWithStores("", "", map[string]types.StoreEngine{"work": types.StorePostgres, "archive": types.StorePostgres})
	actorRole := types.Object{Name: "ActorRole"}
	if err := registry.RegisterPermissions(&actorRole, types.PermissionsDef{Rbac: []types.PermissionsRbacDef{{Name: "User"}}}); err != nil {
		t.Fatal(err)
	}
	return registry
}

func postgresModel(model, store, table string, fields []types.Field) types.Object {
	return types.Object{
		Name:       model,
		Collection: []types.Collection{{Type: string(types.StorePostgres), Name: table, Store: store}},
		Fields:     fields,
	}
}
