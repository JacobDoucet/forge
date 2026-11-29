package compatibility

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	taskfields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/mongocompiler"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestGeneratedMutationClient(t *testing.T){
	uri:=os.Getenv("FORGE_TEST_MONGO_URI")
	if uri==""{t.Skip("FORGE_TEST_MONGO_URI not configured")}
	ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
	mc,err:=mongo.Connect(ctx,options.Client().ApplyURI(uri));if err!=nil{t.Fatal(err)}
	defer mc.Disconnect(context.Background())
	db:=mc.Database("forge_mutation_client_"+primitive.NewObjectID().Hex())
	defer db.Drop(context.Background())
	col:=db.Collection("tasks")
	id:=primitive.NewObjectID()
	created:=bson.D{{Key:"actorId",Value:"original"},{Key:"at",Value:time.Date(2020,1,1,0,0,0,0,time.UTC)}}
	if _,err=col.InsertOne(ctx,bson.M{"_id":id,"title":"old","restrictedNote":"secret","created":created});err!=nil{t.Fatal(err)}
	actor:=&user.Model{Id:primitive.NewObjectID().Hex(),FirstName:"Test",ActorRoles:[]actor_role.Model{{Role:enum_role.User}}}
	guest:=&user.Model{Id:primitive.NewObjectID().Hex(),ActorRoles:[]actor_role.Model{{Role:enum_role.Guest}}}
	req:=func(ops ...task_api.MutationOperation)task_api.MutationRequest{return task_api.MutationRequest{ID:id.Hex(),Operations:ops}}
	read:=func()bson.Raw{t.Helper();var raw bson.Raw;if err:=col.FindOne(ctx,bson.M{"_id":id}).Decode(&raw);err!=nil{t.Fatal(err)};return raw}
	if _,err:=task_api.AsMutationClient(task_api.NewMongoBackedClient(db));!errors.Is(err,mutation.ErrUnsupported){t.Fatalf("legacy client changed capability: %v",err)}
	legacy:=task_api.Hooks{OnUpdate:func(context.Context,permissions.Actor,task.Model,task.Projection,error)error{return nil}}
	if _,err:=task_api.NewMongoMutationClient(db,task_api.MutationHooks{},legacy);!errors.Is(err,mutation.ErrUnsupported){t.Fatalf("legacy hook accepted implicitly: %v",err)}
	client,err:=task_api.NewMongoMutationClient(db,task_api.MutationHooks{});if err!=nil{t.Fatal(err)}
	if _,err=task_api.AsMutationClient(client);err!=nil{t.Fatal(err)}
	for _,item:=range []struct{actor permissions.Actor;r task_api.MutationRequest}{
		{guest,req(taskfields.Field_Title().Set("denied"))},
		{actor,req(taskfields.Field_RestrictedNote().Set("denied"),taskfields.Field_Title().Set("denied"))},
		{actor,task_api.MutationRequest{ID:id.Hex(),Operations:mutation.New(taskfields.Field_Title().Set("denied")),Where:mutation.Where(taskfields.Field_RestrictedNote().Eq("secret"))}},
		{actor,req(taskfields.Field_Title().SetIf(taskfields.Field_RestrictedNote().Eq("secret"),"denied"))},
	}{
		r,err:=client.Mutate(ctx,item.actor,item.r);if r.Outcome!=mutation.OutcomeRejected||!errors.Is(err,mutation.ErrUnauthorized){t.Fatalf("unexpected access result %+v %v",r,err)}
	}
	if read().Lookup("title").StringValue()!="old"{t.Fatal("unauthorized write executed")}
	r,err:=client.Mutate(ctx,actor,req(taskfields.Field_Title().Set("new")));if err!=nil||r.Outcome!=mutation.OutcomeModified{t.Fatalf("mutation failed %+v %v",r,err)}
	raw:=read()
	if raw.Lookup("updated","actorId").StringValue()!=actor.Id||raw.Lookup("updatedByUser","actorId").StringValue()!=actor.Id||raw.Lookup("created","actorId").StringValue()!="original"{t.Fatal("incorrect trace attribution")}
	stamp,ok:=raw.Lookup("updated","at").DateTimeOK()
	if !ok||stamp<time.Now().Add(-time.Minute).UnixMilli()||stamp>time.Now().Add(time.Minute).UnixMilli(){t.Fatalf("updated.at must be a current server date: %v",raw.Lookup("updated","at"))}
	if raw.Lookup("updatedByUser","at").DateTime()!=stamp{t.Fatal("actor trace timestamps diverge")}
	before:=append([]byte(nil),raw...)
	time.Sleep(5*time.Millisecond)
	r,err=client.Mutate(ctx,actor,req(taskfields.Field_Title().Set("new")));if err!=nil||r.Outcome!=mutation.OutcomeUnchanged{t.Fatalf("no-op failed %+v %v",r,err)}
	if string(before)!=string(read()){t.Fatal("no-op changed document or audit")}
	// Simulate a future timestamp caused by clock skew or another writer.
	future:=time.Now().UTC().Add(time.Hour).Truncate(time.Millisecond)
	if _,err:=col.UpdateOne(ctx,bson.M{"_id":id},bson.M{"$set":bson.M{"updated.at":future,"updatedByUser.at":future}});err!=nil{t.Fatal(err)}
	r,err=client.Mutate(ctx,actor,req(taskfields.Field_Title().Set("audit-clock-test")))
	if err!=nil||r.Outcome!=mutation.OutcomeModified{t.Fatalf("audit timestamp mutation failed %+v %v",r,err)}
	raw=read()
	if raw.Lookup("updated","at").DateTime()!=future.UnixMilli()||raw.Lookup("updatedByUser","at").DateTime()!=future.UnixMilli(){t.Fatal("audit timestamp moved backwards or diverged")}

	hookErr:=errors.New("after hook failed")
	hooked,err:=task_api.NewMongoMutationClient(db,task_api.MutationHooks{After:func(_ context.Context,_ permissions.Actor,_ task_api.MutationRequest,r mutation.Result,err error)error{
		if r.Outcome!=mutation.OutcomeModified||err!=nil{t.Fatalf("unexpected hook outcome %+v %v",r,err)}
		return hookErr
	}})
	if err!=nil{t.Fatal(err)}
	r,err=hooked.Mutate(ctx,actor,req(taskfields.Field_Title().Set("committed")))
	var post *mutation.PostCommitError
	if !r.CountsKnown||r.Outcome!=mutation.OutcomeModified||!errors.As(err,&post)||!errors.Is(err,hookErr){t.Fatalf("lost acknowledged result %+v %v",r,err)}
	if read().Lookup("title").StringValue()!="committed"{t.Fatal("post-hook error lost committed write")}
	rewrite,err:=task_api.NewMongoMutationClient(db,task_api.MutationHooks{Before:func(_ context.Context,_ permissions.Actor,r task_api.MutationRequest)(task_api.MutationRequest,error){
		r.Operations=mutation.New(taskfields.Field_RestrictedNote().Set("denied"));return r,nil
	}})
	if err!=nil{t.Fatal(err)}
	r,err=rewrite.Mutate(ctx,actor,req(taskfields.Field_Title().Set("new")))
	if r.Outcome!=mutation.OutcomeRejected||!errors.Is(err,mutation.ErrUnauthorized){t.Fatalf("hook rewrite bypassed authorization %+v %v",r,err)}
}

func TestMutationABACGrantConjunction(t *testing.T){
	uri:=os.Getenv("FORGE_TEST_MONGO_URI");if uri==""{t.Skip("FORGE_TEST_MONGO_URI not configured")}
	ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
	mc,err:=mongo.Connect(ctx,options.Client().ApplyURI(uri));if err!=nil{t.Fatal(err)}
	defer mc.Disconnect(context.Background())
	db:=mc.Database("forge_mutation_abac_"+primitive.NewObjectID().Hex());defer db.Drop(context.Background())
	col:=db.Collection("tasks")
	id:=primitive.NewObjectID()
	if _,err=col.InsertOne(ctx,bson.M{"_id":id,"assigneeId":"a","title":"y","description":"old"});err!=nil{t.Fatal(err)}
	policy:=taskfields.Policy();policy.HasABAC=true
	rules:=[]mongocompiler.PermissionRule{{Role:"User",Attributes:[]mongocompiler.AttributeRule{{Attribute:"Owner",Field:"assigneeId"},{Attribute:"Scope",Field:"title"}}}}
	policy.Read=rules;policy.Write=rules
	i:=mongocompiler.Identity{ID:"user",Type:"User",Roles:[]mongocompiler.RoleGrant{
		{Role:"User",Attributes:map[string]string{"Owner":"a","Scope":"x"}},
		{Role:"User",Attributes:map[string]string{"Owner":"b","Scope":"y"}},
	}}
	schema:=taskfields.Schema()
	r:=task_api.MutationRequest{ID:id.Hex(),Operations:mutation.New(taskfields.Field_Description().Set("new"))}
	filter,err:=mongocompiler.Authorize(schema,policy,i,r.Lower());if err!=nil{t.Fatal(err)}
	plan,err:=mongocompiler.Compile(schema,r.Lower());if err!=nil{t.Fatal(err)}
	got,err:=mongocompiler.Execute(ctx,col,plan,filter)
	if err!=nil||got.Outcome!=mutation.OutcomeNotMatched{t.Fatalf("mixed role grants matched %+v %v",got,err)}
	i.Roles=append(i.Roles,mongocompiler.RoleGrant{Role:"User",Attributes:map[string]string{"Owner":"a","Scope":"y"}})
	filter,err=mongocompiler.Authorize(schema,policy,i,r.Lower());if err!=nil{t.Fatal(err)}
	got,err=mongocompiler.Execute(ctx,col,plan,filter)
	if err!=nil||got.Outcome!=mutation.OutcomeModified{t.Fatalf("complete grant failed %+v %v",got,err)}
	// Authorization was compiled while the old owner was valid. A competing
	// reassignment before submission must invalidate that authorization.
	if _,err:=col.UpdateOne(ctx,bson.M{"_id":id},bson.M{"$set":bson.M{"assigneeId":"revoked","description":"unchanged"}});err!=nil{t.Fatal(err)}
	got,err=mongocompiler.Execute(ctx,col,plan,filter)
	if err!=nil||got.Outcome!=mutation.OutcomeNotMatched{t.Fatalf("stale owner authorization accepted %+v %v",got,err)}
	var stored bson.M
	if err:=col.FindOne(ctx,bson.M{"_id":id}).Decode(&stored);err!=nil||stored["description"]!="unchanged"{t.Fatalf("unauthorized modification %+v %v",stored,err)}

	// Collection default collation must not widen authorization or ledger identity.
	if err:=db.CreateCollection(ctx,"case_insensitive",options.CreateCollection().SetCollation(&options.Collation{Locale:"en",Strength:2}));err!=nil{t.Fatal(err)}
	ci:=db.Collection("case_insensitive")
	if _,err:=ci.InsertOne(ctx,bson.M{"_id":id,"assigneeId":"A","title":"y","description":"unchanged"});err!=nil{t.Fatal(err)}
	got,err=mongocompiler.Execute(ctx,ci,plan,filter)
	if err!=nil||got.Outcome!=mutation.OutcomeNotMatched{t.Fatalf("case-insensitive collation widened ownership %+v %v",got,err)}
	if _,err:=ci.UpdateOne(ctx,bson.M{"_id":id},bson.M{"$set":bson.M{"assigneeId":"a","title":"y","tags":bson.A{"Action"}}});err!=nil{t.Fatal(err)}
	ledgerPlan,err:=mongocompiler.Compile(schema,(task_api.MutationRequest{ID:id.Hex(),Operations:mutation.New(taskfields.Field_Tags().AddToSet("action"))}).Lower())
	if err!=nil{t.Fatal(err)}
	got,err=mongocompiler.Execute(ctx,ci,ledgerPlan,filter)
	if err!=nil||got.Outcome!=mutation.OutcomeModified{t.Fatalf("distinct action ID incorrectly collapsed %+v %v",got,err)}
	i.Roles=nil
	if _,err=mongocompiler.Authorize(schema,policy,i,r.Lower());!errors.Is(err,mutation.ErrUnauthorized){t.Fatalf("empty role grants accepted %v",err)}
}
