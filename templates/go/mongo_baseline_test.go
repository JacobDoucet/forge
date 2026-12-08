package model_template_go

import (
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
)

func TestMongoReferenceLookupBaseline(t *testing.T) {
	registry := types.NewRegistry("example.com/model/", "")
	for _, obj := range []types.Object{
		{Name: "User", Collection: []types.Collection{{Type: "mongo", Name: "people"}}},
		{
			Name: "Assignment", Collection: []types.Collection{{Type: "mongo", Name: "work_assignments"}},
			Fields: []types.Field{{Name: "delegateId", Type: "ParentRef<User>"}},
		},
	} {
		if err := registry.RegisterObject(obj); err != nil {
			t.Fatal(err)
		}
	}
	if err := registry.BuildRefs(); err != nil {
		t.Fatal(err)
	}

	generate, err := NewObjMongoLookupGoGenerator(registry)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		model, collection, local, foreign string
	}{
		{"Assignment", "people", "delegateId", "_id"},
		{"User", "work_assignments", "_id", "delegateId"},
	} {
		t.Run(tc.model, func(t *testing.T) {
			obj, ok := registry.Get(tc.model)
			if !ok {
				t.Fatalf("missing model %s", tc.model)
			}
			output, err := generate(templates.GoTemplateContext{Object: obj})
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{
				`{Key: "from", Value: "` + tc.collection + `"}`,
				`{Key: "localField", Value: "` + tc.local + `"}`,
				`{Key: "foreignField", Value: "` + tc.foreign + `"}`,
			} {
				if !strings.Contains(string(output), want) {
					t.Errorf("missing Mongo lookup operand %s", want)
				}
			}
		})
	}
}

func TestMixedMongoClientCompositionBaseline(t *testing.T) {
	registry := types.NewRegistry("example.com/model/", "")
	for _, obj := range []types.Object{
		{Name: "User", Collection: []types.Collection{{Type: "mongo", Name: "people"}}},
		{Name: "Assignment", Collection: []types.Collection{{Type: "custom", Name: "assignments"}}},
	} {
		if err := registry.RegisterObject(obj); err != nil {
			t.Fatal(err)
		}
	}
	generate, err := NewApiMongoGoGenerator(registry)
	if err != nil {
		t.Fatal(err)
	}
	output, err := generate(templates.GoTemplateContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"user_api.NewMongoBackedClient(db)",
		"Assignment() assignment_api.Client {\n\treturn nil\n}",
	} {
		if !strings.Contains(string(output), want) {
			t.Errorf("missing mixed-store composition %q", want)
		}
	}
}

func TestMongoProjectionGenerationBoundary(t *testing.T) {
	registry := types.NewRegistry("example.com/model/", "")
	obj := types.Object{
		Name:   "Comment",
		Fields: []types.Field{{Name: "text", Type: "string"}},
	}
	ctx := templates.GoTemplateContext{Object: obj}

	logicalGenerator, err := NewObjModelProjectionGoGenerator(registry)
	if err != nil {
		t.Fatal(err)
	}
	logical, err := logicalGenerator(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(logical), "type Projection struct") ||
		strings.Contains(string(logical), packageBson) ||
		strings.Contains(string(logical), "ToBson") {
		t.Fatalf("expected a driver-independent projection declaration, got:\n%s", logical)
	}

	mongoGenerator, err := NewObjModelMongoProjectionGoGenerator(registry)
	if err != nil {
		t.Fatal(err)
	}
	mongo, err := mongoGenerator(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mongo), "func (p Projection) ToBson() bson.M") ||
		!strings.Contains(string(mongo), `projection["text"] = 1`) {
		t.Fatalf("expected the existing MongoDB projection method, got:\n%s", mongo)
	}
}

func TestMongoModelGenerationBoundary(t *testing.T) {
	registry := types.NewRegistry("example.com/model/", "")
	obj := types.Object{
		Name:       "Note",
		Fields:     []types.Field{{Name: "id", Type: "string"}, {Name: "text", Type: "string"}},
		Collection: []types.Collection{{Type: "mongo", Name: "notes"}},
	}
	ctx := templates.GoTemplateContext{Object: obj}

	generateModel, err := NewObjModelGoGenerator(registry)
	if err != nil {
		t.Fatal(err)
	}
	logical, err := generateModel(ctx)
	if err != nil {
		t.Fatal(err)
	}
	generateMongo, err := NewObjModelMongoGoGenerator(registry)
	if err != nil {
		t.Fatal(err)
	}
	mongo, err := generateMongo(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ToMongoRecord", "ToMongoWhereClause", "ToMongoSortParams"} {
		if strings.Contains(string(logical), name) || !strings.Contains(string(mongo), name) {
			t.Errorf("expected %s only in the Mongo model file", name)
		}
	}
	if strings.Contains(string(logical), packageBsonPrimitive) ||
		!strings.Contains(string(logical), "ToHTTPRecord") {
		t.Errorf("expected logical model with HTTP conversion and no BSON import, got:\n%s", logical)
	}
}

func TestMongoFileEmissionDependsOnMongoModel(t *testing.T) {
	for _, tc := range []struct {
		name      string
		withMongo bool
	}{
		{name: "custom collections"},
		{name: "custom collections with Mongo Event", withMongo: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := types.NewRegistry("example.com/model/", "")
			objects := []types.Object{
				{Name: "ActorTrace", Fields: []types.Field{{Name: "at", Type: "timestamp"}}},
				{Name: "Note", Collection: []types.Collection{{Type: "custom", Name: "notes"}}},
			}
			if tc.withMongo {
				objects = append(objects, types.Object{
					Name: "Event", Collection: []types.Collection{{Type: "mongo", Name: "events"}},
				})
			}
			for _, obj := range objects {
				if err := registry.RegisterObject(obj); err != nil {
					t.Fatal(err)
				}
			}
			if err := registry.BuildRefs(); err != nil {
				t.Fatal(err)
			}

			output, err := Gen(GenParams{Registry: registry})
			if err != nil {
				t.Fatal(err)
			}
			emitted := make(map[string]bool, len(output))
			for _, file := range output {
				emitted[file.Path] = true
				if file.Path == "persistence/postgres_schema/schema.go" {
					t.Error("emitted PostgreSQL bootstrap without a PostgreSQL model")
				}
				if file.Path == "internal/postgres_binding/binding.go" {
					t.Error("emitted PostgreSQL bindings without a PostgreSQL model")
				}
				if file.Path == "persistence/postgres_value/value.go" {
					t.Error("emitted PostgreSQL value codecs without a PostgreSQL model")
				}
				if strings.HasPrefix(file.Path, "internal/postgres_record/") {
					t.Errorf("unexpected PostgreSQL scalar record %s", file.Path)
				}
				if file.Path == "internal/postgres_trace/trace.go" {
					t.Error("emitted PostgreSQL actor trace codec without a PostgreSQL model")
				}
				if file.Path == "internal/postgres_array/array.go" {
					t.Error("emitted PostgreSQL array codec without a PostgreSQL model")
				}
				if file.Path == "internal/postgres_json_map/map.go" {
					t.Error("emitted PostgreSQL JSONB map codec without a PostgreSQL model")
				}
				if file.Path == "internal/postgres_document/document.go" || strings.HasPrefix(file.Path, "internal/postgres_embedded/") {
					t.Errorf("unexpected PostgreSQL embedded document file %s", file.Path)
				}
				if !tc.withMongo && strings.HasPrefix(file.Path, "mutation/") &&
					strings.Contains(string(file.Data), "go.mongodb.org/mongo-driver") {
					t.Errorf("unexpected MongoDB import in %s", file.Path)
				}
			}
			for _, path := range []string{
				"mutation/core/contract.go", "mutation/core/result.go", "mutation/core/access.go", "mutation/typed.go",
			} {
				if !emitted[path] {
					t.Errorf("missing shared mutation file %s", path)
				}
			}
			for _, path := range []string{
				"api/mongo.go", "note/mongo.go", "note/projection_mongo.go",
				"actor_trace/mongo.go", "actor_trace/projection_mongo.go",
				"mutation/core/projected.go", "mutation/mongocompiler/authorize.go",
				"mutation/mongocompiler/compiler.go", "mutation/mongocompiler/execute.go",
				"mutation/mongocompiler/lookup.go", "event_api/mutation.go",
			} {
				if emitted[path] != tc.withMongo {
					t.Errorf("emission of %s is %t, want %t", path, emitted[path], tc.withMongo)
				}
			}
		})
	}
}
