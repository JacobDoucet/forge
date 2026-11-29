package compatibility

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	fields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestGeneratedMutationConcurrency(t *testing.T){
	uri:=os.Getenv("FORGE_TEST_MONGO_URI");if uri==""{t.Skip("FORGE_TEST_MONGO_URI not configured")}
	ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
	mc,err:=mongo.Connect(ctx,options.Client().ApplyURI(uri));if err!=nil{t.Fatal(err)}
	defer mc.Disconnect(context.Background())
	db:=mc.Database("forge_mutation_concurrency_"+primitive.NewObjectID().Hex());defer db.Drop(context.Background())
	col:=db.Collection("tasks")
	client,err:=task_api.NewMongoMutationClient(db,task_api.MutationHooks{});if err!=nil{t.Fatal(err)}
	actor:=permissions.NewSuperActor()
	id:=primitive.NewObjectID()
	reset:=func(doc bson.M){
		t.Helper();doc["_id"]=id
		if _,err:=col.DeleteMany(ctx,bson.M{});err!=nil{t.Fatal(err)}
		if _,err:=col.InsertOne(ctx,doc);err!=nil{t.Fatal(err)}
	}
	read:=func()bson.Raw{
		t.Helper();var raw bson.Raw;if err:=col.FindOne(ctx,bson.M{"_id":id}).Decode(&raw);err!=nil{t.Fatal(err)};return raw
	}
	race:=func(n int,request func(int)task_api.MutationRequest)map[mutation.Outcome]int{
		t.Helper()
		type response struct{r mutation.Result;err error}
		results:=make(chan response,n);start:=make(chan struct{})
		var wg sync.WaitGroup
		for i:=0;i<n;i++{req:=request(i);wg.Add(1);go func(){defer wg.Done();<-start;r,e:=client.Mutate(ctx,actor,req);results<-response{r,e}}()}
		close(start);wg.Wait();close(results)
		counts:=map[mutation.Outcome]int{}
		for x:=range results{if x.err!=nil||!x.r.CountsKnown{t.Fatalf("unexpected concurrent outcome %+v %v",x.r,x.err)};counts[x.r.Outcome]++}
		return counts
	}
	t.Run("concurrent distinct and identical additions",func(t *testing.T){
		reset(bson.M{"tags":bson.A{"existing"}})
		counts:=race(32,func(i int)task_api.MutationRequest{return task_api.MutationRequest{ID:id.Hex(),Operations:mutation.New(fields.Field_Tags().AddToSet(fmt.Sprintf("tag-%d",i%16)))}})
		if counts[mutation.OutcomeModified]!=16||counts[mutation.OutcomeUnchanged]!=16{t.Fatalf("unexpected outcomes %v",counts)}
		values,err:=read().Lookup("tags").Array().Values();if err!=nil||len(values)!=17||values[0].StringValue()!="existing"{t.Fatalf("lost or duplicate values %v %v",values,err)}
		seen:=map[string]bool{}
		for _,v:=range values{if seen[v.StringValue()]{t.Fatal("duplicate tag")};seen[v.StringValue()]=true}
	})
	t.Run("concurrent retry only archives original once",func(t *testing.T){
		at:=time.Date(2026,1,1,0,0,0,0,time.UTC)
		old:=bson.D{{Key:"authorId",Value:"attempt-0"},{Key:"text",Value:"failed"},{Key:"createdAt",Value:at},{Key:"unknown",Value:"preserve"}}
		reset(bson.M{"latestComment":old,"comments":bson.A{}})
		counts:=race(24,func(i int)task_api.MutationRequest{
			return task_api.MutationRequest{ID:id.Hex(),Where:mutation.Where(mutation.And(fields.Field_LatestComment_AuthorId().Eq("attempt-0"),fields.Field_LatestComment_Text().Eq("failed"),fields.Field_Comments().LengthLt(1))),Operations:mutation.New(fields.Field_Comments().AppendOriginal(fields.Field_LatestComment()),fields.Field_LatestComment().Set(task_comment.Model{AuthorId:fmt.Sprintf("attempt-%d",i+1),Text:"executing",CreatedAt:at.Add(time.Hour)}))}
		})
		if counts[mutation.OutcomeModified]!=1||counts[mutation.OutcomeNotMatched]!=23{t.Fatalf("multiple retry winners %v",counts)}
		doc:=read()
		history,err:=doc.Lookup("comments").Array().Values();if err!=nil||len(history)!=1{t.Fatalf("bad history %v %v",history,err)}
		want,err:=bson.Marshal(old);if err!=nil{t.Fatal(err)}
		if string(history[0].Document())!=string(want){t.Fatal("archived BSON differs")}
		if doc.Lookup("latestComment","text").StringValue()!="executing"{t.Fatal("reservation not replaced")}
	})
	t.Run("required array survives competing removals",func(t *testing.T){
		reset(bson.M{"requiredTags":bson.A{"a","b"}})
		counts:=race(2,func(i int)task_api.MutationRequest{
			return task_api.MutationRequest{ID:id.Hex(),Operations:mutation.New(fields.Field_RequiredTags().Remove([]string{"a","b"}[i]))}
		})
		if counts[mutation.OutcomeModified]!=1||counts[mutation.OutcomeNotMatched]!=1{t.Fatalf("required array guard failed %v",counts)}
		values,err:=read().Lookup("requiredTags").Array().Values();if err!=nil||len(values)!=1{t.Fatalf("required array was emptied %v %v",values,err)}
	})
	t.Run("concurrent append and remove preserve unrelated values",func(t *testing.T){
		reset(bson.M{"tags":bson.A{"old","keep","old"}})
		counts:=race(2,func(i int)task_api.MutationRequest{
			op:=fields.Field_Tags().Remove("old");if i==1{op=fields.Field_Tags().AddToSet("new")}
			return task_api.MutationRequest{ID:id.Hex(),Operations:mutation.New(op)}
		})
		if counts[mutation.OutcomeModified]!=2{t.Fatalf("unexpected results %v",counts)}
		values,err:=read().Lookup("tags").Array().Values();if err!=nil||len(values)!=2||values[0].StringValue()!="keep"||values[1].StringValue()!="new"{t.Fatalf("unexpected final array %v %v",values,err)}
	})
}
