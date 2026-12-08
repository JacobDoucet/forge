package cmd

import (
	"fmt"

	"github.com/JacobDoucet/forge/types"
)

func validateNamedMongoReferences(registry types.Registry) error {
	for _, obj := range registry.ListObjects() {
		if len(obj.Collection) == 0 {
			continue
		}
		visited := make(map[string]bool)
		if err := validateStoreFields(registry, obj, obj.Collection[0].Store, obj.Name, visited); err != nil {
			return err
		}
	}
	return nil
}

func validateStoreFields(registry types.Registry, obj types.Object, store, path string, visited map[string]bool) error {
	if visited[obj.Name] {
		return nil
	}
	visited[obj.Name] = true
	for _, field := range obj.Fields {
		fieldPath := path + "." + field.Name
		if name, isRef := field.ParseRef(); isRef {
			target, ok := registry.Get(name)
			if !ok || len(target.Collection) != 1 || target.Collection[0].Store != store {
				return fmt.Errorf("reference %s to %s requires a target in the same logical store", fieldPath, name)
			}
		} else if name, class, _ := field.ResolveRootType(registry); class == types.RootFieldTypeObject {
			if nested, ok := registry.Get(name); ok {
				if err := validateStoreFields(registry, nested, store, fieldPath, visited); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
