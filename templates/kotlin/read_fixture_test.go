package model_template_kotlin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JacobDoucet/forge/types"
)

func TestExportKotlinReadFixtures(t *testing.T) {
	dir := os.Getenv("FORGE_KOTLIN_READ_FIXTURES")
	if dir == "" {
		t.Skip("fixture export not requested")
	}
	const packageRoot = "com.forge.readfixture"
	registry := types.NewRegistryWithStores("example/models/", packageRoot, map[string]types.StoreEngine{
		"work": types.StorePostgres, "audit": types.StorePostgres, "directory": types.StoreMongo,
	})
	actorRole := types.Object{Name: "ActorRole", Fields: []types.Field{{Name: "role", Type: "Role"}}}
	if err := registry.RegisterPermissions(&actorRole, types.PermissionsDef{
		Rbac: []types.PermissionsRbacDef{{Name: "User"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterObject(actorRole); err != nil {
		t.Fatal(err)
	}
	for _, model := range []struct {
		name, endpoint, store string
		engine                types.StoreEngine
	}{
		{"WorkRecord", "work", "work", types.StorePostgres},
		{"DirectoryRecord", "directory", "directory", types.StoreMongo},
		{"AuditRecord", "audit", "audit", types.StorePostgres},
		{"ProfileRecord", "profiles", "audit", types.StorePostgres},
	} {
		object := types.Object{
			Name: model.name,
			Fields: []types.Field{
				{Name: "label", Type: "string", Required: true},
				{Name: "tenantId", Type: "string", Required: true},
				{Name: "secret", Type: "string"},
			},
			Collection: []types.Collection{{Type: string(model.engine), Store: model.store, Name: "records"}},
			HTTP:       types.ObjectHTTPDef{Endpoint: model.endpoint, Methods: []string{"GET"}},
		}
		if model.name == "WorkRecord" {
			object.HTTP.Methods = append(object.HTTP.Methods, "POST", "PATCH", "DELETE")
		}
		switch model.name {
		case "AuditRecord":
			object.Fields = append(object.Fields, types.Field{Name: "tags", Type: "List<string>"}, types.Field{Name: "samples", Type: "List<int64>"})
		case "ProfileRecord":
			object.Collection[0].Name = "profile_records"
			object.Fields = append(object.Fields, types.Field{Name: "code", Type: "string"},
				types.Field{Name: "labels", Type: "KeyVal<string>"}, types.Field{Name: "counts", Type: "KeyVal<int64>"})
			object.Indexes = []types.Index{{Name: "by_code", Unique: true, Fields: []types.IndexField{{Name: "code"}}}}
		default:
			object.Indexes = []types.Index{{Name: "by_label", Unique: true, Fields: []types.IndexField{{Name: "label"}}}}
		}
		if err := registry.RegisterObject(object); err != nil {
			t.Fatal(err)
		}
	}
	if err := registry.BuildRefs(); err != nil {
		t.Fatal(err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	files, err := Gen(GenParams{Registry: registry, PkgRoot: packageRoot, OutDir: filepath.Clean(dir) + string(os.PathSeparator)})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if err := os.MkdirAll(filepath.Dir(file.Path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file.Path, file.Data, 0644); err != nil {
			t.Fatal(err)
		}
	}
}
