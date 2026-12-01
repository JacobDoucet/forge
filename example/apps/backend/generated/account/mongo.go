package account

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_trace"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type MongoRecord struct {
	Id            *primitive.ObjectID      `bson:"_id,omitempty"`
	Created       *actor_trace.MongoRecord `bson:"created,omitempty"`
	Name          *string                  `bson:"name,omitempty"`
	Updated       *actor_trace.MongoRecord `bson:"updated,omitempty"`
	UpdatedByUser *actor_trace.MongoRecord `bson:"updatedByUser,omitempty"`
}

type MongoUpdateWhereClause struct {
	Id primitive.ObjectID
}

func (r *MongoRecord) ToModel() (Model, error) {
	m := Model{}
	if r.Id != nil {
		elemid0 := r.Id.Hex()
		m.Id = elemid0
	}
	if r.Created != nil {
		elemcreated0, err := r.Created.ToModel()
		if err != nil {
			return m, err
		}
		m.Created = elemcreated0
	}
	if r.Name != nil {
		elemname0 := r.Name
		m.Name = *elemname0
	}
	if r.Updated != nil {
		elemupdated0, err := r.Updated.ToModel()
		if err != nil {
			return m, err
		}
		m.Updated = elemupdated0
	}
	if r.UpdatedByUser != nil {
		elemupdatedByUser0, err := r.UpdatedByUser.ToModel()
		if err != nil {
			return m, err
		}
		m.UpdatedByUser = elemupdatedByUser0
	}
	return m, nil
}

type MongoSelectByIdQuery struct {
	Id primitive.ObjectID
}

type MongoWhereClause struct {
	// id (Ref<Account>) search options
	IdEq     *primitive.ObjectID
	IdIn     *[]primitive.ObjectID
	IdNin    *[]primitive.ObjectID
	IdExists *bool
	// created (ActorTrace) search options
	Created *actor_trace.MongoWhereClause
	// name (string) search options
	NameEq     *string
	NameNe     *string
	NameGt     *string
	NameGte    *string
	NameLt     *string
	NameLte    *string
	NameIn     *[]string
	NameNin    *[]string
	NameExists *bool
	NameLike   *string
	NameNlike  *string
	// updated (ActorTrace) search options
	Updated *actor_trace.MongoWhereClause
	// updatedByUser (ActorTrace) search options
	UpdatedByUser *actor_trace.MongoWhereClause
}

type MongoLookup interface {
	GetQueryParts() (bson.A, error)
	GetLookupQuery() (bson.M, error)
}

func (o MongoWhereClause) GetLookupQuery() (bson.M, error) {
	query := bson.M{}
	and, err := o.GetQueryParts()
	if err != nil {
		return nil, err
	}
	if len(and) > 0 {
		query["$and"] = and
	}
	return query, nil
}

func (o MongoWhereClause) GetQueryParts() (bson.A, error) {
	and := bson.A{}
	if o.IdEq != nil {
		query := bson.M{}
		query["_id"] = o.IdEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.IdIn != nil {
		query := bson.M{}
		query["_id"] = bson.M{"$in": o.IdIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.IdNin != nil {
		query := bson.M{}
		query["_id"] = bson.M{"$nin": o.IdNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.IdExists != nil {
		query := bson.M{}
		query["_id"] = bson.M{"$exists": *o.IdExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Created != nil {
		query := bson.M{}
		createdQuery, err := o.Created.GetQueryParts()
		if err != nil {
			return nil, err
		}
		for _, part := range createdQuery {
			partAsBsonM, ok := part.(bson.M)
			if !ok {
				continue
			}
			and = append(and, prefixNestedQuery("created.", partAsBsonM))
		}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.NameEq != nil {
		query := bson.M{}
		query["name"] = o.NameEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.NameNe != nil {
		query := bson.M{}
		query["name"] = bson.M{"$ne": o.NameNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.NameGt != nil {
		query := bson.M{}
		query["name"] = bson.M{"$gt": o.NameGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.NameGte != nil {
		query := bson.M{}
		query["name"] = bson.M{"$gte": o.NameGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.NameLt != nil {
		query := bson.M{}
		query["name"] = bson.M{"$lt": o.NameLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.NameLte != nil {
		query := bson.M{}
		query["name"] = bson.M{"$lte": o.NameLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.NameIn != nil {
		query := bson.M{}
		query["name"] = bson.M{"$in": o.NameIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.NameNin != nil {
		query := bson.M{}
		query["name"] = bson.M{"$nin": o.NameNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.NameExists != nil {
		query := bson.M{}
		query["name"] = bson.M{"$exists": *o.NameExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.NameLike != nil {
		query := bson.M{}
		query["name"] = bson.M{"$regex": o.NameLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.NameNlike != nil {
		query := bson.M{}
		query["name"] = bson.M{"$not": bson.M{"$regex": o.NameNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Updated != nil {
		query := bson.M{}
		updatedQuery, err := o.Updated.GetQueryParts()
		if err != nil {
			return nil, err
		}
		for _, part := range updatedQuery {
			partAsBsonM, ok := part.(bson.M)
			if !ok {
				continue
			}
			and = append(and, prefixNestedQuery("updated.", partAsBsonM))
		}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.UpdatedByUser != nil {
		query := bson.M{}
		updatedByUserQuery, err := o.UpdatedByUser.GetQueryParts()
		if err != nil {
			return nil, err
		}
		for _, part := range updatedByUserQuery {
			partAsBsonM, ok := part.(bson.M)
			if !ok {
				continue
			}
			and = append(and, prefixNestedQuery("updatedByUser.", partAsBsonM))
		}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	return and, nil
}

// prefixNestedQuery preserves independent predicates on the same leaf and
// recursively prefixes logical clauses, never the operators themselves.
func prefixNestedQuery(prefix string, query bson.M) bson.M {
	result := bson.M{}
	for key, value := range query {
		switch key {
		case "$and", "$or", "$nor":
			if clauses, ok := value.(bson.A); ok {
				next := bson.A{}
				for _, clause := range clauses {
					if item, ok := clause.(bson.M); ok {
						next = append(next, prefixNestedQuery(prefix, item))
					}
				}
				result[key] = next
			}
		default:
			result[prefix+key] = value
		}
	}
	return result
}

type MongoSortParams struct {
	CreatedAt int8
	UpdatedAt int8
}
