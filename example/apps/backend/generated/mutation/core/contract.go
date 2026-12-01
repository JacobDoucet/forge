package mutation

import (
	"fmt"
	"reflect"
	"strings"
	"time"
)

type Kind string

const (
	Set                  Kind = "set"
	SetProjected         Kind = "set_projected"
	Unset                Kind = "unset"
	AddToSet             Kind = "add_to_set"
	Remove               Kind = "remove"
	Append               Kind = "append"
	ReplaceArray         Kind = "replace_array"
	AppendOriginal       Kind = "append_original"
	AddToSetWithOriginal Kind = "add_to_set_with_original"
	Max                  Kind = "max"
	Min                  Kind = "min"
	Increment            Kind = "increment"
	SetIf                Kind = "set_if"
	Eq                   Kind = "eq"
	Ne                   Kind = "ne"
	Gt                   Kind = "gt"
	Gte                  Kind = "gte"
	Lt                   Kind = "lt"
	Lte                  Kind = "lte"
	In                   Kind = "in"
	NotIn                Kind = "not_in"
	Exists               Kind = "exists"
	IsMissing            Kind = "missing"
	IsNull               Kind = "null"
	IsArray              Kind = "is_array"
	Contains             Kind = "contains"
	LengthEq             Kind = "length_eq"
	LengthLt             Kind = "length_lt"
	LengthLte            Kind = "length_lte"
	LengthGt             Kind = "length_gt"
	LengthGte            Kind = "length_gte"
	IsEmptyObject        Kind = "empty_object"
	AndKind              Kind = "and"
	OrKind               Kind = "or"
	NotKind              Kind = "not"
)

// FieldSpec is generated metadata. The executor must resolve every node
// against its own canonical schema, never trust caller-supplied metadata.
// Shape describes known persisted children. Unknown fields are preserved by
// original-value copies; their presence is not a reason to reject a record.
type Shape struct {
	Type string
	// EnumValues includes canonical persisted values and optional legacy zero.
	EnumValues []any
	Children   []ShapeChild
	Element    *Shape
}
type ShapeChild struct {
	Name     string
	Required bool
	Shape    Shape
}

type FieldSpec struct {
	Model, Name, Path                 string
	Array, Object, Writable, Required bool
	// Protected prohibits writes to this path and every ancestor/descendant.
	Protected bool
	// Authority marks a protected field (or a descendant of one) that an
	// explicitly opted-in authority request may write. It never relaxes
	// Protected for ordinary requests.
	Authority bool
	// Revision marks the integer compare-and-set token of an authority model.
	// It is only ever advanced by the executor, never assigned by a caller.
	Revision bool
	// TypeKey identifies the canonical schema type, including object/ref identity.
	TypeKey string
	// BSONType describes the scalar or array element's persisted type.
	BSONType string
	// ElementShape describes the scalar or array element, including nested fields.
	ElementShape     Shape
	Ordered, Numeric bool
	Encode           func(any) (any, error)
	EncodeProjected  func(any, any) (any, error)
	// ValidateWrite is separate from encoding: comparison with a persisted zero
	// object must not be rejected by required-field validation.
	ValidateWrite func(any) error
}

type Field[T any] struct{ spec FieldSpec }
type ArrayField[T any] struct{ spec FieldSpec }

// Constructors are intended for generated descriptors. Executors revalidate
// field identity, operand type and permitted operations against their schema.
func NewField[T any](s FieldSpec) Field[T]           { return Field[T]{s} }
func NewArrayField[T any](s FieldSpec) ArrayField[T] { return ArrayField[T]{s} }

type Predicate struct {
	kind         Kind
	model, field string
	values       []any
	children     []Predicate
}
type Operation struct {
	kind                     Kind
	model, field             string
	value                    any
	projection               any
	condition                Predicate
	sourceModel, sourceField string
}

func (p Predicate) Kind() Kind                    { return p.kind }
func (p Predicate) Model() string                 { return p.model }
func (p Predicate) Field() string                 { return p.field }
func (p Predicate) Values() []any                 { return append([]any(nil), p.values...) }
func (p Predicate) Children() []Predicate         { return append([]Predicate(nil), p.children...) }
func (o Operation) Kind() Kind                    { return o.kind }
func (o Operation) Model() string                 { return o.model }
func (o Operation) Field() string                 { return o.field }
func (o Operation) Value() any                    { return o.value }
func (o Operation) Projection() any               { return o.projection }
func (o Operation) Condition() Predicate          { return o.condition }
func (o Operation) Source() (model, field string) { return o.sourceModel, o.sourceField }

func pred(s FieldSpec, k Kind, v ...any) Predicate {
	return Predicate{kind: k, model: s.Model, field: s.Name, values: append([]any(nil), v...)}
}
func op(s FieldSpec, k Kind, v any, p Predicate) Operation {
	return Operation{kind: k, model: s.Model, field: s.Name, value: v, condition: p}
}
func vals[T any](vs []T) []any {
	r := make([]any, len(vs))
	for i, v := range vs {
		r[i] = v
	}
	return r
}

func (f Field[T]) Eq(v T) Predicate         { return pred(f.spec, Eq, v) }
func (f Field[T]) Ne(v T) Predicate         { return pred(f.spec, Ne, v) }
func (f Field[T]) Gt(v T) Predicate         { return pred(f.spec, Gt, v) }
func (f Field[T]) Gte(v T) Predicate        { return pred(f.spec, Gte, v) }
func (f Field[T]) Lt(v T) Predicate         { return pred(f.spec, Lt, v) }
func (f Field[T]) Lte(v T) Predicate        { return pred(f.spec, Lte, v) }
func (f Field[T]) In(v ...T) Predicate      { return pred(f.spec, In, vals(v)...) }
func (f Field[T]) NotIn(v ...T) Predicate   { return pred(f.spec, NotIn, vals(v)...) }
func (f Field[T]) Exists() Predicate        { return pred(f.spec, Exists) }
func (f Field[T]) IsMissing() Predicate     { return pred(f.spec, IsMissing) }
func (f Field[T]) IsNull() Predicate        { return pred(f.spec, IsNull) }
func (f Field[T]) IsEmptyObject() Predicate { return pred(f.spec, IsEmptyObject) }
func (f Field[T]) Set(v T) Operation        { return op(f.spec, Set, v, Predicate{}) }

// ProjectedSet is used by generated type-specific helpers. The canonical
// schema checks the model and projection types, not caller-supplied encoders.
func ProjectedSet[T, P any](f Field[T], v T, p P) Operation {
	o := op(f.spec, SetProjected, v, Predicate{})
	o.projection = p
	return o
}
func (f Field[T]) SetIf(p Predicate, v T) Operation { return op(f.spec, SetIf, v, p) }
func (f Field[T]) Unset() Operation                 { return op(f.spec, Unset, nil, Predicate{}) }
func (f Field[T]) Max(v T) Operation                { return op(f.spec, Max, v, Predicate{}) }
func (f Field[T]) Min(v T) Operation                { return op(f.spec, Min, v, Predicate{}) }
func (f Field[T]) Increment(v T) Operation          { return op(f.spec, Increment, v, Predicate{}) }

func (f ArrayField[T]) Exists() Predicate         { return pred(f.spec, Exists) }
func (f ArrayField[T]) IsMissing() Predicate      { return pred(f.spec, IsMissing) }
func (f ArrayField[T]) IsNull() Predicate         { return pred(f.spec, IsNull) }
func (f ArrayField[T]) IsArray() Predicate        { return pred(f.spec, IsArray) }
func (f ArrayField[T]) Contains(v T) Predicate    { return pred(f.spec, Contains, v) }
func (f ArrayField[T]) LengthEq(n int) Predicate  { return pred(f.spec, LengthEq, n) }
func (f ArrayField[T]) LengthLt(n int) Predicate  { return pred(f.spec, LengthLt, n) }
func (f ArrayField[T]) LengthLte(n int) Predicate { return pred(f.spec, LengthLte, n) }
func (f ArrayField[T]) LengthGt(n int) Predicate  { return pred(f.spec, LengthGt, n) }
func (f ArrayField[T]) LengthGte(n int) Predicate { return pred(f.spec, LengthGte, n) }

// Append is non-idempotent. Use an atomic Where guard for retryable workflows.
// Replace explicitly replaces the array; callers must provide a CAS predicate
// when replacement depends on existing state.
func (f ArrayField[T]) Replace(v ...T) Operation {
	return op(f.spec, ReplaceArray, vals(v), Predicate{})
}
func (f ArrayField[T]) Append(v T) Operation { return op(f.spec, Append, v, Predicate{}) }

// AppendOriginal refers to the original persisted value, not a caller snapshot.
// It is only valid for compatible structured object fields.
func (f ArrayField[T]) AppendOriginal(source Field[T]) Operation {
	o := op(f.spec, AppendOriginal, nil, Predicate{})
	o.sourceModel = source.spec.Model
	o.sourceField = source.spec.Name
	return o
}

// AddToSetWithOriginal retains a nonzero original scalar and adds v in
// one operation, without replacing unrelated elements. Missing/null/zero
// sources are ignored; malformed persisted sources reject the write.
func (f ArrayField[T]) AddToSetWithOriginal(source Field[T], v T) Operation {
	o := op(f.spec, AddToSetWithOriginal, v, Predicate{})
	o.sourceModel = source.spec.Model
	o.sourceField = source.spec.Name
	return o
}
func (f ArrayField[T]) AddToSet(v T) Operation { return op(f.spec, AddToSet, v, Predicate{}) }
func (f ArrayField[T]) Remove(v T) Operation   { return op(f.spec, Remove, v, Predicate{}) }
func (f ArrayField[T]) Unset() Operation       { return op(f.spec, Unset, nil, Predicate{}) }
func And(p ...Predicate) Predicate {
	return Predicate{kind: AndKind, children: append([]Predicate(nil), p...)}
}
func Or(p ...Predicate) Predicate {
	return Predicate{kind: OrKind, children: append([]Predicate(nil), p...)}
}
func Not(p Predicate) Predicate      { return Predicate{kind: NotKind, children: []Predicate{p}} }
func New(o ...Operation) []Operation { return append([]Operation(nil), o...) }

type Request struct {
	ID         string
	Where      *Predicate
	Operations []Operation
	// Authority switches the request to authority mode: only authority fields
	// may be targeted and the document's revision must equal ExpectedRevision.
	// The revision is advanced in the same atomic update.
	Authority *Authority
}

// Authority is the compare-and-set precondition of an authority request.
type Authority struct {
	ExpectedRevision int64
}

func Where(p Predicate) *Predicate { return &p }

// Schema is created by generated code, not supplied by mutation callers.
type Schema map[string]FieldSpec

func invalid(s string) error { return fmt.Errorf("%w: %s", ErrInvalid, s) }
func validPath(path string) bool {
	if path == "" || strings.ContainsAny(path, "$\x00") {
		return false
	}
	for _, segment := range strings.Split(path, ".") {
		if segment == "" {
			return false
		}
	}
	return true
}
func overlaps(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+".") || strings.HasPrefix(b, a+".")
}
func (s Schema) resolve(model, name string) (FieldSpec, error) {
	f, ok := s[name]
	if !ok || model == "" || f.Model != model || f.Name != name || !validPath(f.Path) {
		return FieldSpec{}, invalid("unknown field or model")
	}
	// Only explicit, persisted object ancestors may be traversed.
	for parent := f.Path; strings.Contains(parent, "."); {
		parent = parent[:strings.LastIndex(parent, ".")]
		found := false
		for _, candidate := range s {
			if candidate.Model == model && candidate.Path == parent && candidate.Object && !candidate.Array {
				found = true
				break
			}
		}
		if !found {
			return FieldSpec{}, invalid("invalid object ancestor: " + parent)
		}
	}
	return f, nil
}
func (s Schema) Resolve(model, name string) (FieldSpec, error) { return s.resolve(model, name) }

// AuthorityRevision returns the single revision token of an authority model.
func (s Schema) AuthorityRevision(model string) (FieldSpec, error) {
	var found []FieldSpec
	for _, f := range s {
		if f.Model == model && f.Revision {
			found = append(found, f)
		}
	}
	if len(found) != 1 {
		return FieldSpec{}, invalid("model has no unique authority revision")
	}
	f := found[0]
	if !f.Numeric || f.Array || f.Object || f.Authority || strings.Contains(f.Path, ".") || f.BSONType == "" || !f.Protected {
		return FieldSpec{}, invalid("invalid authority revision field")
	}
	return f, nil
}
func (s Schema) Validate(r Request) error {
	if r.ID == "" || len(r.Operations) == 0 || len(r.Operations) > 64 {
		return invalid("ID and 1..64 operations required")
	}
	auth := r.Authority != nil
	if auth {
		if r.Authority.ExpectedRevision < 0 {
			return invalid("expected revision must not be negative")
		}
		if _, err := s.AuthorityRevision(r.Operations[0].model); err != nil {
			return err
		}
	}
	budget := 512
	if r.Where != nil {
		if err := s.validatePredicate(*r.Where, 0, &budget); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, o := range r.Operations {
		f, err := s.resolve(o.model, o.field)
		if err != nil {
			return err
		}
		if auth {
			// Authority requests may only change opted-in authority fields; the
			// revision is advanced by the executor and cannot be assigned.
			if f.Revision {
				return invalid("revision is managed by the authority update: " + f.Name)
			}
			if !f.Authority {
				return invalid("not an authority field: " + f.Name)
			}
		} else if !f.Writable || f.Protected {
			return invalid("immutable target: " + f.Name)
		}
		for path := range seen {
			if overlaps(path, f.Path) {
				return invalid("overlapping target: " + f.Name)
			}
		}
		for _, other := range s {
			if other.Model == f.Model && other.Protected && !(auth && other.Authority) && overlaps(other.Path, f.Path) {
				return invalid("protected path: " + f.Name)
			}
		}
		seen[f.Path] = true
		switch o.kind {
		case Unset:
			if f.Required {
				return invalid("required field cannot be unset")
			}
			continue
		case AppendOriginal:
			if !f.Array || !f.Object || f.TypeKey == "" {
				return invalid("original append requires structured array")
			}
			src, err := s.resolve(o.sourceModel, o.sourceField)
			if err != nil {
				return err
			}
			if src.Model != f.Model || src.Array || !src.Object || src.TypeKey != f.TypeKey || overlaps(src.Path, f.Path) {
				return invalid("incompatible original field")
			}
			continue
		case AddToSetWithOriginal:
			if !f.Array || f.Object || f.BSONType != "string" {
				return invalid("original union requires a string array")
			}
			src, err := s.resolve(o.sourceModel, o.sourceField)
			if err != nil {
				return err
			}
			if src.Model != f.Model || src.Array || src.Object || src.TypeKey != f.TypeKey || src.BSONType != "string" || overlaps(src.Path, f.Path) {
				return invalid("incompatible original scalar")
			}
		case ReplaceArray:
			if !f.Array {
				return invalid("array replacement on scalar")
			}
			values, ok := o.value.([]any)
			if !ok || len(values) > 10000 || (f.Required && len(values) == 0) {
				return invalid("invalid array replacement")
			}
			if f.Encode == nil {
				return invalid("missing field encoder")
			}
			for _, v := range values {
				if _, err = f.Encode(v); err != nil {
					return invalid(f.Name + ": " + err.Error())
				}
				if f.ValidateWrite != nil {
					if err = f.ValidateWrite(v); err != nil {
						return invalid(f.Name + ": " + err.Error())
					}
				}
			}
			continue
		case AddToSet, Remove, Append:
			if !f.Array {
				return invalid("array operation on scalar")
			}
		case SetProjected:
			if f.Array || !f.Object || f.EncodeProjected == nil {
				return invalid("projected assignment requires structured scalar")
			}
			if _, err = f.EncodeProjected(o.value, o.projection); err != nil {
				return invalid(f.Name + ": " + err.Error())
			}
			continue
		case Set, SetIf:
			if f.Array {
				return invalid("scalar assignment on array")
			}
			if o.kind == SetIf {
				if err := s.validatePredicate(o.condition, 0, &budget); err != nil {
					return err
				}
			}
		case Max, Min:
			if f.Array || f.Object || !f.Ordered {
				return invalid("unordered target")
			}
		case Increment:
			if f.Array || f.Object || !f.Numeric {
				return invalid("nonnumeric target")
			}
		default:
			return invalid("unsupported operation")
		}
		if f.Encode == nil {
			return invalid("missing field encoder")
		}
		if _, err = f.Encode(o.value); err != nil {
			return invalid(f.Name + ": " + err.Error())
		}
		if f.ValidateWrite != nil && o.kind != Remove {
			if err = f.ValidateWrite(o.value); err != nil {
				return invalid(f.Name + ": " + err.Error())
			}
		}
	}
	return nil
}
func (s Schema) validatePredicate(p Predicate, depth int, budget *int) error {
	*budget = *budget - 1
	if depth > 16 || *budget < 0 {
		return invalid("predicate complexity exceeded")
	}
	switch p.kind {
	case AndKind, OrKind, NotKind:
		if len(p.children) == 0 || (p.kind == NotKind && len(p.children) != 1) {
			return invalid("invalid logical group")
		}
		for _, c := range p.children {
			if err := s.validatePredicate(c, depth+1, budget); err != nil {
				return err
			}
		}
		return nil
	}
	f, err := s.resolve(p.model, p.field)
	if err != nil {
		return err
	}
	switch p.kind {
	case Exists, IsMissing, IsNull:
		return nil
	case IsArray:
		if f.Array {
			return nil
		}
	case IsEmptyObject:
		if f.Object && !f.Array {
			return nil
		}
	case LengthEq, LengthLt, LengthLte, LengthGt, LengthGte:
		if f.Array && len(p.values) == 1 {
			if n, ok := p.values[0].(int); ok && n >= 0 {
				return nil
			}
		}
	case Contains:
		if !f.Array {
			return invalid("contains requires array")
		}
	case Eq, Ne, In, NotIn:
		if f.Array {
			return invalid("scalar predicate on array")
		}
	case Gt, Gte, Lt, Lte:
		if f.Array || f.Object || !f.Ordered {
			return invalid("unordered predicate")
		}
	default:
		return invalid("unknown predicate")
	}
	switch p.kind {
	case IsArray, IsEmptyObject, LengthEq, LengthLt, LengthLte, LengthGt, LengthGte:
		return invalid("invalid shape predicate")
	}
	if len(p.values) == 0 || len(p.values) > 256 || (p.kind != In && p.kind != NotIn && len(p.values) != 1) {
		return invalid("invalid operand count")
	}
	if f.Encode == nil {
		return invalid("missing encoder")
	}
	for _, v := range p.values {
		if _, err := f.Encode(v); err != nil {
			return invalid(f.Name + ": " + err.Error())
		}
	}
	return nil
}

// EncodeScalar checks exact generated Go type and normalizes timestamp precision.
func EncodeScalar[T any](v any) (any, error) {
	x, ok := v.(T)
	if !ok {
		return nil, invalid("operand type mismatch")
	}
	if t, ok := any(x).(time.Time); ok {
		return t.UTC().Truncate(time.Millisecond), nil
	}
	if reflect.ValueOf(x).Kind() == reflect.Invalid {
		return nil, invalid("nil operand")
	}
	return x, nil
}
