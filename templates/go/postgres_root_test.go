package model_template_go

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/types"
)

func TestGeneratedPostgresRootClient(t *testing.T) {
	const pkgRoot = "example.com/forge-bootstrap-fixture/generated/"
	registry := postgresRootRegistry(t, pkgRoot, false)
	files, err := Gen(GenParams{Registry: registry, PkgRoot: pkgRoot, OutDir: "generated/"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	rootFound := false
	for _, file := range files {
		rootFound = rootFound || file.Path == "generated/api/postgres.go"
		if bytes.Contains(file.Data, []byte("go.mongodb.org/")) {
			t.Fatalf("unexpected MongoDB dependency in %s", file.Path)
		}
		out := filepath.Join(dir, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(out), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, file.Data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if !rootFound {
		t.Fatal("generator did not compose both scalar PostgreSQL clients")
	}

	t.Run("PostgreSQL", func(t *testing.T) {
		if os.Getenv("FORGE_TEST_SCHEMA_POSTGRES_PORT") == "" {
			t.Skip("run task test:postgres with the disposable database")
		}
		fixture := filepath.Join("..", "..", "example", "testdata", "postgres_schema")
		for _, file := range []struct{ source, destination string }{
			{"go.mod", "go.mod"},
			{"go.sum", "go.sum"},
			{"root_client_test.go", "generated/api/root_client_test.go"},
			{"postgres_search_fixture.go", "generated/internal/postgres_search_fixture/fixture.go"},
		} {
			data, err := os.ReadFile(filepath.Join(fixture, file.source))
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(dir, file.destination)
			if err := os.MkdirAll(filepath.Dir(out), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(out, data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "-count=1", "./...")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("generated PostgreSQL root client: %v\n%s", err, output)
		}
	})
}

func TestGeneratedPostgresRootCompositionRemainsGated(t *testing.T) {
	const pkgRoot = "example.com/forge-bootstrap-fixture/generated/"
	for _, tc := range []struct {
		name       string
		exposeHTTP bool
		mongo      []string
	}{
		{name: "HTTP collection", exposeHTTP: true},
		{name: "mixed named stores", mongo: []string{"directory"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files, err := Gen(GenParams{
				Registry: postgresRootRegistry(t, pkgRoot, tc.exposeHTTP),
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

func postgresRootRegistry(t *testing.T, pkgRoot string, exposeHTTP bool) types.Registry {
	t.Helper()
	registry := types.NewRegistryWithStores(pkgRoot, "", map[string]types.StoreEngine{
		"work": types.StorePostgres, "audit": types.StorePostgres,
	})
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
	for _, enum := range append(registry.GetEventEnums(), types.Enum{
		Name: "Model", Type: types.FieldTypeString, Values: []string{"AuditRecord", "WorkRecord", "worker"},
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
	if exposeHTTP {
		work.HTTP = types.ObjectHTTPDef{Endpoint: "records", Methods: []string{"GET"}}
	}
	worker := types.Object{
		Name:       "worker",
		Actor:      types.Actor{Id: "id", Username: "{label}"},
		Fields:     []types.Field{{Name: "label", Type: "string", Required: true}, {Name: "tenantId", Type: "string"}},
		Collection: []types.Collection{{Type: "custom", Name: "workers"}},
		Abac:       []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
	}
	audit := types.Object{
		Name:        "AuditRecord",
		Fields:      fields(),
		Collection:  []types.Collection{{Type: "postgres", Name: "records", Store: "audit"}},
		Permissions: permissions,
		Abac:        []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
	}
	if err := registry.RegisterIfActor(worker); err != nil {
		t.Fatal(err)
	}
	objects := registry.GetEventObjects(nil)
	for i := range objects {
		if objects[i].Name == "Event" {
			objects[i].Collection = []types.Collection{{Type: "custom", Name: "events"}}
			objects[i].HTTP = types.ObjectHTTPDef{}
		}
	}
	for _, object := range append(objects, work, worker, audit, actorRole) {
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
