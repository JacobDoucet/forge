package model_template_go

import (
	"bytes"
	"context"
	"go/build"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/types"
	"gopkg.in/yaml.v3"
)

func TestGeneratedPostgresSchemaBootstrap(t *testing.T) {
	const pkgRoot = "example.com/forge-bootstrap-fixture/generated/"
	registry := bootstrapRegistry(t, pkgRoot)
	files, err := Gen(GenParams{Registry: registry, PkgRoot: pkgRoot, OutDir: "generated/", postgresTestSupport: true})
	if err != nil {
		t.Fatal(err)
	}
	const schemaPath = "generated/persistence/postgres_schema/schema.go"
	const valuePath = "generated/persistence/postgres_value/value.go"
	const recordPath = "generated/internal/postgres_record/"
	const tracePath = "generated/internal/postgres_trace/trace.go"
	const auditPath = "generated/internal/postgres_trace/audit.go"
	const arrayPath = "generated/internal/postgres_array/array.go"
	const mapPath = "generated/internal/postgres_json_map/map.go"
	const documentPath = "generated/internal/postgres_document/document.go"
	const embeddedPath = "generated/internal/postgres_embedded/"
	const predicatePath = "generated/internal/postgres_predicate/compile.go"
	const patchPath = "generated/internal/postgres_patch/patch.go"
	const bindingPath = "generated/internal/postgres_binding/binding.go"
	generated := make(map[string][]byte)
	var modelFound bool
	for _, file := range files {
		if file.Path == "generated/api/postgres.go" {
			t.Fatal("generated a PostgreSQL root client for an unsupported collection shape")
		}
		if file.Path == "generated/create_record_api/legacy_lookup.go" {
			for _, method := range []string{"SelectByByPartialLabel", "SelectByByMissingLookupCode", "SelectByByFixedLookupCode"} {
				if bytes.Contains(file.Data, []byte("func (client *postgresMutationClient) "+method+"(")) {
					t.Errorf("generated unsupported PostgreSQL lookup %s", method)
				}
			}
		}
		if bytes.Contains(file.Data, []byte("go.mongodb.org/")) {
			t.Errorf("unexpected MongoDB dependency in %s", file.Path)
		}
		if strings.HasPrefix(file.Path, "generated/internal/postgres_patch/") ||
			strings.HasPrefix(file.Path, "generated/internal/postgres_auth/") || strings.HasPrefix(file.Path, "generated/internal/postgres_read/") || strings.HasPrefix(file.Path, "generated/internal/postgres_reference/") || strings.HasPrefix(file.Path, "generated/internal/postgres_delete/") || file.Path == predicatePath || file.Path == schemaPath || file.Path == valuePath || file.Path == tracePath || file.Path == auditPath || file.Path == arrayPath || file.Path == mapPath || file.Path == documentPath || file.Path == bindingPath ||
			strings.HasPrefix(file.Path, "generated/mutation/core/") || file.Path == "generated/mutation/typed.go" || file.Path == "generated/mutation/scalar_patch.go" ||
			strings.HasPrefix(file.Path, "generated/mutation/fields/create_record/") ||
			strings.HasPrefix(file.Path, "generated/mutation/fields/scoped_patch/") || strings.HasPrefix(file.Path, "generated/scoped_patch/") || strings.HasPrefix(file.Path, recordPath) || strings.HasPrefix(file.Path, embeddedPath) ||
			strings.HasPrefix(file.Path, "generated/enum_") || strings.HasPrefix(file.Path, "generated/actor_trace/") ||
			strings.HasPrefix(file.Path, "generated/actor_role/") || strings.HasPrefix(file.Path, "generated/permissions/") ||
			strings.HasPrefix(file.Path, "generated/coded_error/") || strings.HasPrefix(file.Path, "generated/event_subject/") ||
			strings.HasPrefix(file.Path, "generated/create_record/") || strings.HasPrefix(file.Path, "generated/create_record_api/") ||
			strings.HasPrefix(file.Path, "generated/nested_record/") || strings.HasPrefix(file.Path, "generated/nested_record_api/") ||
			strings.HasPrefix(file.Path, "generated/nested_unique_record/") || strings.HasPrefix(file.Path, "generated/nested_unique_record_api/") ||
			strings.HasPrefix(file.Path, "generated/nested_unique_detail/") ||
			strings.HasPrefix(file.Path, "generated/nested_collection_record/") || file.Path == "generated/nested_collection_record_api/postgres_search_filter.go" ||
			strings.HasPrefix(file.Path, "generated/collection_members/") || strings.HasPrefix(file.Path, "generated/collection_branch/") ||
			strings.HasPrefix(file.Path, "generated/collection_search_record/") || strings.HasPrefix(file.Path, "generated/collection_search_record_api/") ||
			strings.HasPrefix(file.Path, "generated/collection_search_detail/") ||
			strings.HasPrefix(file.Path, "generated/array_record/") || strings.HasPrefix(file.Path, "generated/array_record_api/") ||
			strings.HasPrefix(file.Path, "generated/scoped_array_record/") || strings.HasPrefix(file.Path, "generated/scoped_array_record_api/") ||
			strings.HasPrefix(file.Path, "generated/scoped_map_record/") || strings.HasPrefix(file.Path, "generated/scoped_map_record_api/") ||
			strings.HasPrefix(file.Path, "generated/mixed_collection_record/") || strings.HasPrefix(file.Path, "generated/mixed_collection_record_api/") ||
			strings.HasPrefix(file.Path, "generated/combined_read_record/") || strings.HasPrefix(file.Path, "generated/combined_read_record_api/") ||
			strings.HasPrefix(file.Path, "generated/document_map_record/") || strings.HasPrefix(file.Path, "generated/document_map_record_api/") ||
			strings.HasPrefix(file.Path, "generated/nested_list_read_record/") || strings.HasPrefix(file.Path, "generated/nested_list_read_record_api/") ||
			strings.HasPrefix(file.Path, "generated/nested_map_read_record/") || strings.HasPrefix(file.Path, "generated/nested_map_read_record_api/") ||
			strings.HasPrefix(file.Path, "generated/list_collection_read_record/") || strings.HasPrefix(file.Path, "generated/list_collection_read_record_api/") ||
			strings.HasPrefix(file.Path, "generated/map_collection_read_record/") || strings.HasPrefix(file.Path, "generated/map_collection_read_record_api/") ||
			strings.HasPrefix(file.Path, "generated/document_search_record/") || strings.HasPrefix(file.Path, "generated/document_search_record_api/") ||
			strings.HasPrefix(file.Path, "generated/document_list_search_record/") || strings.HasPrefix(file.Path, "generated/document_list_search_record_api/") ||
			strings.HasPrefix(file.Path, "generated/document_list_create_record/") || strings.HasPrefix(file.Path, "generated/document_list_create_record_api/") ||
			strings.HasPrefix(file.Path, "generated/event/") || strings.HasPrefix(file.Path, "generated/event_api/") ||
			strings.HasPrefix(file.Path, "generated/map_record/") || strings.HasPrefix(file.Path, "generated/map_record_api/") ||
			strings.HasPrefix(file.Path, "generated/envelope/") || strings.HasPrefix(file.Path, "generated/document/") ||
			strings.HasPrefix(file.Path, "generated/document_link/") || strings.HasPrefix(file.Path, "generated/empty_details/") ||
			strings.HasPrefix(file.Path, "generated/document_group/") || file.Path == "generated/document_group_api/postgres_search_filter.go" ||
			strings.HasPrefix(file.Path, "generated/nested_settings/") || strings.HasPrefix(file.Path, "generated/unreferenced_leaf/") {
			generated[file.Path] = file.Data
		}
		if file.Path != schemaPath && file.Path != arrayPath && file.Path != bindingPath && bytes.Contains(file.Data, []byte("github.com/jackc/pgx/")) {
			t.Errorf("unexpected pgx dependency in %s", file.Path)
		}
		if file.Path == "generated/restricted_document_list_create_record_api/legacy_update.go" {
			t.Errorf("unexpected document-list Update for a protected descendant in %s", file.Path)
		}
		if file.Path == "generated/array_record_api/legacy_lookup.go" ||
			file.Path == "generated/map_record_api/legacy_lookup.go" || file.Path == "generated/map_record_api/legacy_update.go" ||
			file.Path == "generated/mixed_collection_record_api/legacy_update.go" ||
			file.Path == "generated/document_map_record_api/legacy_update.go" ||
			file.Path == "generated/document_search_record_api/legacy_lookup.go" || file.Path == "generated/document_search_record_api/legacy_update.go" ||
			file.Path == "generated/nested_record_api/legacy_lookup.go" || file.Path == "generated/nested_record_api/legacy_update.go" ||
			file.Path == "generated/collection_search_record_api/legacy_lookup.go" || file.Path == "generated/collection_search_record_api/legacy_update.go" ||
			file.Path == "generated/document_list_search_record_api/legacy_lookup.go" || file.Path == "generated/document_list_search_record_api/legacy_update.go" {
			t.Errorf("unexpected scalar ID or update path for non-scalar model in %s", file.Path)
		}
		if strings.HasSuffix(file.Path, "/postgres_create.go") &&
			(strings.HasPrefix(file.Path, "generated/map_record_api/") ||
				strings.HasPrefix(file.Path, "generated/mixed_collection_record_api/") ||
				strings.HasPrefix(file.Path, "generated/document_search_record_api/") ||
				strings.HasPrefix(file.Path, "generated/restricted_document_list_create_record_api/")) {
			t.Errorf("unexpected PostgreSQL Create for unsupported collection shape in %s", file.Path)
		}
		if strings.HasPrefix(file.Path, "generated/document_group_api/") &&
			bytes.Contains(file.Data, []byte("func (client *postgresMutationClient) SelectById(")) {
			t.Errorf("unexpected ID lookup for unsupported collection shape in %s", file.Path)
		}
		if (strings.HasPrefix(file.Path, "generated/junction_owner_api/") || strings.HasPrefix(file.Path, "generated/document_group_api/") ||
			strings.HasPrefix(file.Path, "generated/nested_collection_record_api/")) && bytes.Contains(file.Data, []byte("func (client *postgresMutationClient) Search(")) {
			t.Errorf("unexpected Search client for unsupported shape in %s", file.Path)
		}
		modelFound = modelFound || file.Path == "generated/postgres_schema/model.go"
	}
	if len(generated[schemaPath]) == 0 || len(generated[valuePath]) == 0 {
		t.Fatal("Go generator did not emit PostgreSQL bootstrap and value codecs")
	}
	if len(generated[tracePath]) == 0 || len(generated[auditPath]) == 0 {
		t.Fatal("Go generator did not emit the PostgreSQL actor trace codec and audit column bindings")
	}
	if len(generated[arrayPath]) == 0 {
		t.Fatal("Go generator did not emit the PostgreSQL array codec")
	}
	if len(generated["generated/array_record_api/legacy_update.go"]) == 0 ||
		len(generated["generated/scoped_array_record_api/legacy_update.go"]) == 0 {
		t.Fatal("Go generator did not emit authorized legacy Update for native-array models")
	}
	if len(generated["generated/scoped_map_record_api/legacy_update.go"]) == 0 {
		t.Fatal("Go generator did not emit authorized legacy Update for plain scalar maps")
	}
	if len(generated[mapPath]) == 0 {
		t.Fatal("Go generator did not emit the PostgreSQL JSONB map codec")
	}
	if len(generated[documentPath]) == 0 || len(generated[embeddedPath+"document/scalar.go"]) == 0 {
		t.Fatal("Go generator did not emit the scalar embedded PostgreSQL document codec")
	}
	if len(generated[patchPath]) == 0 {
		t.Fatal("Go generator did not emit the partial update executor")
	}
	if len(generated[predicatePath]) == 0 {
		t.Fatal("Go generator did not emit the PostgreSQL predicate compiler")
	}
	if len(generated[bindingPath]) == 0 {
		t.Fatal("Go generator did not emit the PostgreSQL store binding package")
	}
	if len(generated["generated/create_record_api/postgres_create.go"]) == 0 {
		t.Fatal("Go generator did not emit the authorized scalar create backend")
	}
	if len(generated["generated/array_record_api/postgres_create.go"]) == 0 ||
		len(generated["generated/array_record_api/batch_create.go"]) == 0 ||
		len(generated["generated/scoped_array_record_api/postgres_create.go"]) == 0 {
		t.Fatal("Go generator did not emit authorized single and batch Create for native-array models")
	}
	if len(generated["generated/scoped_map_record_api/postgres_create.go"]) == 0 ||
		len(generated["generated/scoped_map_record_api/batch_create.go"]) == 0 {
		t.Fatal("Go generator did not emit authorized single and batch Create for plain scalar maps")
	}
	for _, pkg := range []string{"document_list_create_record_api", "event_api"} {
		if len(generated["generated/"+pkg+"/postgres_create.go"]) == 0 || len(generated["generated/"+pkg+"/batch_create.go"]) == 0 {
			t.Fatalf("missing checked PostgreSQL document-list Create for %s", pkg)
		}
	}
	if len(generated["generated/document_list_create_record_api/legacy_update.go"]) == 0 ||
		len(generated["generated/event_api/legacy_update.go"]) == 0 {
		t.Fatal("missing checked PostgreSQL document-list Update or Event Update")
	}
	for _, model := range []string{"actor_trace", "nested_settings", "unreferenced_leaf"} {
		if len(generated[embeddedPath+model+"/scalar.go"]) != 0 {
			t.Errorf("unexpected scalar embedded document codec for %s", model)
		}
	}
	for _, model := range []string{"array_record", "document_group", "event", "map_record", "nested_collection_record", "nested_record", "note"} {
		if len(generated[recordPath+model+"/scalar.go"]) == 0 {
			t.Errorf("missing PostgreSQL scalar record for %s", model)
		}
	}
	if !modelFound {
		t.Fatal("logical PostgresSchema model was not emitted separately from bootstrap")
	}

	for _, path := range []string{"reference_task-delegateId_lookup.go", "reference_attempt-taskKey_lookup.go"} {
		if len(generated["generated/internal/postgres_reference/"+path]) == 0 {
			t.Errorf("missing same-store to-one plan %s", path)
		}
	}
	for name := range generated {
		if strings.HasPrefix(name, "generated/internal/postgres_reference/junction_owner-") {
			t.Errorf("emitted a to-one read for a junction field: %s", name)
		}
	}

	mixedRead := generated["generated/mixed_collection_record_api/legacy_search.go"]
	for _, method := range []string{"Search", "SelectById"} {
		if !bytes.Contains(mixedRead, []byte("func (client *postgresMutationClient) "+method+"(")) {
			t.Errorf("mixed scalar collections did not generate %s", method)
		}
	}

	for _, model := range []string{"document_search_record", "collection_search_record", "document_list_search_record", "combined_read_record", "nested_list_read_record", "nested_map_read_record", "list_collection_read_record", "map_collection_read_record"} {
		documentRead := generated["generated/"+model+"_api/legacy_search.go"]
		if !bytes.Contains(documentRead, []byte("func (client *postgresMutationClient) SelectById(")) {
			t.Errorf("missing PostgreSQL ID lookup for %s", model)
		}
	}

	t.Run("PostgreSQL", func(t *testing.T) {
		if os.Getenv("FORGE_TEST_SCHEMA_POSTGRES_PORT") == "" {
			t.Skip("run task test:postgres with the disposable database")
		}
		dir := t.TempDir()
		fixture := filepath.Join("..", "..", "example", "testdata", "postgres_schema")
		for _, name := range []string{"go.mod", "go.sum"} {
			data, err := os.ReadFile(filepath.Join(fixture, name))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		for _, name := range []string{"bootstrap_test.go", "value_test.go", "record_test.go", "trace_test.go", "array_test.go", "map_test.go", "embedded_test.go", "document_group_test.go", "nested_test.go", "nested_search_test.go", "nested_collection_test.go", "binding_test.go", "audit_test.go", "insert_test.go", "batch_insert_test.go", "predicate_test.go", "scalar_patch_test.go", "authorized_patch_test.go", "scoped_delete_test.go", "reference_read_test.go"} {
			data, err := os.ReadFile(filepath.Join(fixture, name))
			if err != nil {
				t.Fatal(err)
			}
			generated["generated/"+name] = data
		}
		for _, name := range []string{"authorized_create_test.go", "typed_patch_client_test.go", "scalar_read_test.go", "delete_client_test.go", "lookup_client_test.go", "unique_lookup_client_test.go", "update_client_test.go", "batch_create_client_test.go", "verified_create_test.go", "search_filter_test.go", "search_page_test.go", "search_client_test.go"} {
			data, err := os.ReadFile(filepath.Join(fixture, name))
			if err != nil {
				t.Fatal(err)
			}
			generated["generated/create_record_api/"+name] = data
		}
		for path, name := range map[string]string{
			"generated/nested_collection_record_api/nested_list_empty_test.go":              "nested_list_empty_test.go",
			"generated/nested_collection_record_api/nested_map_presence_test.go":            "nested_map_presence_test.go",
			"generated/nested_record_api/nested_search_client_test.go":                      "nested_search_client_test.go",
			"generated/nested_record_api/nested_where_test.go":                              "nested_where_test.go",
			"generated/nested_unique_record_api/nested_unique_lookup_test.go":               "nested_unique_lookup_test.go",
			"generated/internal/postgres_read/document_map_expression_test.go":              "document_map_expression_test.go",
			"generated/internal/postgres_read/document_list_expression_test.go":             "document_list_expression_test.go",
			"generated/document_list_search_record_api/document_list_search_client_test.go": "document_list_search_client_test.go",
			"generated/document_list_create_record_api/document_list_create_test.go":        "document_list_create_test.go",
			"generated/document_list_create_record_api/document_list_update_test.go":        "document_list_update_test.go",
			"generated/document_group_api/document_list_where_test.go":                      "document_list_where_test.go",
			"generated/collection_search_record_api/embedded_collection_search_test.go":     "embedded_collection_search_test.go",
			"generated/document_search_record_api/document_search_client_test.go":           "document_search_client_test.go",
			"generated/map_record_api/map_search_client_test.go":                            "map_search_client_test.go",
			"generated/array_record_api/array_where_test.go":                                "array_where_test.go",
			"generated/array_record_api/array_update_test.go":                               "array_update_test.go",
			"generated/array_record_api/array_create_test.go":                               "array_create_test.go",
			"generated/scoped_array_record_api/array_lookup_test.go":                        "array_lookup_test.go",
			"generated/scoped_map_record_api/map_lookup_test.go":                            "map_lookup_test.go",
			"generated/scoped_map_record_api/map_update_test.go":                            "map_update_test.go",
			"generated/scoped_map_record_api/map_create_test.go":                            "map_create_test.go",
			"generated/mixed_collection_record_api/mixed_collection_lookup_test.go":         "mixed_collection_lookup_test.go",
			"generated/combined_read_record_api/combined_lookup_test.go":                    "combined_lookup_test.go",
			"generated/document_map_record_api/document_map_client_test.go":                 "document_map_client_test.go",
			"generated/nested_list_read_record_api/nested_list_read_test.go":                "nested_list_read_test.go",
			"generated/nested_map_read_record_api/nested_map_read_test.go":                  "nested_map_read_test.go",
			"generated/list_collection_read_record_api/list_collection_read_test.go":        "list_collection_read_test.go",
			"generated/map_collection_read_record_api/map_collection_read_test.go":          "map_collection_read_test.go",
			"generated/internal/postgres_search_fixture/fixture.go":                         "postgres_search_fixture.go",
		} {
			data, err := os.ReadFile(filepath.Join(fixture, name))
			if err != nil {
				t.Fatal(err)
			}
			generated[path] = data
		}
		for path, data := range generated {
			out := filepath.Join(dir, filepath.FromSlash(path))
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
			t.Fatalf("generated PostgreSQL schema bootstrap failed: %v\n%s", err, output)
		}
	})
}

func TestPostgresReferenceLookupFiles(t *testing.T) {
	const pkgRoot = "example.com/references/"
	registry := types.NewRegistryWithStores(pkgRoot, "", map[string]types.StoreEngine{"work": types.StorePostgres})
	for _, object := range []types.Object{
		{Name: "ActorTrace"},
		{Name: "Task", Collection: []types.Collection{{Name: "tasks", Type: "postgres", Store: "work"}},
			Fields: []types.Field{
				{Name: "groupOwnerId", Type: "Ref<TaskGroup>"},
				{Name: "integrationTest", Type: "Ref<Task>"},
				{Name: "agentWindows", Type: "Ref<Task>"},
			}},
		{Name: "TaskGroup", Collection: []types.Collection{{Name: "groups", Type: "postgres", Store: "work"}},
			Fields: []types.Field{{Name: "ownerId", Type: "Ref<Task>"}}},
	} {
		if err := registry.RegisterObject(object); err != nil {
			t.Fatal(err)
		}
	}
	files, err := renderPostgresRecords(GenParams{Registry: registry, PkgRoot: pkgRoot})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, file := range files {
		if strings.HasPrefix(file.Path, "internal/postgres_reference/") {
			if err := os.WriteFile(filepath.Join(dir, filepath.Base(file.Path)), file.Data, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Check the ordinary build, where Go excludes test files and other platforms.
	ctx := build.Default
	ctx.GOOS = "linux"
	pkg, err := ctx.ImportDir(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkg.GoFiles) != 4 {
		t.Fatalf("expected four distinct lookup files in a regular build, got %v (tests %v, ignored %v)", pkg.GoFiles, pkg.TestGoFiles, pkg.IgnoredGoFiles)
	}
}

func TestPostgresMapCodecEmittedForEmbeddedUse(t *testing.T) {
	const pkgRoot = "example.com/nested-only/"
	for _, tc := range []struct {
		name, mapType, decoder string
		normalize              bool
	}{
		{"text map", "KeyVal<string>", "ScalarDecoder[string](postgres_value.Text)", true},
		{"integer map", "KeyVal<int64>", "ScalarDecoder[int64](nil)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := types.NewRegistryWithStores(pkgRoot, "", map[string]types.StoreEngine{"work": types.StorePostgres})
			for _, object := range []types.Object{
				{Name: "ActorTrace"},
				{Name: "Settings", Fields: []types.Field{{Name: "labels", Type: tc.mapType}, {Name: "enabled", Type: "bool"}}},
				{
					Name:       "Preferences",
					Fields:     []types.Field{{Name: "settings", Type: "Settings"}},
					Collection: []types.Collection{{Name: "preferences", Type: "postgres", Store: "work"}},
				},
			} {
				if err := registry.RegisterObject(object); err != nil {
					t.Fatal(err)
				}
			}
			files, err := renderPostgresRecords(GenParams{Registry: registry, PkgRoot: pkgRoot})
			if err != nil {
				t.Fatal(err)
			}
			var mapCodec bool
			var read []byte
			for _, file := range files {
				mapCodec = mapCodec || file.Path == "internal/postgres_json_map/map.go"
				if file.Path == "internal/postgres_record/preferences/read.go" {
					read = file.Data
				}
			}
			if !mapCodec {
				t.Fatal("omitted the JSONB map codec required by an embedded map")
			}
			if !bytes.Contains(read, []byte("mutation.EncodeScalar[bool]")) {
				t.Fatal("boolean-only embedded search emitted incorrect operand code")
			}
			if bytes.Contains(read, []byte("persistence/postgres_value")) != tc.normalize ||
				!bytes.Contains(read, []byte("postgres_json_map.DecodeValues[")) ||
				!bytes.Contains(read, []byte(tc.decoder)) {
				t.Fatalf("map projection emitted incorrect decoder or value imports for %s", tc.mapType)
			}
		})
	}
}

func TestDocumentCollectionProjectionAccessRules(t *testing.T) {
	registry := types.NewRegistryWithStores("example.com/list-projection/", "", nil)
	permissions := func(role string) types.ObjectPermissions {
		return types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: role}}}
	}
	element := types.Object{
		Name:        "ListElement",
		Permissions: permissions("ElementReader"),
		Abac:        []types.AbacImpl{{Name: "TenantId", Field: "tenant"}},
		Fields: []types.Field{
			{Name: "count", Type: "int64", Permissions: permissions("CountReader")},
			{Name: "values", Type: "KeyVal<int64>"},
			{Name: "tenant", Type: "string"},
			{Name: "sub", Type: "NestedElement", Permissions: permissions("ParentFieldReader")},
		},
	}
	for _, object := range []types.Object{element, {
		Name:        "NestedElement",
		Permissions: permissions("ParentObjectReader"),
		Abac:        []types.AbacImpl{{Name: "TenantId", Field: "tenant"}},
		Fields: []types.Field{
			{Name: "ranked", Type: "int64", Permissions: permissions("RankReader")},
			{Name: "tenant", Type: "string"},
		},
	}} {
		if err := registry.RegisterObject(object); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, collection string
		list, keyval     bool
	}{
		{"list", "List<ListElement>", true, false},
		{"map", "KeyVal<ListElement>", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			field := types.Field{Name: "items", Type: tc.collection, Permissions: permissions("CollectionReader")}
			got := documentCollectionProjectionFields(field, []postgresSearchDocumentField{
				{Name: "items.count", Path: []string{"count"}, StorageType: "int64"},
				{Name: "items.values", Path: []string{"values"}, StorageType: "int64", JSONMap: true},
				{Name: "items.sub.ranked", Path: []string{"sub", "ranked"}, StorageType: "int64", Type: "pg_catalog.int8"},
			}, registry)
			if len(got) != 3 || got[0].ListElements != tc.list || got[0].MapElements != tc.keyval ||
				!got[0].ProjectionOnly ||
				mutationGroupLiteral(got[0].Read) != `[][]string{{"CollectionReader",},{"ElementReader",},{},{"CountReader",},}` {
				t.Fatalf("projected collection member lost its read requirements: %+v", got)
			}
			if !got[1].JSONMap || got[1].ListElements != tc.list || got[1].MapElements != tc.keyval ||
				!got[1].ProjectionOnly || got[1].ListScalarMember {
				t.Fatalf("element map lost its projected type or gained predicate support: %+v", got[1])
			}
			nested := got[len(got)-1]
			if nested.ListScalarMember || nested.ListElements != tc.list || nested.MapElements != tc.keyval || !nested.ProjectionOnly ||
				mutationGroupLiteral(nested.Read) != `[][]string{{"CollectionReader",},{"ElementReader",},{},{"ParentFieldReader",},{"ParentObjectReader",},{},{"RankReader",},}` {
				t.Fatalf("nested member lost its ancestor grants or gained predicate support: %+v", nested)
			}
		})
	}
}

func TestPostgresProjectableDocumentMapWithoutOtherDocuments(t *testing.T) {
	const pkgRoot = "example.com/document-map-only/"
	registry := types.NewRegistryWithStores(pkgRoot, "", map[string]types.StoreEngine{"work": types.StorePostgres})
	for _, object := range []types.Object{
		{Name: "ActorTrace"},
		{Name: "Item", Fields: []types.Field{{Name: "count", Type: "int64"}}},
		{
			Name:       "Catalog",
			Fields:     []types.Field{{Name: "entries", Type: "KeyVal<Item>"}},
			Collection: []types.Collection{{Name: "catalogs", Type: "postgres", Store: "work"}},
		},
	} {
		if err := registry.RegisterObject(object); err != nil {
			t.Fatal(err)
		}
	}
	files, err := renderPostgresRecords(GenParams{Registry: registry, PkgRoot: pkgRoot})
	if err != nil {
		t.Fatal(err)
	}
	var read, client []byte
	for _, file := range files {
		switch file.Path {
		case "internal/postgres_record/catalog/read.go":
			read = file.Data
		case "catalog_api/legacy_search.go":
			client = file.Data
		case "catalog_api/legacy_lookup.go":
			t.Fatalf("document map enabled scalar lookup via %s", file.Path)
		}
	}
	for _, method := range []string{"Search", "SelectById"} {
		if !bytes.Contains(client, []byte("func (client *postgresMutationClient) "+method+"(")) {
			t.Errorf("document-map-only model did not generate %s", method)
		}
	}
	if !bytes.Contains(read, []byte(`"entries.count"`)) || !bytes.Contains(read, []byte("MapElements: true")) {
		t.Fatal("document-map-only model lacks an authorized member projection")
	}
}

func bootstrapRegistry(t *testing.T, pkgRoot string) types.Registry {
	t.Helper()
	topology := types.PersistenceTopology{
		Stores:     map[string]types.StoreEngine{"work": types.StorePostgres, "audit": types.StorePostgres},
		EventStore: "audit",
	}
	note := types.Object{
		Name: "Note",
		Fields: []types.Field{
			{Name: "label", Type: "string", Required: true},
			{Name: "details", Type: "string"},
			{Name: "observedAt", Type: "timestamp"},
			{Name: "enabled", Type: "bool"},
			{Name: "counter", Type: "int"},
			{Name: "rank", Type: "int32"},
			{Name: "state", Type: "State"},
			{Name: "tags", Type: "List<string>"},
			{Name: "profile", Type: "Document"},
			{Name: "settings", Type: "NestedSettings"},
		},
		Collection: []types.Collection{{Name: "notes", Store: "work"}},
		Indexes:    []types.Index{{Name: "by_label", Unique: true, Fields: []types.IndexField{{Name: "label"}}}},
	}
	document := types.Object{Name: "Document", Fields: []types.Field{
		{Name: "count", Type: "int64", Required: true},
		{Name: "signedRank", Type: "int32"},
		{Name: "privateCount", Type: "int64", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		{Name: "size", Type: "int"},
		{Name: "active", Type: "bool"},
		{Name: "privateActive", Type: "bool", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		{Name: "emptyText", Type: "string"},
		{Name: "nullableText", Type: "string"},
		{Name: "privateText", Type: "string", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		{Name: "omittedText", Type: "string"},
		{Name: "observedAt", Type: "timestamp"},
		{Name: "privateObservedAt", Type: "timestamp", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		{Name: "state", Type: "State"},
		{Name: "privateState", Type: "State", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
	}}
	unreferencedLeaf := types.Object{Name: "UnreferencedLeaf", Fields: []types.Field{{Name: "note", Type: "string"}}}
	settings := types.Object{Name: "NestedSettings", Fields: []types.Field{
		{Name: "child", Type: "UnreferencedLeaf"},
		{Name: "labels", Type: "List<string>"},
		{Name: "traceCopy", Type: "ActorTrace"},
	}}
	emptyDetails := types.Object{Name: "EmptyDetails", Fields: []types.Field{{Name: "summary", Type: "string"}}}
	documentLink := types.Object{Name: "DocumentLink", Fields: []types.Field{{Name: "document", Type: "Document", Required: true}}}
	envelope := types.Object{Name: "Envelope", Fields: []types.Field{
		{Name: "summary", Type: "string"},
		{Name: "accepted", Type: "bool"},
		{Name: "version", Type: "int64"},
		{Name: "size", Type: "int"},
		{Name: "reviewedAt", Type: "timestamp"},
		{Name: "reviewState", Type: "State"},
		{Name: "privateRank", Type: "int32", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		{Name: "privateLabel", Type: "string", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		{Name: "attached", Type: "DocumentLink"},
		{Name: "empty", Type: "EmptyDetails", Required: true},
		{Name: "explicitNull", Type: "Document"},
		{Name: "omitted", Type: "Document", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
	}}
	nested := types.Object{
		Name:       "NestedRecord",
		Fields:     []types.Field{{Name: "body", Type: "Envelope"}, {Name: "details", Type: "EmptyDetails"}},
		Collection: []types.Collection{{Name: "nested_records", Store: "work"}},
	}
	collectionBranch := types.Object{Name: "CollectionBranch", Fields: []types.Field{
		{Name: "counts", Type: "KeyVal<int>"},
		{Name: "labels", Type: "List<string>"},
		{Name: "numbers", Type: "List<int>"},
		{Name: "values", Type: "KeyVal<string>"},
	}}
	collectionSearchDetail := types.Object{Name: "CollectionSearchDetail", Fields: []types.Field{
		{Name: "content", Type: "CollectionBranch"},
		{Name: "privateValues", Type: "KeyVal<string>", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
	}}
	collectionSearchRecord := types.Object{
		Name:       "CollectionSearchRecord",
		Fields:     []types.Field{{Name: "label", Type: "string"}, {Name: "detail", Type: "CollectionSearchDetail"}},
		Collection: []types.Collection{{Name: "collection_search_records", Store: "work"}},
	}
	collections := types.Object{Name: "CollectionMembers", Fields: []types.Field{
		{Name: "deep", Type: "CollectionBranch"},
		{Name: "privateBranch", Type: "CollectionBranch", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		{Name: "documents", Type: "KeyVal<Document>"},
		{Name: "flags", Type: "List<bool>"},
		{Name: "labels", Type: "List<string>"},
		{Name: "numbers", Type: "KeyVal<int64>"},
		{Name: "observedAt", Type: "List<timestamp>"},
		{Name: "privateTimes", Type: "List<timestamp>", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		{Name: "profiles", Type: "List<Document>"},
		{Name: "ranks", Type: "List<int32>"},
		{Name: "secretValues", Type: "KeyVal<string>", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		{Name: "sizes", Type: "List<int64>"},
		{Name: "states", Type: "List<State>", Required: true},
		{Name: "privateStates", Type: "List<State>", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
	}}
	nestedCollections := types.Object{
		Name:        "NestedCollectionRecord",
		Fields:      []types.Field{{Name: "body", Type: "CollectionMembers"}},
		Collection:  []types.Collection{{Name: "nested_collection_records", Store: "work"}},
		Permissions: types.ObjectPermissions{Write: []types.ObjectPermissionsDef{{Rbac: "User"}}},
	}
	junctionOwner := types.Object{
		Name:       "JunctionOwner",
		Fields:     []types.Field{{Name: "profiles", Type: "List<Ref<NestedCollectionRecord>>"}},
		Collection: []types.Collection{{Name: "junction_owners", Store: "work"}},
	}
	var partialLookupIndexes []types.Index
	if err := yaml.Unmarshal([]byte(`
- name: by_partial_label
  unique: true
  fields:
    - name: label
  where:
    - field: privateKey
      op: present
- name: by_present_lookup_code
  unique: true
  fields:
    - name: lookupCode
    - name: counter32
  where:
    - field: lookupCode
      op: present
    - field: counter32
      op: present
- name: by_missing_lookup_code
  unique: true
  fields:
    - name: lookupCode
  where:
    - field: lookupCode
      op: missing
- name: by_fixed_lookup_code
  unique: true
  fields:
    - name: lookupCode
  where:
    - field: lookupCode
      op: eq
      value: fixed
`), &partialLookupIndexes); err != nil {
		t.Fatal(err)
	}
	createRecord := types.Object{
		Name: "CreateRecord",
		Fields: []types.Field{
			{Name: "counter32", Type: "int32"},
			{Name: "counter64", Type: "int64"},
			{Name: "enabled", Type: "bool"},
			{Name: "state", Type: "State"},
			{Name: "label", Type: "string", Required: true},
			{Name: "tenantId", Type: "string", Required: true},
			{Name: "occurredAt", Type: "timestamp"},
			{Name: "guarded", Type: "string", Permissions: types.ObjectPermissions{Write: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
			{Name: "writeOnly", Type: "string", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
			{Name: "privateKey", Type: "string", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
			{Name: "lookupCode", Type: "string"},
		},
		Abac:       []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
		Collection: []types.Collection{{Name: "create_records", Store: "work"}},
		Indexes: []types.Index{
			{Name: "by_label", Unique: true, Fields: []types.IndexField{{Name: "label"}}},
			{Name: "by_counters", Unique: true, Fields: []types.IndexField{{Name: "counter32"}, {Name: "counter64"}}},
			{Name: "by_label_and_private_key", Unique: true, Fields: []types.IndexField{{Name: "label"}, {Name: "privateKey"}}},
			{Name: "by_private_key", Unique: true, Fields: []types.IndexField{{Name: "privateKey"}}},
			{Name: "by_counter32", Fields: []types.IndexField{{Name: "counter32"}}},
			{Name: "by_guarded", Fields: []types.IndexField{{Name: "guarded"}}},
			{Name: "by_write_only", Fields: []types.IndexField{{Name: "writeOnly"}}},
		},
		Permissions: types.ObjectPermissions{
			Read:  []types.ObjectPermissionsDef{{Rbac: "TenantUser", Abac: []string{"TenantId"}}},
			Write: []types.ObjectPermissionsDef{{Rbac: "TenantUser", Abac: []string{"TenantId"}}, {Rbac: "CreateOnly", Abac: []string{"TenantId"}}},
		},
	}
	createRecord.Indexes = append(createRecord.Indexes, partialLookupIndexes...)
	scopedPatch := types.Object{
		Name: "ScopedPatch",
		Fields: []types.Field{
			{Name: "tenantId", Type: "string", Required: true},
			{Name: "regionId", Type: "string", Required: true, Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
			{Name: "value", Type: "int32"},
		},
		Abac: []types.AbacImpl{
			{Name: "TenantId", Field: "tenantId"},
			{Name: "RegionId", Field: "regionId"},
		},
		Collection: []types.Collection{{Name: "scoped_patches", Store: "work"}},
		Permissions: types.ObjectPermissions{
			Read: []types.ObjectPermissionsDef{
				{Rbac: "RegionReader", Abac: []string{"RegionId"}},
				{Rbac: "ScopedReader", Abac: []string{"TenantId", "RegionId"}},
			},
			Write: []types.ObjectPermissionsDef{{Rbac: "ScopedWriter", Abac: []string{"TenantId", "RegionId"}}},
		},
	}
	worker := types.Object{
		Name:       "worker",
		Fields:     []types.Field{{Name: "identity", Type: "string", Required: true}},
		Actor:      types.Actor{Id: "id", Username: "{identity}"},
		Collection: []types.Collection{{Name: "workers", Store: "work"}},
	}
	arrayRecord := types.Object{
		Name: "ArrayRecord",
		Fields: []types.Field{
			{Name: "bits", Type: "List<bool>", Required: true},
			{Name: "counters", Type: "List<int64>"},
			{Name: "sizes", Type: "List<int>"},
			{Name: "ranks", Type: "List<int32>", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
			{Name: "texts", Type: "List<string>"},
		},
		Collection:  []types.Collection{{Name: "array_records", Store: "work"}},
		Permissions: types.ObjectPermissions{Write: []types.ObjectPermissionsDef{{Rbac: "User"}}},
	}
	scopedArray := types.Object{
		Name: "ScopedArrayRecord",
		Fields: []types.Field{
			{Name: "tenantId", Type: "string", Required: true},
			{Name: "texts", Type: "List<string>"},
			{Name: "ranks", Type: "List<int32>", Permissions: types.ObjectPermissions{
				Read:  []types.ObjectPermissionsDef{{Rbac: "Super"}},
				Write: []types.ObjectPermissionsDef{{Rbac: "Super"}},
			}},
		},
		Collection: []types.Collection{{Name: "scoped_array_records", Store: "work"}},
		Abac:       []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
		Permissions: types.ObjectPermissions{
			Read:  []types.ObjectPermissionsDef{{Rbac: "TenantUser", Abac: []string{"TenantId"}}},
			Write: []types.ObjectPermissionsDef{{Rbac: "TenantUser", Abac: []string{"TenantId"}}},
		},
	}
	scopedMap := types.Object{
		Name: "ScopedMapRecord",
		Fields: []types.Field{
			{Name: "tenantId", Type: "string", Required: true},
			{Name: "flags", Type: "KeyVal<bool>", Required: true},
			{Name: "large", Type: "KeyVal<int64>"},
			{Name: "ranks", Type: "KeyVal<int32>", Permissions: types.ObjectPermissions{
				Read:  []types.ObjectPermissionsDef{{Rbac: "Super"}},
				Write: []types.ObjectPermissionsDef{{Rbac: "Super"}},
			}},
			{Name: "sizes", Type: "KeyVal<int>"},
			{Name: "texts", Type: "KeyVal<string>"},
		},
		Collection: []types.Collection{{Name: "scoped_map_records", Store: "work"}},
		Abac:       []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
		Permissions: types.ObjectPermissions{
			Read:  []types.ObjectPermissionsDef{{Rbac: "TenantUser", Abac: []string{"TenantId"}}},
			Write: []types.ObjectPermissionsDef{{Rbac: "TenantUser", Abac: []string{"TenantId"}}},
		},
	}
	mixedCollection := types.Object{
		Name: "MixedCollectionRecord",
		Fields: []types.Field{
			{Name: "texts", Type: "List<string>"},
			{Name: "large", Type: "KeyVal<int64>"},
			{Name: "ranks", Type: "KeyVal<int32>", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		},
		Collection: []types.Collection{{Name: "mixed_collection_records", Store: "work"}},
	}
	combinedRead := types.Object{
		Name: "CombinedReadRecord",
		Fields: []types.Field{
			{Name: "tags", Type: "List<string>"},
			{Name: "scores", Type: "KeyVal<int64>"},
			{Name: "detail", Type: "CollectionSearchDetail"},
			{Name: "profiles", Type: "List<Document>"},
		},
		Collection: []types.Collection{{Name: "combined_read_records", Store: "work"}},
	}
	mapRecord := types.Object{
		Name: "MapRecord",
		Fields: []types.Field{
			{Name: "flags", Type: "KeyVal<bool>", Required: true},
			{Name: "large", Type: "KeyVal<int64>"},
			{Name: "ranks", Type: "KeyVal<int32>", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
			{Name: "sizes", Type: "KeyVal<int>"},
			{Name: "states", Type: "KeyVal<State>"},
			{Name: "texts", Type: "KeyVal<string>"},
			{Name: "times", Type: "KeyVal<timestamp>"},
		},
		Collection: []types.Collection{{Name: "map_records", Store: "work"}},
	}
	documentMap := types.Object{
		Name: "DocumentMapRecord",
		Fields: []types.Field{
			{Name: "entries", Type: "KeyVal<Document>"},
			{Name: "privateEntries", Type: "KeyVal<Document>", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		},
		Collection: []types.Collection{{Name: "document_map_records", Store: "work"}},
	}
	nestedListRead := types.Object{
		Name: "NestedListReadRecord",
		Fields: []types.Field{
			{Name: "items", Type: "List<Envelope>"},
		},
		Collection: []types.Collection{{Name: "nested_list_read_records", Store: "work"}},
	}
	nestedMapRead := types.Object{
		Name: "NestedMapReadRecord",
		Fields: []types.Field{
			{Name: "items", Type: "KeyVal<Envelope>"},
		},
		Collection: []types.Collection{{Name: "nested_map_read_records", Store: "work"}},
	}
	listCollectionRead := types.Object{
		Name: "ListCollectionReadRecord",
		Fields: []types.Field{
			{Name: "items", Type: "List<CollectionSearchDetail>"},
		},
		Collection: []types.Collection{{Name: "list_collection_read_records", Store: "work"}},
	}
	mapCollectionRead := types.Object{
		Name: "MapCollectionReadRecord",
		Fields: []types.Field{
			{Name: "items", Type: "KeyVal<CollectionSearchDetail>"},
		},
		Collection: []types.Collection{{Name: "map_collection_read_records", Store: "work"}},
	}
	tenantRead := types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "TenantUser", Abac: []string{"TenantId"}}}}
	tenantScope := []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}}
	referenceAgent := types.Object{
		Name: "ReferenceAgent",
		Fields: []types.Field{
			{Name: "tenantId", Type: "string", Required: true},
			{Name: "label", Type: "string"},
			{Name: "privateNote", Type: "string", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		},
		Abac: tenantScope,
		Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{
			{Rbac: "TenantUser", Abac: []string{"TenantId"}}, {Rbac: "User"},
		}},
		Collection: []types.Collection{{Name: "reference_agents", Store: "work"}},
	}
	referenceTask := types.Object{
		Name: "ReferenceTask",
		Fields: []types.Field{
			{Name: "tenantId", Type: "string", Required: true},
			{Name: "label", Type: "string"},
			{Name: "delegateId", Type: "Ref<ReferenceAgent>", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "TenantUser"}, {Rbac: "CreateOnly"}}}},
		},
		Abac: tenantScope,
		Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{
			{Rbac: "TenantUser", Abac: []string{"TenantId"}}, {Rbac: "User"}, {Rbac: "CreateOnly"},
		}},
		// Exercise a physical table named like the primary-check CTE as both source and target.
		Collection: []types.Collection{{Name: "observation", Store: "work"}},
	}
	referenceAttempt := types.Object{
		Name: "ReferenceAttempt",
		Fields: []types.Field{
			{Name: "tenantId", Type: "string", Required: true},
			{Name: "taskKey", Type: "ParentRef<ReferenceTask>", Required: true},
		},
		Abac: tenantScope, Permissions: tenantRead,
		Collection: []types.Collection{{Name: "reference_attempts", Store: "work"}},
	}
	documentGroup := types.Object{
		Name: "DocumentGroup",
		Fields: []types.Field{
			{Name: "entries", Type: "KeyVal<Document>"},
			{Name: "profiles", Type: "List<Document>"},
			{Name: "unsupported", Type: "List<NestedSettings>"},
		},
		Collection: []types.Collection{{Name: "document_groups", Store: "work"}},
	}
	documentListSearch := types.Object{
		Name: "DocumentListSearchRecord",
		Fields: []types.Field{
			{Name: "label", Type: "string"},
			{Name: "profiles", Type: "List<Document>"},
			{Name: "privateProfiles", Type: "List<Document>", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
		},
		Collection: []types.Collection{{Name: "document_list_search_records", Store: "work"}},
	}
	documentSearch := types.Object{
		Name: "DocumentSearchRecord",
		Fields: []types.Field{
			{Name: "tenantId", Type: "string", Required: true},
			{Name: "label", Type: "string"},
			{Name: "__forge_sort_0", Type: "string"},
			{Name: "detail", Type: "Document"},
		},
		Abac:       []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
		Collection: []types.Collection{{Name: "document_search_records", Store: "work"}},
		Indexes: []types.Index{
			{Name: "by_detail_count", Fields: []types.IndexField{{Name: "detail.count"}}},
			{Name: "by_detail_private_count", Fields: []types.IndexField{{Name: "detail.privateCount"}}},
			{Name: "by_detail_signed_rank", Fields: []types.IndexField{{Name: "detail.signedRank"}}},
			{Name: "by_detail_size", Fields: []types.IndexField{{Name: "detail.size"}}},
			{Name: "by_detail_active", Fields: []types.IndexField{{Name: "detail.active"}}},
			{Name: "by_detail_private_active", Fields: []types.IndexField{{Name: "detail.privateActive"}}},
			{Name: "by_detail_empty_text", Fields: []types.IndexField{{Name: "detail.emptyText"}}},
			{Name: "by_detail_private_text", Fields: []types.IndexField{{Name: "detail.privateText"}}},
		},
		Permissions: types.ObjectPermissions{
			Read: []types.ObjectPermissionsDef{{Rbac: "TenantUser", Abac: []string{"TenantId"}}},
		},
	}
	nestedUniqueDetail := types.Object{Name: "NestedUniqueDetail", Fields: []types.Field{
		{Name: "code", Type: "string"}, {Name: "rank", Type: "int64"}, {Name: "note", Type: "string"},
		{Name: "privateCode", Type: "string", Permissions: types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
	}}
	nestedUnique := types.Object{
		Name: "NestedUniqueRecord",
		Fields: []types.Field{
			{Name: "tenantId", Type: "string", Required: true},
			{Name: "details", Type: "NestedUniqueDetail"},
		},
		Abac:       []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
		Collection: []types.Collection{{Name: "nested_unique_records", Store: "work"}},
		Indexes: []types.Index{
			{Name: "by_code", Unique: true, Fields: []types.IndexField{{Name: "details.code"}}},
			{Name: "by_rank", Unique: true, Fields: []types.IndexField{{Name: "details.rank"}}},
			{Name: "by_private_code", Unique: true, Fields: []types.IndexField{{Name: "details.privateCode"}}},
		},
		Permissions: types.ObjectPermissions{
			Read: []types.ObjectPermissionsDef{{Rbac: "TenantUser", Abac: []string{"TenantId"}}},
		},
	}
	documentListCreate := types.Object{
		Name: "DocumentListCreateRecord",
		Fields: []types.Field{
			{Name: "tenantId", Type: "string", Required: true}, {Name: "label", Type: "string", Required: true},
			{Name: "subjects", Type: "List<EventSubject>"},
		},
		Abac:       []types.AbacImpl{{Name: "TenantId", Field: "tenantId"}},
		Collection: []types.Collection{{Name: "document_list_create_records", Store: "work"}},
		Permissions: types.ObjectPermissions{
			Read:  []types.ObjectPermissionsDef{{Rbac: "TenantUser", Abac: []string{"TenantId"}}},
			Write: []types.ObjectPermissionsDef{{Rbac: "TenantUser", Abac: []string{"TenantId"}}},
		},
	}
	restrictedSubject := types.Object{Name: "RestrictedSubject", Fields: []types.Field{
		{Name: "name", Type: "string", Permissions: types.ObjectPermissions{Write: []types.ObjectPermissionsDef{{Rbac: "Super"}}}},
	}}
	restrictedCreate := types.Object{
		Name:       "RestrictedDocumentListCreateRecord",
		Fields:     []types.Field{{Name: "subjects", Type: "List<RestrictedSubject>"}},
		Collection: []types.Collection{{Name: "restricted_document_list_create_records", Store: "work"}},
	}
	bindings, err := topology.ResolveBindings([]types.Object{note, worker, arrayRecord, scopedArray, scopedMap, mapRecord, mixedCollection, combinedRead, documentMap, nestedListRead, nestedMapRead, listCollectionRead, mapCollectionRead, documentGroup, referenceAgent, referenceTask, referenceAttempt, nested, nestedCollections, junctionOwner, createRecord, scopedPatch, documentSearch, collectionSearchRecord, documentListSearch, nestedUnique, documentListCreate, restrictedCreate})
	if err != nil {
		t.Fatal(err)
	}
	byModel := make(map[string]types.Collection, len(bindings))
	for _, binding := range bindings {
		byModel[binding.Model] = binding.Collection
	}
	registry := types.NewRegistryWithStores(pkgRoot, "", topology.Stores)
	if err := registry.RegisterIfActor(worker); err != nil {
		t.Fatal(err)
	}
	actorRole := types.Object{Name: "ActorRole", Fields: []types.Field{{Name: "role", Type: "Role"}}}
	if err := registry.RegisterPermissions(&actorRole, types.PermissionsDef{
		Abac: []types.PermissionsAbacDef{{Name: "TenantId", FieldType: "string"}, {Name: "RegionId", FieldType: "string"}},
		Rbac: []types.PermissionsRbacDef{
			{Name: "User"}, {Name: "TenantUser", Abac: []string{"TenantId"}}, {Name: "CreateOnly", Abac: []string{"TenantId"}},
			{Name: "RegionReader", Abac: []string{"RegionId"}}, {Name: "ScopedReader", Abac: []string{"TenantId", "RegionId"}}, {Name: "ScopedWriter", Abac: []string{"TenantId", "RegionId"}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterEvent("NoteCreated"); err != nil {
		t.Fatal(err)
	}
	for _, enum := range append(registry.GetEventEnums(),
		types.Enum{Name: "Model", Type: types.FieldTypeString, Values: []string{"Note", "worker", "ArrayRecord", "ScopedArrayRecord", "ScopedMapRecord", "MapRecord", "MixedCollectionRecord", "CombinedReadRecord", "DocumentMapRecord", "NestedListReadRecord", "NestedMapReadRecord", "ListCollectionReadRecord", "MapCollectionReadRecord", "DocumentGroup", "NestedRecord", "NestedCollectionRecord", "JunctionOwner", "CreateRecord", "ScopedPatch", "DocumentSearchRecord", "CollectionSearchRecord", "DocumentListSearchRecord", "NestedUniqueRecord", "DocumentListCreateRecord", "RestrictedDocumentListCreateRecord", "ReferenceAgent", "ReferenceTask", "ReferenceAttempt"}},
		types.Enum{Name: "State", Type: types.FieldTypeString, Values: []string{"draft", "ready"}},
	) {
		if err := registry.RegisterEnum(enum); err != nil {
			t.Fatal(err)
		}
	}
	eventPermissions := types.ObjectPermissions{Read: []types.ObjectPermissionsDef{{Rbac: "User"}}}
	objects := append(registry.GetEventObjects(&eventPermissions), note, document, settings, unreferencedLeaf, emptyDetails, documentLink, envelope,
		collections, collectionBranch, collectionSearchDetail, collectionSearchRecord, worker, arrayRecord, scopedArray, scopedMap, mapRecord, mixedCollection, combinedRead, documentMap, nestedListRead, nestedMapRead, listCollectionRead, mapCollectionRead, documentGroup, referenceAgent, referenceTask, referenceAttempt, nested, nestedCollections, junctionOwner, createRecord, scopedPatch, documentSearch, documentListSearch, nestedUnique, nestedUniqueDetail, documentListCreate, restrictedCreate, restrictedSubject, actorRole, types.Object{Name: "PostgresSchema"})
	for _, obj := range objects {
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
