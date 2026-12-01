package task

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_trace"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_task_priority"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_task_status"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_reservation"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"time"
)

type MongoRecord struct {
	Id             *primitive.ObjectID           `bson:"_id,omitempty"`
	AssigneeId     *string                       `bson:"assigneeId,omitempty"`
	Comments       *[]task_comment.MongoRecord   `bson:"comments,omitempty"`
	Counter32      *int32                        `bson:"counter32,omitempty"`
	Counter64      *int64                        `bson:"counter64,omitempty"`
	Created        *actor_trace.MongoRecord      `bson:"created,omitempty"`
	Description    *string                       `bson:"description,omitempty"`
	DueDate        *time.Time                    `bson:"dueDate,omitempty"`
	LatestComment  *task_comment.MongoRecord     `bson:"latestComment,omitempty"`
	Priority       *enum_task_priority.Value     `bson:"priority,omitempty"`
	RequiredTags   *[]string                     `bson:"requiredTags,omitempty"`
	Reservation    *task_reservation.MongoRecord `bson:"reservation,omitempty"`
	RestrictedNote *string                       `bson:"restrictedNote,omitempty"`
	Status         *enum_task_status.Value       `bson:"status,omitempty"`
	Tags           *[]string                     `bson:"tags,omitempty"`
	Title          *string                       `bson:"title,omitempty"`
	Updated        *actor_trace.MongoRecord      `bson:"updated,omitempty"`
	UpdatedByUser  *actor_trace.MongoRecord      `bson:"updatedByUser,omitempty"`
}

type MongoUpdateWhereClause struct {
	Id primitive.ObjectID
}

func (r *MongoRecord) ToModel() (Model, error) {
	m := Model{}
	if r.Id != nil {
		elemid0 := r.Id.Hex()
		m.Id = elemid0
	}
	if r.AssigneeId != nil {
		elemassigneeId0 := r.AssigneeId
		m.AssigneeId = *elemassigneeId0
	}
	if r.Comments != nil {
		elemcomments0 := make([]task_comment.Model, 0)
		for _, rcomments0 := range *r.Comments {
			elemcomments1, err := rcomments0.ToModel()
			if err != nil {
				return m, err
			}
			elemcomments0 = append(elemcomments0, elemcomments1)
		}
		m.Comments = elemcomments0
	}
	if r.Counter32 != nil {
		elemcounter320 := r.Counter32
		m.Counter32 = *elemcounter320
	}
	if r.Counter64 != nil {
		elemcounter640 := r.Counter64
		m.Counter64 = *elemcounter640
	}
	if r.Created != nil {
		elemcreated0, err := r.Created.ToModel()
		if err != nil {
			return m, err
		}
		m.Created = elemcreated0
	}
	if r.Description != nil {
		elemdescription0 := r.Description
		m.Description = *elemdescription0
	}
	if r.DueDate != nil {
		elemdueDate0 := r.DueDate
		m.DueDate = *elemdueDate0
	}
	if r.LatestComment != nil {
		elemlatestComment0, err := r.LatestComment.ToModel()
		if err != nil {
			return m, err
		}
		m.LatestComment = elemlatestComment0
	}
	if r.Priority != nil {
		elempriority0 := r.Priority
		m.Priority = *elempriority0
	}
	if r.RequiredTags != nil {
		elemrequiredTags0 := make([]string, 0)
		for _, rrequiredTags0 := range *r.RequiredTags {
			elemrequiredTags1 := rrequiredTags0
			elemrequiredTags0 = append(elemrequiredTags0, elemrequiredTags1)
		}
		m.RequiredTags = elemrequiredTags0
	}
	if r.Reservation != nil {
		elemreservation0, err := r.Reservation.ToModel()
		if err != nil {
			return m, err
		}
		m.Reservation = elemreservation0
	}
	if r.RestrictedNote != nil {
		elemrestrictedNote0 := r.RestrictedNote
		m.RestrictedNote = *elemrestrictedNote0
	}
	if r.Status != nil {
		elemstatus0 := r.Status
		m.Status = *elemstatus0
	}
	if r.Tags != nil {
		elemtags0 := make([]string, 0)
		for _, rtags0 := range *r.Tags {
			elemtags1 := rtags0
			elemtags0 = append(elemtags0, elemtags1)
		}
		m.Tags = elemtags0
	}
	if r.Title != nil {
		elemtitle0 := r.Title
		m.Title = *elemtitle0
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

type MongoWhereClause struct {
	// id (Ref<Task>) search options
	IdEq     *primitive.ObjectID
	IdIn     *[]primitive.ObjectID
	IdNin    *[]primitive.ObjectID
	IdExists *bool
	// assigneeId (string) search options
	AssigneeIdEq     *string
	AssigneeIdNe     *string
	AssigneeIdGt     *string
	AssigneeIdGte    *string
	AssigneeIdLt     *string
	AssigneeIdLte    *string
	AssigneeIdIn     *[]string
	AssigneeIdNin    *[]string
	AssigneeIdExists *bool
	AssigneeIdLike   *string
	AssigneeIdNlike  *string
	// comments (List<TaskComment>) search options
	Comments      *task_comment.MongoWhereClause
	CommentsEmpty *bool
	// counter32 (int32) search options
	Counter32Eq     *int32
	Counter32Ne     *int32
	Counter32Gt     *int32
	Counter32Gte    *int32
	Counter32Lt     *int32
	Counter32Lte    *int32
	Counter32In     *[]int32
	Counter32Nin    *[]int32
	Counter32Exists *bool
	// counter64 (int64) search options
	Counter64Eq     *int64
	Counter64Ne     *int64
	Counter64Gt     *int64
	Counter64Gte    *int64
	Counter64Lt     *int64
	Counter64Lte    *int64
	Counter64In     *[]int64
	Counter64Nin    *[]int64
	Counter64Exists *bool
	// created (ActorTrace) search options
	Created *actor_trace.MongoWhereClause
	// description (string) search options
	DescriptionEq     *string
	DescriptionNe     *string
	DescriptionGt     *string
	DescriptionGte    *string
	DescriptionLt     *string
	DescriptionLte    *string
	DescriptionIn     *[]string
	DescriptionNin    *[]string
	DescriptionExists *bool
	DescriptionLike   *string
	DescriptionNlike  *string
	// dueDate (timestamp) search options
	DueDateEq     *time.Time
	DueDateNe     *time.Time
	DueDateGt     *time.Time
	DueDateGte    *time.Time
	DueDateLt     *time.Time
	DueDateLte    *time.Time
	DueDateIn     *[]time.Time
	DueDateNin    *[]time.Time
	DueDateExists *bool
	// latestComment (TaskComment) search options
	LatestComment *task_comment.MongoWhereClause
	// priority (TaskPriority) search options
	PriorityEq     *enum_task_priority.Value
	PriorityNe     *enum_task_priority.Value
	PriorityGt     *enum_task_priority.Value
	PriorityGte    *enum_task_priority.Value
	PriorityLt     *enum_task_priority.Value
	PriorityLte    *enum_task_priority.Value
	PriorityIn     *[]enum_task_priority.Value
	PriorityNin    *[]enum_task_priority.Value
	PriorityExists *bool
	// requiredTags (List<string>) search options
	RequiredTagsEq     *string
	RequiredTagsNe     *string
	RequiredTagsGt     *string
	RequiredTagsGte    *string
	RequiredTagsLt     *string
	RequiredTagsLte    *string
	RequiredTagsIn     *[]string
	RequiredTagsNin    *[]string
	RequiredTagsExists *bool
	RequiredTagsLike   *string
	RequiredTagsNlike  *string
	RequiredTagsEmpty  *bool
	// reservation (TaskReservation) search options
	Reservation *task_reservation.MongoWhereClause
	// restrictedNote (string) search options
	RestrictedNoteEq     *string
	RestrictedNoteNe     *string
	RestrictedNoteGt     *string
	RestrictedNoteGte    *string
	RestrictedNoteLt     *string
	RestrictedNoteLte    *string
	RestrictedNoteIn     *[]string
	RestrictedNoteNin    *[]string
	RestrictedNoteExists *bool
	RestrictedNoteLike   *string
	RestrictedNoteNlike  *string
	// status (TaskStatus) search options
	StatusEq     *enum_task_status.Value
	StatusNe     *enum_task_status.Value
	StatusGt     *enum_task_status.Value
	StatusGte    *enum_task_status.Value
	StatusLt     *enum_task_status.Value
	StatusLte    *enum_task_status.Value
	StatusIn     *[]enum_task_status.Value
	StatusNin    *[]enum_task_status.Value
	StatusExists *bool
	// tags (List<string>) search options
	TagsEq     *string
	TagsNe     *string
	TagsGt     *string
	TagsGte    *string
	TagsLt     *string
	TagsLte    *string
	TagsIn     *[]string
	TagsNin    *[]string
	TagsExists *bool
	TagsLike   *string
	TagsNlike  *string
	TagsEmpty  *bool
	// title (string) search options
	TitleEq     *string
	TitleNe     *string
	TitleGt     *string
	TitleGte    *string
	TitleLt     *string
	TitleLte    *string
	TitleIn     *[]string
	TitleNin    *[]string
	TitleExists *bool
	TitleLike   *string
	TitleNlike  *string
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
	if o.AssigneeIdEq != nil {
		query := bson.M{}
		query["assigneeId"] = o.AssigneeIdEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AssigneeIdNe != nil {
		query := bson.M{}
		query["assigneeId"] = bson.M{"$ne": o.AssigneeIdNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AssigneeIdGt != nil {
		query := bson.M{}
		query["assigneeId"] = bson.M{"$gt": o.AssigneeIdGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AssigneeIdGte != nil {
		query := bson.M{}
		query["assigneeId"] = bson.M{"$gte": o.AssigneeIdGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AssigneeIdLt != nil {
		query := bson.M{}
		query["assigneeId"] = bson.M{"$lt": o.AssigneeIdLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AssigneeIdLte != nil {
		query := bson.M{}
		query["assigneeId"] = bson.M{"$lte": o.AssigneeIdLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AssigneeIdIn != nil {
		query := bson.M{}
		query["assigneeId"] = bson.M{"$in": o.AssigneeIdIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AssigneeIdNin != nil {
		query := bson.M{}
		query["assigneeId"] = bson.M{"$nin": o.AssigneeIdNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AssigneeIdExists != nil {
		query := bson.M{}
		query["assigneeId"] = bson.M{"$exists": *o.AssigneeIdExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AssigneeIdLike != nil {
		query := bson.M{}
		query["assigneeId"] = bson.M{"$regex": o.AssigneeIdLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.AssigneeIdNlike != nil {
		query := bson.M{}
		query["assigneeId"] = bson.M{"$not": bson.M{"$regex": o.AssigneeIdNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Comments != nil {
		query := bson.M{}
		commentsQuery, err := o.Comments.GetQueryParts()
		if err != nil {
			return nil, err
		}
		for _, part := range commentsQuery {
			partAsBsonM, ok := part.(bson.M)
			if !ok {
				continue
			}
			and = append(and, prefixNestedQuery("comments.", partAsBsonM))
		}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.CommentsEmpty != nil {
		query := bson.M{}
		if *o.CommentsEmpty {
			query["$or"] = bson.A{
				bson.M{"comments": nil},
				bson.M{"comments": bson.A{}},
				bson.M{"comments": bson.M{"$exists": false}},
			}
		} else {
			query["comments"] = bson.M{
				"$ne":     nil,
				"$not":    bson.M{"$size": 0},
				"$exists": true,
			}
		}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter32Eq != nil {
		query := bson.M{}
		query["counter32"] = o.Counter32Eq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter32Ne != nil {
		query := bson.M{}
		query["counter32"] = bson.M{"$ne": o.Counter32Ne}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter32Gt != nil {
		query := bson.M{}
		query["counter32"] = bson.M{"$gt": o.Counter32Gt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter32Gte != nil {
		query := bson.M{}
		query["counter32"] = bson.M{"$gte": o.Counter32Gte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter32Lt != nil {
		query := bson.M{}
		query["counter32"] = bson.M{"$lt": o.Counter32Lt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter32Lte != nil {
		query := bson.M{}
		query["counter32"] = bson.M{"$lte": o.Counter32Lte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter32In != nil {
		query := bson.M{}
		query["counter32"] = bson.M{"$in": o.Counter32In}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter32Nin != nil {
		query := bson.M{}
		query["counter32"] = bson.M{"$nin": o.Counter32Nin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter32Exists != nil {
		query := bson.M{}
		query["counter32"] = bson.M{"$exists": *o.Counter32Exists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter64Eq != nil {
		query := bson.M{}
		query["counter64"] = o.Counter64Eq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter64Ne != nil {
		query := bson.M{}
		query["counter64"] = bson.M{"$ne": o.Counter64Ne}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter64Gt != nil {
		query := bson.M{}
		query["counter64"] = bson.M{"$gt": o.Counter64Gt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter64Gte != nil {
		query := bson.M{}
		query["counter64"] = bson.M{"$gte": o.Counter64Gte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter64Lt != nil {
		query := bson.M{}
		query["counter64"] = bson.M{"$lt": o.Counter64Lt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter64Lte != nil {
		query := bson.M{}
		query["counter64"] = bson.M{"$lte": o.Counter64Lte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter64In != nil {
		query := bson.M{}
		query["counter64"] = bson.M{"$in": o.Counter64In}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter64Nin != nil {
		query := bson.M{}
		query["counter64"] = bson.M{"$nin": o.Counter64Nin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Counter64Exists != nil {
		query := bson.M{}
		query["counter64"] = bson.M{"$exists": *o.Counter64Exists}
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
	if o.DescriptionEq != nil {
		query := bson.M{}
		query["description"] = o.DescriptionEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionNe != nil {
		query := bson.M{}
		query["description"] = bson.M{"$ne": o.DescriptionNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionGt != nil {
		query := bson.M{}
		query["description"] = bson.M{"$gt": o.DescriptionGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionGte != nil {
		query := bson.M{}
		query["description"] = bson.M{"$gte": o.DescriptionGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionLt != nil {
		query := bson.M{}
		query["description"] = bson.M{"$lt": o.DescriptionLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionLte != nil {
		query := bson.M{}
		query["description"] = bson.M{"$lte": o.DescriptionLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionIn != nil {
		query := bson.M{}
		query["description"] = bson.M{"$in": o.DescriptionIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionNin != nil {
		query := bson.M{}
		query["description"] = bson.M{"$nin": o.DescriptionNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionExists != nil {
		query := bson.M{}
		query["description"] = bson.M{"$exists": *o.DescriptionExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionLike != nil {
		query := bson.M{}
		query["description"] = bson.M{"$regex": o.DescriptionLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DescriptionNlike != nil {
		query := bson.M{}
		query["description"] = bson.M{"$not": bson.M{"$regex": o.DescriptionNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DueDateEq != nil {
		query := bson.M{}
		query["dueDate"] = o.DueDateEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DueDateNe != nil {
		query := bson.M{}
		query["dueDate"] = bson.M{"$ne": o.DueDateNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DueDateGt != nil {
		query := bson.M{}
		query["dueDate"] = bson.M{"$gt": o.DueDateGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DueDateGte != nil {
		query := bson.M{}
		query["dueDate"] = bson.M{"$gte": o.DueDateGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DueDateLt != nil {
		query := bson.M{}
		query["dueDate"] = bson.M{"$lt": o.DueDateLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DueDateLte != nil {
		query := bson.M{}
		query["dueDate"] = bson.M{"$lte": o.DueDateLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DueDateIn != nil {
		query := bson.M{}
		query["dueDate"] = bson.M{"$in": o.DueDateIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DueDateNin != nil {
		query := bson.M{}
		query["dueDate"] = bson.M{"$nin": o.DueDateNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.DueDateExists != nil {
		query := bson.M{}
		query["dueDate"] = bson.M{"$exists": *o.DueDateExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.LatestComment != nil {
		query := bson.M{}
		latestCommentQuery, err := o.LatestComment.GetQueryParts()
		if err != nil {
			return nil, err
		}
		for _, part := range latestCommentQuery {
			partAsBsonM, ok := part.(bson.M)
			if !ok {
				continue
			}
			and = append(and, prefixNestedQuery("latestComment.", partAsBsonM))
		}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.PriorityEq != nil {
		query := bson.M{}
		query["priority"] = o.PriorityEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.PriorityNe != nil {
		query := bson.M{}
		query["priority"] = bson.M{"$ne": o.PriorityNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.PriorityGt != nil {
		query := bson.M{}
		query["priority"] = bson.M{"$gt": o.PriorityGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.PriorityGte != nil {
		query := bson.M{}
		query["priority"] = bson.M{"$gte": o.PriorityGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.PriorityLt != nil {
		query := bson.M{}
		query["priority"] = bson.M{"$lt": o.PriorityLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.PriorityLte != nil {
		query := bson.M{}
		query["priority"] = bson.M{"$lte": o.PriorityLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.PriorityIn != nil {
		query := bson.M{}
		query["priority"] = bson.M{"$in": o.PriorityIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.PriorityNin != nil {
		query := bson.M{}
		query["priority"] = bson.M{"$nin": o.PriorityNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.PriorityExists != nil {
		query := bson.M{}
		query["priority"] = bson.M{"$exists": *o.PriorityExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RequiredTagsEq != nil {
		query := bson.M{}
		query["requiredTags"] = o.RequiredTagsEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RequiredTagsNe != nil {
		query := bson.M{}
		query["requiredTags"] = bson.M{"$ne": o.RequiredTagsNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RequiredTagsGt != nil {
		query := bson.M{}
		query["requiredTags"] = bson.M{"$gt": o.RequiredTagsGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RequiredTagsGte != nil {
		query := bson.M{}
		query["requiredTags"] = bson.M{"$gte": o.RequiredTagsGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RequiredTagsLt != nil {
		query := bson.M{}
		query["requiredTags"] = bson.M{"$lt": o.RequiredTagsLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RequiredTagsLte != nil {
		query := bson.M{}
		query["requiredTags"] = bson.M{"$lte": o.RequiredTagsLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RequiredTagsIn != nil {
		query := bson.M{}
		query["requiredTags"] = bson.M{"$in": o.RequiredTagsIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RequiredTagsNin != nil {
		query := bson.M{}
		query["requiredTags"] = bson.M{"$nin": o.RequiredTagsNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RequiredTagsExists != nil {
		query := bson.M{}
		query["requiredTags"] = bson.M{"$exists": *o.RequiredTagsExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RequiredTagsLike != nil {
		query := bson.M{}
		query["requiredTags"] = bson.M{"$regex": o.RequiredTagsLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RequiredTagsNlike != nil {
		query := bson.M{}
		query["requiredTags"] = bson.M{"$not": bson.M{"$regex": o.RequiredTagsNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RequiredTagsEmpty != nil {
		query := bson.M{}
		if *o.RequiredTagsEmpty {
			query["$or"] = bson.A{
				bson.M{"requiredTags": nil},
				bson.M{"requiredTags": bson.A{}},
				bson.M{"requiredTags": bson.M{"$exists": false}},
			}
		} else {
			query["requiredTags"] = bson.M{
				"$ne":     nil,
				"$not":    bson.M{"$size": 0},
				"$exists": true,
			}
		}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.Reservation != nil {
		query := bson.M{}
		reservationQuery, err := o.Reservation.GetQueryParts()
		if err != nil {
			return nil, err
		}
		for _, part := range reservationQuery {
			partAsBsonM, ok := part.(bson.M)
			if !ok {
				continue
			}
			and = append(and, prefixNestedQuery("reservation.", partAsBsonM))
		}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RestrictedNoteEq != nil {
		query := bson.M{}
		query["restrictedNote"] = o.RestrictedNoteEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RestrictedNoteNe != nil {
		query := bson.M{}
		query["restrictedNote"] = bson.M{"$ne": o.RestrictedNoteNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RestrictedNoteGt != nil {
		query := bson.M{}
		query["restrictedNote"] = bson.M{"$gt": o.RestrictedNoteGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RestrictedNoteGte != nil {
		query := bson.M{}
		query["restrictedNote"] = bson.M{"$gte": o.RestrictedNoteGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RestrictedNoteLt != nil {
		query := bson.M{}
		query["restrictedNote"] = bson.M{"$lt": o.RestrictedNoteLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RestrictedNoteLte != nil {
		query := bson.M{}
		query["restrictedNote"] = bson.M{"$lte": o.RestrictedNoteLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RestrictedNoteIn != nil {
		query := bson.M{}
		query["restrictedNote"] = bson.M{"$in": o.RestrictedNoteIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RestrictedNoteNin != nil {
		query := bson.M{}
		query["restrictedNote"] = bson.M{"$nin": o.RestrictedNoteNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RestrictedNoteExists != nil {
		query := bson.M{}
		query["restrictedNote"] = bson.M{"$exists": *o.RestrictedNoteExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RestrictedNoteLike != nil {
		query := bson.M{}
		query["restrictedNote"] = bson.M{"$regex": o.RestrictedNoteLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.RestrictedNoteNlike != nil {
		query := bson.M{}
		query["restrictedNote"] = bson.M{"$not": bson.M{"$regex": o.RestrictedNoteNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.StatusEq != nil {
		query := bson.M{}
		query["status"] = o.StatusEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.StatusNe != nil {
		query := bson.M{}
		query["status"] = bson.M{"$ne": o.StatusNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.StatusGt != nil {
		query := bson.M{}
		query["status"] = bson.M{"$gt": o.StatusGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.StatusGte != nil {
		query := bson.M{}
		query["status"] = bson.M{"$gte": o.StatusGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.StatusLt != nil {
		query := bson.M{}
		query["status"] = bson.M{"$lt": o.StatusLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.StatusLte != nil {
		query := bson.M{}
		query["status"] = bson.M{"$lte": o.StatusLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.StatusIn != nil {
		query := bson.M{}
		query["status"] = bson.M{"$in": o.StatusIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.StatusNin != nil {
		query := bson.M{}
		query["status"] = bson.M{"$nin": o.StatusNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.StatusExists != nil {
		query := bson.M{}
		query["status"] = bson.M{"$exists": *o.StatusExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TagsEq != nil {
		query := bson.M{}
		query["tags"] = o.TagsEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TagsNe != nil {
		query := bson.M{}
		query["tags"] = bson.M{"$ne": o.TagsNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TagsGt != nil {
		query := bson.M{}
		query["tags"] = bson.M{"$gt": o.TagsGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TagsGte != nil {
		query := bson.M{}
		query["tags"] = bson.M{"$gte": o.TagsGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TagsLt != nil {
		query := bson.M{}
		query["tags"] = bson.M{"$lt": o.TagsLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TagsLte != nil {
		query := bson.M{}
		query["tags"] = bson.M{"$lte": o.TagsLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TagsIn != nil {
		query := bson.M{}
		query["tags"] = bson.M{"$in": o.TagsIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TagsNin != nil {
		query := bson.M{}
		query["tags"] = bson.M{"$nin": o.TagsNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TagsExists != nil {
		query := bson.M{}
		query["tags"] = bson.M{"$exists": *o.TagsExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TagsLike != nil {
		query := bson.M{}
		query["tags"] = bson.M{"$regex": o.TagsLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TagsNlike != nil {
		query := bson.M{}
		query["tags"] = bson.M{"$not": bson.M{"$regex": o.TagsNlike, "$options": "i"}}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TagsEmpty != nil {
		query := bson.M{}
		if *o.TagsEmpty {
			query["$or"] = bson.A{
				bson.M{"tags": nil},
				bson.M{"tags": bson.A{}},
				bson.M{"tags": bson.M{"$exists": false}},
			}
		} else {
			query["tags"] = bson.M{
				"$ne":     nil,
				"$not":    bson.M{"$size": 0},
				"$exists": true,
			}
		}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TitleEq != nil {
		query := bson.M{}
		query["title"] = o.TitleEq
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TitleNe != nil {
		query := bson.M{}
		query["title"] = bson.M{"$ne": o.TitleNe}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TitleGt != nil {
		query := bson.M{}
		query["title"] = bson.M{"$gt": o.TitleGt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TitleGte != nil {
		query := bson.M{}
		query["title"] = bson.M{"$gte": o.TitleGte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TitleLt != nil {
		query := bson.M{}
		query["title"] = bson.M{"$lt": o.TitleLt}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TitleLte != nil {
		query := bson.M{}
		query["title"] = bson.M{"$lte": o.TitleLte}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TitleIn != nil {
		query := bson.M{}
		query["title"] = bson.M{"$in": o.TitleIn}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TitleNin != nil {
		query := bson.M{}
		query["title"] = bson.M{"$nin": o.TitleNin}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TitleExists != nil {
		query := bson.M{}
		query["title"] = bson.M{"$exists": *o.TitleExists}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TitleLike != nil {
		query := bson.M{}
		query["title"] = bson.M{"$regex": o.TitleLike, "$options": "i"}
		if len(query) > 0 {
			and = append(and, query)
		}
	}
	if o.TitleNlike != nil {
		query := bson.M{}
		query["title"] = bson.M{"$not": bson.M{"$regex": o.TitleNlike, "$options": "i"}}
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
	AssigneeId       int8
	CreatedActorId   int8
	CreatedActorType int8
	CreatedAt        int8
	Status           int8
	Title            int8
	UpdatedAt        int8
}
