package model_template_ts

import (
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
)

func TestDataGridReferenceSearchCapability(t *testing.T) {
	registry := types.NewRegistry("example/models/", "example")
	objects := []types.Object{
		{Name: "ActorTrace", Fields: []types.Field{{Name: "at", Type: "timestamp"}}},
		{Name: "PrivateTarget", Collection: []types.Collection{{Name: "privateTargets", Type: "mongo"}}},
		{Name: "WriteTarget", Collection: []types.Collection{{Name: "writeTargets", Type: "mongo"}}, HTTP: types.ObjectHTTPDef{Methods: []string{"POST"}}},
		{Name: "ReadTarget", Collection: []types.Collection{{Name: "readTargets", Type: "mongo"}}, HTTP: types.ObjectHTTPDef{Methods: []string{"get"}}},
		{Name: "FullTarget", Collection: []types.Collection{{Name: "fullTargets", Type: "mongo"}}, HTTP: types.ObjectHTTPDef{Methods: []string{"GET", "POST", "PATCH", "DELETE"}}},
		{Name: "Source", Collection: []types.Collection{{Name: "sources", Type: "mongo"}}, HTTP: types.ObjectHTTPDef{Methods: []string{"GET"}}, Fields: []types.Field{
			{Name: "privateId", Type: "Ref<PrivateTarget>"},
			{Name: "writeId", Type: "Ref<WriteTarget>"},
			{Name: "readId", Type: "Ref<ReadTarget>"},
			{Name: "fullId", Type: "Ref<FullTarget>"},
			{Name: "selfId", Type: "Ref<Source>"},
		}},
	}
	for _, obj := range objects {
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
	source, _ := registry.Get("Source")
	gen, err := NewReactMUIObjDataGridApiTsGenerator(registry)
	if err != nil {
		t.Fatal(err)
	}
	output, err := gen(templates.TSTemplateContext{Name: source.Name, Object: source})
	if err != nil {
		t.Fatal(err)
	}
	got := string(output)
	for _, want := range []string{
		"useSearchReadTargets", "useSearchFullTargets",
		"optionLabelField: keyof ReadTarget", "optionLabelField: keyof FullTarget",
		"readTargets.data?.data?.map", "fullTargets.data?.data?.map",
		"useSourcePrivateIdDataGridColumn", "useSourceWriteIdDataGridColumn",
		"useSourceSelfIdDataGridColumn",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("generated grid missing %q", want)
		}
	}
	for _, unwanted := range []string{
		"useSearchPrivateTargets", "useSearchWriteTargets", "useSearchSources",
		"private-target-queries", "write-target-queries",
		"optionLabelField: keyof PrivateTarget", "optionLabelField: keyof WriteTarget",
		"optionLabelField: keyof Source", "privateTargets.data", "writeTargets.data",
	} {
		if strings.Contains(got, unwanted) {
			t.Errorf("generated grid unexpectedly contains %q", unwanted)
		}
	}
}
