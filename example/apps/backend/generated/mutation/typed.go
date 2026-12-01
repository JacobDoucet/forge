// Package mutation is the model-scoped public mutation API. The core package
// is a trusted lowering/validation boundary, not a client-facing API.
package mutation

import core "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/core"

type Result = core.Result
type Outcome = core.Outcome
type PostCommitError = core.PostCommitError

const (
	OutcomeModified   = core.OutcomeModified
	OutcomeUnchanged  = core.OutcomeUnchanged
	OutcomeNotMatched = core.OutcomeNotMatched
	OutcomeConflict   = core.OutcomeConflict
	OutcomeNotFound   = core.OutcomeNotFound
	OutcomeUnknown    = core.OutcomeUnknown
	OutcomeRejected   = core.OutcomeRejected
)

var (
	ErrInvalid        = core.ErrInvalid
	ErrUnauthorized   = core.ErrUnauthorized
	ErrUnsupported    = core.ErrUnsupported
	ErrUnknownOutcome = core.ErrUnknownOutcome
)

// The phantom member is part of the type, preventing conversion between
// different model instantiations even when their underlying AST is identical.
type Predicate[M any] struct {
	raw core.Predicate
	_   [0]*M
}
type Operation[M any] struct {
	raw core.Operation
	_   [0]*M
}
type Request[M any] struct {
	ID         string
	Where      *Predicate[M]
	Operations []Operation[M]
}

func (r Request[M]) Lower() core.Request {
	out := core.Request{ID: r.ID, Operations: make([]core.Operation, len(r.Operations))}
	for i, o := range r.Operations {
		out.Operations[i] = o.raw
	}
	if r.Where != nil {
		p := r.Where.raw
		out.Where = &p
	}
	return out
}

// Authority is a phantom model marker for opted-in authority fields. Operations
// built from authority descriptors have type Operation[Authority[M]], so they
// can only be placed in an AuthorityRequest[M] and never in a plain Request[M].
type Authority[M any] struct{}

// AuthorityRequest is a conditional, atomic update of authority fields. The
// document revision must equal ExpectedRevision and is advanced by the same
// single-document write. Where may add further conditions on the original
// document using read descriptors.
type AuthorityRequest[M any] struct {
	ID               string
	ExpectedRevision int64
	Where            *Predicate[M]
	Operations       []Operation[Authority[M]]
}

func (r AuthorityRequest[M]) Lower() core.Request {
	out := core.Request{ID: r.ID, Operations: make([]core.Operation, len(r.Operations)), Authority: &core.Authority{ExpectedRevision: r.ExpectedRevision}}
	for i, o := range r.Operations {
		out.Operations[i] = o.raw
	}
	if r.Where != nil {
		p := r.Where.raw
		out.Where = &p
	}
	return out
}
func (o Operation[M]) Kind() core.Kind              { return o.raw.Kind() }
func New[M any](ops ...Operation[M]) []Operation[M] { return append([]Operation[M](nil), ops...) }
func Where[M any](p Predicate[M]) *Predicate[M]     { return &p }
func And[M any](p ...Predicate[M]) Predicate[M] {
	return Predicate[M]{raw: core.And(lowerPredicates(p)...)}
}
func Or[M any](p ...Predicate[M]) Predicate[M] {
	return Predicate[M]{raw: core.Or(lowerPredicates(p)...)}
}
func Not[M any](p Predicate[M]) Predicate[M] { return Predicate[M]{raw: core.Not(p.raw)} }
func lowerPredicates[M any](p []Predicate[M]) []core.Predicate {
	out := make([]core.Predicate, len(p))
	for i, v := range p {
		out[i] = v.raw
	}
	return out
}

// Constructors are for generated field descriptors. Canonical schema
// validation remains mandatory for manually constructed descriptors.
type ReadScalarField[M, T any] struct {
	raw core.Field[T]
	_   [0]*M
}

func NewReadScalarField[M, T any](s core.FieldSpec) ReadScalarField[M, T] {
	return ReadScalarField[M, T]{raw: core.NewField[T](s)}
}
func (f ReadScalarField[M, T]) scalarSource() ReadScalarField[M, T] { return f }

type scalarSource[M, T any] interface{ scalarSource() ReadScalarField[M, T] }

func (f ReadScalarField[M, T]) Eq(v T) Predicate[M]    { return Predicate[M]{raw: f.raw.Eq(v)} }
func (f ReadScalarField[M, T]) Ne(v T) Predicate[M]    { return Predicate[M]{raw: f.raw.Ne(v)} }
func (f ReadScalarField[M, T]) In(v ...T) Predicate[M] { return Predicate[M]{raw: f.raw.In(v...)} }
func (f ReadScalarField[M, T]) NotIn(v ...T) Predicate[M] {
	return Predicate[M]{raw: f.raw.NotIn(v...)}
}
func (f ReadScalarField[M, T]) Exists() Predicate[M]    { return Predicate[M]{raw: f.raw.Exists()} }
func (f ReadScalarField[M, T]) IsMissing() Predicate[M] { return Predicate[M]{raw: f.raw.IsMissing()} }
func (f ReadScalarField[M, T]) IsNull() Predicate[M]    { return Predicate[M]{raw: f.raw.IsNull()} }

type ReadOrderedField[M, T any] struct{ ReadScalarField[M, T] }

func NewReadOrderedField[M, T any](s core.FieldSpec) ReadOrderedField[M, T] {
	return ReadOrderedField[M, T]{NewReadScalarField[M, T](s)}
}
func (f ReadOrderedField[M, T]) Gt(v T) Predicate[M]  { return Predicate[M]{raw: f.raw.Gt(v)} }
func (f ReadOrderedField[M, T]) Gte(v T) Predicate[M] { return Predicate[M]{raw: f.raw.Gte(v)} }
func (f ReadOrderedField[M, T]) Lt(v T) Predicate[M]  { return Predicate[M]{raw: f.raw.Lt(v)} }
func (f ReadOrderedField[M, T]) Lte(v T) Predicate[M] { return Predicate[M]{raw: f.raw.Lte(v)} }

type ReadObjectField[M, T any] struct{ ReadScalarField[M, T] }

func NewReadObjectField[M, T any](s core.FieldSpec) ReadObjectField[M, T] {
	return ReadObjectField[M, T]{NewReadScalarField[M, T](s)}
}
func (f ReadObjectField[M, T]) IsEmptyObject() Predicate[M] {
	return Predicate[M]{raw: f.raw.IsEmptyObject()}
}
func (f ReadObjectField[M, T]) objectSource() ReadObjectField[M, T] { return f }

type objectSource[M, T any] interface{ objectSource() ReadObjectField[M, T] }
type ScalarField[M, T any] struct{ ReadScalarField[M, T] }

func NewScalarField[M, T any](s core.FieldSpec) ScalarField[M, T] {
	return ScalarField[M, T]{NewReadScalarField[M, T](s)}
}

type OrderedField[M, T any] struct{ ReadOrderedField[M, T] }

func NewOrderedField[M, T any](s core.FieldSpec) OrderedField[M, T] {
	return OrderedField[M, T]{NewReadOrderedField[M, T](s)}
}

type Integer interface{ ~int | ~int32 | ~int64 }
type NumericField[M any, T Integer] struct{ OrderedField[M, T] }

func NewNumericField[M any, T Integer](s core.FieldSpec) NumericField[M, T] {
	return NumericField[M, T]{NewOrderedField[M, T](s)}
}
func (f NumericField[M, T]) Increment(v T) Operation[M] { return Operation[M]{raw: f.raw.Increment(v)} }

type ObjectField[M, T, P any] struct {
	ReadObjectField[M, T]
	_ [0]*P
}

func NewObjectField[M, T, P any](s core.FieldSpec) ObjectField[M, T, P] {
	return ObjectField[M, T, P]{ReadObjectField: NewReadObjectField[M, T](s)}
}
func (f ObjectField[M, T, P]) SetProjected(v T, p P) Operation[M] {
	return Operation[M]{raw: core.ProjectedSet(f.raw, v, p)}
}
func (f ScalarField[M, T]) Set(v T) Operation[M] { return Operation[M]{raw: f.raw.Set(v)} }
func (f ScalarField[M, T]) SetIf(p Predicate[M], v T) Operation[M] {
	return Operation[M]{raw: f.raw.SetIf(p.raw, v)}
}
func (f OrderedField[M, T]) Set(v T) Operation[M] { return Operation[M]{raw: f.raw.Set(v)} }
func (f OrderedField[M, T]) SetIf(p Predicate[M], v T) Operation[M] {
	return Operation[M]{raw: f.raw.SetIf(p.raw, v)}
}
func (f ObjectField[M, T, P]) Set(v T) Operation[M] { return Operation[M]{raw: f.raw.Set(v)} }
func (f ObjectField[M, T, P]) SetIf(p Predicate[M], v T) Operation[M] {
	return Operation[M]{raw: f.raw.SetIf(p.raw, v)}
}
func (f OrderedField[M, T]) Min(v T) Operation[M] { return Operation[M]{raw: f.raw.Min(v)} }
func (f OrderedField[M, T]) Max(v T) Operation[M] { return Operation[M]{raw: f.raw.Max(v)} }

type ReadArrayField[M, T any] struct {
	raw core.ArrayField[T]
	_   [0]*M
}

func NewReadArrayField[M, T any](s core.FieldSpec) ReadArrayField[M, T] {
	return ReadArrayField[M, T]{raw: core.NewArrayField[T](s)}
}
func (f ReadArrayField[M, T]) Exists() Predicate[M]      { return Predicate[M]{raw: f.raw.Exists()} }
func (f ReadArrayField[M, T]) IsMissing() Predicate[M]   { return Predicate[M]{raw: f.raw.IsMissing()} }
func (f ReadArrayField[M, T]) IsNull() Predicate[M]      { return Predicate[M]{raw: f.raw.IsNull()} }
func (f ReadArrayField[M, T]) IsArray() Predicate[M]     { return Predicate[M]{raw: f.raw.IsArray()} }
func (f ReadArrayField[M, T]) Contains(v T) Predicate[M] { return Predicate[M]{raw: f.raw.Contains(v)} }
func (f ReadArrayField[M, T]) LengthEq(n int) Predicate[M] {
	return Predicate[M]{raw: f.raw.LengthEq(n)}
}
func (f ReadArrayField[M, T]) LengthLt(n int) Predicate[M] {
	return Predicate[M]{raw: f.raw.LengthLt(n)}
}
func (f ReadArrayField[M, T]) LengthLte(n int) Predicate[M] {
	return Predicate[M]{raw: f.raw.LengthLte(n)}
}
func (f ReadArrayField[M, T]) LengthGt(n int) Predicate[M] {
	return Predicate[M]{raw: f.raw.LengthGt(n)}
}
func (f ReadArrayField[M, T]) LengthGte(n int) Predicate[M] {
	return Predicate[M]{raw: f.raw.LengthGte(n)}
}

type ArrayField[M, T any] struct{ ReadArrayField[M, T] }

func NewArrayField[M, T any](s core.FieldSpec) ArrayField[M, T] {
	return ArrayField[M, T]{NewReadArrayField[M, T](s)}
}
func (f ArrayField[M, T]) Append(v T) Operation[M]     { return Operation[M]{raw: f.raw.Append(v)} }
func (f ArrayField[M, T]) AddToSet(v T) Operation[M]   { return Operation[M]{raw: f.raw.AddToSet(v)} }
func (f ArrayField[M, T]) Remove(v T) Operation[M]     { return Operation[M]{raw: f.raw.Remove(v)} }
func (f ArrayField[M, T]) Replace(v ...T) Operation[M] { return Operation[M]{raw: f.raw.Replace(v...)} }

type ObjectArrayField[M, T any] struct{ ArrayField[M, T] }

func NewObjectArrayField[M, T any](s core.FieldSpec) ObjectArrayField[M, T] {
	return ObjectArrayField[M, T]{NewArrayField[M, T](s)}
}
func (f ObjectArrayField[M, T]) AppendOriginal(source objectSource[M, T]) Operation[M] {
	return Operation[M]{raw: f.raw.AppendOriginal(source.objectSource().raw)}
}

type StringArrayField[M, T any] struct{ ArrayField[M, T] }

func NewStringArrayField[M, T any](s core.FieldSpec) StringArrayField[M, T] {
	return StringArrayField[M, T]{NewArrayField[M, T](s)}
}
func (f StringArrayField[M, T]) AddToSetWithOriginal(source scalarSource[M, T], v T) Operation[M] {
	return Operation[M]{raw: f.raw.AddToSetWithOriginal(source.scalarSource().raw, v)}
}

type OptionalScalarField[M, T any] struct{ ScalarField[M, T] }

func NewOptionalScalarField[M, T any](s core.FieldSpec) OptionalScalarField[M, T] {
	return OptionalScalarField[M, T]{NewScalarField[M, T](s)}
}
func (f OptionalScalarField[M, T]) Unset() Operation[M] { return Operation[M]{raw: f.raw.Unset()} }

type OptionalOrderedField[M, T any] struct{ OrderedField[M, T] }

func NewOptionalOrderedField[M, T any](s core.FieldSpec) OptionalOrderedField[M, T] {
	return OptionalOrderedField[M, T]{NewOrderedField[M, T](s)}
}
func (f OptionalOrderedField[M, T]) Unset() Operation[M] { return Operation[M]{raw: f.raw.Unset()} }

type OptionalNumericField[M any, T Integer] struct{ NumericField[M, T] }

func NewOptionalNumericField[M any, T Integer](s core.FieldSpec) OptionalNumericField[M, T] {
	return OptionalNumericField[M, T]{NewNumericField[M, T](s)}
}
func (f OptionalNumericField[M, T]) Unset() Operation[M] { return Operation[M]{raw: f.raw.Unset()} }

type OptionalObjectField[M, T, P any] struct{ ObjectField[M, T, P] }

func NewOptionalObjectField[M, T, P any](s core.FieldSpec) OptionalObjectField[M, T, P] {
	return OptionalObjectField[M, T, P]{NewObjectField[M, T, P](s)}
}
func (f OptionalObjectField[M, T, P]) Unset() Operation[M] { return Operation[M]{raw: f.raw.Unset()} }

type OptionalArrayField[M, T any] struct{ ArrayField[M, T] }

func NewOptionalArrayField[M, T any](s core.FieldSpec) OptionalArrayField[M, T] {
	return OptionalArrayField[M, T]{NewArrayField[M, T](s)}
}
func (f OptionalArrayField[M, T]) Unset() Operation[M] { return Operation[M]{raw: f.raw.Unset()} }

type OptionalObjectArrayField[M, T any] struct{ ObjectArrayField[M, T] }

func NewOptionalObjectArrayField[M, T any](s core.FieldSpec) OptionalObjectArrayField[M, T] {
	return OptionalObjectArrayField[M, T]{NewObjectArrayField[M, T](s)}
}
func (f OptionalObjectArrayField[M, T]) Unset() Operation[M] { return Operation[M]{raw: f.raw.Unset()} }

type OptionalStringArrayField[M, T any] struct{ StringArrayField[M, T] }

func NewOptionalStringArrayField[M, T any](s core.FieldSpec) OptionalStringArrayField[M, T] {
	return OptionalStringArrayField[M, T]{NewStringArrayField[M, T](s)}
}
func (f OptionalStringArrayField[M, T]) Unset() Operation[M] { return Operation[M]{raw: f.raw.Unset()} }
