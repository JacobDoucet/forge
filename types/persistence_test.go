package types

import (
	"reflect"
	"strings"
	"testing"
)

func TestNamedPersistenceBindings(t *testing.T) {
	topology := PersistenceTopology{
		Stores:     map[string]StoreEngine{"default": StoreMongo, "archive": StoreMongo, "work": StorePostgres},
		EventStore: "work",
	}
	models := []Object{
		{Name: "Account", Collection: []Collection{{Type: "mongo", Name: "accounts"}}},
		{Name: "ArchivedAccount", Collection: []Collection{{Name: "accounts", Store: "archive"}}},
		{Name: "Task", Collection: []Collection{{Type: "postgres", Name: "tasks", Store: "work"}}},
		{Name: "Remote", Collection: []Collection{{Type: "custom", Name: "remote"}}},
		{Name: "Embedded"},
	}
	got, err := topology.ResolveBindings(models)
	if err != nil {
		t.Fatal(err)
	}
	want := []CollectionBinding{
		{Model: "Event", Collection: Collection{Type: "postgres", Name: "events", Store: "work"}},
		{Model: "Account", Collection: Collection{Type: "mongo", Name: "accounts", Store: "default"}},
		{Model: "ArchivedAccount", Collection: Collection{Type: "mongo", Name: "accounts", Store: "archive"}},
		{Model: "Task", Collection: Collection{Type: "postgres", Name: "tasks", Store: "work"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("bindings = %+v, want %+v", got, want)
	}
	if models[0].Collection[0].Store != "" || models[1].Collection[0].Type != "" {
		t.Fatal("resolving names modified the model declarations")
	}
	topology.EventStore = ""
	got, err = topology.ResolveBindings(models)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Collection.Store != "default" || got[0].Collection.Type != "mongo" {
		t.Fatalf("implicit Event binding = %+v", got[0])
	}
}

func TestNamedPersistenceRejections(t *testing.T) {
	mixed := PersistenceTopology{
		Stores:     map[string]StoreEngine{"directory": StoreMongo, "work": StorePostgres},
		EventStore: "work",
	}
	for _, tc := range []struct {
		name     string
		topology PersistenceTopology
		objects  []Object
		want     string
	}{
		{name: "no declarations", want: "at least one store"},
		{name: "bad name", topology: PersistenceTopology{Stores: map[string]StoreEngine{"Bad name": StoreMongo}}, want: "invalid persistence store name"},
		{name: "unknown engine", topology: PersistenceTopology{Stores: map[string]StoreEngine{"work": "unknown"}}, want: "unsupported engine"},
		{name: "no Event fallback", topology: PersistenceTopology{Stores: mixed.Stores}, want: "persistence.eventStore is required"},
		{name: "unknown Event store", topology: PersistenceTopology{Stores: mixed.Stores, EventStore: "absent"}, want: "unknown store"},
		{name: "unknown model store", topology: mixed, objects: []Object{{Name: "Task", Collection: []Collection{{Name: "tasks", Store: "absent"}}}}, want: "unknown store"},
		{name: "no implicit choice by engine", topology: mixed, objects: []Object{{Name: "Account", Collection: []Collection{{Type: "mongo", Name: "accounts"}}}}, want: "requires an explicit store"},
		{name: "engine mismatch", topology: mixed, objects: []Object{{Name: "Task", Collection: []Collection{{Type: "mongo", Name: "tasks", Store: "work"}}}}, want: "does not match"},
		{name: "custom with store", topology: mixed, objects: []Object{{Name: "Task", Collection: []Collection{{Type: "custom", Name: "tasks", Store: "work"}}}}, want: "custom collection cannot bind"},
		{name: "multiple bindings", topology: mixed, objects: []Object{{Name: "Task", Collection: []Collection{{Name: "tasks", Store: "work"}, {Name: "tasks", Store: "directory"}}}}, want: "exactly one collection"},
		{name: "physical collision with Event", topology: mixed, objects: []Object{{Name: "Task", Collection: []Collection{{Name: "events", Store: "work"}}}}, want: "shared by models"},
		{name: "reserved Event model", topology: mixed, objects: []Object{{Name: "Event", Collection: []Collection{{Name: "different_events", Store: "directory"}}}}, want: "already registered"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.topology.ResolveBindings(tc.objects)
			if err == nil || !strings.Contains(err.Error(), tc.want) || got != nil {
				t.Fatalf("got %+v, %v, want rejection mentioning %q", got, err, tc.want)
			}
		})
	}
}
