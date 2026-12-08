package types

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestMongoIndexesRejectExplicitWhere(t *testing.T) {
	for _, where := range []string{"[{field: enabled, op: eq, value: true}]", "[]", "null"} {
		t.Run(where, func(t *testing.T) {
			var index Index
			if err := yaml.Unmarshal([]byte("name: by_key\nfields: [{name: key}]\nwhere: "+where+"\n"), &index); err != nil {
				t.Fatal(err)
			}
			obj := Object{Name: "Task", Collection: []Collection{{Type: "mongo", Name: "tasks"}}}
			if err := index.Validate(NewRegistry("", ""), &obj); err == nil || !strings.Contains(err.Error(), "where requires a PostgreSQL collection") {
				t.Fatalf("validation error = %v", err)
			}
		})
	}
}
