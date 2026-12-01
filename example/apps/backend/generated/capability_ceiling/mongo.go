package capability_ceiling

import (
	"go.mongodb.org/mongo-driver/bson"
)

type MongoRecord struct {
	Label    *string   `bson:"label,omitempty"`
	MaxLevel *int      `bson:"maxLevel,omitempty"`
	Regions  *[]string `bson:"regions,omitempty"`
}

func (r *MongoRecord) ToModel() (Model, error) {
	m := Model{}
	if r.Label != nil {
		elemlabel0 := r.Label
		m.Label = *elemlabel0
	}
	if r.MaxLevel != nil {
		elemmaxLevel0 := r.MaxLevel
		m.MaxLevel = *elemmaxLevel0
	}
	if r.Regions != nil {
		elemregions0 := make([]string, 0)
		for _, rregions0 := range *r.Regions {
			elemregions1 := rregions0
			elemregions0 = append(elemregions0, elemregions1)
		}
		m.Regions = elemregions0
	}
	return m, nil
}

type MongoWhereClause struct {
	// label (string) search options
	LabelEq     *string
	LabelNe     *string
	LabelGt     *string
	LabelGte    *string
	LabelLt     *string
	LabelLte    *string
	LabelIn     *[]string
	LabelNin    *[]string
	LabelExists *bool
	LabelLike   *string
	LabelNlike  *string
	// maxLevel (int) search options
	MaxLevelEq     *int
	MaxLevelNe     *int
	MaxLevelGt     *int
	MaxLevelGte    *int
	MaxLevelLt     *int
	MaxLevelLte    *int
	MaxLevelIn     *[]int
	MaxLevelNin    *[]int
	MaxLevelExists *bool
	// regions (List<string>) search options
	RegionsEq     *string
	RegionsNe     *string
	RegionsGt     *string
	RegionsGte    *string
	RegionsLt     *string
	RegionsLte    *string
	RegionsIn     *[]string
	RegionsNin    *[]string
	RegionsExists *bool
	RegionsLike   *string
	RegionsNlike  *string
	RegionsEmpty  *bool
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
	if o.LabelEq != nil {
		query := bson.M{}
		query["label"] = o.LabelEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LabelNe != nil {
		query := bson.M{}
		query["label"] = bson.M{"$ne": o.LabelNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LabelGt != nil {
		query := bson.M{}
		query["label"] = bson.M{"$gt": o.LabelGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LabelGte != nil {
		query := bson.M{}
		query["label"] = bson.M{"$gte": o.LabelGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LabelLt != nil {
		query := bson.M{}
		query["label"] = bson.M{"$lt": o.LabelLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LabelLte != nil {
		query := bson.M{}
		query["label"] = bson.M{"$lte": o.LabelLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LabelIn != nil {
		query := bson.M{}
		query["label"] = bson.M{"$in": o.LabelIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LabelNin != nil {
		query := bson.M{}
		query["label"] = bson.M{"$nin": o.LabelNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LabelExists != nil {
		query := bson.M{}
		query["label"] = bson.M{"$exists": *o.LabelExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LabelLike != nil {
		query := bson.M{}
		query["label"] = bson.M{"$regex": o.LabelLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LabelNlike != nil {
		query := bson.M{}
		query["label"] = bson.M{"$not": bson.M{"$regex": o.LabelNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.MaxLevelEq != nil {
		query := bson.M{}
		query["maxLevel"] = o.MaxLevelEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.MaxLevelNe != nil {
		query := bson.M{}
		query["maxLevel"] = bson.M{"$ne": o.MaxLevelNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.MaxLevelGt != nil {
		query := bson.M{}
		query["maxLevel"] = bson.M{"$gt": o.MaxLevelGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.MaxLevelGte != nil {
		query := bson.M{}
		query["maxLevel"] = bson.M{"$gte": o.MaxLevelGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.MaxLevelLt != nil {
		query := bson.M{}
		query["maxLevel"] = bson.M{"$lt": o.MaxLevelLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.MaxLevelLte != nil {
		query := bson.M{}
		query["maxLevel"] = bson.M{"$lte": o.MaxLevelLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.MaxLevelIn != nil {
		query := bson.M{}
		query["maxLevel"] = bson.M{"$in": o.MaxLevelIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.MaxLevelNin != nil {
		query := bson.M{}
		query["maxLevel"] = bson.M{"$nin": o.MaxLevelNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.MaxLevelExists != nil {
		query := bson.M{}
		query["maxLevel"] = bson.M{"$exists": *o.MaxLevelExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RegionsEq != nil {
		query := bson.M{}
		query["regions"] = o.RegionsEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RegionsNe != nil {
		query := bson.M{}
		query["regions"] = bson.M{"$ne": o.RegionsNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RegionsGt != nil {
		query := bson.M{}
		query["regions"] = bson.M{"$gt": o.RegionsGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RegionsGte != nil {
		query := bson.M{}
		query["regions"] = bson.M{"$gte": o.RegionsGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RegionsLt != nil {
		query := bson.M{}
		query["regions"] = bson.M{"$lt": o.RegionsLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RegionsLte != nil {
		query := bson.M{}
		query["regions"] = bson.M{"$lte": o.RegionsLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RegionsIn != nil {
		query := bson.M{}
		query["regions"] = bson.M{"$in": o.RegionsIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RegionsNin != nil {
		query := bson.M{}
		query["regions"] = bson.M{"$nin": o.RegionsNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RegionsExists != nil {
		query := bson.M{}
		query["regions"] = bson.M{"$exists": *o.RegionsExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RegionsLike != nil {
		query := bson.M{}
		query["regions"] = bson.M{"$regex": o.RegionsLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RegionsNlike != nil {
		query := bson.M{}
		query["regions"] = bson.M{"$not": bson.M{"$regex": o.RegionsNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RegionsEmpty != nil {
		query := bson.M{}
		if *o.RegionsEmpty {
			query["$or"] = bson.A{
				bson.M{"regions": nil},
				bson.M{"regions": bson.A{}},
				bson.M{"regions": bson.M{"$exists": false}},
			}
		} else {
			query["regions"] = bson.M{
				"$ne":     nil,
				"$not":    bson.M{"$size": 0},
				"$exists": true,
			}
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
