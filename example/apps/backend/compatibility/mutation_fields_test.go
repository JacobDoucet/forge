package compatibility

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_task_status"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	core "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/core"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	taskfields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_comment"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_reservation"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestGeneratedMutationFields(t *testing.T) {
	schema:=taskfields.Schema()
	comment:=task_comment.Model{Text:"new",AuthorId:"actor",CreatedAt:time.Now().UTC()}
	request:=task_api.MutationRequest{ID:primitive.NewObjectID().Hex(),Where:mutation.Where(mutation.And(
		taskfields.Field_LatestComment_AuthorId().Eq("old"),
		taskfields.Field_Comments().LengthLt(100),
		taskfields.Field_Created_ActorId().Eq("actor"),
	)),Operations:mutation.New(taskfields.Field_Comments().AppendOriginal(taskfields.Field_LatestComment()),taskfields.Field_LatestComment().Set(comment))}
	if err:=schema.Validate(request.Lower());err!=nil{t.Fatal(err)}
	for _,op:=range []task_api.MutationOperation{
		taskfields.Field_LatestComment().Set(task_comment.Model{}),
		taskfields.Field_Comments().Append(task_comment.Model{}),
		taskfields.SetProjected_LatestComment(comment,task_comment.Projection{Text:true}),
		taskfields.Field_Status().Set(enum_task_status.Value("invalid")),
		taskfields.Field_Title().Set(""),
	}{
		if err:=schema.Validate((task_api.MutationRequest{ID:request.ID,Operations:mutation.New(op)}).Lower());!errors.Is(err,mutation.ErrInvalid){t.Fatalf("expected invalid %v: %v",op.Kind(),err)}
	}
	// Sparse replacements validate only included fields, while required
	// children of an included object must still be present and valid.
	reservation:=task_reservation.Model{AttemptId:"attempt"}
	for _,tc:=range []struct{p task_reservation.Projection; valid bool}{
		{task_reservation.Projection{AttemptId:true},true},
		{task_reservation.Projection{},false},
		{task_reservation.Projection{AttemptId:true,Detail:true,DetailFields:task_comment.NewProjection(true)},false},
	}{
		op:=taskfields.SetProjected_Reservation(reservation,tc.p)
		err:=schema.Validate((task_api.MutationRequest{ID:request.ID,Operations:mutation.New(op)}).Lower())
		if (err==nil)!=tc.valid{t.Fatalf("projection validation: want valid=%v got %v",tc.valid,err)}
	}
	// Exercise forged descriptor inputs at the trusted core boundary too.
	for _,op:=range []core.Operation{
		core.NewField[string](schema["created.actorId"]).Set("spoof"),
		core.NewField[string](schema["id"]).Set(request.ID),
		core.ProjectedSet(core.NewField[task_comment.Model](schema["latestComment"]),comment,struct{}{}),
	}{
		if err:=schema.Validate(core.Request{ID:request.ID,Operations:core.New(op)});!errors.Is(err,mutation.ErrInvalid){t.Fatalf("forged operation accepted: %v",err)}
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
