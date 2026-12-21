package model_template_go

import (
	"testing"

	"github.com/JacobDoucet/forge/types"
)

func TestRejectInvalidRecordDescriptors(t *testing.T) {
	r := types.NewRegistry("test/", "test")
	for _, spec := range []types.MongoRecords{
		{},
		{Fields: []string{"id", "id"}},
		{Fields: []string{"$or"}},
		{Fields: []string{"id"}, Patch: []string{"id"}},
		{Fields: []string{"id"}, Patch: []string{"missing"}},
		{Fields: []string{"id"}, Replace: true},
		{Fields: []string{"id"}, InsertMissingBy: "id"},
	} {
		obj := types.Object{Name: "Row", MongoRecords: &spec}
		if _, err := genRecordStore(obj, r); err == nil {
			t.Errorf("accepted invalid spec %+v", spec)
		}
	}
	obj := types.Object{Name: "Actor", IsActor: true, MongoRecords: &types.MongoRecords{Fields: []string{"id"}, Delete: true}}
	if _, err := genRecordStore(obj, r); err == nil {
		t.Fatal("actor deletion must be rejected")
	}
}
