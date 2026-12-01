package task_reservation

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
	"go.mongodb.org/mongo-driver/bson"
)

type MongoRecord struct {
	AttemptId *string                   `bson:"attemptId,omitempty"`
	Detail    *task_comment.MongoRecord `bson:"detail,omitempty"`
}

func (r *MongoRecord) ToModel() (Model, error) {
	m := Model{}
	if r.AttemptId != nil {
		elemattemptId0 := r.AttemptId
		m.AttemptId = *elemattemptId0
	}
	if r.Detail != nil {
		elemdetail0, err := r.Detail.ToModel()
		if err != nil {
			return m, err
		}
		m.Detail = elemdetail0
	}
	return m, nil
}

type MongoWhereClause struct {
	// attemptId (string) search options
	AttemptIdEq     *string
	AttemptIdNe     *string
	AttemptIdGt     *string
	AttemptIdGte    *string
	AttemptIdLt     *string
	AttemptIdLte    *string
	AttemptIdIn     *[]string
	AttemptIdNin    *[]string
	AttemptIdExists *bool
	AttemptIdLike   *string
	AttemptIdNlike  *string
	// detail (TaskComment) search options
	Detail *task_comment.MongoWhereClause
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
	if o.AttemptIdEq != nil {
		query := bson.M{}
		query["attemptId"] = o.AttemptIdEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AttemptIdNe != nil {
		query := bson.M{}
		query["attemptId"] = bson.M{"$ne": o.AttemptIdNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AttemptIdGt != nil {
		query := bson.M{}
		query["attemptId"] = bson.M{"$gt": o.AttemptIdGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AttemptIdGte != nil {
		query := bson.M{}
		query["attemptId"] = bson.M{"$gte": o.AttemptIdGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AttemptIdLt != nil {
		query := bson.M{}
		query["attemptId"] = bson.M{"$lt": o.AttemptIdLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AttemptIdLte != nil {
		query := bson.M{}
		query["attemptId"] = bson.M{"$lte": o.AttemptIdLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AttemptIdIn != nil {
		query := bson.M{}
		query["attemptId"] = bson.M{"$in": o.AttemptIdIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AttemptIdNin != nil {
		query := bson.M{}
		query["attemptId"] = bson.M{"$nin": o.AttemptIdNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AttemptIdExists != nil {
		query := bson.M{}
		query["attemptId"] = bson.M{"$exists": *o.AttemptIdExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AttemptIdLike != nil {
		query := bson.M{}
		query["attemptId"] = bson.M{"$regex": o.AttemptIdLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AttemptIdNlike != nil {
		query := bson.M{}
		query["attemptId"] = bson.M{"$not": bson.M{"$regex": o.AttemptIdNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Detail != nil {
		query := bson.M{}
		detailQuery, err := o.Detail.GetQueryParts()
		if err != nil {
			return nil, err
		}
		for _, part := range detailQuery {
			partAsBsonM, ok := part.(bson.M)
			if !ok {
				continue
			}
			and = append(and, prefixNestedQuery("detail.", partAsBsonM))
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
}
