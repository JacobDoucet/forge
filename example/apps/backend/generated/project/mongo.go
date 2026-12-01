package project

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_trace"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type MongoRecord struct {
	Id            *primitive.ObjectID      `bson:"_id,omitempty"`
	Created       *actor_trace.MongoRecord `bson:"created,omitempty"`
	Description   *string                  `bson:"description,omitempty"`
	Name          *string                  `bson:"name,omitempty"`
	OwnerId       *string                  `bson:"ownerId,omitempty"`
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
	if r.Description != nil {
		elemdescription0 := r.Description
		m.Description = *elemdescription0
	}
	if r.Name != nil {
		elemname0 := r.Name
		m.Name = *elemname0
	}
	if r.OwnerId != nil {
		elemownerId0 := r.OwnerId
		m.OwnerId = *elemownerId0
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
	// id (Ref<Project>) search options
	IdEq     *primitive.ObjectID
	IdIn     *[]primitive.ObjectID
	IdNin    *[]primitive.ObjectID
	IdExists *bool
	// created (ActorTrace) search options
	Created *actor_trace.MongoWhereClause
	// description (string) search options
	DescriptionEq     *string
	DescriptionNe     *string
	DescriptionGt     *string
	DescriptionGte    *string
	DescriptionLt     *string
	DescriptionLte    *string
	DescriptionIn     *[]string
	DescriptionNin    *[]string
	DescriptionExists *bool
	DescriptionLike   *string
	DescriptionNlike  *string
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
	// ownerId (string) search options
	OwnerIdEq     *string
	OwnerIdNe     *string
	OwnerIdGt     *string
	OwnerIdGte    *string
	OwnerIdLt     *string
	OwnerIdLte    *string
	OwnerIdIn     *[]string
	OwnerIdNin    *[]string
	OwnerIdExists *bool
	OwnerIdLike   *string
	OwnerIdNlike  *string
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
	if o.DescriptionEq != nil {
		query := bson.M{}
		query["description"] = o.DescriptionEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionNe != nil {
		query := bson.M{}
		query["description"] = bson.M{"$ne": o.DescriptionNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionGt != nil {
		query := bson.M{}
		query["description"] = bson.M{"$gt": o.DescriptionGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionGte != nil {
		query := bson.M{}
		query["description"] = bson.M{"$gte": o.DescriptionGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionLt != nil {
		query := bson.M{}
		query["description"] = bson.M{"$lt": o.DescriptionLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionLte != nil {
		query := bson.M{}
		query["description"] = bson.M{"$lte": o.DescriptionLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionIn != nil {
		query := bson.M{}
		query["description"] = bson.M{"$in": o.DescriptionIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionNin != nil {
		query := bson.M{}
		query["description"] = bson.M{"$nin": o.DescriptionNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionExists != nil {
		query := bson.M{}
		query["description"] = bson.M{"$exists": *o.DescriptionExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionLike != nil {
		query := bson.M{}
		query["description"] = bson.M{"$regex": o.DescriptionLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionNlike != nil {
		query := bson.M{}
		query["description"] = bson.M{"$not": bson.M{"$regex": o.DescriptionNlike, "$options": "i"}}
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
	if o.OwnerIdEq != nil {
		query := bson.M{}
		query["ownerId"] = o.OwnerIdEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.OwnerIdNe != nil {
		query := bson.M{}
		query["ownerId"] = bson.M{"$ne": o.OwnerIdNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.OwnerIdGt != nil {
		query := bson.M{}
		query["ownerId"] = bson.M{"$gt": o.OwnerIdGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.OwnerIdGte != nil {
		query := bson.M{}
		query["ownerId"] = bson.M{"$gte": o.OwnerIdGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.OwnerIdLt != nil {
		query := bson.M{}
		query["ownerId"] = bson.M{"$lt": o.OwnerIdLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.OwnerIdLte != nil {
		query := bson.M{}
		query["ownerId"] = bson.M{"$lte": o.OwnerIdLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.OwnerIdIn != nil {
		query := bson.M{}
		query["ownerId"] = bson.M{"$in": o.OwnerIdIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.OwnerIdNin != nil {
		query := bson.M{}
		query["ownerId"] = bson.M{"$nin": o.OwnerIdNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.OwnerIdExists != nil {
		query := bson.M{}
		query["ownerId"] = bson.M{"$exists": *o.OwnerIdExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.OwnerIdLike != nil {
		query := bson.M{}
		query["ownerId"] = bson.M{"$regex": o.OwnerIdLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.OwnerIdNlike != nil {
		query := bson.M{}
		query["ownerId"] = bson.M{"$not": bson.M{"$regex": o.OwnerIdNlike, "$options": "i"}}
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
