package user_mongo

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/account"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/group"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
)

type Model struct {
	user.MongoRecord `bson:",inline"`
	Account          *account.MongoRecord `bson:"Account,omitempty"`
	Group            *group.MongoRecord   `bson:"Group,omitempty"`
}

type QueryResult struct {
	Data  []Model `bson:"data"`
	Count int     `bson:"count"`
	Skip  int     `bson:"skip"`
}
