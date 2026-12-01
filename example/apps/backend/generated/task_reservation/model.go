package task_reservation

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
)

type Model struct {
	AttemptId string
	Detail    task_comment.Model
}

func (m *Model) ToMongoRecord(projection Projection) (MongoRecord, error) {
	r := MongoRecord{}
	if projection.AttemptId {
		elemattemptId0 := m.AttemptId
		r.AttemptId = &elemattemptId0
	}
	if projection.Detail {
		elemdetail0, err := m.Detail.ToMongoRecord(projection.DetailFields)
		if err != nil {
			return r, err
		}
		r.Detail = &elemdetail0
	}
	return r, nil
}

func (m *Model) ToHTTPRecord(projection Projection) (HTTPRecord, error) {
	r := HTTPRecord{}
	if projection.AttemptId {
		elemattemptId0 := m.AttemptId
		r.AttemptId = &elemattemptId0
	}
	if projection.Detail {
		elemdetail0, err := m.Detail.ToHTTPRecord(projection.DetailFields)
		if err != nil {
			return r, err
		}
		r.Detail = &elemdetail0
	}
	return r, nil
}

type WhereClause struct {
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
	Detail *task_comment.WhereClause
}

func (o WhereClause) ToMongoWhereClause() (MongoWhereClause, error) {
	to := MongoWhereClause{}
	if o.AttemptIdEq != nil {
		elemattemptIdEq0 := o.AttemptIdEq
		to.AttemptIdEq = elemattemptIdEq0
	}
	if o.AttemptIdNe != nil {
		elemattemptIdNe0 := o.AttemptIdNe
		to.AttemptIdNe = elemattemptIdNe0
	}
	if o.AttemptIdGt != nil {
		elemattemptIdGt0 := o.AttemptIdGt
		to.AttemptIdGt = elemattemptIdGt0
	}
	if o.AttemptIdGte != nil {
		elemattemptIdGte0 := o.AttemptIdGte
		to.AttemptIdGte = elemattemptIdGte0
	}
	if o.AttemptIdLt != nil {
		elemattemptIdLt0 := o.AttemptIdLt
		to.AttemptIdLt = elemattemptIdLt0
	}
	if o.AttemptIdLte != nil {
		elemattemptIdLte0 := o.AttemptIdLte
		to.AttemptIdLte = elemattemptIdLte0
	}
	if o.AttemptIdIn != nil {
		elemattemptIdIn0 := make([]string, 0)
		for _, oattemptIdIn0 := range *o.AttemptIdIn {
			elemattemptIdIn1 := oattemptIdIn0
			elemattemptIdIn0 = append(elemattemptIdIn0, elemattemptIdIn1)
		}
		to.AttemptIdIn = &elemattemptIdIn0
	}
	if o.AttemptIdNin != nil {
		elemattemptIdNin0 := make([]string, 0)
		for _, oattemptIdNin0 := range *o.AttemptIdNin {
			elemattemptIdNin1 := oattemptIdNin0
			elemattemptIdNin0 = append(elemattemptIdNin0, elemattemptIdNin1)
		}
		to.AttemptIdNin = &elemattemptIdNin0
	}
	if o.AttemptIdExists != nil {
		elemattemptIdExists0 := o.AttemptIdExists
		to.AttemptIdExists = elemattemptIdExists0
	}
	if o.AttemptIdLike != nil {
		elemattemptIdLike0 := o.AttemptIdLike
		to.AttemptIdLike = elemattemptIdLike0
	}
	if o.AttemptIdNlike != nil {
		elemattemptIdNlike0 := o.AttemptIdNlike
		to.AttemptIdNlike = elemattemptIdNlike0
	}
	if o.Detail != nil {
		elemdetail0, err := o.Detail.ToMongoWhereClause()
		if err != nil {
			return to, err
		}
		to.Detail = &elemdetail0
	}
	return to, nil
}

type SortParams struct {
}

func (s SortParams) ToMongoSortParams() MongoSortParams {
	to := MongoSortParams{}
	return to
}
