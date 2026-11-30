package compatibility

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/actor_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/enum_role"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_checkout"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_checkout_borrower"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
)

func TestNestedReadProjection(t *testing.T) {
	checkout := task_checkout.Model{
		IsCheckedOut: true,
		Borrower: task_checkout_borrower.Model{
			Reference: "public-reference",
			FirstName: "secret-first",
			LastName: "secret-last",
			Email: "secret-email",
		},
	}
	model := task.Model{Checkout: checkout, CheckoutHistory: []task_checkout.Model{checkout, checkout}, PrivateCheckout: checkout}
	for _, role := range []enum_role.Value{enum_role.User, enum_role.Guest, enum_role.Admin, enum_role.Super} {
		t.Run(string(role), func(t *testing.T) {
			actor := &user.Model{ActorRoles: []actor_role.Model{{Role: role}}}
			requested := task.NewProjection(true)
			projected := task.ProjectReadPermissions(requested, actor)
			privileged := role == enum_role.Admin || role == enum_role.Super
			if privileged && !reflect.DeepEqual(requested, projected) {
				t.Fatal("privileged projection changed")
			}
			bsonProjection := projected.ToBson()
			for _, prefix := range []string{"checkout", "checkoutHistory"} {
				for _, field := range []string{"isCheckedOut", "borrower.reference"} {
					if _, ok := bsonProjection[prefix+"."+field]; !ok {
						t.Errorf("allowed field missing: %s.%s", prefix, field)
					}
				}
				for _, field := range []string{"firstName", "lastName", "email"} {
					_, ok := bsonProjection[prefix+".borrower."+field]
					if ok != privileged {
						t.Errorf("incorrect BSON access: %s.%s", prefix, field)
					}
				}
			}
			for key := range bsonProjection {
				if !privileged && (key == "privateCheckout" || strings.HasPrefix(key, "privateCheckout.")) {
					t.Errorf("denied parent leaked through BSON projection: %s", key)
				}
			}
			record, err := model.ToHTTPRecord(projected)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(record)
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]any
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			check := func(value any) {
				t.Helper()
				obj, ok := value.(map[string]any)
				if !ok || obj["isCheckedOut"] != true {
					t.Fatalf("missing checkout status: %v", value)
				}
				borrower, ok := obj["borrower"].(map[string]any)
				if !ok || borrower["reference"] != "public-reference" {
					t.Fatalf("missing public borrower reference: %v", obj)
				}
				for _, name := range []string{"firstName", "lastName", "email"} {
					if _, exists := borrower[name]; exists != privileged {
						t.Errorf("incorrect JSON access: %s", name)
					}
				}
			}
			check(doc["checkout"])
			history, ok := doc["checkoutHistory"].([]any)
			if !ok || len(history) != 2 {
				t.Fatalf("missing checkout history: %v", doc)
			}
			for _, entry := range history {
				check(entry)
			}
			if _, exists := doc["privateCheckout"]; exists != privileged {
				t.Error("incorrect parent JSON access")
			}
			empty := task.NewProjection(false)
			if !reflect.DeepEqual(empty, task.ProjectReadPermissions(empty, actor)) {
				t.Error("permission checks widened empty projection")
			}
		})
	}
}

func TestNestedReadQuery(t *testing.T) {
	secret := "secret-email"
	public := "public-reference"
	empty := false
	for _, role := range []enum_role.Value{enum_role.User, enum_role.Guest, enum_role.Admin, enum_role.Super} {
		actor := &user.Model{ActorRoles: []actor_role.Model{{Role: role}}}
		privileged := role == enum_role.Admin || role == enum_role.Super
		for _, query := range []task.WhereClause{
			{Checkout: &task_checkout.WhereClause{Borrower: &task_checkout_borrower.WhereClause{EmailEq: &secret}}},
			{CheckoutHistory: &task_checkout.WhereClause{Borrower: &task_checkout_borrower.WhereClause{EmailLike: &secret}}},
			{PrivateCheckout: &task_checkout.WhereClause{IsCheckedOutEq: &empty}},
		} {
			err := task.ValidateReadQuery(actor, query)
			if (err == nil) != privileged {
				t.Errorf("unexpected restricted query access for %s: %v", role, err)
			}
		}
		for _, query := range []task.WhereClause{
			{},
			{CheckoutHistoryEmpty: &empty},
			{Checkout: &task_checkout.WhereClause{Borrower: &task_checkout_borrower.WhereClause{ReferenceEq: &public}}},
		} {
			if err := task.ValidateReadQuery(actor, query); err != nil {
				t.Errorf("permitted query rejected for %s: %v", role, err)
			}
		}
	}
}
