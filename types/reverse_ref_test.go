package types

import "testing"

// A reference field need not be named after its target. The reverse reference
// the target gains must still record the field that holds its id, or a reverse
// lookup joins on a field that does not exist and silently returns nothing.
func TestReverseRefRecordsTheReferencingField(t *testing.T) {
	for name, tc := range map[string]struct{ field, want string }{
		"named after the target": {field: "userId", want: "userId"},
		"aliased":                {field: "delegatedByUserId", want: "delegatedByUserId"},
	} {
		t.Run(name, func(t *testing.T) {
			registry := NewRegistry("example.com/models/", "com.example")
			for _, obj := range []Object{
				{Name: "User", Fields: []Field{{Name: "email", Type: "string"}}},
				{Name: "Connection", Fields: []Field{{Name: tc.field, Type: "Ref<User>"}}},
			} {
				if err := registry.RegisterObject(obj); err != nil {
					t.Fatalf("register %s: %v", obj.Name, err)
				}
			}
			if err := registry.BuildRefs(); err != nil {
				t.Fatalf("build refs: %v", err)
			}
			user, ok := registry.Get("User")
			if !ok {
				t.Fatal("User not registered")
			}
			reverse := user.ListToManyRefFields()
			if len(reverse) != 1 {
				t.Fatalf("User has %d reverse references, want 1", len(reverse))
			}
			if reverse[0].Name != "Connections" || reverse[0].ReferencingField != tc.want {
				t.Fatalf("reverse reference = %+v, want Connections joined on %s", reverse[0], tc.want)
			}
			connection, _ := registry.Get("Connection")
			if got := connection.ListToOneRefFields(); len(got) != 1 || got[0].Name != tc.field {
				t.Fatalf("to-one references = %+v, want the %s field", got, tc.field)
			}
		})
	}
}
