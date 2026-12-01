package api

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/account_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/event_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/group_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/project_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/tenant_record_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user_api"
	"go.mongodb.org/mongo-driver/mongo"
)

func NewMongoBackedClient(db *mongo.Database) Client {
	return &mongoClient{
		account:      account_api.NewMongoBackedClient(db),
		event:        event_api.NewMongoBackedClient(db),
		group:        group_api.NewMongoBackedClient(db),
		project:      project_api.NewMongoBackedClient(db),
		task:         task_api.NewMongoBackedClient(db),
		tenantRecord: tenant_record_api.NewMongoBackedClient(db),
		user:         user_api.NewMongoBackedClient(db),
	}
}

type mongoClient struct {
	account      account_api.Client
	event        event_api.Client
	group        group_api.Client
	project      project_api.Client
	task         task_api.Client
	tenantRecord tenant_record_api.Client
	user         user_api.Client
}

func (m *mongoClient) ValidateClients() error {
	return nil
}
func (c *mongoClient) Account() account_api.Client {
	return c.account
}
func (c *mongoClient) Event() event_api.Client {
	return c.event
}
func (c *mongoClient) Group() group_api.Client {
	return c.group
}
func (c *mongoClient) Project() project_api.Client {
	return c.project
}
func (c *mongoClient) Task() task_api.Client {
	return c.task
}
func (c *mongoClient) TenantRecord() tenant_record_api.Client {
	return c.tenantRecord
}
func (c *mongoClient) User() user_api.Client {
	return c.user
}
