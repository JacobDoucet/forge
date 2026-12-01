package account_api

import (
	"context"
	"errors"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/account"
)

type UnimplementedClient struct{}

func (c *UnimplementedClient) Search(ctx context.Context, query WhereClause, options QueryOptions) (QueryResult, error) {
	return QueryResult{}, errors.New("search is not implemented")
}

func (c *UnimplementedClient) Create(ctx context.Context, obj account.Model, projection account.Projection) (account.Model, error) {
	return account.Model{}, errors.New("create is not implemented")
}

func (c *UnimplementedClient) Update(ctx context.Context, obj account.Model, where account.WhereClause, projection account.Projection) (account.Model, error) {
	return account.Model{}, errors.New("update is not implemented")
}

func (c *UnimplementedClient) Delete(ctx context.Context, id string) error {
	return errors.New("delete is not implemented")
}
