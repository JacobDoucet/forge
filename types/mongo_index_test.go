package types

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestMongoIndexOptions(t *testing.T) {
	r := NewRegistry("test", "test")
	embedded := Object{Name: "Hardware", Fields: []Field{{Name: "imeis", Type: "List<string>"}, {Name: "name", Type: "string"}}}
	if err := r.RegisterObject(embedded); err != nil {
		t.Fatal(err)
	}
	obj := Object{Name: "Enrollment", Collection: []Collection{{Type: "mongo", Name: "enrollments"}}, Fields: []Field{
		{Name: "deviceId", Type: "Ref<Enrollment>"}, {Name: "hardware", Type: "Hardware"}, {Name: "revoked", Type: "bool"}, {Name: "expires", Type: "timestamp"}, {Name: "tags", Type: "List<string>"},
	}}
	if err := obj.buildFieldMap(r); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ok   bool
		spec string
	}{
		{true, "unique: true, fields: [{name: deviceId}], where: {revoked: false}"},
		{true, "unique: true, includeNull: true, enforceUnique: true, mongoName: existing, fields: [{name: deviceId}]"},
		{false, "includeNull: true, enforceUnique: true, fields: [{name: deviceId}]"},
		{false, "unique: true, enforceUnique: true, fields: [{name: deviceId}]"},
		{true, "unique: true, fields: [{name: hardware.imeis}], multikey: true, where: {hardware.imeis: {exists: true}}"},
		{true, "fields: [{name: expires}], expireAfterSeconds: 0"},
		{true, "fields: [{name: expires}], <<: {expireAfterSeconds: 5}, expireAfterSeconds: 0"},
		{true, "unique: true, fields: [{name: deviceId}], <<: {where: {revoked: false}}"},
		{false, "unique: true, fields: [{name: deviceId}], <<: {where: null}"},
		{false, "fields: [{name: expires}], <<: {expireAfterSeconds: 0.9}"},
		{false, "fields: [{name: expires}], <<: {expireAfterSeconds: null}"},
		{false, "fields: [{name: id}], where: {revoked: false}"},
		{true, "fields: [{name: expires}], expireAfterSeconds: 2147483647"},
		{true, "fields: [{name: expires}], expiration: true"},
		{false, "fields: [{name: expires}], expiration: true, expireAfterSeconds: 0"},
		{false, "fields: [{name: expires}], expireAfterSeconds: -1"},
		{false, "fields: [{name: expires}], expireAfterSeconds: 2147483648"},
		{false, "fields: [{name: expires}], expireAfterSeconds: 0.5"},
		{false, "fields: [{name: expires}], expireAfterSeconds: null"},
		{false, "fields: [{name: expires}, {name: revoked}], expireAfterSeconds: 1"},
		{false, "fields: [{name: revoked}], expireAfterSeconds: 1"},
		{false, "fields: [{name: deviceId}], where: {}"},
		{false, "fields: [{name: deviceId}], where: null"},
		{false, "fields: [{name: deviceId}], where: {revoked: 'false'}"},
		{false, "fields: [{name: deviceId}], where: {revoked: {$ne: true}}"},
		{false, "fields: [{name: deviceId}], where: {revoked: {exists: false}}"},
		{false, "fields: [{name: deviceId}], where: {missing: true}"},
		{false, "fields: [{name: deviceId}], where: {deviceId.revoked: true}"},
		{false, "fields: [{name: deviceId}], where: {revoked: false}, includeNull: true"},
		{false, "fields: [{name: deviceId}], multikey: true"},
		{false, "fields: [{name: hardware.imeis}, {name: tags}], multikey: true"},
		{false, "fields: [{name: hardware.imeis}], unique: true"},
		{false, "fields: [{name: hardware.imeis}], where: {revoked: false}"},
	} {
		var index Index
		err := yaml.Unmarshal([]byte("{name: test, "+tc.spec+"}"), &index)
		if err == nil {
			err = index.Validate(r, &obj)
		}
		if (err == nil) != tc.ok {
			t.Errorf("expected valid=%t for %s: %v", tc.ok, tc.spec, err)
		}
	}
}
