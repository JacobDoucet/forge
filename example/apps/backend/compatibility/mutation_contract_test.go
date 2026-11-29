package compatibility

import (
	"errors"
	"testing"
	"time"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/mutation"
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
