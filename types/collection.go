package types

import (
	"errors"
	"fmt"
)

type CollectionType string

const (
	CollectionTypeMongo    CollectionType = "mongo"
	CollectionTypeCustom   CollectionType = "custom"
	CollectionTypePostgres CollectionType = "postgres"
)

type Collection struct {
	Type  string `yaml:"type"`
	Name  string `yaml:"name"`
	Store string `yaml:"store,omitempty"`
}

func (c *Collection) Validate(reg Registry) error {
	if c.Store != "" {
		configured, ok := reg.(*registry)
		if !ok || len(configured.stores) == 0 {
			return fmt.Errorf("named collection store %q requires explicit persistence configuration", c.Store)
		}
		if engine, ok := configured.stores[c.Store]; !ok || string(engine) != c.Type {
			return fmt.Errorf("collection %q does not match configured store %q", c.Name, c.Store)
		}
	}
	if c.Name == "" {
		return errors.New("collection name is required")
	}

	switch CollectionType(c.Type) {
	case CollectionTypeMongo:
		return nil
	case CollectionTypeCustom:
		return nil
	case CollectionTypePostgres:
		if c.Store == "" {
			return fmt.Errorf("PostgreSQL collection %q requires a named store", c.Name)
		}
		return nil
	default:
		return fmt.Errorf("collection type '%s' is not valid", c.Type)
	}
}
