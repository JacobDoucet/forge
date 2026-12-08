package types

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

type IndexPredicate struct {
	Field string    `yaml:"field"`
	Op    string    `yaml:"op"`
	Value yaml.Node `yaml:"value"`
}

// Predicates decodes a conjunction while preserving the presence and type of
// each literal. Engine-specific planning validates fields and operators.
func (i Index) Predicates() ([]IndexPredicate, error) {
	if i.Where.Kind == 0 {
		return nil, nil
	}
	if i.Where.Kind != yaml.SequenceNode || len(i.Where.Content) == 0 {
		return nil, fmt.Errorf("where must be a nonempty list of predicates")
	}
	predicates := make([]IndexPredicate, 0, len(i.Where.Content))
	for position, node := range i.Where.Content {
		if node.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("where term %d must be a mapping", position+1)
		}
		for offset := 0; offset < len(node.Content); offset += 2 {
			key, value := node.Content[offset], node.Content[offset+1]
			if key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str" {
				return nil, fmt.Errorf("where term %d keys must be strings", position+1)
			}
			switch key.Value {
			case "field", "op":
				if value.Kind != yaml.ScalarNode || value.ShortTag() != "!!str" {
					return nil, fmt.Errorf("where term %d %q must be a string", position+1, key.Value)
				}
			case "value":
			default:
				return nil, fmt.Errorf("where term %d has unknown field %q", position+1, key.Value)
			}
		}
		var term IndexPredicate
		if err := node.Decode(&term); err != nil {
			return nil, fmt.Errorf("where term %d: %w", position+1, err)
		}
		if term.Field == "" || term.Op == "" {
			return nil, fmt.Errorf("where term %d requires field and op", position+1)
		}
		predicates = append(predicates, term)
	}
	return predicates, nil
}
