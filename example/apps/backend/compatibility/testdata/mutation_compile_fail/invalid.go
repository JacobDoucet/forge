package mutationcompilefail

import (
	"context"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	taskfields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/task"
	userfields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/user"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
)

func invalid(client task_api.MutationClient, actor permissions.Actor) {
	// foreign operation must not fit a task request
	_ = task_api.MutationRequest{Operations: mutation.New(userfields.Field_FirstName().Set("name"))}
	// foreign predicate cannot be used as a task condition
	_ = taskfields.Field_Title().SetIf(userfields.Field_FirstName().Eq("name"), "title")
	// cannot use a different model's request with this client
	_, _ = client.Mutate(context.Background(), actor, user_api.MutationRequest{})
	// field value and capability errors
	_ = taskfields.Field_Title().Set(123)
	_ = taskfields.Field_Title().Increment("x")
	_ = taskfields.Field_Created_ActorId().Set("spoof")
	_ = taskfields.Field_Title().Unset()
	_ = taskfields.Field_Tags().AppendOriginal(taskfields.Field_Title())
	_ = taskfields.Field_LatestComment().SetProjected(task_comment.Model{}, struct{}{})
}
