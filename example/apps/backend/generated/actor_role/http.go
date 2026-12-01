package actor_role

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_role"
)

type HTTPRecord struct {
	Role     *enum_role.Value `json:"role,omitempty"`
	TenantId *string          `json:"tenantId,omitempty"`
}

func (r *HTTPRecord) ToModel() (Model, error) {
	m := Model{}
	if r.Role != nil {
		elemrole0 := r.Role
		m.Role = *elemrole0
	}
	if r.TenantId != nil {
		elemtenantId0 := r.TenantId
		m.TenantId = *elemtenantId0
	}
	return m, nil
}

func (r *HTTPRecord) ToProjection() (Projection, error) {
	p := Projection{}
	if r.Role != nil {
		p.Role = true
	}
	if r.TenantId != nil {
		p.TenantId = true
	}
	return p, nil
}

type HTTPWhereClause struct {
	// role (Role) search options
	RoleEq     *enum_role.Value   `json:"roleEq,omitempty"`
	RoleNe     *enum_role.Value   `json:"roleNe,omitempty"`
	RoleGt     *enum_role.Value   `json:"roleGt,omitempty"`
	RoleGte    *enum_role.Value   `json:"roleGte,omitempty"`
	RoleLt     *enum_role.Value   `json:"roleLt,omitempty"`
	RoleLte    *enum_role.Value   `json:"roleLte,omitempty"`
	RoleIn     *[]enum_role.Value `json:"roleIn,omitempty"`
	RoleNin    *[]enum_role.Value `json:"roleNin,omitempty"`
	RoleExists *bool              `json:"roleExists,omitempty"`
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
}

func (o HTTPWhereClause) ToWhereClause() (WhereClause, error) {
	to := WhereClause{}
	if o.RoleEq != nil {
		elemroleEq0 := o.RoleEq
		to.RoleEq = elemroleEq0
	}
	if o.RoleNe != nil {
		elemroleNe0 := o.RoleNe
		to.RoleNe = elemroleNe0
	}
	if o.RoleGt != nil {
		elemroleGt0 := o.RoleGt
		to.RoleGt = elemroleGt0
	}
	if o.RoleGte != nil {
		elemroleGte0 := o.RoleGte
		to.RoleGte = elemroleGte0
	}
	if o.RoleLt != nil {
		elemroleLt0 := o.RoleLt
		to.RoleLt = elemroleLt0
	}
	if o.RoleLte != nil {
		elemroleLte0 := o.RoleLte
		to.RoleLte = elemroleLte0
	}
	if o.RoleIn != nil {
		elemroleIn0 := make([]enum_role.Value, 0)
		for _, oroleIn0 := range *o.RoleIn {
			elemroleIn1 := oroleIn0
			elemroleIn0 = append(elemroleIn0, elemroleIn1)
		}
		to.RoleIn = &elemroleIn0
	}
	if o.RoleNin != nil {
		elemroleNin0 := make([]enum_role.Value, 0)
		for _, oroleNin0 := range *o.RoleNin {
			elemroleNin1 := oroleNin0
			elemroleNin0 = append(elemroleNin0, elemroleNin1)
		}
		to.RoleNin = &elemroleNin0
	}
	if o.RoleExists != nil {
		elemroleExists0 := o.RoleExists
		to.RoleExists = elemroleExists0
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
	return to, nil
}

type HTTPSortParams struct {
}

func (s HTTPSortParams) ToSortParams() SortParams {
	to := SortParams{}
	return to
}
