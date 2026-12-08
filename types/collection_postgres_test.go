package types

import (
	"strings"
	"testing"
)

func TestPostgresCollectionRequiresMatchingNamedStore(t *testing.T) {
	named := NewRegistryWithStores("", "", map[string]StoreEngine{"work": StorePostgres, "legacy": StoreMongo})
	for _, tc := range []struct {
		name     string
		registry Registry
		store    string
		want     string
	}{
		{name: "matched", registry: named, store: "work"},
		{name: "missing", registry: named, want: "requires a named store"},
		{name: "unknown", registry: named, store: "other", want: "does not match configured store"},
		{name: "wrong engine", registry: named, store: "legacy", want: "does not match configured store"},
		{name: "legacy topology", registry: NewRegistry("", ""), store: "work", want: "requires explicit persistence configuration"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			collection := Collection{Type: string(CollectionTypePostgres), Name: "tasks", Store: tc.store}
			err := collection.Validate(tc.registry)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("validation error = %v, want %q", err, tc.want)
			}
		})
	}
}
