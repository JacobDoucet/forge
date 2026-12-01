package user_api

import (
	"errors"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/account"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/group"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
)

type HTTPQueryResult struct {
	Data     []HTTPModel    `json:"data"`
	Total    int            `json:"total"`
	Skip     int            `json:"skip"`
	Metadata map[string]any `json:"metadata"`
}

func ToHTTPQueryResult(r QueryResult, projection Projection) (HTTPQueryResult, error) {
	data, err := ToHTTPModelList(r.Data, projection)
	return HTTPQueryResult{
		Data:     data,
		Total:    r.Total,
		Skip:     r.Skip,
		Metadata: make(map[string]any),
	}, err
}

type HTTPMutationResult struct {
	Data     user.HTTPRecord `json:"data"`
	Metadata map[string]any  `json:"metadata"`
}

func ToHTTPMutationResult(obj user.Model, projection user.Projection) (HTTPMutationResult, error) {
	data, err := obj.ToHTTPRecord(projection)
	return HTTPMutationResult{
		Data:     data,
		Metadata: make(map[string]any),
	}, err
}

type HTTPDeleteResult struct {
	Id       string         `json:"id"`
	Metadata map[string]any `json:"metadata"`
}

func ToHTTPDeleteResult(id string) HTTPDeleteResult {
	return HTTPDeleteResult{
		Id:       id,
		Metadata: make(map[string]any),
	}
}

type HTTPModel struct {
	user.HTTPRecord `json:"user"`
	Account         *account.HTTPRecord `json:"account,omitempty"`
	Group           *group.HTTPRecord   `json:"group,omitempty"`
}

type HTTPModelList []HTTPModel

func (r *HTTPModel) ToDomainModel() (Model, error) {
	m := Model{}
	var err error
	m.Model, err = r.ToModel()
	if r.Account != nil {
		val, toModelErr := r.Account.ToModel()
		if toModelErr != nil {
			err = errors.Join(err, toModelErr)
		}
		m.Account = &val
	}
	if r.Group != nil {
		val, toModelErr := r.Group.ToModel()
		if toModelErr != nil {
			err = errors.Join(err, toModelErr)
		}
		m.Group = &val
	}
	return m, err
}

func (rs *HTTPModelList) ToDomainModel() ([]Model, error) {
	ms := make([]Model, len(*rs))
	var err error
	for i, r := range *rs {
		var iErr error
		ms[i], iErr = r.ToDomainModel()
		if iErr != nil {
			err = errors.Join(err, iErr)
		}
	}
	return ms, err
}

func ToHTTPModel(r Model, projection Projection) (HTTPModel, error) {
	m := HTTPModel{}
	var err error
	m.HTTPRecord, err = r.ToHTTPRecord(projection.Projection)
	if r.Account != nil && projection.Account != nil {
		refProjection := *projection.Account
		val, toHTTPRecordErr := r.Account.ToHTTPRecord(refProjection)
		if toHTTPRecordErr != nil {
			err = errors.Join(err, toHTTPRecordErr)
		}
		m.Account = &val
	}
	if r.Group != nil && projection.Group != nil {
		refProjection := *projection.Group
		val, toHTTPRecordErr := r.Group.ToHTTPRecord(refProjection)
		if toHTTPRecordErr != nil {
			err = errors.Join(err, toHTTPRecordErr)
		}
		m.Group = &val
	}
	return m, err
}

func ToHTTPModelList(rs []Model, projection Projection) ([]HTTPModel, error) {
	ms := make([]HTTPModel, len(rs))
	var err error
	for i, r := range rs {
		var iErr error
		ms[i], iErr = ToHTTPModel(r, projection)
		if iErr != nil {
			err = errors.Join(err, iErr)
		}
	}
	return ms, err
}
