package tenant_record

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_trace"
)

type HTTPRecord struct {
	Id            *string                 `json:"id,omitempty"`
	Created       *actor_trace.HTTPRecord `json:"created,omitempty"`
	Name          *string                 `json:"name,omitempty"`
	TenantId      *string                 `json:"tenantId,omitempty"`
	Updated       *actor_trace.HTTPRecord `json:"updated,omitempty"`
	UpdatedByUser *actor_trace.HTTPRecord `json:"updatedByUser,omitempty"`
}

func (r *HTTPRecord) ToModel() (Model, error) {
	m := Model{}
	if r.Id != nil {
		elemid0 := r.Id
		m.Id = *elemid0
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
	if r.TenantId != nil {
		elemtenantId0 := r.TenantId
		m.TenantId = *elemtenantId0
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

func (r *HTTPRecord) ToProjection() (Projection, error) {
	p := Projection{}
	if r.Id != nil {
		p.Id = true
	}
	if r.Created != nil {
		p.Created = true
		p.CreatedFields = actor_trace.NewProjection(true)
	}
	if r.Name != nil {
		p.Name = true
	}
	if r.TenantId != nil {
		p.TenantId = true
	}
	if r.Updated != nil {
		p.Updated = true
		p.UpdatedFields = actor_trace.NewProjection(true)
	}
	if r.UpdatedByUser != nil {
		p.UpdatedByUser = true
		p.UpdatedByUserFields = actor_trace.NewProjection(true)
	}
	return p, nil
}

type HTTPSelectByIdQuery struct {
	Id string `json:"id"`
}

type HTTPWhereClause struct {
	// id (Ref<TenantRecord>) search options
	IdEq     *string   `json:"idEq,omitempty"`
	IdIn     *[]string `json:"idIn,omitempty"`
	IdNin    *[]string `json:"idNin,omitempty"`
	IdExists *bool     `json:"idExists,omitempty"`
	// created (ActorTrace) search options
	Created *actor_trace.HTTPWhereClause `json:"created,omitempty"`
	// name (string) search options
	NameEq     *string   `json:"nameEq,omitempty"`
	NameNe     *string   `json:"nameNe,omitempty"`
	NameGt     *string   `json:"nameGt,omitempty"`
	NameGte    *string   `json:"nameGte,omitempty"`
	NameLt     *string   `json:"nameLt,omitempty"`
	NameLte    *string   `json:"nameLte,omitempty"`
	NameIn     *[]string `json:"nameIn,omitempty"`
	NameNin    *[]string `json:"nameNin,omitempty"`
	NameExists *bool     `json:"nameExists,omitempty"`
	NameLike   *string   `json:"nameLike,omitempty"`
	NameNlike  *string   `json:"nameNlike,omitempty"`
	// tenantId (string) search options
	TenantIdEq     *string   `json:"tenantIdEq,omitempty"`
	TenantIdNe     *string   `json:"tenantIdNe,omitempty"`
	TenantIdGt     *string   `json:"tenantIdGt,omitempty"`
	TenantIdGte    *string   `json:"tenantIdGte,omitempty"`
	TenantIdLt     *string   `json:"tenantIdLt,omitempty"`
	TenantIdLte    *string   `json:"tenantIdLte,omitempty"`
	TenantIdIn     *[]string `json:"tenantIdIn,omitempty"`
	TenantIdNin    *[]string `json:"tenantIdNin,omitempty"`
	TenantIdExists *bool     `json:"tenantIdExists,omitempty"`
	TenantIdLike   *string   `json:"tenantIdLike,omitempty"`
	TenantIdNlike  *string   `json:"tenantIdNlike,omitempty"`
	// updated (ActorTrace) search options
	Updated *actor_trace.HTTPWhereClause `json:"updated,omitempty"`
	// updatedByUser (ActorTrace) search options
	UpdatedByUser *actor_trace.HTTPWhereClause `json:"updatedByUser,omitempty"`
}

func (o HTTPSelectByIdQuery) ToSelectByIdQuery() (SelectByIdQuery, error) {
	to := SelectByIdQuery{}
	elemid0 := o.Id
	to.Id = elemid0
	return to, nil
}

func (o HTTPWhereClause) ToWhereClause() (WhereClause, error) {
	to := WhereClause{}
	if o.IdEq != nil {
		elemidEq0 := o.IdEq
		to.IdEq = elemidEq0
	}
	if o.IdIn != nil {
		elemidIn0 := make([]string, 0)
		for _, oidIn0 := range *o.IdIn {
			elemidIn1 := oidIn0
			elemidIn0 = append(elemidIn0, elemidIn1)
		}
		to.IdIn = &elemidIn0
	}
	if o.IdNin != nil {
		elemidNin0 := make([]string, 0)
		for _, oidNin0 := range *o.IdNin {
			elemidNin1 := oidNin0
			elemidNin0 = append(elemidNin0, elemidNin1)
		}
		to.IdNin = &elemidNin0
	}
	if o.IdExists != nil {
		elemidExists0 := o.IdExists
		to.IdExists = elemidExists0
	}
	if o.Created != nil {
		elemcreated0, err := o.Created.ToWhereClause()
		if err != nil {
			return to, err
		}
		to.Created = &elemcreated0
	}
	if o.NameEq != nil {
		elemnameEq0 := o.NameEq
		to.NameEq = elemnameEq0
	}
	if o.NameNe != nil {
		elemnameNe0 := o.NameNe
		to.NameNe = elemnameNe0
	}
	if o.NameGt != nil {
		elemnameGt0 := o.NameGt
		to.NameGt = elemnameGt0
	}
	if o.NameGte != nil {
		elemnameGte0 := o.NameGte
		to.NameGte = elemnameGte0
	}
	if o.NameLt != nil {
		elemnameLt0 := o.NameLt
		to.NameLt = elemnameLt0
	}
	if o.NameLte != nil {
		elemnameLte0 := o.NameLte
		to.NameLte = elemnameLte0
	}
	if o.NameIn != nil {
		elemnameIn0 := make([]string, 0)
		for _, onameIn0 := range *o.NameIn {
			elemnameIn1 := onameIn0
			elemnameIn0 = append(elemnameIn0, elemnameIn1)
		}
		to.NameIn = &elemnameIn0
	}
	if o.NameNin != nil {
		elemnameNin0 := make([]string, 0)
		for _, onameNin0 := range *o.NameNin {
			elemnameNin1 := onameNin0
			elemnameNin0 = append(elemnameNin0, elemnameNin1)
		}
		to.NameNin = &elemnameNin0
	}
	if o.NameExists != nil {
		elemnameExists0 := o.NameExists
		to.NameExists = elemnameExists0
	}
	if o.NameLike != nil {
		elemnameLike0 := o.NameLike
		to.NameLike = elemnameLike0
	}
	if o.NameNlike != nil {
		elemnameNlike0 := o.NameNlike
		to.NameNlike = elemnameNlike0
	}
	if o.TenantIdEq != nil {
		elemtenantIdEq0 := o.TenantIdEq
		to.TenantIdEq = elemtenantIdEq0
	}
	if o.TenantIdNe != nil {
		elemtenantIdNe0 := o.TenantIdNe
		to.TenantIdNe = elemtenantIdNe0
	}
	if o.TenantIdGt != nil {
		elemtenantIdGt0 := o.TenantIdGt
		to.TenantIdGt = elemtenantIdGt0
	}
	if o.TenantIdGte != nil {
		elemtenantIdGte0 := o.TenantIdGte
		to.TenantIdGte = elemtenantIdGte0
	}
	if o.TenantIdLt != nil {
		elemtenantIdLt0 := o.TenantIdLt
		to.TenantIdLt = elemtenantIdLt0
	}
	if o.TenantIdLte != nil {
		elemtenantIdLte0 := o.TenantIdLte
		to.TenantIdLte = elemtenantIdLte0
	}
	if o.TenantIdIn != nil {
		elemtenantIdIn0 := make([]string, 0)
		for _, otenantIdIn0 := range *o.TenantIdIn {
			elemtenantIdIn1 := otenantIdIn0
			elemtenantIdIn0 = append(elemtenantIdIn0, elemtenantIdIn1)
		}
		to.TenantIdIn = &elemtenantIdIn0
	}
	if o.TenantIdNin != nil {
		elemtenantIdNin0 := make([]string, 0)
		for _, otenantIdNin0 := range *o.TenantIdNin {
			elemtenantIdNin1 := otenantIdNin0
			elemtenantIdNin0 = append(elemtenantIdNin0, elemtenantIdNin1)
		}
		to.TenantIdNin = &elemtenantIdNin0
	}
	if o.TenantIdExists != nil {
		elemtenantIdExists0 := o.TenantIdExists
		to.TenantIdExists = elemtenantIdExists0
	}
	if o.TenantIdLike != nil {
		elemtenantIdLike0 := o.TenantIdLike
		to.TenantIdLike = elemtenantIdLike0
	}
	if o.TenantIdNlike != nil {
		elemtenantIdNlike0 := o.TenantIdNlike
		to.TenantIdNlike = elemtenantIdNlike0
	}
	if o.Updated != nil {
		elemupdated0, err := o.Updated.ToWhereClause()
		if err != nil {
			return to, err
		}
		to.Updated = &elemupdated0
	}
	if o.UpdatedByUser != nil {
		elemupdatedByUser0, err := o.UpdatedByUser.ToWhereClause()
		if err != nil {
			return to, err
		}
		to.UpdatedByUser = &elemupdatedByUser0
	}
	return to, nil
}

type HTTPSortParams struct {
	CreatedAt *int8 `json:"createdAt,omitempty"`
	UpdatedAt *int8 `json:"updatedAt,omitempty"`
}

func (s HTTPSortParams) ToSortParams() SortParams {
	to := SortParams{}
	if s.CreatedAt != nil {
		to.CreatedAt = *s.CreatedAt
	}
	if s.UpdatedAt != nil {
		to.UpdatedAt = *s.UpdatedAt
	}
	return to
}
