// Package mongocompiler is the trusted persistence boundary. Application
// callers use generated typed descriptors, not BSON filters or pipelines.
package mongocompiler

import (
	"fmt"
	"strings"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/core"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type Plan struct {
	Filter   bson.D
	Pipeline mongo.Pipeline
	// Changed is an original-state expression used by the audit stage builder.
	Changed any
}

func expr(op string, v any) bson.D      { return bson.D{{Key: op, Value: v}} }
func binary(op string, a, b any) bson.D { return expr(op, bson.A{a, b}) }
func literal(v any) bson.D              { return expr("$literal", v) }
func cond(test, yes, no any) bson.D     { return expr("$cond", bson.A{test, yes, no}) }
func and(v ...any) any {
	if len(v) == 0 {
		return literal(true)
	}
	return expr("$and", bson.A(v))
}
func or(v ...any) any {
	if len(v) == 0 {
		return literal(false)
	}
	return expr("$or", bson.A(v))
}
func not(v any) any              { return expr("$not", bson.A{v}) }
func typ(v any) any              { return expr("$type", v) }
func isType(v any, t string) any { return binary("$eq", typ(v), literal(t)) }
func absent(v any) any           { return or(isType(v, "missing"), isType(v, "null")) }
func compatible(v any, t string) any {
	if t == "integer" {
		return or(isType(v, "int"), isType(v, "long"))
	}
	return isType(v, t)
}
func keep(v any) any         { return cond(isType(v, "missing"), "$$REMOVE", v) }
func arrayOrEmpty(v any) any { return cond(absent(v), literal(bson.A{}), v) }
func changed(old, next any) any {
	// Distinguish missing from null and type changes from numeric equivalence.
	return cond(binary("$ne", typ(old), typ(next)), literal(true),
		cond(isType(old, "missing"), literal(false), binary("$ne", old, next)))
}
func bad(message string) error { return fmt.Errorf("%w: %s", mutation.ErrInvalid, message) }

type compiler struct {
	schema mutation.Schema
	guards []any
}

// Compile validates against the trusted generated schema. The caller of this
// low-level function must conjoin independently generated authorization filters.
func Compile(schema mutation.Schema, r mutation.Request) (Plan, error) {
	if err := schema.Validate(r); err != nil {
		return Plan{}, err
	}
	id, err := primitive.ObjectIDFromHex(r.ID)
	if err != nil {
		return Plan{}, bad("invalid document ID")
	}
	c := compiler{schema: schema}
	if r.Where != nil {
		p, err := c.predicate(*r.Where)
		if err != nil {
			return Plan{}, err
		}
		c.guards = append(c.guards, p)
	}
	var sets bson.D
	var changes []any
	for _, op := range r.Operations {
		f, err := schema.Resolve(op.Model(), op.Field())
		if err != nil {
			return Plan{}, err
		}
		if f.BSONType == "" {
			return Plan{}, bad("missing persisted type for " + f.Name)
		}
		// Require existing object ancestors for nested writes. This prevents
		// dotted assignments from materializing a parent on an otherwise no-op.
		c.guardAncestors(f.Path, true)
		next, guard, err := c.operation(f, op)
		if err != nil {
			return Plan{}, err
		}
		c.guards = append(c.guards, guard)
		sets = append(sets, bson.E{Key: f.Path, Value: next})
		changes = append(changes, changed("$"+f.Path, next))
	}
	if r.Authority != nil {
		// Compare-and-set and advance the revision inside the same single-document
		// update. A missing revision is generation zero. Guards are evaluated on
		// the original document, so a competing writer at the same revision
		// matches at most once.
		rev, err := schema.AuthorityRevision(r.Operations[0].Model())
		if err != nil {
			return Plan{}, err
		}
		v := "$" + rev.Path
		current := cond(isType(v, "missing"), literal(int64(0)), v)
		c.guards = append(c.guards, and(or(isType(v, "missing"), compatible(v, rev.BSONType)), binary("$eq", current, literal(r.Authority.ExpectedRevision))))
		next, guard := increment(rev, v, literal(int64(1)))
		c.guards = append(c.guards, guard)
		sets = append(sets, bson.E{Key: rev.Path, Value: next})
		changes = append(changes, changed(v, next))
	}
	return Plan{
		Filter:   bson.D{{Key: "_id", Value: id}, {Key: "$expr", Value: and(c.guards...)}},
		Pipeline: mongo.Pipeline{expr("$set", sets)},
		Changed:  or(changes...),
	}, nil
}

func (c *compiler) guardAncestors(path string, write bool) {
	for parent := path; strings.Contains(parent, "."); {
		parent = parent[:strings.LastIndex(parent, ".")]
		v := "$" + parent
		g := isType(v, "object")
		if !write {
			g = or(g, absent(v))
		}
		c.guards = append(c.guards, g)
	}
}

func (c *compiler) predicate(p mutation.Predicate) (any, error) {
	switch p.Kind() {
	case mutation.AndKind, mutation.OrKind, mutation.NotKind:
		var children []any
		for _, child := range p.Children() {
			v, err := c.predicate(child)
			if err != nil {
				return nil, err
			}
			children = append(children, v)
		}
		switch p.Kind() {
		case mutation.AndKind:
			return and(children...), nil
		case mutation.OrKind:
			return or(children...), nil
		default:
			return not(children[0]), nil
		}
	}
	f, err := c.schema.Resolve(p.Model(), p.Field())
	if err != nil {
		return nil, err
	}
	if f.BSONType == "" {
		return nil, bad("missing persisted type for " + f.Name)
	}
	c.guardAncestors(f.Path, false)
	v := "$" + f.Path
	c.guards = append(c.guards, fieldShape(v, f))
	switch p.Kind() {
	case mutation.Exists:
		return not(isType(v, "missing")), nil
	case mutation.IsMissing:
		return isType(v, "missing"), nil
	case mutation.IsNull:
		return isType(v, "null"), nil
	case mutation.IsArray:
		return isType(v, "array"), nil
	case mutation.IsEmptyObject:
		return cond(isType(v, "object"), binary("$eq", v, literal(bson.D{})), literal(false)), nil
	case mutation.LengthEq, mutation.LengthLt, mutation.LengthLte, mutation.LengthGt, mutation.LengthGte:
		op := map[mutation.Kind]string{mutation.LengthEq: "$eq", mutation.LengthLt: "$lt", mutation.LengthLte: "$lte", mutation.LengthGt: "$gt", mutation.LengthGte: "$gte"}[p.Kind()]
		return cond(isType(v, "array"), binary(op, expr("$size", v), literal(p.Values()[0])), literal(false)), nil
	}
	var values bson.A
	for _, value := range p.Values() {
		x, err := f.Encode(value)
		if err != nil {
			return nil, err
		}
		values = append(values, x)
	}
	switch p.Kind() {
	case mutation.Contains:
		return cond(isType(v, "array"), binary("$in", literal(values[0]), v), literal(false)), nil
	case mutation.In, mutation.NotIn:
		match := cond(compatible(v, f.BSONType), binary("$in", v, literal(values)), literal(false))
		if p.Kind() == mutation.NotIn {
			return not(match), nil
		}
		return match, nil
	case mutation.Eq, mutation.Ne, mutation.Gt, mutation.Gte, mutation.Lt, mutation.Lte:
		op := map[mutation.Kind]string{mutation.Eq: "$eq", mutation.Ne: "$eq", mutation.Gt: "$gt", mutation.Gte: "$gte", mutation.Lt: "$lt", mutation.Lte: "$lte"}[p.Kind()]
		match := cond(compatible(v, f.BSONType), binary(op, v, literal(values[0])), literal(false))
		if p.Kind() == mutation.Ne {
			return not(match), nil
		}
		return match, nil
	default:
		return nil, bad("unsupported predicate")
	}
}

// shapeMatches validates known children, while preserving unknown BSON fields.
// Every type-sensitive operator is behind a conditional type check.
func shapeMatches(v any, s mutation.Shape) any {
	switch s.Type {
	case "object":
		var children []any
		for _, child := range s.Children {
			value := expr("$getField", bson.D{{Key: "field", Value: literal(child.Name)}, {Key: "input", Value: v}})
			children = append(children, or(absent(value), shapeMatches(value, child.Shape)))
		}
		return cond(isType(v, "object"), and(children...), literal(false))
	case "array", "map":
		if s.Element == nil {
			return literal(false)
		}
		input := v
		item := "$$shapeItem"
		var element any = item
		t := "array"
		if s.Type == "map" {
			t = "object"
			input = expr("$objectToArray", v)
			element = item + ".v"
		}
		elements := expr("$map", bson.D{{Key: "input", Value: input}, {Key: "as", Value: "shapeItem"}, {Key: "in", Value: shapeMatches(element, *s.Element)}})
		return cond(isType(v, t), expr("$allElementsTrue", bson.A{elements}), literal(false))
	case "unsupported", "":
		return literal(false)
	default:
		if len(s.EnumValues) > 0 {
			return cond(compatible(v, s.Type), binary("$in", v, literal(s.EnumValues)), literal(false))
		}
		return compatible(v, s.Type)
	}
}

func elementShape(f mutation.FieldSpec) mutation.Shape {
	if f.ElementShape.Type == "" {
		return mutation.Shape{Type: f.BSONType}
	}
	return f.ElementShape
}
func fieldShape(v any, f mutation.FieldSpec) any {
	s := elementShape(f)
	if f.Array {
		element := s
		s = mutation.Shape{Type: "array", Element: &element}
	}
	return or(absent(v), shapeMatches(v, s))
}

func (c *compiler) operation(f mutation.FieldSpec, o mutation.Operation) (next any, guard any, err error) {
	v := "$" + f.Path
	shape := fieldShape(v, f)
	if o.Kind() == mutation.Unset {
		return "$$REMOVE", shape, nil
	}
	if o.Kind() == mutation.AppendOriginal {
		model, name := o.Source()
		source, err := c.schema.Resolve(model, name)
		if err != nil {
			return nil, nil, err
		}
		c.guardAncestors(source.Path, true)
		sourceValue := "$" + source.Path
		return expr("$concatArrays", bson.A{arrayOrEmpty(v), bson.A{sourceValue}}), and(shape, shapeMatches(sourceValue, elementShape(source))), nil
	}
	if o.Kind() == mutation.SetProjected {
		value, err := f.EncodeProjected(o.Value(), o.Projection())
		if err != nil {
			return nil, nil, err
		}
		return literal(value), shape, nil
	}
	if o.Kind() == mutation.ReplaceArray {
		values := bson.A{}
		for _, v := range o.Value().([]any) {
			encoded, err := f.Encode(v)
			if err != nil {
				return nil, nil, err
			}
			values = append(values, encoded)
		}
		return literal(values), shape, nil
	}
	value, err := f.Encode(o.Value())
	if err != nil {
		return nil, nil, err
	}
	x := literal(value)
	switch o.Kind() {
	case mutation.Set:
		return x, shape, nil
	case mutation.SetIf:
		p, err := c.predicate(o.Condition())
		if err != nil {
			return nil, nil, err
		}
		return cond(p, x, keep(v)), cond(p, shape, literal(true)), nil
	case mutation.Append:
		return expr("$concatArrays", bson.A{arrayOrEmpty(v), bson.A{x}}), shape, nil
	case mutation.AddToSetWithOriginal:
		model, name := o.Source()
		source, err := c.schema.Resolve(model, name)
		if err != nil {
			return nil, nil, err
		}
		c.guardAncestors(source.Path, false)
		original := "$" + source.Path
		base := arrayOrEmpty(v)
		// Both original and new values are evaluated against the same document.
		// Append only absent values, preserving existing order and duplicates.
		addOriginal := cond(and(isType(original, "string"), binary("$ne", original, literal(""))),
			cond(binary("$in", original, base), base, expr("$concatArrays", bson.A{base, bson.A{original}})), base)
		next := cond(binary("$in", x, addOriginal), addOriginal, expr("$concatArrays", bson.A{addOriginal, bson.A{x}}))
		return next, and(shape, fieldShape(original, source)), nil
	case mutation.AddToSet:
		return cond(binary("$in", x, arrayOrEmpty(v)), keep(v), expr("$concatArrays", bson.A{arrayOrEmpty(v), bson.A{x}})), shape, nil
	case mutation.Remove:
		filter := expr("$filter", bson.D{{Key: "input", Value: v}, {Key: "as", Value: "element"}, {Key: "cond", Value: binary("$ne", "$$element", x)}})
		guard := shape
		if f.Required {
			// A required array must remain nonempty, including under competing removals.
			guard = and(shape, cond(isType(v, "array"), binary("$gt", expr("$size", filter), literal(0)), literal(false)))
		}
		return cond(absent(v), keep(v), filter), guard, nil
	case mutation.Max, mutation.Min:
		cmp := "$gt"
		if o.Kind() == mutation.Min {
			cmp = "$lt"
		}
		return cond(absent(v), x, cond(binary(cmp, x, v), x, keep(v))), shape, nil
	case mutation.Increment:
		next, guard := increment(f, v, x)
		return next, guard, nil
	default:
		return nil, nil, bad("unsupported operation")
	}
}

// increment builds the original-state addition shared by caller increments and
// the authority revision advance. x is an already encoded literal operand.
func increment(f mutation.FieldSpec, v string, x any) (next any, guard any) {
	// Decimal addition avoids int64 overflow promotion to double. Guard
	// representability before converting to the persisted integer type.
	valid := or(isType(v, "missing"), compatible(v, f.BSONType))
	base := cond(isType(v, "missing"), literal(int64(0)), v)
	sum := binary("$add", expr("$toDecimal", base), expr("$toDecimal", x))
	var min, max int64 = -9223372036854775808, 9223372036854775807
	target := "long"
	if f.BSONType == "int" {
		min, max = -2147483648, 2147483647
		target = "int"
	}
	inRange := and(binary("$gte", sum, literal(min)), binary("$lte", sum, literal(max)))
	converted := expr("$convert", bson.D{{Key: "input", Value: sum}, {Key: "to", Value: target}})
	if f.BSONType == "integer" {
		converted = cond(and(isType(v, "int"), binary("$gte", sum, literal(int64(-2147483648))), binary("$lte", sum, literal(int64(2147483647)))), expr("$convert", bson.D{{Key: "input", Value: sum}, {Key: "to", Value: "int"}}), converted)
	}
	return converted, cond(valid, inRange, literal(false))
}

// WithAudit adds trusted document-level traces to the existing single stage.
// It never changes creation attribution or touches audit fields on no-op.
func WithAudit(plan Plan, trace any, actorSpecificPath string) (Plan, error) {
	if len(plan.Pipeline) != 1 || len(plan.Pipeline[0]) != 1 || plan.Pipeline[0][0].Key != "$set" || plan.Changed == nil {
		return Plan{}, bad("invalid audit plan")
	}
	sets, ok := plan.Pipeline[0][0].Value.(bson.D)
	if !ok {
		return Plan{}, bad("invalid audit stage")
	}
	sets = append(bson.D(nil), sets...)
	paths := []string{"updated"}
	if actorSpecificPath != "" {
		if !strings.HasPrefix(actorSpecificPath, "updatedBy") || strings.ContainsAny(actorSpecificPath, ".$\x00") {
			return Plan{}, bad("invalid audit path")
		}
		paths = append(paths, actorSpecificPath)
	}
	// Use one server-evaluated timestamp for all audit traces, without moving
	// an existing timestamp backwards even if clocks drift or writes race.
	times := bson.A{"$$NOW"}
	for _, path := range paths {
		v := "$" + path + ".at"
		times = append(times, cond(isType(v, "date"), v, "$$NOW"))
	}
	auditTrace := expr("$mergeObjects", bson.A{literal(trace), bson.D{{Key: "at", Value: expr("$max", times)}}})
	for _, path := range paths {
		for _, set := range sets {
			if set.Key == path || strings.HasPrefix(set.Key, path+".") {
				return Plan{}, bad("audit path conflict")
			}
		}
		sets = append(sets, bson.E{Key: path, Value: cond(plan.Changed, auditTrace, keep("$"+path))})
	}
	plan.Pipeline = mongo.Pipeline{expr("$set", sets)}
	return plan, nil
}
