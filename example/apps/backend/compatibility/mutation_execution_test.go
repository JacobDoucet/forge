package compatibility

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	taskfields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/mongocompiler"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/event"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/writeconcern"
)

func TestMutationExecution(t *testing.T) {
	uri:=os.Getenv("FORGE_TEST_MONGO_URI")
	if uri==""{t.Skip("FORGE_TEST_MONGO_URI not configured")}
	ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
	commands:=make(chan bson.Raw,32)
	monitor:=&event.CommandMonitor{Started:func(_ context.Context,e *event.CommandStartedEvent){
		if e.CommandName=="update"{commands<-append(bson.Raw(nil),e.Command...)}
	}}
	client,err:=mongo.Connect(ctx,options.Client().ApplyURI(uri).SetMonitor(monitor));if err!=nil{t.Fatal(err)}
	defer client.Disconnect(context.Background())
	db:=client.Database("forge_mutation_execution_"+primitive.NewObjectID().Hex())
	defer db.Drop(context.Background())
	col:=db.Collection("tasks")
	id:=primitive.NewObjectID()
	if _,err=col.InsertMany(ctx,[]any{bson.M{"_id":id,"title":"old","assigneeId":"owner"},bson.M{"title":"duplicate"}});err!=nil{t.Fatal(err)}
	if _,err=col.Indexes().CreateOne(ctx,mongo.IndexModel{Keys:bson.D{{Key:"title",Value:1}},Options:options.Index().SetUnique(true)});err!=nil{t.Fatal(err)}
	plan:=func(title string)mongocompiler.Plan{
		t.Helper()
		p,err:=mongocompiler.Compile(taskfields.Schema(),(task_api.MutationRequest{ID:id.Hex(),Operations:mutation.New(taskfields.Field_Title().Set(title))}).Lower())
		if err!=nil{t.Fatal(err)};return p
	}
	auth:=bson.D{{Key:"assigneeId",Value:"owner"}}
	assertResult:=func(r mutation.Result,err error,want mutation.Outcome,known bool){
		t.Helper();if err!=nil||r.Outcome!=want||r.CountsKnown!=known{t.Fatalf("unexpected outcome %+v %v",r,err)}
	}
	t.Run("conjunction preserves both ID and authorization",func(t *testing.T){
		r,err:=mongocompiler.Execute(ctx,col,plan("new"),bson.D{{Key:"assigneeId",Value:"other"}})
		assertResult(r,err,mutation.OutcomeNotMatched,true)
		r,err=mongocompiler.Execute(ctx,col,plan("new"),bson.D{{Key:"_id",Value:primitive.NewObjectID()}})
		assertResult(r,err,mutation.OutcomeNotMatched,true)
		r,err=mongocompiler.Execute(ctx,col,plan("new"),auth)
		assertResult(r,err,mutation.OutcomeModified,true)
		r,err=mongocompiler.Execute(ctx,col,plan("new"),auth)
		assertResult(r,err,mutation.OutcomeUnchanged,true)
	})
	t.Run("explicit majority journaled concern overrides unacknowledged handle",func(t *testing.T){
		for len(commands)>0{<-commands}
		unack,err:=col.Clone(options.Collection().SetWriteConcern(writeconcern.New(writeconcern.W(0))));if err!=nil{t.Fatal(err)}
		r,err:=mongocompiler.Execute(ctx,unack,plan("durable"),auth)
		assertResult(r,err,mutation.OutcomeModified,true)
		select{
		case cmd:=<-commands:
			wc:=cmd.Lookup("writeConcern").Document()
			if wc.Lookup("w").StringValue()!="majority"||!wc.Lookup("j").Boolean(){t.Fatalf("unexpected write concern %v",wc)}
		default:t.Fatal("missing update command")
		}
	})
	t.Run("preflight rejects without submitting",func(t *testing.T){
		for len(commands)>0{<-commands}
		r,err:=mongocompiler.Execute(ctx,col,plan("never"),nil)
		if r.Outcome!=mutation.OutcomeRejected||!errors.Is(err,mutation.ErrInvalid){t.Fatalf("unexpected result %+v %v",r,err)}
		canceled,stop:=context.WithCancel(ctx);stop()
		r,err=mongocompiler.Execute(canceled,col,plan("never"),auth)
		if r.Outcome!=mutation.OutcomeRejected||!errors.Is(err,context.Canceled){t.Fatalf("unexpected result %+v %v",r,err)}
		session,err:=client.StartSession();if err!=nil{t.Fatal(err)}
		defer session.EndSession(ctx)
		r,err=mongocompiler.Execute(mongo.NewSessionContext(ctx,session),col,plan("never"),auth)
		if r.Outcome!=mutation.OutcomeRejected||!errors.Is(err,mutation.ErrUnsupported){t.Fatalf("unexpected session result %+v %v",r,err)}
		if len(commands)!=0{t.Fatal("preflight submitted a write")}
	})
	t.Run("driver failure preserves cause and does not claim counts",func(t *testing.T){
		r,err:=mongocompiler.Execute(ctx,col,plan("duplicate"),auth)
		if r.Outcome!=mutation.OutcomeUnknown||r.CountsKnown||!errors.Is(err,mutation.ErrUnknownOutcome)||!mongo.IsDuplicateKeyError(err){t.Fatalf("unexpected driver failure %+v %v",r,err)}
		var doc bson.M
		if err:=col.FindOne(ctx,bson.M{"_id":id}).Decode(&doc);err!=nil{t.Fatal(err)}
		if doc["title"]!="durable"{t.Fatal("failed write changed record")}
	})
}
