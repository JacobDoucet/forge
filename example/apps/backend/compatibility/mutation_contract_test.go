package compatibility

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/core"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation/mongocompiler"
)

func TestMutationContract(t *testing.T) {
	status := mutation.FieldSpec{Model:"Task",Name:"status",Path:"status",Writable:true,Required:true,Encode:mutation.EncodeScalar[string]}
	tags := mutation.FieldSpec{Model:"Task",Name:"tags",Path:"tags",Array:true,Writable:true,Encode:mutation.EncodeScalar[string]}
	count := mutation.FieldSpec{Model:"Task",Name:"count",Path:"count",Writable:true,Numeric:true,Ordered:true,Encode:mutation.EncodeScalar[int64]}
	id := mutation.FieldSpec{Model:"Task",Name:"id",Path:"_id",Encode:mutation.EncodeScalar[string]}
	schema := mutation.Schema{"status":status,"tags":tags,"count":count,"id":id}
	s := mutation.NewField[string](status)
	a := mutation.NewArrayField[string](tags)
	n := mutation.NewField[int64](count)
	immutable := mutation.NewField[string](id)
	foreign := status
	foreign.Model = "Other"
	foreignField := mutation.NewField[string](foreign)
	forged := mutation.NewField[int](status)
	wrongKind := mutation.NewField[string](tags)
	deep := s.Eq("ready")
	for i:=0;i<18;i++ {deep=mutation.Not(deep)}
	cases:=[]struct{
		name string
		ops []mutation.Operation
		where *mutation.Predicate
		valid bool
	}{
		{"conditional append",mutation.New(a.AddToSet("a"),s.SetIf(mutation.Or(a.IsMissing(),a.IsNull(),a.LengthEq(0)),"ready"),n.Max(3)),mutation.Where(mutation.Not(a.Contains("a"))),true},
		{"remove",mutation.New(a.Remove("a")),nil,true},
		{"increment",mutation.New(n.Increment(2)),nil,true},
		{"unset optional",mutation.New(a.Unset()),nil,true},
		{"required unset",mutation.New(s.Unset()),nil,false},
		{"immutable",mutation.New(immutable.Set("new")),nil,false},
		{"duplicate",mutation.New(a.AddToSet("a"),a.Remove("b")),nil,false},
		{"foreign target",mutation.New(foreignField.Set("ready")),nil,false},
		{"foreign predicate",mutation.New(s.Set("ready")),mutation.Where(foreignField.Eq("ready")),false},
		{"wrong type",mutation.New(forged.Set(1)),nil,false},
		{"wrong kind",mutation.New(wrongKind.Set("x")),nil,false},
		{"unordered",mutation.New(s.Max("x")),nil,false},
		{"nonnumeric",mutation.New(s.Increment("x")),nil,false},
		{"empty logical",mutation.New(s.Set("x")),mutation.Where(mutation.And()),false},
		{"empty membership",mutation.New(s.Set("x")),mutation.Where(s.In()),false},
		{"negative length",mutation.New(s.Set("x")),mutation.Where(a.LengthEq(-1)),false},
		{"deep predicate",mutation.New(s.Set("x")),mutation.Where(deep),false},
		{"zero operation",mutation.New(mutation.Operation{}),nil,false},
		{"zero predicate",mutation.New(s.Set("x")),mutation.Where(mutation.Predicate{}),false},
		{"empty operations",nil,nil,false},
	}
	for _,c:=range cases {t.Run(c.name,func(t *testing.T){
		err:=schema.Validate(mutation.Request{ID:"example",Where:c.where,Operations:c.ops})
		if c.valid && err!=nil {t.Fatal(err)}
		if !c.valid && !errors.Is(err,mutation.ErrInvalid){t.Fatalf("expected ErrInvalid, got %v",err)}
	})}
}
func TestMutationAcknowledged(t *testing.T) {
	for _,c:=range []struct{m,d int64;out mutation.Outcome;known bool}{
		{1,1,mutation.OutcomeModified,true},{1,0,mutation.OutcomeUnchanged,true},
		{0,0,mutation.OutcomeNotMatched,true},{0,1,mutation.OutcomeUnknown,false},
		{2,1,mutation.OutcomeUnknown,false},{-1,0,mutation.OutcomeUnknown,false},
	}{
		got,err:=mutation.Acknowledged(c.m,c.d)
		if got.Outcome!=c.out || got.CountsKnown!=c.known || (err==nil)!=c.known {t.Fatalf("unexpected result %+v, %v",got,err)}
	}
	cause:=errors.New("hook")
	if !errors.Is(&mutation.PostCommitError{Err:cause},cause){t.Fatal("lost hook cause")}
}
func TestMutationTimestampNormalization(t *testing.T){
	input:=time.Date(2026,1,1,0,0,0,123456789,time.FixedZone("offset",3600))
	got,err:=mutation.EncodeScalar[time.Time](input)
	if err!=nil || got!=input.UTC().Truncate(time.Millisecond){t.Fatalf("unexpected encoded timestamp %v, %v",got,err)}
}

func TestStructuredMutationContract(t *testing.T) {
	type reservation struct { AttemptID string }
	encode := mutation.EncodeScalar[reservation]
	res := mutation.FieldSpec{Model:"Action",Name:"reservation",Path:"executionReservation",Object:true,Writable:true,TypeKey:"Reservation",Encode:encode,ValidateWrite:func(v any)error{
		if v.(reservation).AttemptID=="" {return errors.New("missing attempt ID")}
		return nil
	}}
	history := mutation.FieldSpec{Model:"Action",Name:"history",Path:"executionHistory",Array:true,Object:true,Writable:true,TypeKey:"Reservation",Encode:encode}
	attempt := mutation.FieldSpec{Model:"Action",Name:"attempt",Path:"executionReservation.attemptId",Writable:true,Encode:mutation.EncodeScalar[string]}
	created := mutation.FieldSpec{Model:"Action",Name:"created",Path:"created",Object:true,Protected:true,TypeKey:"Trace"}
	actor := mutation.FieldSpec{Model:"Action",Name:"actor",Path:"created.actorId",Writable:true,Encode:mutation.EncodeScalar[string]}
	foreign := res
	foreign.Model="Other"
	wrong := res
	wrong.Name="other"
	wrong.Path="other"
	wrong.TypeKey="OtherReservation"
	orphan := attempt
	orphan.Name="orphan"
	orphan.Path="unknown.attemptId"
	schema := mutation.Schema{"reservation":res,"history":history,"attempt":attempt,"created":created,"actor":actor,"other":wrong,"orphan":orphan}
	r:=mutation.NewField[reservation](res)
	h:=mutation.NewArrayField[reservation](history)
	a:=mutation.NewField[string](attempt)
	traceActor:=mutation.NewField[string](actor)
	other:=mutation.NewField[reservation](wrong)
	next:=reservation{AttemptID:"new"}
	guard:=mutation.And(a.Eq("old"),mutation.Or(h.IsMissing(),h.IsNull(),h.LengthLt(100)),traceActor.Eq("actor"))
	cases:=[]struct{name string;ops []mutation.Operation;where *mutation.Predicate;valid bool}{
		{"retry with original reservation",mutation.New(h.AppendOriginal(r),r.Set(next)),mutation.Where(guard),true},
		{"structured append",mutation.New(h.Append(next)),nil,true},
		{"nested assignment",mutation.New(a.Set("new")),nil,true},
		{"uninitialized reservation",mutation.New(r.Set(next)),mutation.Where(mutation.Or(r.IsMissing(),r.IsNull(),r.IsEmptyObject(),r.Eq(reservation{}))),true},
		{"conditional structured assignment",mutation.New(r.SetIf(r.IsEmptyObject(),next)),nil,true},
		{"invalid required value",mutation.New(r.Set(reservation{})),nil,false},
		{"overlapping targets",mutation.New(r.Set(next),a.Set("different")),nil,false},
		{"overlapping targets reverse",mutation.New(a.Set("different"),r.Set(next)),nil,false},
		{"protected descendant",mutation.New(traceActor.Set("spoof")),nil,false},
		{"incompatible original type",mutation.New(h.AppendOriginal(other)),nil,false},
		{"foreign original source",mutation.New(h.AppendOriginal(mutation.NewField[reservation](foreign))),nil,false},
		{"unknown ancestor",mutation.New(mutation.NewField[string](orphan).Set("x")),nil,false},
		{"empty scalar predicate",mutation.New(a.Set("new")),mutation.Where(a.IsEmptyObject()),false},
		{"negative array bound",mutation.New(h.AppendOriginal(r)),mutation.Where(h.LengthLt(-1)),false},
	}
	for _,c:=range cases{t.Run(c.name,func(t *testing.T){
		err:=schema.Validate(mutation.Request{ID:"action",Operations:c.ops,Where:c.where})
		if c.valid && err!=nil{t.Fatal(err)}
		if !c.valid && !errors.Is(err,mutation.ErrInvalid){t.Fatalf("expected ErrInvalid, got %v",err)}
	})}
	original:=h.AppendOriginal(r)
	model,field:=original.Source()
	if original.Kind()!=mutation.AppendOriginal || model!="Action" || field!="reservation" || original.Value()!=nil{t.Fatal("original reference contains wrong identity or a caller snapshot")}
	// An immutable leaf also protects whole-object replacement.
	protected:=attempt
	protected.Protected=true
	schema["attempt"]=protected
	if err:=schema.Validate(mutation.Request{ID:"action",Operations:mutation.New(r.Set(next))});!errors.Is(err,mutation.ErrInvalid){t.Fatalf("protected leaf replacement accepted: %v",err)}
}

func TestAuthorityMutationContract(t *testing.T) {
	tenant := mutation.FieldSpec{Model:"Agent",Name:"tenantId",Path:"tenantId",BSONType:"string",Protected:true,Authority:true,Encode:mutation.EncodeScalar[string]}
	email := mutation.FieldSpec{Model:"Agent",Name:"email",Path:"email",Writable:true,Encode:mutation.EncodeScalar[string]}
	rev := mutation.FieldSpec{Model:"Agent",Name:"rev",Path:"rev",BSONType:"long",Numeric:true,Ordered:true,Protected:true,Revision:true,Encode:mutation.EncodeScalar[int64]}
	schema := mutation.Schema{"tenantId":tenant,"email":email,"rev":rev}
	tenantField := mutation.NewField[string](tenant)
	emailField := mutation.NewField[string](email)
	revField := mutation.NewField[int64](rev)
	authority := func(expected int64) *mutation.Authority {return &mutation.Authority{ExpectedRevision:expected}}
	cases:=[]struct{
		name string
		req mutation.Request
		valid bool
	}{
		{"authority field",mutation.Request{ID:"0123456789abcdef01234567",Operations:mutation.New(tenantField.Set("t")),Authority:authority(0)},true},
		{"authority field without authority mode",mutation.Request{ID:"0123456789abcdef01234567",Operations:mutation.New(tenantField.Set("t"))},false},
		{"ordinary field in authority mode",mutation.Request{ID:"0123456789abcdef01234567",Operations:mutation.New(emailField.Set("e")),Authority:authority(0)},false},
		{"mixed fields in authority mode",mutation.Request{ID:"0123456789abcdef01234567",Operations:mutation.New(tenantField.Set("t"),emailField.Set("e")),Authority:authority(0)},false},
		{"revision assignment",mutation.Request{ID:"0123456789abcdef01234567",Operations:mutation.New(revField.Set(5)),Authority:authority(0)},false},
		{"revision increment",mutation.Request{ID:"0123456789abcdef01234567",Operations:mutation.New(revField.Increment(1)),Authority:authority(0)},false},
		{"negative expected revision",mutation.Request{ID:"0123456789abcdef01234567",Operations:mutation.New(tenantField.Set("t")),Authority:authority(-1)},false},
	}
	for _,c:=range cases {t.Run(c.name,func(t *testing.T){
		err:=schema.Validate(c.req)
		if c.valid && err!=nil {t.Fatal(err)}
		if !c.valid && !errors.Is(err,mutation.ErrInvalid){t.Fatalf("expected ErrInvalid, got %v",err)}
		if !c.valid {
			if _,err:=mongocompiler.Compile(schema,c.req);err==nil {t.Fatal("compiled an invalid authority request")}
		}
	})}
	// A schema lacking a revision cannot be used for authority requests.
	noRev := mutation.Schema{"tenantId":tenant}
	if err:=noRev.Validate(mutation.Request{ID:"0123456789abcdef01234567",Operations:mutation.New(tenantField.Set("t")),Authority:authority(0)});!errors.Is(err,mutation.ErrInvalid){t.Fatalf("authority request accepted without revision: %v",err)}

	plan,err:=mongocompiler.Compile(schema,mutation.Request{ID:"0123456789abcdef01234567",Operations:mutation.New(tenantField.Set("t")),Authority:authority(4)})
	if err!=nil {t.Fatal(err)}
	if got:=fmt.Sprint(plan.Filter);!strings.Contains(got,"rev") {t.Fatalf("revision guard missing from filter: %s",got)}
	if got:=fmt.Sprint(plan.Pipeline);!strings.Contains(got,"$add") {t.Fatalf("revision increment missing from update: %s",got)}
}
