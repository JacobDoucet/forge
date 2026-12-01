package compatibility

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/capability_ceiling"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	corepkg "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/core"
	taskfields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/task"
	userfields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/user"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/mongocompiler"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user_api"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type authorityHarness struct {
	t      *testing.T
	ctx    context.Context
	db     *mongo.Database
	col    *mongo.Collection
	client user_api.AuthorityMutationClient
}

func newAuthorityHarness(t *testing.T, hooks user_api.MutationHooks) *authorityHarness {
	t.Helper()
	uri := os.Getenv("FORGE_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("FORGE_TEST_MONGO_URI not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	mc, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mc.Disconnect(context.Background()) })
	db := mc.Database("forge_authority_" + primitive.NewObjectID().Hex())
	t.Cleanup(func() { _ = db.Drop(context.Background()) })
	base, err := user_api.NewMongoMutationClient(db, hooks)
	if err != nil {
		t.Fatal(err)
	}
	client, err := user_api.AsAuthorityMutationClient(base)
	if err != nil {
		t.Fatal(err)
	}
	return &authorityHarness{t: t, ctx: ctx, db: db, col: db.Collection("users"), client: client}
}

func (h *authorityHarness) seed(doc bson.M) primitive.ObjectID {
	h.t.Helper()
	id, ok := doc["_id"].(primitive.ObjectID)
	if !ok {
		id = primitive.NewObjectID()
		doc["_id"] = id
	}
	if _, err := h.col.InsertOne(h.ctx, doc); err != nil {
		h.t.Fatal(err)
	}
	return id
}

func (h *authorityHarness) read(id primitive.ObjectID) bson.Raw {
	h.t.Helper()
	var raw bson.Raw
	if err := h.col.FindOne(h.ctx, bson.M{"_id": id}).Decode(&raw); err != nil {
		h.t.Fatal(err)
	}
	return raw
}

func roleDoc(role enum_role.Value, tenant string) bson.D {
	return bson.D{{Key: "role", Value: string(role)}, {Key: "tenantId", Value: tenant}}
}

func authorityActor(roles ...actor_role.Model) *user.Model {
	return &user.Model{Id: primitive.NewObjectID().Hex(), Email: "actor@example.com", FirstName: "Act", LastName: "Or", ActorRoles: roles}
}

func adminActor() *user.Model { return authorityActor(actor_role.Model{Role: enum_role.Admin}) }

func authoritySeedDoc(tenant string, revision any) bson.M {
	doc := bson.M{
		"email":         "target@example.com",
		"tenantId":      tenant,
		"accountId":     primitive.NewObjectID(),
		"groupId":       primitive.NewObjectID(),
		"allowedScopes": bson.A{"read"},
		"actorRoles":    bson.A{roleDoc(enum_role.User, "")},
		"ceiling":       bson.D{{Key: "maxLevel", Value: int64(1)}, {Key: "label", Value: "old"}, {Key: "regions", Value: bson.A{"us"}}},
		"created":       bson.D{{Key: "actorId", Value: "original"}, {Key: "at", Value: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)}},
	}
	if revision != nil {
		doc["authorityRevision"] = revision
	}
	return doc
}

func revisionOf(t *testing.T, raw bson.Raw) int64 {
	t.Helper()
	v, ok := raw.Lookup("authorityRevision").AsInt64OK()
	if !ok {
		t.Fatalf("authorityRevision is not an integer: %v", raw.Lookup("authorityRevision"))
	}
	return v
}

func TestAuthorityMutationAtomicMultiFieldUpdate(t *testing.T) {
	var after []mutation.Result
	h := newAuthorityHarness(t, user_api.MutationHooks{AfterAuthority: func(_ context.Context, _ permissions.Actor, _ user_api.AuthorityMutationRequest, r mutation.Result, _ error) error {
		after = append(after, r)
		return nil
	}})
	id := h.seed(authoritySeedDoc("tenant-a", int64(3)))
	newAccount, newGroup := primitive.NewObjectID(), primitive.NewObjectID()
	_ = newGroup
	admin := adminActor()
	r, err := h.client.MutateAuthority(h.ctx, admin, user_api.AuthorityMutationRequest{
		ID:               id.Hex(),
		ExpectedRevision: 3,
		Operations: mutation.New(
			userfields.AuthorityField_ActorRoles().Replace(actor_role.Model{Role: enum_role.TenantMember, TenantId: "tenant-b"}),
			userfields.AuthorityField_TenantId().Set("tenant-b"),
			userfields.AuthorityField_AccountId().Set(newAccount.Hex()),
			userfields.AuthorityField_GroupId().Unset(),
			userfields.AuthorityField_AllowedScopes().Replace("read", "write"),
		),
	})
	if err != nil || r.Outcome != mutation.OutcomeModified {
		t.Fatalf("authority update failed: %+v %v", r, err)
	}
	raw := h.read(id)
	if got := revisionOf(t, raw); got != 4 {
		t.Fatalf("revision not advanced atomically: %d", got)
	}
	if raw.Lookup("tenantId").StringValue() != "tenant-b" {
		t.Fatal("tenant not updated")
	}
	if raw.Lookup("accountId").ObjectID() != newAccount {
		t.Fatal("account reference not updated as an ObjectID")
	}
	if _, err := raw.LookupErr("groupId"); err == nil {
		t.Fatal("optional group reference was not cleared")
	}
	roles, _ := raw.Lookup("actorRoles").Array().Values()
	if len(roles) != 1 || roles[0].Document().Lookup("role").StringValue() != "TenantMember" || roles[0].Document().Lookup("tenantId").StringValue() != "tenant-b" {
		t.Fatalf("roles not replaced: %v", raw.Lookup("actorRoles"))
	}
	scopes, _ := raw.Lookup("allowedScopes").Array().Values()
	if len(scopes) != 2 || scopes[1].StringValue() != "write" {
		t.Fatalf("scopes not replaced: %v", raw.Lookup("allowedScopes"))
	}
	if raw.Lookup("updated", "actorId").StringValue() != admin.Id || raw.Lookup("updatedByUser", "actorId").StringValue() != admin.Id {
		t.Fatalf("audit attribution missing: %v", raw)
	}
	if raw.Lookup("created", "actorId").StringValue() != "original" {
		t.Fatal("creation attribution changed")
	}
	if len(after) != 1 || after[0].Outcome != mutation.OutcomeModified {
		t.Fatalf("after hook calls: %+v", after)
	}

	// Replaying the same revision is a stale write: nothing changes.
	before := append([]byte(nil), raw...)
	r, err = h.client.MutateAuthority(h.ctx, admin, user_api.AuthorityMutationRequest{
		ID: id.Hex(), ExpectedRevision: 3,
		Operations: mutation.New(userfields.AuthorityField_TenantId().Set("tenant-z")),
	})
	if err != nil || r.Outcome != mutation.OutcomeNotMatched {
		t.Fatalf("stale revision must not match: %+v %v", r, err)
	}
	if !bytes.Equal(before, h.read(id)) {
		t.Fatal("stale authority update wrote data")
	}
}

func TestAuthorityMutationNestedProjectionAndSuperFieldPermission(t *testing.T) {
	h := newAuthorityHarness(t, user_api.MutationHooks{})
	id := h.seed(authoritySeedDoc("tenant-a", int64(0)))
	value := capability_ceiling.Model{MaxLevel: 5, Regions: []string{"eu"}, Label: "dropped-by-projection"}
	projection := capability_ceiling.Projection{MaxLevel: true, Regions: true}
	req := user_api.AuthorityMutationRequest{ID: id.Hex(), ExpectedRevision: 0, Operations: mutation.New(userfields.AuthoritySetProjected_Ceiling(value, projection))}

	// The ceiling field carries a field-level write permission for Super only.
	before := append([]byte(nil), h.read(id)...)
	if r, err := h.client.MutateAuthority(h.ctx, adminActor(), req); !errors.Is(err, mutation.ErrUnauthorized) || r.Outcome != mutation.OutcomeRejected {
		t.Fatalf("field-level write permission ignored: %+v %v", r, err)
	}
	if !bytes.Equal(before, h.read(id)) {
		t.Fatal("rejected request wrote data")
	}

	r, err := h.client.MutateAuthority(h.ctx, permissions.NewSuperActor(), req)
	if err != nil || r.Outcome != mutation.OutcomeModified {
		t.Fatalf("super authority update failed: %+v %v", r, err)
	}
	raw := h.read(id)
	ceiling := raw.Lookup("ceiling").Document()
	if ceiling.Lookup("maxLevel").AsInt64() != 5 {
		t.Fatalf("projected value missing: %v", ceiling)
	}
	if _, err := ceiling.LookupErr("label"); err == nil {
		t.Fatalf("unprojected nested field persisted: %v", ceiling)
	}
	if revisionOf(t, raw) != 1 {
		t.Fatal("revision not advanced")
	}
}

func TestAuthorityMutationMissingRevisionIsGenerationZero(t *testing.T) {
	h := newAuthorityHarness(t, user_api.MutationHooks{})
	id := h.seed(authoritySeedDoc("tenant-a", nil))
	req := func(expected int64) user_api.AuthorityMutationRequest {
		return user_api.AuthorityMutationRequest{ID: id.Hex(), ExpectedRevision: expected, Operations: mutation.New(userfields.AuthorityField_TenantId().Set("tenant-c"))}
	}
	if r, err := h.client.MutateAuthority(h.ctx, adminActor(), req(1)); err != nil || r.Outcome != mutation.OutcomeNotMatched {
		t.Fatalf("revision 1 must not match a legacy record: %+v %v", r, err)
	}
	if r, err := h.client.MutateAuthority(h.ctx, adminActor(), req(0)); err != nil || r.Outcome != mutation.OutcomeModified {
		t.Fatalf("legacy record must start at generation 0: %+v %v", r, err)
	}
	if got := revisionOf(t, h.read(id)); got != 1 {
		t.Fatalf("revision after first authority write: %d", got)
	}
}

func TestAuthorityMutationDeniesUnauthorizedActors(t *testing.T) {
	h := newAuthorityHarness(t, user_api.MutationHooks{})
	id := h.seed(authoritySeedDoc("tenant-a", int64(7)))
	before := append([]byte(nil), h.read(id)...)
	req := user_api.AuthorityMutationRequest{ID: id.Hex(), ExpectedRevision: 7, Operations: mutation.New(
		userfields.AuthorityField_ActorRoles().Replace(actor_role.Model{Role: enum_role.Admin}),
	)}
	for name, actor := range map[string]permissions.Actor{
		"plain user":                 authorityActor(actor_role.Model{Role: enum_role.User}),
		"guest":                      authorityActor(actor_role.Model{Role: enum_role.Guest}),
		"no roles":                   authorityActor(),
		"same-tenant tenant member":  authorityActor(actor_role.Model{Role: enum_role.TenantMember, TenantId: "tenant-a"}),
		"other-tenant tenant member": authorityActor(actor_role.Model{Role: enum_role.TenantMember, TenantId: "tenant-b"}),
		"nil actor":                  nil,
	} {
		t.Run(name, func(t *testing.T) {
			r, err := h.client.MutateAuthority(h.ctx, actor, req)
			if !errors.Is(err, mutation.ErrUnauthorized) || r.Outcome != mutation.OutcomeRejected {
				t.Fatalf("unauthorized actor was not rejected: %+v %v", r, err)
			}
			if !bytes.Equal(before, h.read(id)) {
				t.Fatal("unauthorized request wrote data")
			}
		})
	}
}

func TestAuthorityMutationDeniesSelfEscalation(t *testing.T) {
	h := newAuthorityHarness(t, user_api.MutationHooks{})
	admin := adminActor()
	selfID, _ := primitive.ObjectIDFromHex(admin.Id)
	doc := authoritySeedDoc("tenant-a", int64(0))
	doc["_id"] = selfID
	h.seed(doc)
	before := append([]byte(nil), h.read(selfID)...)
	r, err := h.client.MutateAuthority(h.ctx, admin, user_api.AuthorityMutationRequest{
		ID: selfID.Hex(), ExpectedRevision: 0,
		Operations: mutation.New(userfields.AuthorityField_AllowedScopes().Replace("everything")),
	})
	if !errors.Is(err, mutation.ErrUnauthorized) || r.Outcome != mutation.OutcomeRejected {
		t.Fatalf("self authority update accepted: %+v %v", r, err)
	}
	if !bytes.Equal(before, h.read(selfID)) {
		t.Fatal("self-escalation wrote data")
	}

	// The atomic filter must also exclude the actor when its identifier is
	// stored under a field other than "id". Exercise it through the public
	// compiler/executor with a policy that identifies actors by email.
	other := h.seed(authoritySeedDoc("tenant-a", int64(0)))
	policy := userfields.Policy()
	authorityPolicy := *policy.Authority
	authorityPolicy.ActorField = "email"
	policy.Authority = &authorityPolicy
	identity, err := userfields.Identity(admin)
	if err != nil {
		t.Fatal(err)
	}
	identity.ID = "target@example.com"
	lowered := (user_api.AuthorityMutationRequest{ID: other.Hex(), ExpectedRevision: 0, Operations: mutation.New(userfields.AuthorityField_TenantId().Set("tenant-z"))}).Lower()
	authorization, err := mongocompiler.Authorize(userfields.Schema(), policy, identity, lowered)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := mongocompiler.Compile(userfields.Schema(), lowered)
	if err != nil {
		t.Fatal(err)
	}
	res, err := mongocompiler.Execute(h.ctx, h.col, plan, authorization)
	if err != nil || res.Outcome != mutation.OutcomeNotMatched {
		t.Fatalf("filter-level self exclusion failed: %+v %v", res, err)
	}
}

func TestAuthorityMutationProtectedWithoutOptIn(t *testing.T) {
	h := newAuthorityHarness(t, user_api.MutationHooks{})
	id := h.seed(authoritySeedDoc("tenant-a", int64(2)))
	before := append([]byte(nil), h.read(id)...)
	admin := adminActor()
	identity, err := userfields.Identity(admin)
	if err != nil {
		t.Fatal(err)
	}
	authorityReq := user_api.AuthorityMutationRequest{ID: id.Hex(), ExpectedRevision: 2, Operations: mutation.New(userfields.AuthorityField_TenantId().Set("tenant-z"))}

	// An authority operation smuggled into an ordinary request (no authority
	// mode) is rejected by the schema, before authorization or compilation.
	ordinary := authorityReq.Lower()
	ordinary.Authority = nil
	if _, err := mongocompiler.Authorize(userfields.Schema(), userfields.Policy(), identity, ordinary); !errors.Is(err, mutation.ErrInvalid) {
		t.Fatalf("authority field writable without authority mode: %v", err)
	}
	if _, err := mongocompiler.Compile(userfields.Schema(), ordinary); !errors.Is(err, mutation.ErrInvalid) {
		t.Fatalf("authority field compiled without authority mode: %v", err)
	}

	// An ordinary operation smuggled into an authority request is rejected.
	plain := (user_api.MutationRequest{ID: id.Hex(), Operations: mutation.New(userfields.Field_FirstName().Set("x"))}).Lower()
	plain.Authority = &corepkg.Authority{ExpectedRevision: 2}
	if _, err := mongocompiler.Authorize(userfields.Schema(), userfields.Policy(), identity, plain); !errors.Is(err, mutation.ErrInvalid) {
		t.Fatalf("non-authority field accepted in authority mode: %v", err)
	}

	// A model without an authority block has no revision and no policy.
	taskReq := (task_api.MutationRequest{ID: id.Hex(), Operations: mutation.New(taskfields.Field_Title().Set("x"))}).Lower()
	taskReq.Authority = &corepkg.Authority{}
	if _, err := mongocompiler.Compile(taskfields.Schema(), taskReq); !errors.Is(err, mutation.ErrInvalid) {
		t.Fatalf("authority mode accepted for a non-opted model: %v", err)
	}
	if _, err := mongocompiler.Authorize(taskfields.Schema(), taskfields.Policy(), identity, taskReq); err == nil {
		t.Fatal("authority mode authorized for a non-opted model")
	}

	// Ordinary updates of the opted-in revision are impossible too.
	if _, err := userfields.Schema().Resolve("User", "authorityRevision"); err != nil {
		t.Fatal(err)
	}
	if !userfields.Schema()["authorityRevision"].Protected || !userfields.Schema()["tenantId"].Protected {
		t.Fatal("authority fields must stay protected for ordinary requests")
	}
	if !bytes.Equal(before, h.read(id)) {
		t.Fatal("rejected requests wrote data")
	}
}

func TestAuthorityMutationDoesNotRegressOrdinaryMutations(t *testing.T) {
	h := newAuthorityHarness(t, user_api.MutationHooks{})
	base, err := user_api.NewMongoMutationClient(h.db, user_api.MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	idA := h.seed(authoritySeedDoc("tenant-a", int64(5)))
	idB := h.seed(authoritySeedDoc("tenant-b", int64(5)))
	rename := func(id primitive.ObjectID) user_api.MutationRequest {
		return user_api.MutationRequest{ID: id.Hex(), Operations: mutation.New(userfields.Field_FirstName().Set("Renamed"))}
	}
	if r, err := base.Mutate(h.ctx, adminActor(), rename(idA)); err != nil || r.Outcome != mutation.OutcomeModified {
		t.Fatalf("admin ordinary mutation: %+v %v", r, err)
	}
	member := authorityActor(actor_role.Model{Role: enum_role.TenantMember, TenantId: "tenant-a"})
	if r, err := base.Mutate(h.ctx, member, rename(idA)); err != nil || r.Outcome != mutation.OutcomeUnchanged {
		t.Fatalf("scoped tenant member ordinary mutation: %+v %v", r, err)
	}
	if r, err := base.Mutate(h.ctx, member, rename(idB)); err != nil || r.Outcome != mutation.OutcomeNotMatched {
		t.Fatalf("ABAC scope not enforced for ordinary mutation: %+v %v", r, err)
	}
	if h.read(idB).Lookup("firstName").Type != 0 {
		t.Fatal("cross-tenant write happened")
	}
	// Ordinary mutations never touch the authority revision.
	if revisionOf(t, h.read(idA)) != 5 {
		t.Fatal("ordinary mutation advanced the authority revision")
	}
	if r, err := base.Mutate(h.ctx, authorityActor(actor_role.Model{Role: enum_role.User}), rename(idA)); !errors.Is(err, mutation.ErrUnauthorized) || r.Outcome != mutation.OutcomeRejected {
		t.Fatalf("RBAC not enforced for ordinary mutation: %+v %v", r, err)
	}
}

func TestAuthorityMutationConditionalWhere(t *testing.T) {
	h := newAuthorityHarness(t, user_api.MutationHooks{})
	id := h.seed(authoritySeedDoc("tenant-a", int64(1)))
	req := func(tenant string) user_api.AuthorityMutationRequest {
		return user_api.AuthorityMutationRequest{
			ID: id.Hex(), ExpectedRevision: 1,
			Where:      mutation.Where(userfields.Field_TenantId().Eq(tenant)),
			Operations: mutation.New(userfields.AuthorityField_AllowedScopes().Replace("x")),
		}
	}
	if r, err := h.client.MutateAuthority(h.ctx, adminActor(), req("other")); err != nil || r.Outcome != mutation.OutcomeNotMatched {
		t.Fatalf("failed condition must not match: %+v %v", r, err)
	}
	if got := revisionOf(t, h.read(id)); got != 1 {
		t.Fatalf("revision advanced without a match: %d", got)
	}
	if r, err := h.client.MutateAuthority(h.ctx, adminActor(), req("tenant-a")); err != nil || r.Outcome != mutation.OutcomeModified {
		t.Fatalf("satisfied condition must match: %+v %v", r, err)
	}
}

func TestAuthorityMutationConcurrentSameRevisionWriters(t *testing.T) {
	h := newAuthorityHarness(t, user_api.MutationHooks{})
	id := h.seed(authoritySeedDoc("tenant-0", int64(9)))
	const writers = 24
	accounts := make([]primitive.ObjectID, writers)
	for i := range accounts {
		accounts[i] = primitive.NewObjectID()
	}
	admin := adminActor()
	start := make(chan struct{})
	outcomes := make([]mutation.Outcome, writers)
	errs := make([]error, writers)
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			tenant := fmt.Sprintf("tenant-%d", i+1)
			r, err := h.client.MutateAuthority(h.ctx, admin, user_api.AuthorityMutationRequest{
				ID: id.Hex(), ExpectedRevision: 9,
				Operations: mutation.New(
					userfields.AuthorityField_TenantId().Set(tenant),
					userfields.AuthorityField_AccountId().Set(accounts[i].Hex()),
					userfields.AuthorityField_ActorRoles().Replace(actor_role.Model{Role: enum_role.TenantMember, TenantId: tenant}),
				),
			})
			outcomes[i], errs[i] = r.Outcome, err
		}(i)
	}
	close(start)
	wg.Wait()
	winner := -1
	for i := range outcomes {
		if errs[i] != nil {
			t.Fatalf("writer %d: %v", i, errs[i])
		}
		switch outcomes[i] {
		case mutation.OutcomeModified:
			if winner != -1 {
				t.Fatalf("more than one writer succeeded at the same revision: %d and %d", winner, i)
			}
			winner = i
		case mutation.OutcomeNotMatched:
		default:
			t.Fatalf("writer %d unexpected outcome %s", i, outcomes[i])
		}
	}
	if winner == -1 {
		t.Fatal("no writer succeeded")
	}
	raw := h.read(id)
	tenant := fmt.Sprintf("tenant-%d", winner+1)
	roles, _ := raw.Lookup("actorRoles").Array().Values()
	if revisionOf(t, raw) != 10 || raw.Lookup("tenantId").StringValue() != tenant || raw.Lookup("accountId").ObjectID() != accounts[winner] ||
		len(roles) != 1 || roles[0].Document().Lookup("tenantId").StringValue() != tenant {
		t.Fatalf("persisted state is not exactly the winning writer's update: %v", raw)
	}
}
