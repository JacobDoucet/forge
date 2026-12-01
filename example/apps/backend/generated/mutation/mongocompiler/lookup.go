package mongocompiler

import (
	"context"
	"strings"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/core"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readconcern"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

type LookupKey struct {
	Name  string
	Value any
}

// LookupUnique is a trusted internal helper. Generated methods supply the
// fixed index keys and projection; callers cannot supply arbitrary BSON.
func LookupUnique(ctx context.Context, collection *mongo.Collection, schema mutation.Schema, policy Policy, identity Identity, keys []LookupKey, projection bson.M, result any) error {
	if ctx == nil || collection == nil || len(keys) == 0 || len(projection) == 0 {
		return mutation.ErrInvalid
	}
	if mongo.SessionFromContext(ctx) != nil {
		return mutation.ErrUnsupported
	}
	if identity.Type == "" || (identity.ID == "" && !(identity.Type == "Super" && identity.hasRole("Super"))) {
		return denied()
	}
	read, err := permissionExpression(schema, policy, identity, policy.Read)
	if err != nil {
		return err
	}
	// A projected nested array leaf may be covered by its whole-array
	// policy. The nearest ancestor policy includes all descendants.
	for path, value := range projection {
		if value != 1 {
			return mutation.ErrInvalid
		}
		parts := strings.Split(path, ".")
		for i, part := range parts {
			if part == "_id" {
				parts[i] = "id"
			}
		}
		name := strings.Join(parts, ".")
		for {
			if p, ok := policy.Fields[name]; ok {
				if !identity.allows(p.Read) {
					return denied()
				}
				break
			}
			last := strings.LastIndex(name, ".")
			if last < 0 {
				return denied()
			}
			name = name[:last]
		}
	}
	filter := bson.D{}
	guards := []any{read}
	for _, key := range keys {
		f, err := schema.Resolve(policy.Model, key.Name)
		if err != nil || f.Array || f.Object || f.Encode == nil {
			return mutation.ErrInvalid
		}
		p, ok := policy.Fields[key.Name]
		if !ok || !identity.allows(p.Read) {
			return denied()
		}
		encoded, err := f.Encode(key.Value)
		if err != nil {
			return err
		}
		// Direct equality allows index selection. The expression guards
		// exclude malformed multikey values and non-object ancestors.
		filter = append(filter, bson.E{Key: f.Path, Value: encoded})
		v := "$" + f.Path
		guards = append(guards, cond(compatible(v, f.BSONType), binary("$eq", v, literal(encoded)), literal(false)))
		for parent := f.Path; strings.Contains(parent, "."); {
			parent = parent[:strings.LastIndex(parent, ".")]
			guards = append(guards, isType("$"+parent, "object"))
		}
	}
	filter = append(filter, bson.E{Key: "$expr", Value: and(guards...)})
	primary, err := collection.Clone(options.Collection().SetReadPreference(readpref.Primary()).SetReadConcern(readconcern.Majority()))
	if err != nil {
		return err
	}
	return primary.FindOne(ctx, filter, options.FindOne().SetProjection(projection).SetCollation(&options.Collation{Locale: "simple"})).Decode(result)
}
