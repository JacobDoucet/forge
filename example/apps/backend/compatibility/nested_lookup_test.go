package compatibility

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_trace"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_task_status"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_http"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_mongo"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestNestedTraceIndexAndLookup(t *testing.T){
	uri:=os.Getenv("FORGE_TEST_MONGO_URI");if uri==""{t.Skip("FORGE_TEST_MONGO_URI not configured")}
	ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
	mc,err:=mongo.Connect(ctx,options.Client().ApplyURI(uri));if err!=nil{t.Fatal(err)}
	defer mc.Disconnect(context.Background())
	db:=mc.Database("forge_nested_lookup_"+primitive.NewObjectID().Hex());defer db.Drop(context.Background())
	col:=db.Collection("tasks")
	if err:=task_mongo.CreateIndexes(ctx,db);err!=nil{t.Fatal(err)}
	cursor,err:=col.Indexes().List(ctx);if err!=nil{t.Fatal(err)}
	var indexes []bson.Raw
	if err:=cursor.All(ctx,&indexes);err!=nil{t.Fatal(err)}
	found:=false
	for _,idx:=range indexes{
		if idx.Lookup("name").StringValue()!="creator_title"{continue}
		found=true
		keys,err:=idx.Lookup("key").Document().Elements();if err!=nil||len(keys)!=3{t.Fatalf("invalid index keys %v %v",keys,err)}
		for i,key:=range []string{"created.actorId","created.actorType","title"}{if keys[i].Key()!=key{t.Fatalf("unexpected compound key %s",keys[i].Key())}}
		if !idx.Lookup("unique").Boolean(){t.Fatal("index is not unique")}
	}
	if !found{t.Fatal("nested index missing")}
	at:=time.Date(2026,1,1,0,0,0,0,time.UTC)
	insert:=func(actorID,actorType,title string,stamp time.Time)error{
		_,err:=col.InsertOne(ctx,bson.M{"title":title,"status":"pending","created":bson.M{"actorId":actorID,"actorType":actorType,"at":stamp},"restrictedNote":"secret"})
		return err
	}
	if err:=insert("a","User","first",at.Add(time.Hour));err!=nil{t.Fatal(err)}
	if err:=insert("a","User","first",at.Add(2*time.Hour));!mongo.IsDuplicateKeyError(err){t.Fatalf("duplicate accepted %v",err)}
	if err:=insert("b","User","first",at);err!=nil{t.Fatal(err)}
	if err:=insert("a","Other","first",at.Add(3*time.Hour));err!=nil{t.Fatal(err)}
	if err:=insert("a","User","second",at.Add(4*time.Hour));err!=nil{t.Fatal(err)}
	lookup,err:=task_api.NewMongoNestedLookupClient(db);if err!=nil{t.Fatal(err)}
	query:=task_api.SelectByCreatorTitleQuery{CreatedActorId:"a",CreatedActorType:"User",Title:"first"}
	super:=permissions.NewSuperActor()
	record,err:=lookup.SelectByCreatorTitle(ctx,super,query,task.NewProjection(true))
	if err!=nil||record.Created.ActorId!="a"||record.Created.ActorType!="User"||record.Title!="first"{t.Fatalf("lookup mismatch %+v %v",record,err)}
	mixed,err:=lookup.SelectByCreatorTitleStatus(ctx,super,task_api.SelectByCreatorTitleStatusQuery{CreatedActorId:"a",CreatedActorType:"User",Title:"first",Status:enum_task_status.Pending},task.NewProjection(true))
	if err!=nil||mixed.Title!="first"||mixed.Status!=enum_task_status.Pending{t.Fatalf("mixed nested enum lookup mismatch %+v %v",mixed,err)}
	guest:=&user.Model{Id:primitive.NewObjectID().Hex(),ActorRoles:[]actor_role.Model{{Role:enum_role.Guest}}}
	if _,err:=lookup.SelectByCreatorTitle(ctx,guest,query,task.NewProjection(true));!errors.Is(err,mutation.ErrUnauthorized){t.Fatalf("restricted projection accepted %v",err)}
	projection:=task.NewProjection(false);projection.Title=true
	record,err=lookup.SelectByCreatorTitle(ctx,guest,query,projection)
	if err!=nil||record.Title!="first"||record.RestrictedNote!=""{t.Fatalf("authorized projected lookup failed %+v %v",record,err)}
	session,err:=mc.StartSession();if err!=nil{t.Fatal(err)}
	defer session.EndSession(ctx)
	if _,err:=lookup.SelectByCreatorTitle(mongo.NewSessionContext(ctx,session),guest,query,projection);!errors.Is(err,mutation.ErrUnsupported){t.Fatalf("explicit session accepted: %v",err)}
	query.CreatedActorId="missing"
	if _,err:=lookup.SelectByCreatorTitle(ctx,guest,query,projection);!errors.Is(err,mongo.ErrNoDocuments){t.Fatalf("missing lookup result %v",err)}
	// Existing typed nested filtering preserves both bounds on the same leaf.
	lower,upper:=at.Add(30*time.Minute),at.Add(2*time.Hour)
	actorID:="a"
	legacy:=task_api.NewMongoBackedClient(db)
	p:=task_api.NewProjection(false);p.Title=true
	result,_,err:=legacy.Search(ctx,super,task.WhereClause{Created:&actor_trace.WhereClause{ActorIdEq:&actorID,AtGt:&lower,AtLt:&upper}},task_api.QueryOptions{Projection:&p,Limit:10})
	if err!=nil||len(result.Data)!=1||result.Data[0].Title!="first"{t.Fatalf("nested range filtering failed %+v %v",result,err)}
	// Sort by the nonprojected creation timestamp.
	result,_,err=legacy.Search(ctx,super,task.WhereClause{Created:&actor_trace.WhereClause{ActorIdEq:&actorID}},task_api.QueryOptions{Projection:&p,Sort:task.SortParams{CreatedAt:-1},Limit:10})
	if err!=nil||len(result.Data)!=3||result.Data[0].Title!="second"{t.Fatalf("nested sort failed %+v %v",result,err)}
}

// Compiling this package verifies that the mixed unique index does not leak
// an unused enum import into the legacy generated HTTP handler package.
func TestMixedNestedIndexHTTPHandlersCompile(t *testing.T) {
	if _, err := task_http.RegisterRoutes(task_http.HandlerProps{}); err == nil {
		t.Fatal("expected missing client validation error")
	}
}
