package types

import (
	"fmt"
	"regexp"
	"sort"

	"gopkg.in/yaml.v3"
)

type StoreEngine string

const (
	StoreMongo    StoreEngine = "mongo"
	StorePostgres StoreEngine = "postgres"

	legacyMongoStore = "default"
)

var storeNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// PersistenceTopology contains logical configuration only. Handle and
// connection settings belong to the generated application's runtime.
type PersistenceTopology struct {
	Stores     map[string]StoreEngine `yaml:"stores"`
	EventStore string                 `yaml:"eventStore,omitempty"`
}

func (p *PersistenceTopology) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("persistence must be a mapping")
	}
	for i := 0; i < len(node.Content); i += 2 {
		switch key := node.Content[i].Value; key {
		case "stores", "eventStore":
		default:
			return fmt.Errorf("unknown persistence field %q", key)
		}
	}
	type topologyConfig PersistenceTopology
	return node.Decode((*topologyConfig)(p))
}

type CollectionBinding struct {
	Model      string
	Collection Collection
}

// ResolveBindings validates an explicit topology and resolves each managed
// model and the generated Event to its logical store.
func (p PersistenceTopology) ResolveBindings(objects []Object) ([]CollectionBinding, error) {
	if len(p.Stores) == 0 {
		return nil, fmt.Errorf("persistence.stores must declare at least one store")
	}
	stores := make([]string, 0, len(p.Stores))
	for name := range p.Stores {
		stores = append(stores, name)
	}
	sort.Strings(stores)
	for _, name := range stores {
		if !storeNamePattern.MatchString(name) {
			return nil, fmt.Errorf("invalid persistence store name %q", name)
		}
		switch p.Stores[name] {
		case StoreMongo, StorePostgres:
		default:
			return nil, fmt.Errorf("store %q has unsupported engine %q", name, p.Stores[name])
		}
	}

	eventStore := p.EventStore
	if eventStore == "" {
		if p.Stores[legacyMongoStore] != StoreMongo {
			return nil, fmt.Errorf("persistence.eventStore is required without a default MongoDB store")
		}
		eventStore = legacyMongoStore
	}
	eventEngine, ok := p.Stores[eventStore]
	if !ok {
		return nil, fmt.Errorf("persistence.eventStore refers to unknown store %q", eventStore)
	}

	bindings := []CollectionBinding{{
		Model: "Event",
		Collection: Collection{
			Type: string(eventEngine), Name: eventCollectionName, Store: eventStore,
		},
	}}
	type collectionKey struct {
		store string
		name  string
	}
	modelNames := map[string]bool{"Event": true}
	registered := map[collectionKey]string{
		{store: eventStore, name: eventCollectionName}: "Event",
	}
	for _, obj := range objects {
		if modelNames[obj.Name] {
			return nil, fmt.Errorf("model %q is already registered", obj.Name)
		}
		modelNames[obj.Name] = true
		if len(obj.Collection) == 0 {
			continue
		}
		if len(obj.Collection) > 1 {
			return nil, fmt.Errorf("model %q must declare exactly one collection with named persistence stores", obj.Name)
		}
		collection, err := p.resolveCollection(obj.Collection[0])
		if err != nil {
			return nil, fmt.Errorf("model %q: %w", obj.Name, err)
		}
		key := collectionKey{store: collection.Store, name: collection.Name}
		if previous, exists := registered[key]; exists {
			return nil, fmt.Errorf("collection %q in store %q is shared by models %q and %q", key.name, key.store, previous, obj.Name)
		}
		registered[key] = obj.Name
		if collection.Type != string(CollectionTypeCustom) {
			bindings = append(bindings, CollectionBinding{Model: obj.Name, Collection: collection})
		}
	}
	return bindings, nil
}

func (p PersistenceTopology) resolveCollection(collection Collection) (Collection, error) {
	if collection.Name == "" {
		return Collection{}, fmt.Errorf("collection name is required")
	}
	if collection.Type == string(CollectionTypeCustom) {
		if collection.Store != "" {
			return Collection{}, fmt.Errorf("custom collection cannot bind to store %q", collection.Store)
		}
		return collection, nil
	}
	if collection.Store == "" {
		if collection.Type != string(CollectionTypeMongo) || p.Stores[legacyMongoStore] != StoreMongo {
			return Collection{}, fmt.Errorf("collection %q requires an explicit store", collection.Name)
		}
		collection.Store = legacyMongoStore
	}
	engine, ok := p.Stores[collection.Store]
	if !ok {
		return Collection{}, fmt.Errorf("collection %q refers to unknown store %q", collection.Name, collection.Store)
	}
	if collection.Type != "" && collection.Type != string(engine) {
		return Collection{}, fmt.Errorf("collection %q type %q does not match store %q engine %q", collection.Name, collection.Type, collection.Store, engine)
	}
	collection.Type = string(engine)
	return collection, nil
}
