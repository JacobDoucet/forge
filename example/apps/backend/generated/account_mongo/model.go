package account_mongo

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/account"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
)

type Model struct {
	account.MongoRecord `bson:",inline"`
	Users               *[]user.MongoRecord `bson:"Users,omitempty"`
}

type QueryResult struct {
	Data  []Model `bson:"data"`
	Count int     `bson:"count"`
	Skip  int     `bson:"skip"`
}
