package types

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// StorageOnly indexes express persistence constraints, never an unconditional
// lookup or public sort capability. In particular a partial unique key can
// match many documents outside the predicate.
func (i Index) StorageOnly() bool {
	return i.Where != nil || i.Multikey || i.ExpireAfterSeconds != nil
}

// Validate effective values after resolving aliases and merge keys, before
// yaml.v3 can coerce a fractional TTL to an integer or a null to an absent
// filter. Checking only the literal mapping misses inherited constraints.
func (i *Index) UnmarshalYAML(n *yaml.Node) error {
	var options map[string]any
	if err := n.Decode(&options); err != nil {
		return err
	}
	if v, ok := options["where"]; ok && v == nil {
		return fmt.Errorf("index where cannot be null")
	}
	if v, ok := options["multikey"]; ok {
		if _, valid := v.(bool); !valid {
			return fmt.Errorf("multikey requires a boolean")
		}
	}
	if v, ok := options["expireAfterSeconds"]; ok {
		switch v.(type) {
		case int, int64:
		default:
			return fmt.Errorf("expireAfterSeconds requires an integer")
		}
	}
	type plain Index
	return n.Decode((*plain)(i))
}

func (i Index) validateMongoOptions(registry Registry, obj Object) error {
	if !i.StorageOnly() {
		return nil
	}
	if !obj.HasCollectionType(CollectionTypeMongo) {
		return fmt.Errorf("requires MongoDB collection")
	}
	if i.Expiration || i.IncludeNull {
		return fmt.Errorf("cannot combine explicit Mongo options with expiration or includeNull")
	}
	if i.Where != nil && len(i.Where) == 0 {
		return fmt.Errorf("empty where clause")
	}
	if len(i.Fields) == 1 && i.Fields[0].MongoPath() == "_id" {
		return fmt.Errorf("cannot change MongoDB's default _id index")
	}
	seen := map[string]bool{}
	lists := 0
	for _, key := range i.Fields {
		p := key.MongoPath()
		if seen[p] {
			return fmt.Errorf("duplicate key %q", p)
		}
		seen[p] = true
		f, list, err := mongoIndexPath(registry, obj, key.Name)
		if err != nil {
			return err
		}
		if list {
			lists++
		}
		if ttl := i.ExpireAfterSeconds; ttl != nil {
			if *ttl < 0 || *ttl > math.MaxInt32 || i.Unique || len(i.Fields) != 1 || list || f.Type != "timestamp" {
				return fmt.Errorf("expireAfterSeconds must be 0..2147483647 on one non-unique scalar timestamp")
			}
		}
	}
	if lists > 1 || i.Multikey != (lists == 1) {
		return fmt.Errorf("multikey: true requires exactly one array key and vice versa")
	}
	for path, v := range i.Where {
		f, list, err := mongoIndexPath(registry, obj, path)
		if err != nil {
			return err
		}
		if op, ok := v.(map[string]any); ok && len(op) == 1 && op["exists"] == true {
			continue
		}
		if list || !indexEquality(registry, f, v) {
			return fmt.Errorf("invalid where value for %q (%s)", path, f.Type)
		}
	}
	return nil
}

// Only persisted fields can be indexed. Follow embedded objects, never
// references. One list (at the leaf or on the path) makes a multikey index.
func mongoIndexPath(registry Registry, obj Object, path string) (Field, bool, error) {
	parts := strings.Split(path, ".")
	list := false
	for n, part := range parts {
		field, ok := obj.GetField(part)
		if !ok || part == "" || strings.HasPrefix(part, "$") || (part == "id" && !obj.HasCollection()) {
			break
		}
		if typ, isList := field.ParseList(); isList {
			if list {
				break
			}
			list = true
			field.Type = typ
		}
		if n == len(parts)-1 {
			if field.IsPrimitive() || field.IsEnum(registry) || field.IsRef() {
				return field, list, nil
			}
			break
		}
		if field.IsRef() {
			break
		}
		obj, ok = registry.Get(field.Type)
		if !ok {
			break
		}
	}
	return Field{}, false, fmt.Errorf("invalid persisted index path %q", path)
}

func indexEquality(r Registry, f Field, v any) bool {
	switch val := v.(type) {
	case bool:
		return f.Type == "bool"
	case string:
		if enum, ok := r.GetEnum(f.Type); ok {
			return enum.Type == FieldTypeString && slices.Contains(enum.Values, val)
		}
		return f.Type == "string"
	case int:
		return f.Type == "int" || f.Type == "int64" || (f.Type == "int32" && val >= math.MinInt32 && val <= math.MaxInt32)
	case int64:
		return f.Type == "int64"
	}
	return false
}
