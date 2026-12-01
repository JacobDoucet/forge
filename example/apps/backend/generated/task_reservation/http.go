package task_reservation

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
)

type HTTPRecord struct {
	AttemptId *string                  `json:"attemptId,omitempty"`
	Detail    *task_comment.HTTPRecord `json:"detail,omitempty"`
}

func (r *HTTPRecord) ToModel() (Model, error) {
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

func (r *HTTPRecord) ToProjection() (Projection, error) {
	p := Projection{}
	if r.AttemptId != nil {
		p.AttemptId = true
	}
	if r.Detail != nil {
		p.Detail = true
		p.DetailFields = task_comment.NewProjection(true)
	}
	return p, nil
}

type HTTPWhereClause struct {
	// attemptId (string) search options
	AttemptIdEq     *string   `json:"attemptIdEq,omitempty"`
	AttemptIdNe     *string   `json:"attemptIdNe,omitempty"`
	AttemptIdGt     *string   `json:"attemptIdGt,omitempty"`
	AttemptIdGte    *string   `json:"attemptIdGte,omitempty"`
	AttemptIdLt     *string   `json:"attemptIdLt,omitempty"`
	AttemptIdLte    *string   `json:"attemptIdLte,omitempty"`
	AttemptIdIn     *[]string `json:"attemptIdIn,omitempty"`
	AttemptIdNin    *[]string `json:"attemptIdNin,omitempty"`
	AttemptIdExists *bool     `json:"attemptIdExists,omitempty"`
	AttemptIdLike   *string   `json:"attemptIdLike,omitempty"`
	AttemptIdNlike  *string   `json:"attemptIdNlike,omitempty"`
	// detail (TaskComment) search options
	Detail *task_comment.HTTPWhereClause `json:"detail,omitempty"`
}

func (o HTTPWhereClause) ToWhereClause() (WhereClause, error) {
	to := WhereClause{}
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
		elemdetail0, err := o.Detail.ToWhereClause()
		if err != nil {
			return to, err
		}
		to.Detail = &elemdetail0
	}
	return to, nil
}

type HTTPSortParams struct {
}

func (s HTTPSortParams) ToSortParams() SortParams {
	to := SortParams{}
	return to
}
