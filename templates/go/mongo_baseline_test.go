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
