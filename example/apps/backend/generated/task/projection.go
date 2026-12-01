package task

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_trace"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_reservation"
	"go.mongodb.org/mongo-driver/bson"
)

type Projection struct {
	Id                  bool                        `json:"id"`
	AssigneeId          bool                        `json:"assigneeId"`
	Comments            bool                        `json:"comments"`
	CommentsFields      task_comment.Projection     `json:"commentsFields,omitempty"`
	Counter32           bool                        `json:"counter32"`
	Counter64           bool                        `json:"counter64"`
	Created             bool                        `json:"created"`
	CreatedFields       actor_trace.Projection      `json:"createdFields,omitempty"`
	Description         bool                        `json:"description"`
	DueDate             bool                        `json:"dueDate"`
	LatestComment       bool                        `json:"latestComment"`
	LatestCommentFields task_comment.Projection     `json:"latestCommentFields,omitempty"`
	Priority            bool                        `json:"priority"`
	RequiredTags        bool                        `json:"requiredTags"`
	Reservation         bool                        `json:"reservation"`
	ReservationFields   task_reservation.Projection `json:"reservationFields,omitempty"`
	RestrictedNote      bool                        `json:"restrictedNote"`
	Status              bool                        `json:"status"`
	Tags                bool                        `json:"tags"`
	Title               bool                        `json:"title"`
	Updated             bool                        `json:"updated"`
	UpdatedFields       actor_trace.Projection      `json:"updatedFields,omitempty"`
	UpdatedByUser       bool                        `json:"updatedByUser"`
	UpdatedByUserFields actor_trace.Projection      `json:"updatedByUserFields,omitempty"`
}

func NewProjection(defaultVal bool) Projection {
	return Projection{
		Id:                  defaultVal,
		AssigneeId:          defaultVal,
		Comments:            defaultVal,
		CommentsFields:      task_comment.NewProjection(defaultVal),
		Counter32:           defaultVal,
		Counter64:           defaultVal,
		Created:             defaultVal,
		CreatedFields:       actor_trace.NewProjection(defaultVal),
		Description:         defaultVal,
		DueDate:             defaultVal,
		LatestComment:       defaultVal,
		LatestCommentFields: task_comment.NewProjection(defaultVal),
		Priority:            defaultVal,
		RequiredTags:        defaultVal,
		Reservation:         defaultVal,
		ReservationFields:   task_reservation.NewProjection(defaultVal),
		RestrictedNote:      defaultVal,
		Status:              defaultVal,
		Tags:                defaultVal,
		Title:               defaultVal,
		Updated:             defaultVal,
		UpdatedFields:       actor_trace.NewProjection(defaultVal),
		UpdatedByUser:       defaultVal,
		UpdatedByUserFields: actor_trace.NewProjection(defaultVal),
	}
}

func (p Projection) ToBson() bson.M {
	projection := bson.M{}
	projection["_id"] = 1
	if p.AssigneeId {
		projection["assigneeId"] = 1
	}
	if p.Comments {
		if p.CommentsFields.AuthorId {
			projection["comments.authorId"] = 1
		}
		if p.CommentsFields.CreatedAt {
			projection["comments.createdAt"] = 1
		}
		if p.CommentsFields.Text {
			projection["comments.text"] = 1
		}
	}
	if p.Counter32 {
		projection["counter32"] = 1
	}
	if p.Counter64 {
		projection["counter64"] = 1
	}
	if p.Created {
		if p.CreatedFields.ActorId {
			projection["created.actorId"] = 1
		}
		if p.CreatedFields.ActorName {
			projection["created.actorName"] = 1
		}
		if p.CreatedFields.ActorType {
			projection["created.actorType"] = 1
		}
		if p.CreatedFields.At {
			projection["created.at"] = 1
		}
	}
	if p.Description {
		projection["description"] = 1
	}
	if p.DueDate {
		projection["dueDate"] = 1
	}
	if p.LatestComment {
		if p.LatestCommentFields.AuthorId {
			projection["latestComment.authorId"] = 1
		}
		if p.LatestCommentFields.CreatedAt {
			projection["latestComment.createdAt"] = 1
		}
		if p.LatestCommentFields.Text {
			projection["latestComment.text"] = 1
		}
	}
	if p.Priority {
		projection["priority"] = 1
	}
	if p.RequiredTags {
		projection["requiredTags"] = 1
	}
	if p.Reservation {
		if p.ReservationFields.AttemptId {
			projection["reservation.attemptId"] = 1
		}
		if p.ReservationFields.Detail {
			if p.ReservationFields.DetailFields.AuthorId {
				projection["reservation.detail.authorId"] = 1
			}
			if p.ReservationFields.DetailFields.CreatedAt {
				projection["reservation.detail.createdAt"] = 1
			}
			if p.ReservationFields.DetailFields.Text {
				projection["reservation.detail.text"] = 1
			}
		}
	}
	if p.RestrictedNote {
		projection["restrictedNote"] = 1
	}
	if p.Status {
		projection["status"] = 1
	}
	if p.Tags {
		projection["tags"] = 1
	}
	if p.Title {
		projection["title"] = 1
	}
	if p.Updated {
		if p.UpdatedFields.ActorId {
			projection["updated.actorId"] = 1
		}
		if p.UpdatedFields.ActorName {
			projection["updated.actorName"] = 1
		}
		if p.UpdatedFields.ActorType {
			projection["updated.actorType"] = 1
		}
		if p.UpdatedFields.At {
			projection["updated.at"] = 1
		}
	}
	if p.UpdatedByUser {
		if p.UpdatedByUserFields.ActorId {
			projection["updatedByUser.actorId"] = 1
		}
		if p.UpdatedByUserFields.ActorName {
			projection["updatedByUser.actorName"] = 1
		}
		if p.UpdatedByUserFields.ActorType {
			projection["updatedByUser.actorType"] = 1
		}
		if p.UpdatedByUserFields.At {
			projection["updatedByUser.at"] = 1
		}
	}
	return projection
}
