package model_template_go

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/types"
)

func TestGeneratedGoBuildsWithoutMongoDB(t *testing.T) {
	const module = "example.com/driver-isolation"
	const pkgRoot = module + "/generated/"
	registry := types.NewRegistry(pkgRoot, "")
	actorRole := types.Object{
		Name:   "ActorRole",
		Fields: []types.Field{{Name: "role", Type: "Role"}},
	}
	if err := registry.RegisterPermissions(&actorRole, types.PermissionsDef{
		Rbac: []types.PermissionsRbacDef{{Name: "User"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterEvent("NoteCreated"); err != nil {
		t.Fatal(err)
	}
	for _, enum := range append(registry.GetEventEnums(), types.Enum{
		Name: "Model", Type: types.FieldTypeString, Values: []string{"Note"},
	}) {
		if err := registry.RegisterEnum(enum); err != nil {
			t.Fatal(err)
		}
	}
	objects := append(registry.GetEventObjects(nil), actorRole, types.Object{
		Name:       "Note",
		Collection: []types.Collection{{Type: string(types.CollectionTypeCustom), Name: "notes"}},
		Fields:     []types.Field{{Name: "label", Type: "string"}},
	})
	for _, obj := range objects {
		if obj.Name == "Event" {
			obj.Collection[0].Type = string(types.CollectionTypeCustom)
			obj.HTTP = types.ObjectHTTPDef{}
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

	files, err := Gen(GenParams{Registry: registry, OutDir: "generated/", PkgRoot: pkgRoot})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+module+"\n\ngo 1.23.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		path := filepath.Join(dir, file.Path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, file.Data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"list", "-mod=readonly", "-deps", "./generated/..."},
		{"build", "-mod=readonly", "./generated/..."},
	} {
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, output)
		}
		if strings.Contains(string(output), "go.mongodb.org/") {
			t.Fatalf("unexpected MongoDB driver dependency:\n%s", output)
		}
	}
}
