package user

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_trace"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/capability_ceiling"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_role"
)

type HTTPRecord struct {
	Id                *string                        `json:"id,omitempty"`
	AccountId         *string                        `json:"accountId,omitempty"`
	ActorRoles        *[]actor_role.HTTPRecord       `json:"actorRoles,omitempty"`
	AllowedScopes     *[]string                      `json:"allowedScopes,omitempty"`
	AuthorityRevision *int64                         `json:"authorityRevision,omitempty"`
	Ceiling           *capability_ceiling.HTTPRecord `json:"ceiling,omitempty"`
	Created           *actor_trace.HTTPRecord        `json:"created,omitempty"`
	Email             *string                        `json:"email,omitempty"`
	FirstName         *string                        `json:"firstName,omitempty"`
	GroupId           *string                        `json:"groupId,omitempty"`
	Language          *string                        `json:"language,omitempty"`
	LastName          *string                        `json:"lastName,omitempty"`
	Role              *enum_role.Value               `json:"role,omitempty"`
	TenantId          *string                        `json:"tenantId,omitempty"`
	Updated           *actor_trace.HTTPRecord        `json:"updated,omitempty"`
	UpdatedByUser     *actor_trace.HTTPRecord        `json:"updatedByUser,omitempty"`
}

func (r *HTTPRecord) ToModel() (Model, error) {
	m := Model{}
	if r.Id != nil {
		elemid0 := r.Id
		m.Id = *elemid0
	}
	if r.AccountId != nil {
		elemaccountId0 := r.AccountId
		m.AccountId = *elemaccountId0
	}
	if r.ActorRoles != nil {
		elemactorRoles0 := make([]actor_role.Model, 0)
		for _, ractorRoles0 := range *r.ActorRoles {
			elemactorRoles1, err := ractorRoles0.ToModel()
			if err != nil {
				return m, err
			}
			elemactorRoles0 = append(elemactorRoles0, elemactorRoles1)
		}
		m.ActorRoles = elemactorRoles0
	}
	if r.AllowedScopes != nil {
		elemallowedScopes0 := make([]string, 0)
		for _, rallowedScopes0 := range *r.AllowedScopes {
			elemallowedScopes1 := rallowedScopes0
			elemallowedScopes0 = append(elemallowedScopes0, elemallowedScopes1)
		}
		m.AllowedScopes = elemallowedScopes0
	}
	if r.AuthorityRevision != nil {
		elemauthorityRevision0 := r.AuthorityRevision
		m.AuthorityRevision = *elemauthorityRevision0
	}
	if r.Ceiling != nil {
		elemceiling0, err := r.Ceiling.ToModel()
		if err != nil {
			return m, err
		}
		m.Ceiling = elemceiling0
	}
	if r.Created != nil {
		elemcreated0, err := r.Created.ToModel()
		if err != nil {
			return m, err
		}
		m.Created = elemcreated0
	}
	if r.Email != nil {
		elememail0 := r.Email
		m.Email = *elememail0
	}
	if r.FirstName != nil {
		elemfirstName0 := r.FirstName
		m.FirstName = *elemfirstName0
	}
	if r.GroupId != nil {
		elemgroupId0 := r.GroupId
		m.GroupId = *elemgroupId0
	}
	if r.Language != nil {
		elemlanguage0 := r.Language
		m.Language = *elemlanguage0
	}
	if r.LastName != nil {
		elemlastName0 := r.LastName
		m.LastName = *elemlastName0
	}
	if r.Role != nil {
		elemrole0 := r.Role
		m.Role = *elemrole0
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
	if r.AccountId != nil {
		p.AccountId = true
	}
	if r.ActorRoles != nil {
		p.ActorRoles = true
		p.ActorRolesFields = actor_role.NewProjection(true)
	}
	if r.AllowedScopes != nil {
		p.AllowedScopes = true
	}
	if r.AuthorityRevision != nil {
		p.AuthorityRevision = true
	}
	if r.Ceiling != nil {
		p.Ceiling = true
		p.CeilingFields = capability_ceiling.NewProjection(true)
	}
	if r.Created != nil {
		p.Created = true
		p.CreatedFields = actor_trace.NewProjection(true)
	}
	if r.Email != nil {
		p.Email = true
	}
	if r.FirstName != nil {
		p.FirstName = true
	}
	if r.GroupId != nil {
		p.GroupId = true
	}
	if r.Language != nil {
		p.Language = true
	}
	if r.LastName != nil {
		p.LastName = true
	}
	if r.Role != nil {
		p.Role = true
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
type HTTPSelectByEmailIdxQuery struct {
	Email string `json:"email"`
}

type HTTPWhereClause struct {
	// id (Ref<User>) search options
	IdEq     *string   `json:"idEq,omitempty"`
	IdIn     *[]string `json:"idIn,omitempty"`
	IdNin    *[]string `json:"idNin,omitempty"`
	IdExists *bool     `json:"idExists,omitempty"`
	// accountId (Ref<Account>) search options
	AccountIdEq     *string   `json:"accountIdEq,omitempty"`
	AccountIdIn     *[]string `json:"accountIdIn,omitempty"`
	AccountIdNin    *[]string `json:"accountIdNin,omitempty"`
	AccountIdExists *bool     `json:"accountIdExists,omitempty"`
	// actorRoles (List<ActorRole>) search options
	ActorRoles      *actor_role.HTTPWhereClause `json:"actorRoles,omitempty"`
	ActorRolesEmpty *bool                       `json:"actorRolesEmpty,omitempty"`
	// allowedScopes (List<string>) search options
	AllowedScopesEq     *string   `json:"allowedScopesEq,omitempty"`
	AllowedScopesNe     *string   `json:"allowedScopesNe,omitempty"`
	AllowedScopesGt     *string   `json:"allowedScopesGt,omitempty"`
	AllowedScopesGte    *string   `json:"allowedScopesGte,omitempty"`
	AllowedScopesLt     *string   `json:"allowedScopesLt,omitempty"`
	AllowedScopesLte    *string   `json:"allowedScopesLte,omitempty"`
	AllowedScopesIn     *[]string `json:"allowedScopesIn,omitempty"`
	AllowedScopesNin    *[]string `json:"allowedScopesNin,omitempty"`
	AllowedScopesExists *bool     `json:"allowedScopesExists,omitempty"`
	AllowedScopesLike   *string   `json:"allowedScopesLike,omitempty"`
	AllowedScopesNlike  *string   `json:"allowedScopesNlike,omitempty"`
	AllowedScopesEmpty  *bool     `json:"allowedScopesEmpty,omitempty"`
	// authorityRevision (int64) search options
	AuthorityRevisionEq     *int64   `json:"authorityRevisionEq,omitempty"`
	AuthorityRevisionNe     *int64   `json:"authorityRevisionNe,omitempty"`
	AuthorityRevisionGt     *int64   `json:"authorityRevisionGt,omitempty"`
	AuthorityRevisionGte    *int64   `json:"authorityRevisionGte,omitempty"`
	AuthorityRevisionLt     *int64   `json:"authorityRevisionLt,omitempty"`
	AuthorityRevisionLte    *int64   `json:"authorityRevisionLte,omitempty"`
	AuthorityRevisionIn     *[]int64 `json:"authorityRevisionIn,omitempty"`
	AuthorityRevisionNin    *[]int64 `json:"authorityRevisionNin,omitempty"`
	AuthorityRevisionExists *bool    `json:"authorityRevisionExists,omitempty"`
	// ceiling (CapabilityCeiling) search options
	Ceiling *capability_ceiling.HTTPWhereClause `json:"ceiling,omitempty"`
	// created (ActorTrace) search options
	Created *actor_trace.HTTPWhereClause `json:"created,omitempty"`
	// email (string) search options
	EmailEq     *string   `json:"emailEq,omitempty"`
	EmailNe     *string   `json:"emailNe,omitempty"`
	EmailGt     *string   `json:"emailGt,omitempty"`
	EmailGte    *string   `json:"emailGte,omitempty"`
	EmailLt     *string   `json:"emailLt,omitempty"`
	EmailLte    *string   `json:"emailLte,omitempty"`
	EmailIn     *[]string `json:"emailIn,omitempty"`
	EmailNin    *[]string `json:"emailNin,omitempty"`
	EmailExists *bool     `json:"emailExists,omitempty"`
	EmailLike   *string   `json:"emailLike,omitempty"`
	EmailNlike  *string   `json:"emailNlike,omitempty"`
	// firstName (string) search options
	FirstNameEq     *string   `json:"firstNameEq,omitempty"`
	FirstNameNe     *string   `json:"firstNameNe,omitempty"`
	FirstNameGt     *string   `json:"firstNameGt,omitempty"`
	FirstNameGte    *string   `json:"firstNameGte,omitempty"`
	FirstNameLt     *string   `json:"firstNameLt,omitempty"`
	FirstNameLte    *string   `json:"firstNameLte,omitempty"`
	FirstNameIn     *[]string `json:"firstNameIn,omitempty"`
	FirstNameNin    *[]string `json:"firstNameNin,omitempty"`
	FirstNameExists *bool     `json:"firstNameExists,omitempty"`
	FirstNameLike   *string   `json:"firstNameLike,omitempty"`
	FirstNameNlike  *string   `json:"firstNameNlike,omitempty"`
	// groupId (Ref<Group>) search options
	GroupIdEq     *string   `json:"groupIdEq,omitempty"`
	GroupIdIn     *[]string `json:"groupIdIn,omitempty"`
	GroupIdNin    *[]string `json:"groupIdNin,omitempty"`
	GroupIdExists *bool     `json:"groupIdExists,omitempty"`
	// language (string) search options
	LanguageEq     *string   `json:"languageEq,omitempty"`
	LanguageNe     *string   `json:"languageNe,omitempty"`
	LanguageGt     *string   `json:"languageGt,omitempty"`
	LanguageGte    *string   `json:"languageGte,omitempty"`
	LanguageLt     *string   `json:"languageLt,omitempty"`
	LanguageLte    *string   `json:"languageLte,omitempty"`
	LanguageIn     *[]string `json:"languageIn,omitempty"`
	LanguageNin    *[]string `json:"languageNin,omitempty"`
	LanguageExists *bool     `json:"languageExists,omitempty"`
	LanguageLike   *string   `json:"languageLike,omitempty"`
	LanguageNlike  *string   `json:"languageNlike,omitempty"`
	// lastName (string) search options
	LastNameEq     *string   `json:"lastNameEq,omitempty"`
	LastNameNe     *string   `json:"lastNameNe,omitempty"`
	LastNameGt     *string   `json:"lastNameGt,omitempty"`
	LastNameGte    *string   `json:"lastNameGte,omitempty"`
	LastNameLt     *string   `json:"lastNameLt,omitempty"`
	LastNameLte    *string   `json:"lastNameLte,omitempty"`
	LastNameIn     *[]string `json:"lastNameIn,omitempty"`
	LastNameNin    *[]string `json:"lastNameNin,omitempty"`
	LastNameExists *bool     `json:"lastNameExists,omitempty"`
	LastNameLike   *string   `json:"lastNameLike,omitempty"`
	LastNameNlike  *string   `json:"lastNameNlike,omitempty"`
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
func (o HTTPSelectByEmailIdxQuery) ToSelectByEmailIdxQuery() (SelectByEmailIdxQuery, error) {
	to := SelectByEmailIdxQuery{}
	elememail0 := o.Email
	to.Email = elememail0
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
	if o.AccountIdEq != nil {
		elemaccountIdEq0 := o.AccountIdEq
		to.AccountIdEq = elemaccountIdEq0
	}
	if o.AccountIdIn != nil {
		elemaccountIdIn0 := make([]string, 0)
		for _, oaccountIdIn0 := range *o.AccountIdIn {
			elemaccountIdIn1 := oaccountIdIn0
			elemaccountIdIn0 = append(elemaccountIdIn0, elemaccountIdIn1)
		}
		to.AccountIdIn = &elemaccountIdIn0
	}
	if o.AccountIdNin != nil {
		elemaccountIdNin0 := make([]string, 0)
		for _, oaccountIdNin0 := range *o.AccountIdNin {
			elemaccountIdNin1 := oaccountIdNin0
			elemaccountIdNin0 = append(elemaccountIdNin0, elemaccountIdNin1)
		}
		to.AccountIdNin = &elemaccountIdNin0
	}
	if o.AccountIdExists != nil {
		elemaccountIdExists0 := o.AccountIdExists
		to.AccountIdExists = elemaccountIdExists0
	}
	if o.ActorRoles != nil {
		elemactorRoles0, err := o.ActorRoles.ToWhereClause()
		if err != nil {
			return to, err
		}
		to.ActorRoles = &elemactorRoles0
	}
	if o.ActorRolesEmpty != nil {
		elemactorRolesEmpty0 := o.ActorRolesEmpty
		to.ActorRolesEmpty = elemactorRolesEmpty0
	}
	if o.AllowedScopesEq != nil {
		elemallowedScopesEq0 := o.AllowedScopesEq
		to.AllowedScopesEq = elemallowedScopesEq0
	}
	if o.AllowedScopesNe != nil {
		elemallowedScopesNe0 := o.AllowedScopesNe
		to.AllowedScopesNe = elemallowedScopesNe0
	}
	if o.AllowedScopesGt != nil {
		elemallowedScopesGt0 := o.AllowedScopesGt
		to.AllowedScopesGt = elemallowedScopesGt0
	}
	if o.AllowedScopesGte != nil {
		elemallowedScopesGte0 := o.AllowedScopesGte
		to.AllowedScopesGte = elemallowedScopesGte0
	}
	if o.AllowedScopesLt != nil {
		elemallowedScopesLt0 := o.AllowedScopesLt
		to.AllowedScopesLt = elemallowedScopesLt0
	}
	if o.AllowedScopesLte != nil {
		elemallowedScopesLte0 := o.AllowedScopesLte
		to.AllowedScopesLte = elemallowedScopesLte0
	}
	if o.AllowedScopesIn != nil {
		elemallowedScopesIn0 := make([]string, 0)
		for _, oallowedScopesIn0 := range *o.AllowedScopesIn {
			elemallowedScopesIn1 := oallowedScopesIn0
			elemallowedScopesIn0 = append(elemallowedScopesIn0, elemallowedScopesIn1)
		}
		to.AllowedScopesIn = &elemallowedScopesIn0
	}
	if o.AllowedScopesNin != nil {
		elemallowedScopesNin0 := make([]string, 0)
		for _, oallowedScopesNin0 := range *o.AllowedScopesNin {
			elemallowedScopesNin1 := oallowedScopesNin0
			elemallowedScopesNin0 = append(elemallowedScopesNin0, elemallowedScopesNin1)
		}
		to.AllowedScopesNin = &elemallowedScopesNin0
	}
	if o.AllowedScopesExists != nil {
		elemallowedScopesExists0 := o.AllowedScopesExists
		to.AllowedScopesExists = elemallowedScopesExists0
	}
	if o.AllowedScopesLike != nil {
		elemallowedScopesLike0 := o.AllowedScopesLike
		to.AllowedScopesLike = elemallowedScopesLike0
	}
	if o.AllowedScopesNlike != nil {
		elemallowedScopesNlike0 := o.AllowedScopesNlike
		to.AllowedScopesNlike = elemallowedScopesNlike0
	}
	if o.AllowedScopesEmpty != nil {
		elemallowedScopesEmpty0 := o.AllowedScopesEmpty
		to.AllowedScopesEmpty = elemallowedScopesEmpty0
	}
	if o.AuthorityRevisionEq != nil {
		elemauthorityRevisionEq0 := o.AuthorityRevisionEq
		to.AuthorityRevisionEq = elemauthorityRevisionEq0
	}
	if o.AuthorityRevisionNe != nil {
		elemauthorityRevisionNe0 := o.AuthorityRevisionNe
		to.AuthorityRevisionNe = elemauthorityRevisionNe0
	}
	if o.AuthorityRevisionGt != nil {
		elemauthorityRevisionGt0 := o.AuthorityRevisionGt
		to.AuthorityRevisionGt = elemauthorityRevisionGt0
	}
	if o.AuthorityRevisionGte != nil {
		elemauthorityRevisionGte0 := o.AuthorityRevisionGte
		to.AuthorityRevisionGte = elemauthorityRevisionGte0
	}
	if o.AuthorityRevisionLt != nil {
		elemauthorityRevisionLt0 := o.AuthorityRevisionLt
		to.AuthorityRevisionLt = elemauthorityRevisionLt0
	}
	if o.AuthorityRevisionLte != nil {
		elemauthorityRevisionLte0 := o.AuthorityRevisionLte
		to.AuthorityRevisionLte = elemauthorityRevisionLte0
	}
	if o.AuthorityRevisionIn != nil {
		elemauthorityRevisionIn0 := make([]int64, 0)
		for _, oauthorityRevisionIn0 := range *o.AuthorityRevisionIn {
			elemauthorityRevisionIn1 := oauthorityRevisionIn0
			elemauthorityRevisionIn0 = append(elemauthorityRevisionIn0, elemauthorityRevisionIn1)
		}
		to.AuthorityRevisionIn = &elemauthorityRevisionIn0
	}
	if o.AuthorityRevisionNin != nil {
		elemauthorityRevisionNin0 := make([]int64, 0)
		for _, oauthorityRevisionNin0 := range *o.AuthorityRevisionNin {
			elemauthorityRevisionNin1 := oauthorityRevisionNin0
			elemauthorityRevisionNin0 = append(elemauthorityRevisionNin0, elemauthorityRevisionNin1)
		}
		to.AuthorityRevisionNin = &elemauthorityRevisionNin0
	}
	if o.AuthorityRevisionExists != nil {
		elemauthorityRevisionExists0 := o.AuthorityRevisionExists
		to.AuthorityRevisionExists = elemauthorityRevisionExists0
	}
	if o.Ceiling != nil {
		elemceiling0, err := o.Ceiling.ToWhereClause()
		if err != nil {
			return to, err
		}
		to.Ceiling = &elemceiling0
	}
	if o.Created != nil {
		elemcreated0, err := o.Created.ToWhereClause()
		if err != nil {
			return to, err
		}
		to.Created = &elemcreated0
	}
	if o.EmailEq != nil {
		elememailEq0 := o.EmailEq
		to.EmailEq = elememailEq0
	}
	if o.EmailNe != nil {
		elememailNe0 := o.EmailNe
		to.EmailNe = elememailNe0
	}
	if o.EmailGt != nil {
		elememailGt0 := o.EmailGt
		to.EmailGt = elememailGt0
	}
	if o.EmailGte != nil {
		elememailGte0 := o.EmailGte
		to.EmailGte = elememailGte0
	}
	if o.EmailLt != nil {
		elememailLt0 := o.EmailLt
		to.EmailLt = elememailLt0
	}
	if o.EmailLte != nil {
		elememailLte0 := o.EmailLte
		to.EmailLte = elememailLte0
	}
	if o.EmailIn != nil {
		elememailIn0 := make([]string, 0)
		for _, oemailIn0 := range *o.EmailIn {
			elememailIn1 := oemailIn0
			elememailIn0 = append(elememailIn0, elememailIn1)
		}
		to.EmailIn = &elememailIn0
	}
	if o.EmailNin != nil {
		elememailNin0 := make([]string, 0)
		for _, oemailNin0 := range *o.EmailNin {
			elememailNin1 := oemailNin0
			elememailNin0 = append(elememailNin0, elememailNin1)
		}
		to.EmailNin = &elememailNin0
	}
	if o.EmailExists != nil {
		elememailExists0 := o.EmailExists
		to.EmailExists = elememailExists0
	}
	if o.EmailLike != nil {
		elememailLike0 := o.EmailLike
		to.EmailLike = elememailLike0
	}
	if o.EmailNlike != nil {
		elememailNlike0 := o.EmailNlike
		to.EmailNlike = elememailNlike0
	}
	if o.FirstNameEq != nil {
		elemfirstNameEq0 := o.FirstNameEq
		to.FirstNameEq = elemfirstNameEq0
	}
	if o.FirstNameNe != nil {
		elemfirstNameNe0 := o.FirstNameNe
		to.FirstNameNe = elemfirstNameNe0
	}
	if o.FirstNameGt != nil {
		elemfirstNameGt0 := o.FirstNameGt
		to.FirstNameGt = elemfirstNameGt0
	}
	if o.FirstNameGte != nil {
		elemfirstNameGte0 := o.FirstNameGte
		to.FirstNameGte = elemfirstNameGte0
	}
	if o.FirstNameLt != nil {
		elemfirstNameLt0 := o.FirstNameLt
		to.FirstNameLt = elemfirstNameLt0
	}
	if o.FirstNameLte != nil {
		elemfirstNameLte0 := o.FirstNameLte
		to.FirstNameLte = elemfirstNameLte0
	}
	if o.FirstNameIn != nil {
		elemfirstNameIn0 := make([]string, 0)
		for _, ofirstNameIn0 := range *o.FirstNameIn {
			elemfirstNameIn1 := ofirstNameIn0
			elemfirstNameIn0 = append(elemfirstNameIn0, elemfirstNameIn1)
		}
		to.FirstNameIn = &elemfirstNameIn0
	}
	if o.FirstNameNin != nil {
		elemfirstNameNin0 := make([]string, 0)
		for _, ofirstNameNin0 := range *o.FirstNameNin {
			elemfirstNameNin1 := ofirstNameNin0
			elemfirstNameNin0 = append(elemfirstNameNin0, elemfirstNameNin1)
		}
		to.FirstNameNin = &elemfirstNameNin0
	}
	if o.FirstNameExists != nil {
		elemfirstNameExists0 := o.FirstNameExists
		to.FirstNameExists = elemfirstNameExists0
	}
	if o.FirstNameLike != nil {
		elemfirstNameLike0 := o.FirstNameLike
		to.FirstNameLike = elemfirstNameLike0
	}
	if o.FirstNameNlike != nil {
		elemfirstNameNlike0 := o.FirstNameNlike
		to.FirstNameNlike = elemfirstNameNlike0
	}
	if o.GroupIdEq != nil {
		elemgroupIdEq0 := o.GroupIdEq
		to.GroupIdEq = elemgroupIdEq0
	}
	if o.GroupIdIn != nil {
		elemgroupIdIn0 := make([]string, 0)
		for _, ogroupIdIn0 := range *o.GroupIdIn {
			elemgroupIdIn1 := ogroupIdIn0
			elemgroupIdIn0 = append(elemgroupIdIn0, elemgroupIdIn1)
		}
		to.GroupIdIn = &elemgroupIdIn0
	}
	if o.GroupIdNin != nil {
		elemgroupIdNin0 := make([]string, 0)
		for _, ogroupIdNin0 := range *o.GroupIdNin {
			elemgroupIdNin1 := ogroupIdNin0
			elemgroupIdNin0 = append(elemgroupIdNin0, elemgroupIdNin1)
		}
		to.GroupIdNin = &elemgroupIdNin0
	}
	if o.GroupIdExists != nil {
		elemgroupIdExists0 := o.GroupIdExists
		to.GroupIdExists = elemgroupIdExists0
	}
	if o.LanguageEq != nil {
		elemlanguageEq0 := o.LanguageEq
		to.LanguageEq = elemlanguageEq0
	}
	if o.LanguageNe != nil {
		elemlanguageNe0 := o.LanguageNe
		to.LanguageNe = elemlanguageNe0
	}
	if o.LanguageGt != nil {
		elemlanguageGt0 := o.LanguageGt
		to.LanguageGt = elemlanguageGt0
	}
	if o.LanguageGte != nil {
		elemlanguageGte0 := o.LanguageGte
		to.LanguageGte = elemlanguageGte0
	}
	if o.LanguageLt != nil {
		elemlanguageLt0 := o.LanguageLt
		to.LanguageLt = elemlanguageLt0
	}
	if o.LanguageLte != nil {
		elemlanguageLte0 := o.LanguageLte
		to.LanguageLte = elemlanguageLte0
	}
	if o.LanguageIn != nil {
		elemlanguageIn0 := make([]string, 0)
		for _, olanguageIn0 := range *o.LanguageIn {
			elemlanguageIn1 := olanguageIn0
			elemlanguageIn0 = append(elemlanguageIn0, elemlanguageIn1)
		}
		to.LanguageIn = &elemlanguageIn0
	}
	if o.LanguageNin != nil {
		elemlanguageNin0 := make([]string, 0)
		for _, olanguageNin0 := range *o.LanguageNin {
			elemlanguageNin1 := olanguageNin0
			elemlanguageNin0 = append(elemlanguageNin0, elemlanguageNin1)
		}
		to.LanguageNin = &elemlanguageNin0
	}
	if o.LanguageExists != nil {
		elemlanguageExists0 := o.LanguageExists
		to.LanguageExists = elemlanguageExists0
	}
	if o.LanguageLike != nil {
		elemlanguageLike0 := o.LanguageLike
		to.LanguageLike = elemlanguageLike0
	}
	if o.LanguageNlike != nil {
		elemlanguageNlike0 := o.LanguageNlike
		to.LanguageNlike = elemlanguageNlike0
	}
	if o.LastNameEq != nil {
		elemlastNameEq0 := o.LastNameEq
		to.LastNameEq = elemlastNameEq0
	}
	if o.LastNameNe != nil {
		elemlastNameNe0 := o.LastNameNe
		to.LastNameNe = elemlastNameNe0
	}
	if o.LastNameGt != nil {
		elemlastNameGt0 := o.LastNameGt
		to.LastNameGt = elemlastNameGt0
	}
	if o.LastNameGte != nil {
		elemlastNameGte0 := o.LastNameGte
		to.LastNameGte = elemlastNameGte0
	}
	if o.LastNameLt != nil {
		elemlastNameLt0 := o.LastNameLt
		to.LastNameLt = elemlastNameLt0
	}
	if o.LastNameLte != nil {
		elemlastNameLte0 := o.LastNameLte
		to.LastNameLte = elemlastNameLte0
	}
	if o.LastNameIn != nil {
		elemlastNameIn0 := make([]string, 0)
		for _, olastNameIn0 := range *o.LastNameIn {
			elemlastNameIn1 := olastNameIn0
			elemlastNameIn0 = append(elemlastNameIn0, elemlastNameIn1)
		}
		to.LastNameIn = &elemlastNameIn0
	}
	if o.LastNameNin != nil {
		elemlastNameNin0 := make([]string, 0)
		for _, olastNameNin0 := range *o.LastNameNin {
			elemlastNameNin1 := olastNameNin0
			elemlastNameNin0 = append(elemlastNameNin0, elemlastNameNin1)
		}
		to.LastNameNin = &elemlastNameNin0
	}
	if o.LastNameExists != nil {
		elemlastNameExists0 := o.LastNameExists
		to.LastNameExists = elemlastNameExists0
	}
	if o.LastNameLike != nil {
		elemlastNameLike0 := o.LastNameLike
		to.LastNameLike = elemlastNameLike0
	}
	if o.LastNameNlike != nil {
		elemlastNameNlike0 := o.LastNameNlike
		to.LastNameNlike = elemlastNameNlike0
	}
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
	Email     *int8 `json:"email,omitempty"`
	UpdatedAt *int8 `json:"updatedAt,omitempty"`
}

func (s HTTPSortParams) ToSortParams() SortParams {
	to := SortParams{}
	if s.CreatedAt != nil {
		to.CreatedAt = *s.CreatedAt
	}
	if s.Email != nil {
		to.Email = *s.Email
	}
	if s.UpdatedAt != nil {
		to.UpdatedAt = *s.UpdatedAt
	}
	return to
}
