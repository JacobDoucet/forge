package api

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/account_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/event_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/group_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/project_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/tenant_record_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user_api"
)

type Client interface {
	Account() account_api.Client
	Event() event_api.Client
	Group() group_api.Client
	Project() project_api.Client
	Task() task_api.Client
	TenantRecord() tenant_record_api.Client
	User() user_api.Client
	ValidateClients() error
}

type CustomClient struct {
	account      account_api.Client
	event        event_api.Client
	group        group_api.Client
	project      project_api.Client
	task         task_api.Client
	tenantRecord tenant_record_api.Client
	user         user_api.Client
}

func NewUnimplementedClient() CustomClient {
	c := &CustomClient{}
	c.ValidateClients()
	return *c
}

func (c *CustomClient) ValidateClients() error {
	if c.account == nil {
		c.account = account_api.New(&account_api.UnimplementedClient{})
	}
	if c.event == nil {
		c.event = event_api.New(&event_api.UnimplementedClient{})
	}
	if c.group == nil {
		c.group = group_api.New(&group_api.UnimplementedClient{})
	}
	if c.project == nil {
		c.project = project_api.New(&project_api.UnimplementedClient{})
	}
	if c.task == nil {
		c.task = task_api.New(&task_api.UnimplementedClient{})
	}
	if c.tenantRecord == nil {
		c.tenantRecord = tenant_record_api.New(&tenant_record_api.UnimplementedClient{})
	}
	if c.user == nil {
		c.user = user_api.New(&user_api.UnimplementedClient{})
	}
	return nil
}
func (c *CustomClient) UseAccountClient(client account_api.Client) *CustomClient {
	if client == nil {
		c.account = account_api.New(&account_api.UnimplementedClient{})
		return c
	}
	c.account = client
	return c
}

func (c *CustomClient) Account() account_api.Client {
	return c.account
}
func (c *CustomClient) UseEventClient(client event_api.Client) *CustomClient {
	if client == nil {
		c.event = event_api.New(&event_api.UnimplementedClient{})
		return c
	}
	c.event = client
	return c
}

func (c *CustomClient) Event() event_api.Client {
	return c.event
}
func (c *CustomClient) UseGroupClient(client group_api.Client) *CustomClient {
	if client == nil {
		c.group = group_api.New(&group_api.UnimplementedClient{})
		return c
	}
	c.group = client
	return c
}

func (c *CustomClient) Group() group_api.Client {
	return c.group
}
func (c *CustomClient) UseProjectClient(client project_api.Client) *CustomClient {
	if client == nil {
		c.project = project_api.New(&project_api.UnimplementedClient{})
		return c
	}
	c.project = client
	return c
}

func (c *CustomClient) Project() project_api.Client {
	return c.project
}
func (c *CustomClient) UseTaskClient(client task_api.Client) *CustomClient {
	if client == nil {
		c.task = task_api.New(&task_api.UnimplementedClient{})
		return c
	}
	c.task = client
	return c
}

func (c *CustomClient) Task() task_api.Client {
	return c.task
}
func (c *CustomClient) UseTenantRecordClient(client tenant_record_api.Client) *CustomClient {
	if client == nil {
		c.tenantRecord = tenant_record_api.New(&tenant_record_api.UnimplementedClient{})
		return c
	}
	c.tenantRecord = client
	return c
}

func (c *CustomClient) TenantRecord() tenant_record_api.Client {
	return c.tenantRecord
}
func (c *CustomClient) UseUserClient(client user_api.Client) *CustomClient {
	if client == nil {
		c.user = user_api.New(&user_api.UnimplementedClient{})
		return c
	}
	c.user = client
	return c
}

func (c *CustomClient) User() user_api.Client {
	return c.user
}
