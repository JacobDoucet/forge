package capability_ceiling

type Model struct {
	Label    string
	MaxLevel int
	Regions  []string
}

func (m *Model) ToMongoRecord(projection Projection) (MongoRecord, error) {
	r := MongoRecord{}
	if projection.Label {
		elemlabel0 := m.Label
		r.Label = &elemlabel0
	}
	if projection.MaxLevel {
		elemmaxLevel0 := m.MaxLevel
		r.MaxLevel = &elemmaxLevel0
	}
	if projection.Regions {
		elemregions0 := make([]string, 0)
		for _, mregions0 := range m.Regions {
			elemregions1 := mregions0
			elemregions0 = append(elemregions0, elemregions1)
		}
		r.Regions = &elemregions0
	}
	return r, nil
}

func (m *Model) ToHTTPRecord(projection Projection) (HTTPRecord, error) {
	r := HTTPRecord{}
	if projection.Label {
		elemlabel0 := m.Label
		r.Label = &elemlabel0
	}
	if projection.MaxLevel {
		elemmaxLevel0 := m.MaxLevel
		r.MaxLevel = &elemmaxLevel0
	}
	if projection.Regions {
		elemregions0 := make([]string, 0)
		for _, mregions0 := range m.Regions {
			elemregions1 := mregions0
			elemregions0 = append(elemregions0, elemregions1)
		}
		r.Regions = &elemregions0
	}
	return r, nil
}

type WhereClause struct {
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

func (o WhereClause) ToMongoWhereClause() (MongoWhereClause, error) {
	to := MongoWhereClause{}
	if o.LabelEq != nil {
		elemlabelEq0 := o.LabelEq
		to.LabelEq = elemlabelEq0
	}
	if o.LabelNe != nil {
		elemlabelNe0 := o.LabelNe
		to.LabelNe = elemlabelNe0
	}
	if o.LabelGt != nil {
		elemlabelGt0 := o.LabelGt
		to.LabelGt = elemlabelGt0
	}
	if o.LabelGte != nil {
		elemlabelGte0 := o.LabelGte
		to.LabelGte = elemlabelGte0
	}
	if o.LabelLt != nil {
		elemlabelLt0 := o.LabelLt
		to.LabelLt = elemlabelLt0
	}
	if o.LabelLte != nil {
		elemlabelLte0 := o.LabelLte
		to.LabelLte = elemlabelLte0
	}
	if o.LabelIn != nil {
		elemlabelIn0 := make([]string, 0)
		for _, olabelIn0 := range *o.LabelIn {
			elemlabelIn1 := olabelIn0
			elemlabelIn0 = append(elemlabelIn0, elemlabelIn1)
		}
		to.LabelIn = &elemlabelIn0
	}
	if o.LabelNin != nil {
		elemlabelNin0 := make([]string, 0)
		for _, olabelNin0 := range *o.LabelNin {
			elemlabelNin1 := olabelNin0
			elemlabelNin0 = append(elemlabelNin0, elemlabelNin1)
		}
		to.LabelNin = &elemlabelNin0
	}
	if o.LabelExists != nil {
		elemlabelExists0 := o.LabelExists
		to.LabelExists = elemlabelExists0
	}
	if o.LabelLike != nil {
		elemlabelLike0 := o.LabelLike
		to.LabelLike = elemlabelLike0
	}
	if o.LabelNlike != nil {
		elemlabelNlike0 := o.LabelNlike
		to.LabelNlike = elemlabelNlike0
	}
	if o.MaxLevelEq != nil {
		elemmaxLevelEq0 := o.MaxLevelEq
		to.MaxLevelEq = elemmaxLevelEq0
	}
	if o.MaxLevelNe != nil {
		elemmaxLevelNe0 := o.MaxLevelNe
		to.MaxLevelNe = elemmaxLevelNe0
	}
	if o.MaxLevelGt != nil {
		elemmaxLevelGt0 := o.MaxLevelGt
		to.MaxLevelGt = elemmaxLevelGt0
	}
	if o.MaxLevelGte != nil {
		elemmaxLevelGte0 := o.MaxLevelGte
		to.MaxLevelGte = elemmaxLevelGte0
	}
	if o.MaxLevelLt != nil {
		elemmaxLevelLt0 := o.MaxLevelLt
		to.MaxLevelLt = elemmaxLevelLt0
	}
	if o.MaxLevelLte != nil {
		elemmaxLevelLte0 := o.MaxLevelLte
		to.MaxLevelLte = elemmaxLevelLte0
	}
	if o.MaxLevelIn != nil {
		elemmaxLevelIn0 := make([]int, 0)
		for _, omaxLevelIn0 := range *o.MaxLevelIn {
			elemmaxLevelIn1 := omaxLevelIn0
			elemmaxLevelIn0 = append(elemmaxLevelIn0, elemmaxLevelIn1)
		}
		to.MaxLevelIn = &elemmaxLevelIn0
	}
	if o.MaxLevelNin != nil {
		elemmaxLevelNin0 := make([]int, 0)
		for _, omaxLevelNin0 := range *o.MaxLevelNin {
			elemmaxLevelNin1 := omaxLevelNin0
			elemmaxLevelNin0 = append(elemmaxLevelNin0, elemmaxLevelNin1)
		}
		to.MaxLevelNin = &elemmaxLevelNin0
	}
	if o.MaxLevelExists != nil {
		elemmaxLevelExists0 := o.MaxLevelExists
		to.MaxLevelExists = elemmaxLevelExists0
	}
	if o.RegionsEq != nil {
		elemregionsEq0 := o.RegionsEq
		to.RegionsEq = elemregionsEq0
	}
	if o.RegionsNe != nil {
		elemregionsNe0 := o.RegionsNe
		to.RegionsNe = elemregionsNe0
	}
	if o.RegionsGt != nil {
		elemregionsGt0 := o.RegionsGt
		to.RegionsGt = elemregionsGt0
	}
	if o.RegionsGte != nil {
		elemregionsGte0 := o.RegionsGte
		to.RegionsGte = elemregionsGte0
	}
	if o.RegionsLt != nil {
		elemregionsLt0 := o.RegionsLt
		to.RegionsLt = elemregionsLt0
	}
	if o.RegionsLte != nil {
		elemregionsLte0 := o.RegionsLte
		to.RegionsLte = elemregionsLte0
	}
	if o.RegionsIn != nil {
		elemregionsIn0 := make([]string, 0)
		for _, oregionsIn0 := range *o.RegionsIn {
			elemregionsIn1 := oregionsIn0
			elemregionsIn0 = append(elemregionsIn0, elemregionsIn1)
		}
		to.RegionsIn = &elemregionsIn0
	}
	if o.RegionsNin != nil {
		elemregionsNin0 := make([]string, 0)
		for _, oregionsNin0 := range *o.RegionsNin {
			elemregionsNin1 := oregionsNin0
			elemregionsNin0 = append(elemregionsNin0, elemregionsNin1)
		}
		to.RegionsNin = &elemregionsNin0
	}
	if o.RegionsExists != nil {
		elemregionsExists0 := o.RegionsExists
		to.RegionsExists = elemregionsExists0
	}
	if o.RegionsLike != nil {
		elemregionsLike0 := o.RegionsLike
		to.RegionsLike = elemregionsLike0
	}
	if o.RegionsNlike != nil {
		elemregionsNlike0 := o.RegionsNlike
		to.RegionsNlike = elemregionsNlike0
	}
	if o.RegionsEmpty != nil {
		elemregionsEmpty0 := o.RegionsEmpty
		to.RegionsEmpty = elemregionsEmpty0
	}
	return to, nil
}

type SortParams struct {
}

func (s SortParams) ToMongoSortParams() MongoSortParams {
	to := MongoSortParams{}
	return to
}
