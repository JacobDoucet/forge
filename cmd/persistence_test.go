package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/types"
)

func TestBuildRejectsUnsupportedNamedTopology(t *testing.T) {
	previousConfig, previousSpec := configFile, specDir
	previousGoOut, previousGoRoot := goOutDir, goPkgRoot
	previousTSOut := tsOutDir
	previousKotlinOut, previousKotlinRoot := kotlinOutDir, kotlinPkgRoot
	t.Cleanup(func() {
		configFile, specDir = previousConfig, previousSpec
		goOutDir, goPkgRoot = previousGoOut, previousGoRoot
		tsOutDir, kotlinOutDir, kotlinPkgRoot = previousTSOut, previousKotlinOut, previousKotlinRoot
	})

	for _, tc := range []struct {
		name, store, eventStore, extraModel, extraConfig, want string
		paths                                                  []string
		omitGo                                                 bool
	}{
		{name: "unknown Event store", store: "work", eventStore: "missing", want: "eventStore refers to unknown store"},
		{name: "unknown store", store: "missing", eventStore: "directory", want: "refers to unknown store"},
		{name: "unknown configuration", store: "work", eventStore: "directory", extraConfig: "  endpoint: local\n", want: "unknown persistence field"},
		{name: "timestamp-valued PostgreSQL map", store: "work", eventStore: "directory",
			extraModel: "      - name: timestamps\n        type: KeyVal<timestamp>\n", want: "Create", paths: []string{"timestamps"}},
		{name: "combined PostgreSQL array and map", store: "work", eventStore: "directory",
			extraModel: "      - name: tags\n        type: List<string>\n      - name: labels\n        type: KeyVal<string>\n", want: "Create", paths: []string{"tags", "labels"}},
		{name: "PostgreSQL embedded object with a protected member", store: "work", eventStore: "directory",
			extraModel: "      - name: detail\n        type: NoteDetail\n  - name: NoteDetail\n    fields:\n      - name: text\n        type: string\n        permissions:\n          read:\n            - rbac: Super\n", want: "Create", paths: []string{"detail"}},
		{name: "scalar-map model with incompatible partial unique lookup", store: "work", eventStore: "directory",
			extraModel: "      - name: labels\n        type: KeyVal<string>\n    indexes:\n      - name: by_label\n        unique: true\n        fields:\n          - name: label\n        where: [{field: label, op: eq, value: fixed}]\n", want: "SelectByByLabel", paths: []string{"label", "by_label", "lookup: false"}},
		{name: "native-array model with incompatible partial unique lookup", store: "work", eventStore: "directory",
			extraModel: "      - name: tags\n        type: List<string>\n    indexes:\n      - name: by_label\n        unique: true\n        fields:\n          - name: label\n        where: [{field: label, op: eq, value: fixed}]\n", want: "SelectByByLabel", paths: []string{"label", "by_label", "lookup: false"}},
		{name: "PostgreSQL HTTP PUT", store: "work", eventStore: "directory",
			extraModel: "    http:\n      endpoint: notes\n      methods: [PUT]\n", want: "HTTP PUT", paths: []string{"notes"}},
		{name: "PostgreSQL HTTP POST on a combined array and map model", store: "work", eventStore: "directory",
			extraModel: "      - name: tags\n        type: List<string>\n      - name: labels\n        type: KeyVal<string>\n    http:\n      endpoint: notes\n      methods: [POST]\n", want: "HTTP POST", paths: []string{"tags", "labels"}},
		{name: "PostgreSQL HTTP PATCH on a combined array and map model", store: "work", eventStore: "directory",
			extraModel: "      - name: tags\n        type: List<string>\n      - name: labels\n        type: KeyVal<string>\n    http:\n      endpoint: notes\n      methods: [PATCH]\n", want: "HTTP PATCH", paths: []string{"tags", "labels"}},
		{name: "PostgreSQL HTTP POST on a timestamp-valued map model", store: "work", eventStore: "directory",
			extraModel: "      - name: timestamps\n        type: KeyVal<timestamp>\n    http:\n      endpoint: notes\n      methods: [POST]\n", want: "HTTP POST", paths: []string{"timestamps"}},
		{name: "PostgreSQL HTTP PATCH on a timestamp-valued map model", store: "work", eventStore: "directory",
			extraModel: "      - name: timestamps\n        type: KeyVal<timestamp>\n    http:\n      endpoint: notes\n      methods: [PATCH]\n", want: "HTTP PATCH", paths: []string{"timestamps"}},
		{name: "PostgreSQL HTTP DELETE on a combined array and map model", store: "work", eventStore: "directory",
			extraModel: "      - name: tags\n        type: List<string>\n      - name: labels\n        type: KeyVal<string>\n    http:\n      endpoint: notes\n      methods: [DELETE]\n", want: "HTTP DELETE", paths: []string{"tags", "labels"}},
		{name: "PostgreSQL HTTP DELETE on a timestamp-valued map model", store: "work", eventStore: "directory",
			extraModel: "      - name: timestamps\n        type: KeyVal<timestamp>\n    http:\n      endpoint: notes\n      methods: [DELETE]\n", want: "HTTP DELETE", paths: []string{"timestamps"}},
		{name: "PostgreSQL MCP UPDATE on a combined array and map model", store: "work", eventStore: "directory",
			extraModel: "      - name: tags\n        type: List<string>\n      - name: labels\n        type: KeyVal<string>\n    mcp:\n      methods: [UPDATE]\n", want: "MCP UPDATE", paths: []string{"tags", "labels"}},
		{name: "PostgreSQL MCP UPDATE on a timestamp-valued map model", store: "work", eventStore: "directory",
			extraModel: "      - name: timestamps\n        type: KeyVal<timestamp>\n    mcp:\n      methods: [UPDATE]\n", want: "MCP UPDATE", paths: []string{"timestamps"}},
		{name: "PostgreSQL MCP DELETE on a combined array and map model", store: "work", eventStore: "directory",
			extraModel: "      - name: tags\n        type: List<string>\n      - name: labels\n        type: KeyVal<string>\n    mcp:\n      methods: [DELETE]\n", want: "MCP DELETE", paths: []string{"tags", "labels"}},
		{name: "PostgreSQL MCP DELETE on a timestamp-valued map model", store: "work", eventStore: "directory",
			extraModel: "      - name: timestamps\n        type: KeyVal<timestamp>\n    mcp:\n      methods: [DELETE]\n", want: "MCP DELETE", paths: []string{"timestamps"}},
		{name: "PostgreSQL MCP CREATE on a combined array and map model", store: "work", eventStore: "directory",
			extraModel: "      - name: tags\n        type: List<string>\n      - name: labels\n        type: KeyVal<string>\n    mcp:\n      methods: [CREATE]\n", want: "MCP CREATE", paths: []string{"tags", "labels"}},
		{name: "PostgreSQL MCP CREATE on a timestamp-valued map model", store: "work", eventStore: "directory",
			extraModel: "      - name: timestamps\n        type: KeyVal<timestamp>\n    mcp:\n      methods: [CREATE]\n", want: "MCP CREATE", paths: []string{"timestamps"}},
		{name: "TypeScript without Go", store: "work", eventStore: "directory", omitGo: true,
			extraConfig: "typescript:\n  outDir: typescript\n", want: "require Go generation"},
		{name: "Kotlin without Go", store: "work", eventStore: "directory", omitGo: true,
			extraConfig: "kotlin:\n  outDir: kotlin\n  pkgRoot: com.example.probe\n", want: "require Go generation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			spec := filepath.Join(root, "spec")
			if err := os.Mkdir(spec, 0755); err != nil {
				t.Fatal(err)
			}
			models := `permissions:
  rbac:
    - name: User
events: [NoteCreated]
objects:
  - name: Note
    collection:
      - name: notes
        store: ` + tc.store + `
    fields:
      - name: label
        type: string
        required: true
` + tc.extraModel
			if err := os.WriteFile(filepath.Join(spec, "models.yml"), []byte(models), 0644); err != nil {
				t.Fatal(err)
			}
			goConfig := `go:
  outDir: generated
  pkgRoot: example.com/probe/generated
`
			if tc.omitGo {
				goConfig = ""
			}
			config := []byte("specDir: spec\n" + goConfig + `persistence:
  stores:
    work: postgres
    directory: mongo
  eventStore: ` + tc.eventStore + "\n" + tc.extraConfig)
			configFile = filepath.Join(root, ".forge.yml")
			if err := os.WriteFile(configFile, config, 0644); err != nil {
				t.Fatal(err)
			}
			specDir, goOutDir, goPkgRoot = "", "", ""
			tsOutDir, kotlinOutDir, kotlinPkgRoot = "", "", ""

			err := runBuild(buildCmd, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("build error = %v, want %q", err, tc.want)
			}
			if len(tc.paths) != 0 && !strings.Contains(err.Error(), `PostgreSQL model "Note"`) {
				t.Errorf("diagnostic omitted its model: %v", err)
			}
			for _, path := range tc.paths {
				if !strings.Contains(err.Error(), path) {
					t.Errorf("diagnostic omitted %q: %v", path, err)
				}
			}
			for _, output := range []string{"generated", "typescript", "kotlin"} {
				entries, err := os.ReadDir(filepath.Join(root, output))
				if err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if len(entries) != 0 {
					t.Fatalf("generated %s output from unsupported store configuration", output)
				}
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
