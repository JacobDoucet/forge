package compatibility

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_task_status"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	taskfields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestGeneratedMutationFields(t *testing.T) {
	schema:=taskfields.Schema()
	comment:=task_comment.Model{Text:"new",AuthorId:"actor",CreatedAt:time.Now().UTC()}
	request:=mutation.Request{ID:primitive.NewObjectID().Hex(),Where:mutation.Where(mutation.And(
		taskfields.Field_LatestComment_AuthorId().Eq("old"),
		taskfields.Field_Comments().LengthLt(100),
		taskfields.Field_Created_ActorId().Eq("actor"),
	)),Operations:mutation.New(taskfields.Field_Comments().AppendOriginal(taskfields.Field_LatestComment()),taskfields.Field_LatestComment().Set(comment))}
	if err:=schema.Validate(request);err!=nil{t.Fatal(err)}
	for _,op:=range []mutation.Operation{
		taskfields.Field_Created_ActorId().Set("spoof"),
		taskfields.Field_Id().Set(request.ID),
		taskfields.Field_LatestComment().Set(task_comment.Model{}),
		taskfields.Field_Comments().Append(task_comment.Model{}),
		taskfields.SetProjected_LatestComment(comment,task_comment.Projection{Text:true}),
		mutation.ProjectedSet(taskfields.Field_LatestComment(),comment,struct{}{}),
		taskfields.Field_Status().Set(enum_task_status.Value("invalid")),
		taskfields.Field_Title().Set(""),
	}{
		if err:=schema.Validate(mutation.Request{ID:request.ID,Operations:mutation.New(op)});!errors.Is(err,mutation.ErrInvalid){t.Fatalf("expected invalid %v: %v",op.Kind(),err)}
	}
	nested,err:=schema.Resolve("Task","created.actorId")
	if err!=nil || nested.Path!="created.actorId" || nested.Writable{t.Fatalf("bad trace descriptor: %+v %v",nested,err)}
	id,err:=schema.Resolve("Task","id")
	if err!=nil{t.Fatal(err)}
	value,err:=id.Encode(request.ID)
	if err!=nil || value.(primitive.ObjectID).Hex()!=request.ID{t.Fatalf("bad reference encoding: %v %v",value,err)}
	if _,err=id.Encode("bad");err==nil{t.Fatal("invalid ObjectID accepted")}
	f:=schema["latestComment"]
	got,err:=f.Encode(comment)
	if err!=nil{t.Fatal(err)}
	want,err:=comment.ToMongoRecord(task_comment.NewProjection(true))
	if err!=nil{t.Fatal(err)}
	gotBytes,err:=bson.Marshal(got)
	if err!=nil{t.Fatal(err)}
	wantBytes,err:=bson.Marshal(want)
	if err!=nil || !bytes.Equal(gotBytes,wantBytes){t.Fatalf("structured encoder diverges from legacy Mongo projection")}
	delete(schema,"title")
	if _,ok:=taskfields.Schema()["title"];!ok{t.Fatal("schema shared between calls")}
}
