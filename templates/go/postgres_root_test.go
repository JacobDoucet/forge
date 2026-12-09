package model_template_go

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/types"
	"gopkg.in/yaml.v3"
)

func TestGeneratedPostgresRootClient(t *testing.T) {
	const pkgRoot = "example.com/forge-bootstrap-fixture/generated/"
	registry := postgresRootRegistry(t, pkgRoot, false, false)
	dir := generatePostgresRootProject(t, GenParams{Registry: registry, PkgRoot: pkgRoot, OutDir: "generated/"}, "NewPostgresBackedClient")
	t.Run("PostgreSQL", func(t *testing.T) {
		if os.Getenv("FORGE_TEST_SCHEMA_POSTGRES_PORT") == "" {
			t.Skip("run task test:postgres with the disposable database")
		}
		runPostgresRootProject(t, dir, "postgres_schema", "root_client_test.go")
	})
}

func TestGeneratedPostgresMixedRootClient(t *testing.T) {
	const pkgRoot = "example.com/forge-bootstrap-fixture/generated/"
	registry := postgresRootRegistry(t, pkgRoot, false, true)
	dir := generatePostgresRootProject(t, GenParams{
		Registry: registry, PkgRoot: pkgRoot, OutDir: "generated/", MongoStores: []string{"directory"},
	}, "NewMixedStoreBackedClient")
	t.Run("PostgreSQLAndMongoDB", func(t *testing.T) {
		if os.Getenv("FORGE_TEST_SCHEMA_POSTGRES_PORT") == "" || os.Getenv("FORGE_TEST_MIXED_MONGO_URI") == "" {
			t.Skip("requires both disposable PostgreSQL and MongoDB fixtures")
		}
		runPostgresRootProject(t, dir, "postgres_mixed", "mixed_fixture_test.go", "mixed_root_client_test.go", "mixed_http_test.go", "mixed_mcp_test.go")
	})
}

func generatePostgresRootProject(t *testing.T, params GenParams, constructor string) string {
	t.Helper()
	files, err := Gen(params)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	rootFound := false
	for _, file := range files {
		if file.Path == "generated/api/postgres.go" {
			rootFound = bytes.Contains(file.Data, []byte("func "+constructor+"("))
		}
		if len(params.MongoStores) == 0 && bytes.Contains(file.Data, []byte("go.mongodb.org/")) {
			t.Fatalf("unexpected MongoDB dependency in %s", file.Path)
		}
		for _, helper := range []string{"func ReadSearchPage(", "func AuthorizeSearchFilter(", "func preparePostgresSearchFilter(", "func readPostgresSearchPage(", "func readPostgresSearchOptions("} {
			if bytes.Contains(file.Data, []byte(helper)) {
				t.Fatalf("application output contains fixture helper %s in %s", helper, file.Path)
			}
		}
		if strings.HasSuffix(file.Path, "_api/mutation.go") && bytes.Contains(file.Data, []byte("UnimplementedClient")) {
			t.Fatalf("fully composed PostgreSQL client has an unimplemented fallback in %s", file.Path)
		}
		writeRootFixtureFile(t, dir, file.Path, file.Data)
	}
	if !rootFound {
		t.Fatalf("generator did not emit %s", constructor)
	}
	return dir
}

func runPostgresRootProject(t *testing.T, dir, moduleDir string, testFiles ...string) {
	t.Helper()
	fixtures := filepath.Join("..", "..", "example", "testdata")
	for _, file := range []struct{ source, destination string }{
		{filepath.Join(moduleDir, "go.mod"), "go.mod"},
		{filepath.Join(moduleDir, "go.sum"), "go.sum"},
		{filepath.Join("postgres_schema", "postgres_search_fixture.go"), "generated/internal/postgres_search_fixture/fixture.go"},
	} {
		data, err := os.ReadFile(filepath.Join(fixtures, file.source))
		if err != nil {
			t.Fatal(err)
		}
		writeRootFixtureFile(t, dir, file.destination, data)
	}
	for _, testFile := range testFiles {
		data, err := os.ReadFile(filepath.Join(fixtures, moduleDir, testFile))
		if err != nil {
			t.Fatal(err)
		}
		writeRootFixtureFile(t, dir, filepath.Join("generated", "api", testFile), data)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "-count=1", "./...")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated PostgreSQL root client: %v\n%s", err, output)
	}
}

func writeRootFixtureFile(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	out := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(out), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestGeneratedPostgresRootCompositionRemainsGated(t *testing.T) {
	const pkgRoot = "example.com/forge-bootstrap-fixture/generated/"
	for _, tc := range []struct {
		name          string
		exposeHTTPPut bool
		mongo         []string
	}{
		{name: "HTTP PUT collection", exposeHTTPPut: true},
		{name: "mixed named stores", mongo: []string{"directory"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files, err := Gen(GenParams{
				Registry: postgresRootRegistry(t, pkgRoot, tc.exposeHTTPPut, false),
				PkgRoot:  pkgRoot, OutDir: "generated/", MongoStores: tc.mongo,
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range files {
				if file.Path == "generated/api/postgres.go" {
					t.Fatalf("generated unsupported PostgreSQL root composition for %s", tc.name)
				}
			}
		})
	}
}

func postgresRootRegistry(t *testing.T, pkgRoot string, exposeHTTPPut, mixed bool) types.Registry {
	t.Helper()
	stores := map[string]types.StoreEngine{"work": types.StorePostgres, "audit": types.StorePostgres}
	if mixed {
		stores["directory"] = types.StoreMongo
	}
	registry := types.NewRegistryWithStores(pkgRoot, "", stores)
	actorRole := types.Object{Name: "ActorRole", Fields: []types.Field{{Name: "role", Type: "Role"}}}
	if err := registry.RegisterPermissions(&actorRole, types.PermissionsDef{
		Abac: []types.PermissionsAbacDef{{Name: "TenantId", FieldType: "string"}},
		Rbac: []types.PermissionsRbacDef{{Name: "TenantReader", Abac: []string{"TenantId"}}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterEvent("RecordCreated"); err != nil {
		t.Fatal(err)
	}
	modelNames := []string{"AuditRecord", "WorkRecord", "worker"}
	if mixed {
		modelNames = append(modelNames, "DirectoryRecord", "ProfileRecord")
	}
	for _, enum := range append(registry.GetEventEnums(), types.Enum{
		Name: "Model", Type: types.FieldTypeString, Values: modelNames,
	}) {
		if err := registry.RegisterEnum(enum); err != nil {
			t.Fatal(err)
		}
	}

	fields := func() []types.Field {
		return []types.Field{
			{Name: "label", Type: "string", Required: true},
			{Name: "tenantId", Type: "string", Required: true},
			{Name: "secret", Type: "string", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		}
	}
	tenantGrant := []types.ObjectPermissionsDef{{Rbac: "TenantReader", Abac: []string{"TenantId"}}}
	permissions := types.ObjectPermissions{Read: tenantGrant, Write: tenantGrant}
	work := types.Object{
		Name:        "WorkRecord",
		Fields:      fields(),
		Collection:  []types.Collection{{Type: "postgres", Name: "records", Store: "work"}},
		Indexes:     []types.Index{{Name: "by_label", Unique: true, Fields: []types.IndexField{{Name: "label"}}}},
		Permissions: permissions,
		Abac:        []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
	}
	if exposeHTTPPut {
		work.HTTP = types.ObjectHTTPDef{Endpoint: "work", Methods: []string{"PUT"}}
	} else if mixed {
		work.HTTP = types.ObjectHTTPDef{Endpoint: "work", Methods: []string{"GET", "POST", "PATCH", "DELETE"}}
		work.MCP = types.ObjectMCPDef{Methods: []string{"GET", "SEARCH", "CREATE", "UPDATE", "DELETE"}}
		work.Indexes = append(work.Indexes, types.Index{Name: "by_secret", Fields: []types.IndexField{{Name: "secret"}}})
	}
	worker := types.Object{
		Name:       "worker",
		Actor:      types.Actor{Id: "id", Username: "{label}"},
		Fields:     []types.Field{{Name: "label", Type: "string", Required: true}, {Name: "tenantId", Type: "string"}},
		Collection: []types.Collection{{Type: "custom", Name: "workers"}},
		Abac:       []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
	}
	audit := types.Object{
		Name: "AuditRecord",
		Fields: append(fields(),
			types.Field{Name: "tags", Type: "List<string>"},
			types.Field{Name: "samples", Type: "List<int64>", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		),
		Collection:  []types.Collection{{Type: "postgres", Name: "records", Store: "audit"}},
		Permissions: permissions,
		Abac:        []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
	}
	const auditIndexes = `
- name: by_label
  unique: true
  fields:
    - name: label
- name: by_owner_label
  unique: true
  fields:
    - name: tenantId
    - name: label
- name: by_secret_label
  unique: true
  fields:
    - name: secret
    - name: label
  where:
    - field: secret
      op: present
    - field: label
      op: present
`
	if err := yaml.Unmarshal([]byte(auditIndexes), &audit.Indexes); err != nil {
		t.Fatal(err)
	}
	if mixed {
		audit.HTTP = types.ObjectHTTPDef{Endpoint: "audit", Methods: []string{"GET", "POST", "PATCH", "DELETE"}}
		audit.MCP = types.ObjectMCPDef{Methods: []string{"GET", "SEARCH", "CREATE", "UPDATE", "DELETE"}}
	}
	if err := registry.RegisterIfActor(worker); err != nil {
		t.Fatal(err)
	}
	eventPermissions := types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "TenantReader"}}}
	objects := registry.GetEventObjects(&eventPermissions)
	for i := range objects {
		if objects[i].Name != "Event" {
			continue
		}
		if mixed {
			objects[i].Collection = []types.Collection{{Type: "mongo", Name: "events", Store: "directory"}}
		} else {
			objects[i].Collection = []types.Collection{{Type: "custom", Name: "events"}}
			objects[i].HTTP = types.ObjectHTTPDef{}
		}
	}
	objects = append(objects, work, worker, audit, actorRole)
	if mixed {
		profile := types.Object{
			Name: "ProfileRecord",
			Fields: append(fields(),
				types.Field{Name: "code", Type: "string"},
				types.Field{Name: "labels", Type: "KeyVal<string>"},
				types.Field{Name: "counts", Type: "KeyVal<int64>", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
			),
			Collection:  []types.Collection{{Type: "postgres", Name: "profile_records", Store: "audit"}},
			HTTP:        types.ObjectHTTPDef{Endpoint: "profiles", Methods: []string{"GET", "POST", "PATCH", "DELETE"}},
			MCP:         types.ObjectMCPDef{Methods: []string{"GET", "SEARCH", "CREATE", "UPDATE", "DELETE"}},
			Permissions: permissions,
			Abac:        []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
		}
		const profileIndexes = `
- name: by_code
  unique: true
  fields: [{name: code}]
- name: by_owner_code
  unique: true
  fields: [{name: tenantId}, {name: code}]
- name: by_secret_code
  unique: true
  fields: [{name: secret}, {name: code}]
  where:
    - field: secret
      op: present
    - field: code
      op: present
`
		if err := yaml.Unmarshal([]byte(profileIndexes), &profile.Indexes); err != nil {
			t.Fatal(err)
		}
		objects = append(objects, profile, types.Object{
			Name:        "DirectoryRecord",
			Fields:      fields(),
			Collection:  []types.Collection{{Type: "mongo", Name: "records", Store: "directory"}},
			HTTP:        types.ObjectHTTPDef{Endpoint: "directory", Methods: []string{"GET"}},
			MCP:         types.ObjectMCPDef{Methods: []string{"GET", "SEARCH"}},
			Indexes:     []types.Index{{Name: "by_label", Unique: true, Fields: []types.IndexField{{Name: "label"}}}},
			Permissions: permissions,
			Abac:        []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
		})
	}
	for _, object := range objects {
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
	return registry
}
