package compatibility

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
	fields "github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/fields/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readconcern"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

// A TCP relay drops exactly one update reply after receiving the complete
// server response. This exercises actual driver/network outcome ambiguity,
// without enabling MongoDB test commands or mocking the persistence API.
func readMongoMessage(r io.Reader)([]byte,error){
	header:=make([]byte,16)
	if _,err:=io.ReadFull(r,header);err!=nil{return nil,err}
	n:=int(binary.LittleEndian.Uint32(header[:4]))
	if n<16||n>64*1024*1024{return nil,errors.New("invalid Mongo message length")}
	msg:=make([]byte,n)
	copy(msg,header)
	_,err:=io.ReadFull(r,msg[16:])
	return msg,err
}
func mongoUpdateCommand(msg []byte)bool{
	// OP_MSG, flags (4 bytes), section kind 0, BSON command body.
	if len(msg)<26||binary.LittleEndian.Uint32(msg[12:16])!=2013||msg[20]!=0{return false}
	n:=int(binary.LittleEndian.Uint32(msg[21:25]))
	if n<5||n>len(msg)-21{return false}
	elements,err:=bson.Raw(msg[21:21+n]).Elements()
	return err==nil&&len(elements)>0&&elements[0].Key()=="update"
}
func relayMongoConnection(front,back net.Conn,armed *atomic.Bool,dropped chan<- struct{}){
	defer front.Close();defer back.Close()
	var updateID atomic.Uint32
	var hasUpdate atomic.Bool
	done:=make(chan struct{})
	go func(){
		defer close(done)
		defer back.Close()
		for {
			msg,err:=readMongoMessage(front);if err!=nil{return}
			if mongoUpdateCommand(msg)&&armed.CompareAndSwap(true,false){
				updateID.Store(binary.LittleEndian.Uint32(msg[4:8]))
				hasUpdate.Store(true)
			}
			if _,err=back.Write(msg);err!=nil{return}
		}
	}()
	for {
		msg,err:=readMongoMessage(back);if err!=nil{break}
		if hasUpdate.Load()&&binary.LittleEndian.Uint32(msg[8:12])==updateID.Load(){
			dropped<-struct{}{}
			break
		}
		if _,err=front.Write(msg);err!=nil{break}
	}
	front.Close();back.Close();<-done
}

func TestMutationLostAcknowledgement(t *testing.T){
	uri:=os.Getenv("FORGE_TEST_MONGO_URI");if uri==""{t.Skip("FORGE_TEST_MONGO_URI not configured")}
	u,err:=url.Parse(uri);if err!=nil{t.Fatal(err)}
	if u.Scheme!="mongodb"||u.User!=nil||u.RawQuery!=""{t.Skip("relay fixture requires local plaintext Mongo endpoint")}
	host:=u.Hostname()
	if host!="localhost"&&host!="127.0.0.1"&&host!="::1"{t.Skip("relay fixture is restricted to local Mongo")}
	ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
	direct,err:=mongo.Connect(ctx,options.Client().ApplyURI(uri).SetReadPreference(readpref.Primary()).SetReadConcern(readconcern.Majority()))
	if err!=nil{t.Fatal(err)}
	defer direct.Disconnect(context.Background())
	name:="forge_ack_loss_"+primitive.NewObjectID().Hex()
	db:=direct.Database(name);defer db.Drop(context.Background())
	id:=primitive.NewObjectID()
	col:=db.Collection("tasks")
	if _,err:=col.InsertOne(ctx,bson.M{"_id":id,"tags":bson.A{"keep"}});err!=nil{t.Fatal(err)}
	ln,err:=net.Listen("tcp","127.0.0.1:0");if err!=nil{t.Fatal(err)}
	defer ln.Close()
	var armed atomic.Bool
	armed.Store(true)
	dropped:=make(chan struct{},1)
	go func(){
		for {
			front,err:=ln.Accept();if err!=nil{return}
			go func(){
				back,err:=net.DialTimeout("tcp",u.Host,5*time.Second);if err!=nil{front.Close();return}
				relayMongoConnection(front,back,&armed,dropped)
			}()
		}
	}()
	proxy,err:=mongo.Connect(ctx,options.Client().ApplyURI("mongodb://"+ln.Addr().String()+"/?directConnection=true&retryWrites=false"))
	if err!=nil{t.Fatal(err)}
	defer proxy.Disconnect(context.Background())
	typedObserved := 0
	client,err:=task_api.NewMongoMutationClient(proxy.Database(name),task_api.MutationHooks{
		After: func(context.Context, permissions.Actor, task_api.MutationRequest, mutation.Result, error) error {
			typedObserved++
			return nil
		},
	})
	if err!=nil{t.Fatal(err)}
	actor:=permissions.NewSuperActor()
	req:=task_api.MutationRequest{ID:id.Hex(),Where:mutation.Where(mutation.Not(fields.Field_Tags().Contains("action-id"))),Operations:mutation.New(fields.Field_Tags().AddToSet("action-id"))}
	result,err:=client.Mutate(ctx,actor,req)
	if !errors.Is(err,mutation.ErrUnknownOutcome)||result.Outcome!=mutation.OutcomeUnknown||result.CountsKnown||typedObserved!=0{t.Fatalf("lost typed response returned %+v %v and %d observer calls",result,err,typedObserved)}
	select{case <-dropped:default:t.Fatal("update response was not dropped")}
	var stored bson.M
	if err:=col.FindOne(ctx,bson.M{"_id":id,"tags":"action-id"}).Decode(&stored);err!=nil{t.Fatalf("effect not recoverable from majority read: %v",err)}
	recovery,err:=task_api.NewMongoMutationClient(db,task_api.MutationHooks{});if err!=nil{t.Fatal(err)}
	result,err=recovery.Mutate(ctx,actor,req)
	if err!=nil||result.Outcome!=mutation.OutcomeNotMatched||!result.CountsKnown{t.Fatalf("guarded replay must not reapply: %+v %v",result,err)}
	var doc struct{Tags []string `bson:"tags"`}
	if err:=col.FindOne(ctx,bson.M{"_id":id}).Decode(&doc);err!=nil||len(doc.Tags)!=2||doc.Tags[0]!="keep"||doc.Tags[1]!="action-id"{t.Fatalf("recovery changed ledger: %+v %v",doc,err)}

	t.Run("legacy Update", func(t *testing.T) {
		observed := 0
		legacy := task_api.NewMongoBackedClient(proxy.Database(name), task_api.Hooks{
			OnUpdate: func(context.Context, permissions.Actor, task.Model, task.Projection, error) error {
				observed++
				return nil
			},
		})
		armed.Store(true)
		value, projection, err := legacy.Update(ctx, actor,
			task.Model{Id: id.Hex(), Tags: []string{"keep", "action-id", "legacy"}}, task.Projection{Tags: true})
		if !errors.Is(err, mutation.ErrUnknownOutcome) || value.Id != "" || projection.Updated || observed != 0 {
			t.Fatalf("legacy Update returned value=%+v, projection=%+v, error=%v, observers=%d", value, projection, err, observed)
		}
		select {
		case <-dropped:
		default:
			t.Fatal("legacy update response was not dropped")
		}
		if err := col.FindOne(ctx, bson.M{"_id": id, "tags": "legacy"}).Decode(&doc); err != nil || len(doc.Tags) != 3 {
			t.Fatalf("legacy effect not recoverable from majority read: %+v, %v", doc, err)
		}
	})
}
