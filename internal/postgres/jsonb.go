package postgres

import (
	"fmt"

	"github.com/JacobDoucet/forge/types"
)

func validateEmbeddedObject(registry types.Registry, obj types.Object, embedded map[string]bool) error {
	if obj.HasCollection() {
		return fmt.Errorf("object %q has a collection and cannot be embedded in PostgreSQL JSONB", obj.Name)
	}
	// A false entry is being visited. A true entry has already passed validation.
	if valid, seen := embedded[obj.Name]; seen {
		if valid {
			return nil
		}
		return fmt.Errorf("recursive embedded object %q is unsupported in PostgreSQL JSONB", obj.Name)
	}
	embedded[obj.Name] = false
	for _, field := range obj.Fields {
		if _, isRef := field.ParseRef(); isRef {
			return fmt.Errorf("%s.%s: reference type %q is unsupported in PostgreSQL JSONB", obj.Name, field.Name, field.Type)
		}
		fieldType, isList := field.ParseList()
		if !isList {
			fieldType = field.Type
		}
		if primitiveKind(fieldType) != 0 {
			continue
		}
		var err error
		if child, ok := registry.Get(fieldType); ok {
			err = validateEmbeddedObject(registry, child, embedded)
		} else {
			_, err = resolveTextEnum(registry, fieldType)
		}
		if err != nil {
			return fmt.Errorf("%s.%s: %w", obj.Name, field.Name, err)
		}
	}
	embedded[obj.Name] = true
	return nil
}
