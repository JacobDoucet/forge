package compatibility

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_task_status"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	taskfields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/mongocompiler"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestMutationMongoCompiler(t *testing.T) {
	uri:=os.Getenv("FORGE_TEST_MONGO_URI")
	if uri==""{t.Skip("FORGE_TEST_MONGO_URI not configured")}
	ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
	client,err:=mongo.Connect(ctx,options.Client().ApplyURI(uri));if err!=nil{t.Fatal(err)}
	defer client.Disconnect(context.Background())
	db:=client.Database("forge_mutation_test_"+primitive.NewObjectID().Hex())
	defer db.Drop(context.Background())
	col:=db.Collection("tasks")
	id:=primitive.NewObjectID()
	insert:=func(doc bson.M){
		t.Helper()
		doc["_id"]=id
		if _,err:=col.DeleteMany(ctx,bson.M{});err!=nil{t.Fatal(err)}
		if _,err:=col.InsertOne(ctx,doc);err!=nil{t.Fatal(err)}
	}
	run:=func(where *task_api.MutationPredicate,ops ...task_api.MutationOperation)*mongo.UpdateResult{
		t.Helper()
		p,err:=mongocompiler.Compile(taskfields.Schema(),(task_api.MutationRequest{ID:id.Hex(),Where:where,Operations:ops}).Lower())
		if err!=nil{t.Fatal(err)}
		if len(p.Pipeline)!=1{t.Fatal("expected single stage")}
		r,err:=col.UpdateOne(ctx,p.Filter,p.Pipeline)
		if err!=nil{t.Fatal(err)}
		return r
	}
	read:=func()bson.Raw{
		t.Helper();var r bson.Raw
		if err:=col.FindOne(ctx,bson.M{"_id":id}).Decode(&r);err!=nil{t.Fatal(err)};return r
	}
	t.Run("copy exact original with stale replay",func(t *testing.T){
		old:=bson.D{{Key:"authorId",Value:"old"},{Key:"text",Value:"old reservation"},{Key:"unknownFutureField",Value:bson.D{{Key:"version",Value:7}}}}
		insert(bson.M{"latestComment":old,"comments":bson.A{}})
		where:=mutation.Where(mutation.And(taskfields.Field_LatestComment_AuthorId().Eq("old"),taskfields.Field_Comments().LengthLt(1)))
		next:=task_comment.Model{AuthorId:"new",Text:"replacement",CreatedAt:time.Now().UTC()}
		ops:=mutation.New(taskfields.Field_Comments().AppendOriginal(taskfields.Field_LatestComment()),taskfields.Field_LatestComment().Set(next))
		if r:=run(where,ops...);r.MatchedCount!=1||r.ModifiedCount!=1{t.Fatalf("unexpected result %+v",r)}
		if r:=run(where,ops...);r.MatchedCount!=0{t.Fatalf("stale retry matched %+v",r)}
		doc:=read()
		history,err:=doc.Lookup("comments").Array().Values();if err!=nil||len(history)!=1{t.Fatalf("bad history %v %v",history,err)}
		original,err:=bson.Marshal(old);if err!=nil{t.Fatal(err)}
		if string(history[0].Document())!=string(original){t.Fatal("original BSON not preserved")}
		if doc.Lookup("latestComment","authorId").StringValue()!="new"{t.Fatal("replacement missing")}
	})
	t.Run("conditional mutation sees original array",func(t *testing.T){
		insert(bson.M{"tags":bson.A{},"status":"pending","title":"old"})
		ops:=mutation.New(taskfields.Field_Tags().AddToSet("$literal-value"),taskfields.Field_Status().SetIf(taskfields.Field_Tags().LengthEq(0),enum_task_status.Completed))
		if r:=run(nil,ops...);r.ModifiedCount!=1{t.Fatalf("not modified %+v",r)}
		if r:=run(nil,ops...);r.MatchedCount!=1||r.ModifiedCount!=0{t.Fatalf("replay changed record %+v",r)}
		doc:=read()
		if doc.Lookup("status").StringValue()!="completed"{t.Fatal("condition did not see original state")}
		values,err:=doc.Lookup("tags").Array().Values();if err!=nil||len(values)!=1||values[0].StringValue()!="$literal-value"{t.Fatalf("literal not preserved %v %v",values,err)}
	})
	t.Run("malformed data cannot partially update",func(t *testing.T){
		for _,bad:=range []any{"not an array",bson.A{"valid",int32(5)}}{
			insert(bson.M{"tags":bad,"title":"old"})
			if r:=run(nil,taskfields.Field_Tags().AddToSet("x"),taskfields.Field_Title().Set("new"));r.MatchedCount!=0{t.Fatalf("malformed array accepted %+v",r)}
			if read().Lookup("title").StringValue()!="old"{t.Fatal("partial write")}
		}
		insert(bson.M{"latestComment":bson.A{bson.M{"authorId":"old"}},"title":"old"})
		if r:=run(mutation.Where(taskfields.Field_LatestComment_AuthorId().Eq("old")),taskfields.Field_Title().Set("new"));r.MatchedCount!=0{t.Fatal("array traversal matched nested predicate")}
		if r:=run(nil,taskfields.Field_LatestComment_AuthorId().Set("new"));r.MatchedCount!=0{t.Fatal("malformed parent accepted")}
	})
	t.Run("missing null and empty object remain distinct",func(t *testing.T){
		for _,item:=range []struct{doc bson.M;p task_api.MutationPredicate}{
			{bson.M{},taskfields.Field_LatestComment().IsMissing()},
			{bson.M{"latestComment":nil},taskfields.Field_LatestComment().IsNull()},
			{bson.M{"latestComment":bson.D{}},taskfields.Field_LatestComment().IsEmptyObject()},
		}{
			item.doc["title"]="old";insert(item.doc)
			if r:=run(mutation.Where(item.p),taskfields.Field_Title().Set("new"));r.MatchedCount!=1{t.Fatal("shape predicate failed")}
		}
		insert(bson.M{"title":"old"})
		if r:=run(nil,taskfields.Field_Description().SetIf(taskfields.Field_Title().Eq("other"),"x"));r.ModifiedCount!=0{t.Fatal("false conditional changed missing field")}
		if read().Lookup("description").Type!=0{t.Fatal("missing field materialized")}
	})
	t.Run("remove preserves unrelated duplicates and absence",func(t *testing.T){
		insert(bson.M{"tags":bson.A{"a","b","a","b"}})
		run(nil,taskfields.Field_Tags().Remove("a"))
		v,err:=read().Lookup("tags").Array().Values()
		if err!=nil||len(v)!=2||v[0].StringValue()!="b"||v[1].StringValue()!="b"{t.Fatal("remove altered order or unrelated duplicates")}
		insert(bson.M{})
		if r:=run(nil,taskfields.Field_Tags().Remove("a"));r.ModifiedCount!=0{t.Fatal("remove changed missing array")}
	})
	t.Run("structured corruption rejects entire atomic update",func(t *testing.T){
		valid:=bson.D{{Key:"authorId",Value:"old"},{Key:"text",Value:"failed"}}
		bad:=bson.D{{Key:"authorId",Value:"old"},{Key:"text",Value:42}}
		for _,doc:=range []bson.M{
			{"latestComment":bad,"comments":bson.A{},"title":"old"},
			{"latestComment":valid,"comments":bson.A{bad},"title":"old"},
		}{
			insert(doc)
			r:=run(nil,taskfields.Field_Comments().AppendOriginal(taskfields.Field_LatestComment()),taskfields.Field_Title().Set("new"))
			if r.MatchedCount!=0 || read().Lookup("title").StringValue()!="old"{t.Fatal("corrupt structured history was accepted")}
		}
		insert(bson.M{"status":42,"title":"old"})
		r:=run(mutation.Where(taskfields.Field_Status().Ne(enum_task_status.Completed)),taskfields.Field_Title().Set("new"))
		if r.MatchedCount!=0 || read().Lookup("title").StringValue()!="old"{t.Fatal("negative predicate accepted malformed data")}
	})
	t.Run("missing or null history can be explicitly initialized",func(t *testing.T){
		old:=bson.D{{Key:"authorId",Value:"old"},{Key:"text",Value:"failed"}}
		for _,doc:=range []bson.M{{"latestComment":old},{"latestComment":old,"comments":nil}}{
			insert(doc)
			where:=mutation.Where(mutation.And(taskfields.Field_LatestComment_AuthorId().Eq("old"),mutation.Or(taskfields.Field_Comments().IsMissing(),taskfields.Field_Comments().IsNull(),taskfields.Field_Comments().LengthLt(1))))
			r:=run(where,taskfields.Field_Comments().AppendOriginal(taskfields.Field_LatestComment()),taskfields.Field_LatestComment().Set(task_comment.Model{AuthorId:"new",Text:"executing"}))
			if r.ModifiedCount!=1{t.Fatalf("history was not initialized %+v",r)}
			if r:=run(where,taskfields.Field_Comments().AppendOriginal(taskfields.Field_LatestComment()));r.MatchedCount!=0{t.Fatal("stale retry accepted")}
		}
	})

	t.Run("integer overflow and type boundaries reject atomically",func(t *testing.T){
		insert(bson.M{"counter32":int32(2147483647),"counter64":int64(9223372036854775807),"title":"old"})
		for _,op:=range []task_api.MutationOperation{taskfields.Field_Counter32().Increment(1),taskfields.Field_Counter64().Increment(1)}{
			r:=run(nil,op,taskfields.Field_Title().Set("new"))
			if r.MatchedCount!=0||read().Lookup("title").StringValue()!="old"{t.Fatal("overflow was not rejected atomically")}
		}
		insert(bson.M{"counter32":int32(-2147483648),"counter64":int64(-9223372036854775808),"title":"old"})
		for _,op:=range []task_api.MutationOperation{taskfields.Field_Counter32().Increment(-1),taskfields.Field_Counter64().Increment(-1)}{
			if r:=run(nil,op,taskfields.Field_Title().Set("new"));r.MatchedCount!=0{t.Fatal("underflow matched")}
		}
		insert(bson.M{"counter32":int32(4),"counter64":int64(2147483647)})
		if r:=run(nil,taskfields.Field_Counter32().Increment(2),taskfields.Field_Counter64().Increment(1));r.ModifiedCount!=1{t.Fatalf("valid increment failed %+v",r)}
		doc:=read()
		if doc.Lookup("counter32").Int32()!=6||doc.Lookup("counter64").Int64()!=2147483648{t.Fatal("wrong persisted integer type or value")}
	})
	t.Run("typed array replacement with original-state CAS",func(t *testing.T){
		insert(bson.M{"tags":bson.A{},"title":"old"})
		guard:=mutation.Where(taskfields.Field_Tags().LengthEq(0))
		ops:=mutation.New(taskfields.Field_Tags().Replace("a","$b"),taskfields.Field_Title().Set("new"))
		if r:=run(guard,ops...);r.ModifiedCount!=1{t.Fatalf("replacement failed %+v",r)}
		if r:=run(guard,ops...);r.MatchedCount!=0{t.Fatal("stale replacement matched")}
		values,err:=read().Lookup("tags").Array().Values();if err!=nil||len(values)!=2||values[1].StringValue()!="$b"{t.Fatal("literal replacement values corrupted")}
		if r:=run(nil,taskfields.Field_Tags().Replace());r.ModifiedCount!=1{t.Fatal("explicit empty replacement failed")}
		if r:=run(nil,taskfields.Field_Tags().Replace());r.ModifiedCount!=0{t.Fatal("empty replacement not idempotent")}
	})
	t.Run("enum membership and legacy zero predicate",func(t *testing.T){
		insert(bson.M{"status":"invalid_persisted_enum","title":"old"})
		if r:=run(mutation.Where(taskfields.Field_Status().Ne(enum_task_status.Completed)),taskfields.Field_Title().Set("new"));r.MatchedCount!=0{t.Fatal("unknown stored enum passed negative guard")}
		insert(bson.M{"priority":"","title":"old"})
		if r:=run(mutation.Where(taskfields.Field_Priority().Eq("")),taskfields.Field_Title().Set("new"));r.ModifiedCount!=1{t.Fatal("optional zero enum predicate failed")}
	})
	t.Run("monotonic business timestamps",func(t *testing.T){
		newer:=time.Date(2026,1,2,0,0,0,0,time.UTC)
		older:=newer.Add(-time.Hour)
		insert(bson.M{"dueDate":newer})
		if r:=run(nil,taskfields.Field_DueDate().Max(older));r.ModifiedCount!=0{t.Fatal("older timestamp overwrote newer")}
		if r:=run(nil,taskfields.Field_DueDate().Max(newer.Add(time.Hour)));r.ModifiedCount!=1{t.Fatal("later timestamp did not update")}
	})

	t.Run("projected reservation replacement copies exact original",func(t *testing.T){
		old:=bson.D{{Key:"authorId",Value:"old"},{Key:"text",Value:"failed"},{Key:"unknown",Value:"retain"}}
		insert(bson.M{"latestComment":old,"comments":bson.A{}})
		next:=task_comment.Model{AuthorId:"new",Text:"executing"}
		op:=taskfields.SetProjected_LatestComment(next,task_comment.Projection{AuthorId:true,Text:true})
		if r:=run(mutation.Where(taskfields.Field_LatestComment_AuthorId().Eq("old")),taskfields.Field_Comments().AppendOriginal(taskfields.Field_LatestComment()),op);r.ModifiedCount!=1{t.Fatalf("projected CAS failed %+v",r)}
		doc:=read()
		replacement:=doc.Lookup("latestComment").Document()
		if replacement.Lookup("createdAt").Type!=0||replacement.Lookup("unknown").Type!=0{t.Fatal("projection did not produce sparse replacement")}
		history,err:=doc.Lookup("comments").Array().Values();if err!=nil||len(history)!=1{t.Fatal("history missing")}
		want,err:=bson.Marshal(old);if err!=nil||string(history[0].Document())!=string(want){t.Fatal("original history changed")}
	})
	t.Run("preserve singular original ledger marker atomically",func(t *testing.T){
		for _,doc:=range []bson.M{{"title":"old","tags":bson.A{"keep"}},{"title":"old"},{"title":"old","tags":nil}}{
			insert(doc)
			ops:=mutation.New(taskfields.Field_Tags().AddToSetWithOriginal(taskfields.Field_Title(),"new"),taskfields.Field_Title().Set("new"))
			if r:=run(nil,ops...);r.ModifiedCount!=1{t.Fatal("ledger transition failed")}
			values,err:=read().Lookup("tags").Array().Values();if err!=nil||len(values)<2||values[len(values)-2].StringValue()!="old"||values[len(values)-1].StringValue()!="new"{t.Fatal("previous ledger marker lost")}
			if r:=run(nil,ops...);r.ModifiedCount!=0{t.Fatal("ledger transition replay changed record")}
		}
		insert(bson.M{"title":42,"tags":bson.A{"keep"}})
		if r:=run(nil,taskfields.Field_Tags().AddToSetWithOriginal(taskfields.Field_Title(),"new"));r.MatchedCount!=0{t.Fatal("malformed original accepted")}
	})

}
