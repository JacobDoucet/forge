package task_reservation

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
	"go.mongodb.org/mongo-driver/bson"
)

type Projection struct {
	AttemptId    bool                    `json:"attemptId"`
	Detail       bool                    `json:"detail"`
	DetailFields task_comment.Projection `json:"detailFields,omitempty"`
}

func NewProjection(defaultVal bool) Projection {
	return Projection{
		AttemptId:    defaultVal,
		Detail:       defaultVal,
		DetailFields: task_comment.NewProjection(defaultVal),
	}
}

func (p Projection) ToBson() bson.M {
	projection := bson.M{}
	if p.AttemptId {
		projection["attemptId"] = 1
	}
	if p.Detail {
		if p.DetailFields.AuthorId {
			projection["detail.authorId"] = 1
		}
		if p.DetailFields.CreatedAt {
			projection["detail.createdAt"] = 1
		}
		if p.DetailFields.Text {
			projection["detail.text"] = 1
		}
	}
	return projection
}
