package postgres

import (
	"fmt"

	"github.com/JacobDoucet/forge/types"
)

type Junction struct {
	Name     Identifier
	Field    Identifier
	Target   Identifier
	Presence Identifier
}

func junctionTarget(field types.Field) (string, bool) {
	element, isList := field.ParseList()
	if !isList {
		return "", false
	}
	value := types.Field{Type: element}
	if _, parent := value.ParseParentRef(); parent || !value.IsRef() {
		return "", false
	}
	return value.ParseRef()
}

func planJunction(registry types.Registry, store string, table, field Identifier, target string, required bool) (Junction, error) {
	relation, err := referenceTable(registry, store, target)
	if err != nil {
		return Junction{}, err
	}
	junction := Junction{Name: constraintName("junction", table, field), Field: field, Target: relation}
	if !required {
		junction.Presence = constraintName("present", table, field)
	}
	return junction, nil
}

func junctionPrimaryKey(junction Junction) Identifier {
	return constraintName("pk", junction.Name, Identifier{name: "owner_id"})
}

func renderJunction(owner Identifier, junction Junction) string {
	return fmt.Sprintf(`CREATE TABLE %s (
    "owner_id" %s NOT NULL,
    "ordinal" pg_catalog.int8 NOT NULL CHECK ("ordinal" OPERATOR(pg_catalog.>=) 0::pg_catalog.int8),
    "target_id" %s NOT NULL,
    CONSTRAINT %s PRIMARY KEY ("owner_id", "ordinal"),
    CONSTRAINT "fk_owner" FOREIGN KEY ("owner_id") REFERENCES %s ("id") ON DELETE CASCADE,
    CONSTRAINT "fk_target" FOREIGN KEY ("target_id") REFERENCES %s ("id") ON DELETE RESTRICT
);`, junction.Name.SQL(), comparableText, comparableText, junctionPrimaryKey(junction).SQL(), owner.SQL(), junction.Target.SQL())
}
