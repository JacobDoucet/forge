package model_template_go

import (
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
)

func TestStorageIndexIsNotLookup(t *testing.T) {
	i := types.Index{Name: "active", Unique: true, Fields: []types.IndexField{{Name: "deviceId"}}, Where: map[string]any{"revoked": false, "name": "unsafe\"\n"}}
	m := types.Index{Name: "owners", Unique: true, Multikey: true, Fields: []types.IndexField{{Name: "hardware.imeis"}}}
	obj := types.Object{Name: "Phone", Collection: []types.Collection{{Type: "mongo"}}, Indexes: []types.Index{i, m}}
	if got := templates.ListIndexes(obj); len(got) != 1 || got[0].Name != "id" {
		t.Fatalf("unexpected routes: %v", got)
	}
	if len(templates.GetLookupMethods(obj)) > 0 || len(templates.ListAllIndexFields(obj)) > 0 {
		t.Fatal("leaked lookup or sort")
	}
	if b, err := genNestedLookup(obj, types.NewRegistry("test", "test")); err != nil || len(b) != 0 {
		t.Fatal("unexpected typed lookup", err)
	}
	if got := mongoIndexOptions(i); !strings.Contains(got, `{Key:"name", Value:"unsafe\"\n"},{Key:"revoked", Value:false}`) {
		t.Fatal(got)
	}
}
