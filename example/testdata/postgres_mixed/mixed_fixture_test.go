package api_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type tenantActor struct {
	permissions.SuperActor
	super bool
}

func (actor *tenantActor) Actor() permissions.Actor   { return actor }
func (*tenantActor) ActorType() permissions.ActorType { return permissions.ActorTypeWorker }
func (*tenantActor) GetActorId() string               { return "worker:mixed-fixture" }
func (*tenantActor) GetTenantId() string              { return "alpha" }
func (actor *tenantActor) GetActorRoles() []actor_role.Model {
	roles := []actor_role.Model{{Role: enum_role.TenantReader, TenantId: "alpha"}}
	if actor.super {
		roles = append(roles, actor_role.Model{Role: enum_role.Super})
	}
	return roles
}
func (actor *tenantActor) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(actor.GetActorRoles())
}

func fixtureMongo(t *testing.T, ctx context.Context) *mongo.Database {
	t.Helper()
	connection := os.Getenv("FORGE_TEST_MIXED_MONGO_URI")
	uri, err := url.Parse(connection)
	if err != nil || uri.Scheme != "mongodb" || uri.Hostname() != "127.0.0.1" || uri.Port() == "" ||
		uri.User != nil || uri.Path != "" || uri.RawQuery != "" || uri.Fragment != "" {
		t.Fatal("expected a single disposable loopback MongoDB endpoint")
	}
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(connection))
	if err != nil {
		t.Fatal(err)
	}
	db := client.Database(fmt.Sprintf("forge_mixed_%d", time.Now().UnixNano()))
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := db.Drop(cleanup); err != nil {
			t.Errorf("drop disposable MongoDB database %q: %v", db.Name(), err)
		}
		if err := client.Disconnect(cleanup); err != nil {
			t.Errorf("disconnect disposable MongoDB client: %v", err)
		}
	})
	if err := client.Ping(ctx, nil); err != nil {
		t.Fatal(err)
	}
	return db
}
