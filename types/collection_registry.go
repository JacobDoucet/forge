package types

import "fmt"

type CollectionRegistry interface {
	Get(name string) (Collection, bool)
	Register(coll Collection) error
	List() []Collection
}

func newCollectionRegistry() CollectionRegistry {
	return &collectionRegistry{
		collections: make(map[collectionKey]Collection),
	}
}

type collectionKey struct {
	store string
	name  string
}

type collectionRegistry struct {
	collections map[collectionKey]Collection
}

func (r *collectionRegistry) Get(name string) (Collection, bool) {
	coll, ok := r.collections[collectionKey{name: name}]
	return coll, ok
}

func (r *collectionRegistry) Register(coll Collection) error {
	key := collectionKey{store: coll.Store, name: coll.Name}
	if _, ok := r.collections[key]; ok {
		return fmt.Errorf("collection %s already registered", coll.Name)
	}
	r.collections[key] = coll
	return nil
}

func (r *collectionRegistry) List() []Collection {
	var collections []Collection
	for _, coll := range r.collections {
		collections = append(collections, coll)
	}
	return collections
}
