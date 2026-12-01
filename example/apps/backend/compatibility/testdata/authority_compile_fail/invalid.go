package authoritycompilefail

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	userfields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/user"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user_api"
)

func invalid() {
	// authority fields are not available to ordinary mutation requests
	_ = user_api.MutationRequest{Operations: mutation.New(userfields.AuthorityField_TenantId().Set("tenant"))}
	// ordinary fields are not available to authority mutation requests
	_ = user_api.AuthorityMutationRequest{Operations: mutation.New(userfields.Field_FirstName().Set("name"))}
	// the revision is read-only; it is advanced only by the compare-and-set
	_ = userfields.Field_AuthorityRevision().Set(1)
	// a model without an authority block exposes no authority client
	_, _ = task_api.AsAuthorityMutationClient(nil)
}
