package types

import (
	"fmt"
	"strings"

	"github.com/JacobDoucet/forge/utils"
)

type Index struct {
	Name        string       `yaml:"name"`
	Unique      bool         `yaml:"unique"`
	Expiration  bool         `yaml:"expiration"`
	Fields      []IndexField `yaml:"fields"`
	IncludeNull bool         `yaml:"includeNull"`
	// MongoName preserves an existing physical name without renaming generated lookups.
	MongoName          string         `yaml:"mongoName"`
	EnforceUnique      bool           `yaml:"enforceUnique"`
	Where              map[string]any `yaml:"where"`
	Multikey           bool           `yaml:"multikey"`
	ExpireAfterSeconds *int64         `yaml:"expireAfterSeconds"`
}

type IndexField struct {
	Name  string `yaml:"name"`
	Order int    `yaml:"order"`
}

// HasNestedFields identifies indexes whose keys are embedded persisted paths.
func (i Index) HasNestedFields() bool {
	for _, field := range i.Fields { if strings.Contains(field.Name, ".") { return true } }
	return false
}

// ResolveIndexField resolves a scalar leaf through embedded objects only.
// Unlike legacy multikey index validation, unique typed lookups cannot
// traverse references, maps or arrays.
func ResolveIndexField(registry Registry, obj Object, path string) (Field, error) {
	parts := strings.Split(path, ".")
	for i, part := range parts {
		if part == "" { return Field{}, fmt.Errorf("empty index path segment") }
		f, ok := obj.GetField(part)
		if !ok { return Field{}, fmt.Errorf("unknown field %s.%s", obj.Name, part) }
		if i == len(parts)-1 {
			if _, ok := f.ParseList(); ok { return Field{}, fmt.Errorf("array index leaf is not scalar") }
			if _, ok := f.ParseKeyVal(); ok { return Field{}, fmt.Errorf("map index leaf is not scalar") }
			if f.IsPrimitive() || f.IsEnum(registry) || f.IsRef() { return f, nil }
			return Field{}, fmt.Errorf("index leaf %s is not scalar", path)
		}
		if _, ok := f.ParseList(); ok { return Field{}, fmt.Errorf("array index ancestor is not an embedded object") }
		if _, ok := f.ParseKeyVal(); ok { return Field{}, fmt.Errorf("map index ancestor is not an embedded object") }
		if f.IsRef() { return Field{}, fmt.Errorf("reference index ancestor is not an embedded object") }
		next, ok := registry.Get(f.Type)
		if !ok { return Field{}, fmt.Errorf("index ancestor %s is not an embedded object", part) }
		obj = next
	}
	return Field{}, fmt.Errorf("empty index path")
}

// MongoPath uses the same persisted ID field spelling as generated records.
func (f IndexField) MongoPath() string {
	parts := strings.Split(f.Name, ".")
	for i, part := range parts { if part == "id" { parts[i] = "_id" } }
	return strings.Join(parts, ".")
}

func (f *IndexField) FormatSortParam() string {
	return utils.UCC(strings.ReplaceAll(f.Name, ".", "_"))
}

func (i *Index) Validate(registry Registry, obj *Object) error {
	if i.MongoName != "" && (!obj.HasCollectionType(CollectionTypeMongo) || strings.ContainsRune(i.MongoName, 0)) {
		return fmt.Errorf("invalid mongoName on %s", i.Name)
	}
	if i.EnforceUnique && (!i.Unique || !i.IncludeNull || i.HasNestedFields() || i.StorageOnly() || !obj.HasCollectionType(CollectionTypeMongo)) {
		return fmt.Errorf("enforceUnique is only for flat unique lookups with includeNull")
	}
	if i.Name == "" {
		return fmt.Errorf("index name is required")
	}
	if len(i.Fields) == 0 {
		return fmt.Errorf("index fields are required")
	}
	if err := i.validateMongoOptions(registry, *obj); err != nil {
		return fmt.Errorf("index %s: %w", i.Name, err)
	}
	seen := map[string]bool{}
	for iField, field := range i.Fields {
		if !i.StorageOnly() && i.Unique && i.HasNestedFields() {
			if _, err := ResolveIndexField(registry, *obj, field.Name); err != nil {
				return fmt.Errorf("nested unique index %s: %w", i.Name, err)
			}
			if seen[field.FormatSortParam()] { return fmt.Errorf("duplicate or colliding nested index key: %s", field.Name) }
			seen[field.FormatSortParam()] = true
		} else if !i.StorageOnly() {
			if err := validateIndexField(strings.Split(field.Name, "."), registry, *obj); err != nil {
				return fmt.Errorf("index field %s is invalid: %w", field.Name, err)
			}
		}
		if field.Order < 0 {
			field.Order = -1
		} else {
			field.Order = 1
		}
		i.Fields[iField] = field
	}
	return nil
}

func validateIndexField(namePath []string, registry Registry, obj Object) error {
	if len(namePath) == 0 {
		return fmt.Errorf("index field name is required")
	}
	fieldName := namePath[0]
	if len(namePath) == 1 {
		if _, ok := obj.fieldMap[fieldName]; !ok {
			return fmt.Errorf("field %s.%s is not defined", obj.Name, fieldName)
		}
		return nil
	}

	field, ok := obj.GetField(fieldName)
	if !ok {
		return fmt.Errorf("field %s.%s is not defined", obj.Name, fieldName)
	}

	rootType, _, _ := field.ResolveRootType(registry)
	nextObj, ok := registry.Get(rootType)
	if !ok {
		return fmt.Errorf("field %s.%s of type %s is not a valid reference", obj.Name, fieldName, field.Type)
	}

	return validateIndexField(namePath[1:], registry, nextObj)
}
