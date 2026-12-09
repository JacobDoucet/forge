package compatibility

import (
	"context"
	"errors"
	"testing"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_task_status"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
)

type unknownCreateBackend struct {
	legacyBackend
	attempts int
}

func (backend *unknownCreateBackend) Create(context.Context, task.Model, task.Projection) (task.Model, error) {
	backend.attempts++
	return task.Model{}, mutation.ErrUnknownOutcome
}

func TestCreateUnknownOutcomeSkipsObserverAndRetry(t *testing.T) {
	backend := &unknownCreateBackend{}
	observed := 0
	client := task_api.New(backend, task_api.Hooks{
		OnCreate: func(context.Context, permissions.Actor, task.Model, task.Projection, error) error {
			observed++
			return nil
		},
	})
	value, visible, err := client.Create(context.Background(), permissions.NewSuperActor(), task.Model{
		Title: "unknown acknowledgement", Status: enum_task_status.Pending, RequiredTags: []string{"fixture"},
	}, task.Projection{Title: true, Status: true, RequiredTags: true})
	if !errors.Is(err, mutation.ErrUnknownOutcome) || backend.attempts != 1 || observed != 0 || value.Id != "" || visible.Id {
		t.Fatalf("unknown Create returned id=%q, visible id=%t, error=%v and %d attempts/%d callbacks",
			value.Id, visible.Id, err, backend.attempts, observed)
	}
}
