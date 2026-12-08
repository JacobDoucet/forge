package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/types"
)

func TestBuildRejectsUnsupportedNamedTopology(t *testing.T) {
	previousConfig := configFile
	previousSpec := specDir
	previousGoOut, previousGoRoot := goOutDir, goPkgRoot
	t.Cleanup(func() {
		configFile, specDir = previousConfig, previousSpec
		goOutDir, goPkgRoot = previousGoOut, previousGoRoot
	})

	for _, tc := range []struct {
		store, extraConfig, want string
	}{
		{"work", "", "needs PostgreSQL client generation"},
		{"missing", "", "refers to unknown store"},
		{"work", "  endpoint: local\n", "unknown persistence field"},
	} {
		t.Run(tc.store, func(t *testing.T) {
			root := t.TempDir()
			spec := filepath.Join(root, "spec")
			if err := os.Mkdir(spec, 0755); err != nil {
				t.Fatal(err)
			}
			models := "objects:\n  - name: Note\n    collection:\n      - name: notes\n        store: " + tc.store + "\n"
			if err := os.WriteFile(filepath.Join(spec, "models.yml"), []byte(models), 0644); err != nil {
				t.Fatal(err)
			}
			config := []byte(`specDir: spec
go:
  outDir: generated
  pkgRoot: example.com/probe/generated
persistence:
  stores:
    work: postgres
  eventStore: work
` + tc.extraConfig)
			configFile = filepath.Join(root, ".forge.yml")
			if err := os.WriteFile(configFile, config, 0644); err != nil {
				t.Fatal(err)
			}
			specDir, goOutDir, goPkgRoot = "", "", ""

			if err := runBuild(buildCmd, nil); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("build error = %v, want %q", err, tc.want)
			}
			entries, err := os.ReadDir(filepath.Join(root, "generated"))
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Fatal("generated output from unsupported store configuration")
			}
		})
	}
}

func TestNamedMongoReferencesRejectCrossStoreTargets(t *testing.T) {
	registry := types.NewRegistryWithStores("example.com/probe/", "", map[string]types.StoreEngine{
		"default": types.StoreMongo, "archive": types.StoreMongo,
	})
	for _, obj := range []types.Object{
		{Name: "Remote", Collection: []types.Collection{{Type: "mongo", Name: "items", Store: "archive"}}},
		{Name: "Link", Fields: []types.Field{{Name: "target", Type: "Ref<Remote>"}}},
		{
			Name: "Local", Collection: []types.Collection{{Type: "mongo", Name: "items", Store: "default"}},
			Fields: []types.Field{{Name: "links", Type: "List<Link>"}},
		},
	} {
		if err := registry.RegisterObject(obj); err != nil {
			t.Fatal(err)
		}
	}
	err := validateNamedMongoReferences(registry)
	if err == nil || !strings.Contains(err.Error(), "Local.links.target") {
		t.Fatalf("cross-store nested reference error = %v", err)
	}
}
