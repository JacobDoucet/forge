package postgres

import (
	"fmt"

	"github.com/JacobDoucet/forge/types"
)

func referenceTable(registry types.Registry, store, target string) (Identifier, error) {
	obj, ok := registry.Get(target)
	if !ok {
		return Identifier{}, fmt.Errorf("unknown reference target %q", target)
	}
	collection, err := validatedCollection(registry, obj)
	if err != nil {
		return Identifier{}, fmt.Errorf("reference target %q: %w", target, err)
	}
	if collection.Store != store {
		return Identifier{}, fmt.Errorf("reference target %q belongs to store %q, expected %q", target, collection.Store, store)
	}
	return parseIdentifier(collection.Name)
}

func renderForeignKey(table Identifier, column Column) string {
	name := constraintName("fk", table, column.Name)
	return "ALTER TABLE " + table.SQL() + " ADD CONSTRAINT " + name.SQL() +
		" FOREIGN KEY (" + column.Name.SQL() + ") REFERENCES " + column.References.SQL() + ` ("id") ON DELETE RESTRICT;`
}
