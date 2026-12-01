package user

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_trace"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/capability_ceiling"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_role"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type MongoRecord struct {
	Id                *primitive.ObjectID             `bson:"_id,omitempty"`
	AccountId         *primitive.ObjectID             `bson:"accountId,omitempty"`
	ActorRoles        *[]actor_role.MongoRecord       `bson:"actorRoles,omitempty"`
	AllowedScopes     *[]string                       `bson:"allowedScopes,omitempty"`
	AuthorityRevision *int64                          `bson:"authorityRevision,omitempty"`
	Ceiling           *capability_ceiling.MongoRecord `bson:"ceiling,omitempty"`
	Created           *actor_trace.MongoRecord        `bson:"created,omitempty"`
	Email             *string                         `bson:"email,omitempty"`
	FirstName         *string                         `bson:"firstName,omitempty"`
	GroupId           *primitive.ObjectID             `bson:"groupId,omitempty"`
	Language          *string                         `bson:"language,omitempty"`
	LastName          *string                         `bson:"lastName,omitempty"`
	Role              *enum_role.Value                `bson:"role,omitempty"`
	TenantId          *string                         `bson:"tenantId,omitempty"`
	Updated           *actor_trace.MongoRecord        `bson:"updated,omitempty"`
	UpdatedByUser     *actor_trace.MongoRecord        `bson:"updatedByUser,omitempty"`
}

type MongoUpdateWhereClause struct {
	Id         primitive.ObjectID
	TenantIdIn *[]string
}

func (r *MongoRecord) ToModel() (Model, error) {
	m := Model{}
	if r.Id != nil {
		elemid0 := r.Id.Hex()
		m.Id = elemid0
	}
	if r.AccountId != nil {
		elemaccountId0 := r.AccountId.Hex()
		m.AccountId = elemaccountId0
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
		elemgroupId0 := r.GroupId.Hex()
		m.GroupId = elemgroupId0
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

type MongoSelectByIdQuery struct {
	Id primitive.ObjectID
}
type MongoSelectByEmailIdxQuery struct {
	Email string
}

type MongoWhereClause struct {
	// id (Ref<User>) search options
	IdEq     *primitive.ObjectID
	IdIn     *[]primitive.ObjectID
	IdNin    *[]primitive.ObjectID
	IdExists *bool
	// accountId (Ref<Account>) search options
	AccountIdEq     *primitive.ObjectID
	AccountIdIn     *[]primitive.ObjectID
	AccountIdNin    *[]primitive.ObjectID
	AccountIdExists *bool
	// actorRoles (List<ActorRole>) search options
	ActorRoles      *actor_role.MongoWhereClause
	ActorRolesEmpty *bool
	// allowedScopes (List<string>) search options
	AllowedScopesEq     *string
	AllowedScopesNe     *string
	AllowedScopesGt     *string
	AllowedScopesGte    *string
	AllowedScopesLt     *string
	AllowedScopesLte    *string
	AllowedScopesIn     *[]string
	AllowedScopesNin    *[]string
	AllowedScopesExists *bool
	AllowedScopesLike   *string
	AllowedScopesNlike  *string
	AllowedScopesEmpty  *bool
	// authorityRevision (int64) search options
	AuthorityRevisionEq     *int64
	AuthorityRevisionNe     *int64
	AuthorityRevisionGt     *int64
	AuthorityRevisionGte    *int64
	AuthorityRevisionLt     *int64
	AuthorityRevisionLte    *int64
	AuthorityRevisionIn     *[]int64
	AuthorityRevisionNin    *[]int64
	AuthorityRevisionExists *bool
	// ceiling (CapabilityCeiling) search options
	Ceiling *capability_ceiling.MongoWhereClause
	// created (ActorTrace) search options
	Created *actor_trace.MongoWhereClause
	// email (string) search options
	EmailEq     *string
	EmailNe     *string
	EmailGt     *string
	EmailGte    *string
	EmailLt     *string
	EmailLte    *string
	EmailIn     *[]string
	EmailNin    *[]string
	EmailExists *bool
	EmailLike   *string
	EmailNlike  *string
	// firstName (string) search options
	FirstNameEq     *string
	FirstNameNe     *string
	FirstNameGt     *string
	FirstNameGte    *string
	FirstNameLt     *string
	FirstNameLte    *string
	FirstNameIn     *[]string
	FirstNameNin    *[]string
	FirstNameExists *bool
	FirstNameLike   *string
	FirstNameNlike  *string
	// groupId (Ref<Group>) search options
	GroupIdEq     *primitive.ObjectID
	GroupIdIn     *[]primitive.ObjectID
	GroupIdNin    *[]primitive.ObjectID
	GroupIdExists *bool
	// language (string) search options
	LanguageEq     *string
	LanguageNe     *string
	LanguageGt     *string
	LanguageGte    *string
	LanguageLt     *string
	LanguageLte    *string
	LanguageIn     *[]string
	LanguageNin    *[]string
	LanguageExists *bool
	LanguageLike   *string
	LanguageNlike  *string
	// lastName (string) search options
	LastNameEq     *string
	LastNameNe     *string
	LastNameGt     *string
	LastNameGte    *string
	LastNameLt     *string
	LastNameLte    *string
	LastNameIn     *[]string
	LastNameNin    *[]string
	LastNameExists *bool
	LastNameLike   *string
	LastNameNlike  *string
	// role (Role) search options
	RoleEq     *enum_role.Value
	RoleNe     *enum_role.Value
	RoleGt     *enum_role.Value
	RoleGte    *enum_role.Value
	RoleLt     *enum_role.Value
	RoleLte    *enum_role.Value
	RoleIn     *[]enum_role.Value
	RoleNin    *[]enum_role.Value
	RoleExists *bool
	// tenantId (string) search options
	TenantIdEq     *string
	TenantIdNe     *string
	TenantIdGt     *string
	TenantIdGte    *string
	TenantIdLt     *string
	TenantIdLte    *string
	TenantIdIn     *[]string
	TenantIdNin    *[]string
	TenantIdExists *bool
	TenantIdLike   *string
	TenantIdNlike  *string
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
	if o.AccountIdEq != nil {
		query := bson.M{}
		query["accountId"] = o.AccountIdEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AccountIdIn != nil {
		query := bson.M{}
		query["accountId"] = bson.M{"$in": o.AccountIdIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AccountIdNin != nil {
		query := bson.M{}
		query["accountId"] = bson.M{"$nin": o.AccountIdNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AccountIdExists != nil {
		query := bson.M{}
		query["accountId"] = bson.M{"$exists": *o.AccountIdExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.ActorRoles != nil {
		query := bson.M{}
		actorRolesQuery, err := o.ActorRoles.GetQueryParts()
		if err != nil {
			return nil, err
		}
		for _, part := range actorRolesQuery {
			partAsBsonM, ok := part.(bson.M)
			if !ok {
				continue
			}
			and = append(and, prefixNestedQuery("actorRoles.", partAsBsonM))
		}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.ActorRolesEmpty != nil {
		query := bson.M{}
		if *o.ActorRolesEmpty {
			query["$or"] = bson.A{
				bson.M{"actorRoles": nil},
				bson.M{"actorRoles": bson.A{}},
				bson.M{"actorRoles": bson.M{"$exists": false}},
			}
		} else {
			query["actorRoles"] = bson.M{
				"$ne":     nil,
				"$not":    bson.M{"$size": 0},
				"$exists": true,
			}
		}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AllowedScopesEq != nil {
		query := bson.M{}
		query["allowedScopes"] = o.AllowedScopesEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AllowedScopesNe != nil {
		query := bson.M{}
		query["allowedScopes"] = bson.M{"$ne": o.AllowedScopesNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AllowedScopesGt != nil {
		query := bson.M{}
		query["allowedScopes"] = bson.M{"$gt": o.AllowedScopesGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AllowedScopesGte != nil {
		query := bson.M{}
		query["allowedScopes"] = bson.M{"$gte": o.AllowedScopesGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AllowedScopesLt != nil {
		query := bson.M{}
		query["allowedScopes"] = bson.M{"$lt": o.AllowedScopesLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AllowedScopesLte != nil {
		query := bson.M{}
		query["allowedScopes"] = bson.M{"$lte": o.AllowedScopesLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AllowedScopesIn != nil {
		query := bson.M{}
		query["allowedScopes"] = bson.M{"$in": o.AllowedScopesIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AllowedScopesNin != nil {
		query := bson.M{}
		query["allowedScopes"] = bson.M{"$nin": o.AllowedScopesNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AllowedScopesExists != nil {
		query := bson.M{}
		query["allowedScopes"] = bson.M{"$exists": *o.AllowedScopesExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AllowedScopesLike != nil {
		query := bson.M{}
		query["allowedScopes"] = bson.M{"$regex": o.AllowedScopesLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AllowedScopesNlike != nil {
		query := bson.M{}
		query["allowedScopes"] = bson.M{"$not": bson.M{"$regex": o.AllowedScopesNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AllowedScopesEmpty != nil {
		query := bson.M{}
		if *o.AllowedScopesEmpty {
			query["$or"] = bson.A{
				bson.M{"allowedScopes": nil},
				bson.M{"allowedScopes": bson.A{}},
				bson.M{"allowedScopes": bson.M{"$exists": false}},
			}
		} else {
			query["allowedScopes"] = bson.M{
				"$ne":     nil,
				"$not":    bson.M{"$size": 0},
				"$exists": true,
			}
		}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AuthorityRevisionEq != nil {
		query := bson.M{}
		query["authorityRevision"] = o.AuthorityRevisionEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AuthorityRevisionNe != nil {
		query := bson.M{}
		query["authorityRevision"] = bson.M{"$ne": o.AuthorityRevisionNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AuthorityRevisionGt != nil {
		query := bson.M{}
		query["authorityRevision"] = bson.M{"$gt": o.AuthorityRevisionGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AuthorityRevisionGte != nil {
		query := bson.M{}
		query["authorityRevision"] = bson.M{"$gte": o.AuthorityRevisionGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AuthorityRevisionLt != nil {
		query := bson.M{}
		query["authorityRevision"] = bson.M{"$lt": o.AuthorityRevisionLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AuthorityRevisionLte != nil {
		query := bson.M{}
		query["authorityRevision"] = bson.M{"$lte": o.AuthorityRevisionLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AuthorityRevisionIn != nil {
		query := bson.M{}
		query["authorityRevision"] = bson.M{"$in": o.AuthorityRevisionIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AuthorityRevisionNin != nil {
		query := bson.M{}
		query["authorityRevision"] = bson.M{"$nin": o.AuthorityRevisionNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AuthorityRevisionExists != nil {
		query := bson.M{}
		query["authorityRevision"] = bson.M{"$exists": *o.AuthorityRevisionExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Ceiling != nil {
		query := bson.M{}
		ceilingQuery, err := o.Ceiling.GetQueryParts()
		if err != nil {
			return nil, err
		}
		for _, part := range ceilingQuery {
			partAsBsonM, ok := part.(bson.M)
			if !ok {
				continue
			}
			and = append(and, prefixNestedQuery("ceiling.", partAsBsonM))
		}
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
	if o.EmailEq != nil {
		query := bson.M{}
		query["email"] = o.EmailEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.EmailNe != nil {
		query := bson.M{}
		query["email"] = bson.M{"$ne": o.EmailNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.EmailGt != nil {
		query := bson.M{}
		query["email"] = bson.M{"$gt": o.EmailGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.EmailGte != nil {
		query := bson.M{}
		query["email"] = bson.M{"$gte": o.EmailGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.EmailLt != nil {
		query := bson.M{}
		query["email"] = bson.M{"$lt": o.EmailLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.EmailLte != nil {
		query := bson.M{}
		query["email"] = bson.M{"$lte": o.EmailLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.EmailIn != nil {
		query := bson.M{}
		query["email"] = bson.M{"$in": o.EmailIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.EmailNin != nil {
		query := bson.M{}
		query["email"] = bson.M{"$nin": o.EmailNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.EmailExists != nil {
		query := bson.M{}
		query["email"] = bson.M{"$exists": *o.EmailExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.EmailLike != nil {
		query := bson.M{}
		query["email"] = bson.M{"$regex": o.EmailLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.EmailNlike != nil {
		query := bson.M{}
		query["email"] = bson.M{"$not": bson.M{"$regex": o.EmailNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.FirstNameEq != nil {
		query := bson.M{}
		query["firstName"] = o.FirstNameEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.FirstNameNe != nil {
		query := bson.M{}
		query["firstName"] = bson.M{"$ne": o.FirstNameNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.FirstNameGt != nil {
		query := bson.M{}
		query["firstName"] = bson.M{"$gt": o.FirstNameGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.FirstNameGte != nil {
		query := bson.M{}
		query["firstName"] = bson.M{"$gte": o.FirstNameGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.FirstNameLt != nil {
		query := bson.M{}
		query["firstName"] = bson.M{"$lt": o.FirstNameLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.FirstNameLte != nil {
		query := bson.M{}
		query["firstName"] = bson.M{"$lte": o.FirstNameLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.FirstNameIn != nil {
		query := bson.M{}
		query["firstName"] = bson.M{"$in": o.FirstNameIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.FirstNameNin != nil {
		query := bson.M{}
		query["firstName"] = bson.M{"$nin": o.FirstNameNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.FirstNameExists != nil {
		query := bson.M{}
		query["firstName"] = bson.M{"$exists": *o.FirstNameExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.FirstNameLike != nil {
		query := bson.M{}
		query["firstName"] = bson.M{"$regex": o.FirstNameLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.FirstNameNlike != nil {
		query := bson.M{}
		query["firstName"] = bson.M{"$not": bson.M{"$regex": o.FirstNameNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.GroupIdEq != nil {
		query := bson.M{}
		query["groupId"] = o.GroupIdEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.GroupIdIn != nil {
		query := bson.M{}
		query["groupId"] = bson.M{"$in": o.GroupIdIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.GroupIdNin != nil {
		query := bson.M{}
		query["groupId"] = bson.M{"$nin": o.GroupIdNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.GroupIdExists != nil {
		query := bson.M{}
		query["groupId"] = bson.M{"$exists": *o.GroupIdExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LanguageEq != nil {
		query := bson.M{}
		query["language"] = o.LanguageEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LanguageNe != nil {
		query := bson.M{}
		query["language"] = bson.M{"$ne": o.LanguageNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LanguageGt != nil {
		query := bson.M{}
		query["language"] = bson.M{"$gt": o.LanguageGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LanguageGte != nil {
		query := bson.M{}
		query["language"] = bson.M{"$gte": o.LanguageGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LanguageLt != nil {
		query := bson.M{}
		query["language"] = bson.M{"$lt": o.LanguageLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LanguageLte != nil {
		query := bson.M{}
		query["language"] = bson.M{"$lte": o.LanguageLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LanguageIn != nil {
		query := bson.M{}
		query["language"] = bson.M{"$in": o.LanguageIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LanguageNin != nil {
		query := bson.M{}
		query["language"] = bson.M{"$nin": o.LanguageNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LanguageExists != nil {
		query := bson.M{}
		query["language"] = bson.M{"$exists": *o.LanguageExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LanguageLike != nil {
		query := bson.M{}
		query["language"] = bson.M{"$regex": o.LanguageLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LanguageNlike != nil {
		query := bson.M{}
		query["language"] = bson.M{"$not": bson.M{"$regex": o.LanguageNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LastNameEq != nil {
		query := bson.M{}
		query["lastName"] = o.LastNameEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LastNameNe != nil {
		query := bson.M{}
		query["lastName"] = bson.M{"$ne": o.LastNameNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LastNameGt != nil {
		query := bson.M{}
		query["lastName"] = bson.M{"$gt": o.LastNameGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LastNameGte != nil {
		query := bson.M{}
		query["lastName"] = bson.M{"$gte": o.LastNameGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LastNameLt != nil {
		query := bson.M{}
		query["lastName"] = bson.M{"$lt": o.LastNameLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LastNameLte != nil {
		query := bson.M{}
		query["lastName"] = bson.M{"$lte": o.LastNameLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LastNameIn != nil {
		query := bson.M{}
		query["lastName"] = bson.M{"$in": o.LastNameIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LastNameNin != nil {
		query := bson.M{}
		query["lastName"] = bson.M{"$nin": o.LastNameNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LastNameExists != nil {
		query := bson.M{}
		query["lastName"] = bson.M{"$exists": *o.LastNameExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LastNameLike != nil {
		query := bson.M{}
		query["lastName"] = bson.M{"$regex": o.LastNameLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LastNameNlike != nil {
		query := bson.M{}
		query["lastName"] = bson.M{"$not": bson.M{"$regex": o.LastNameNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleEq != nil {
		query := bson.M{}
		query["role"] = o.RoleEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleNe != nil {
		query := bson.M{}
		query["role"] = bson.M{"$ne": o.RoleNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleGt != nil {
		query := bson.M{}
		query["role"] = bson.M{"$gt": o.RoleGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleGte != nil {
		query := bson.M{}
		query["role"] = bson.M{"$gte": o.RoleGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleLt != nil {
		query := bson.M{}
		query["role"] = bson.M{"$lt": o.RoleLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleLte != nil {
		query := bson.M{}
		query["role"] = bson.M{"$lte": o.RoleLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleIn != nil {
		query := bson.M{}
		query["role"] = bson.M{"$in": o.RoleIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleNin != nil {
		query := bson.M{}
		query["role"] = bson.M{"$nin": o.RoleNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RoleExists != nil {
		query := bson.M{}
		query["role"] = bson.M{"$exists": *o.RoleExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdEq != nil {
		query := bson.M{}
		query["tenantId"] = o.TenantIdEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdNe != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$ne": o.TenantIdNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdGt != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$gt": o.TenantIdGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdGte != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$gte": o.TenantIdGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdLt != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$lt": o.TenantIdLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdLte != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$lte": o.TenantIdLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdIn != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$in": o.TenantIdIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdNin != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$nin": o.TenantIdNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdExists != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$exists": *o.TenantIdExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdLike != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$regex": o.TenantIdLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TenantIdNlike != nil {
		query := bson.M{}
		query["tenantId"] = bson.M{"$not": bson.M{"$regex": o.TenantIdNlike, "$options": "i"}}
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
	Email     int8
	UpdatedAt int8
}
