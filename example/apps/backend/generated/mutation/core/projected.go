package mutation

import (
	"fmt"
	"reflect"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/bsontype"
)

// ValidateProjectedRecord validates the actual generated BSON, rather than
// fields deliberately excluded from a whole-value replacement.
func ValidateProjectedRecord(record any, shape Shape) error {
	raw, err := bson.Marshal(record)
	if err != nil {
		return err
	}
	return validateProjectedValue(bson.RawValue{Type: bsontype.EmbeddedDocument, Value: raw}, shape, true, 0)
}
func validateProjectedValue(v bson.RawValue, s Shape, required bool, depth int) error {
	if depth > 32 {
		return invalid("projected shape too deep")
	}
	if v.Type == bsontype.Null || v.Type == 0 {
		if required {
			return invalid("missing required projected value")
		}
		return nil
	}
	switch s.Type {
	case "object":
		doc, ok := v.DocumentOK()
		if !ok {
			return invalid("expected projected object")
		}
		for _, child := range s.Children {
			if err := validateProjectedValue(doc.Lookup(child.Name), child.Shape, child.Required, depth+1); err != nil {
				return fmt.Errorf("%s: %w", child.Name, err)
			}
		}
	case "array":
		arr, ok := v.ArrayOK()
		if !ok || s.Element == nil {
			return invalid("expected projected array")
		}
		values, err := arr.Values()
		if err != nil {
			return err
		}
		if required && len(values) == 0 {
			return invalid("required projected array is empty")
		}
		for _, value := range values {
			if err := validateProjectedValue(value, *s.Element, false, depth+1); err != nil {
				return err
			}
		}
	case "map":
		doc, ok := v.DocumentOK()
		if !ok || s.Element == nil {
			return invalid("expected projected map")
		}
		values, err := doc.Elements()
		if err != nil {
			return err
		}
		if required && len(values) == 0 {
			return invalid("required projected map is empty")
		}
		for _, value := range values {
			if err := validateProjectedValue(value.Value(), *s.Element, false, depth+1); err != nil {
				return err
			}
		}
	case "string":
		x, ok := v.StringValueOK()
		if !ok || required && len(s.EnumValues) == 0 && x == "" {
			return invalid("invalid projected string")
		}
	case "objectId":
		if _, ok := v.ObjectIDOK(); !ok {
			return invalid("invalid projected reference")
		}
	case "bool":
		if v.Type != bsontype.Boolean {
			return invalid("invalid projected boolean")
		}
	case "date":
		if v.Type != bsontype.DateTime {
			return invalid("invalid projected timestamp")
		}
	case "integer":
		if v.Type != bsontype.Int32 && v.Type != bsontype.Int64 {
			return invalid("invalid projected integer")
		}
	case "int":
		if v.Type != bsontype.Int32 {
			return invalid("invalid projected int32")
		}
	default:
		return invalid("unsupported projected field")
	}
	if len(s.EnumValues) > 0 {
		for _, allowed := range s.EnumValues {
			if v.Type == bsontype.String {
				if x, ok := allowed.(string); ok && x == v.StringValue() {
					return nil
				}
			} else {
				x := reflect.ValueOf(allowed)
				if x.IsValid() && (x.Kind() == reflect.Int || x.Kind() == reflect.Int32 || x.Kind() == reflect.Int64) {
					if v.Type == bsontype.Int32 && int64(v.Int32()) == x.Int() || v.Type == bsontype.Int64 && v.Int64() == x.Int() {
						return nil
					}
				}
			}
		}
		return invalid("invalid projected enum")
	}
	return nil
}
