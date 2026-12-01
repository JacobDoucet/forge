package group_mongo

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/group"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/user"
)

type Model struct {
	group.MongoRecord `bson:",inline"`
	Users             *[]user.MongoRecord `bson:"Users,omitempty"`
}

type QueryResult struct {
	Data  []Model `bson:"data"`
	Count int     `bson:"count"`
	Skip  int     `bson:"skip"`
}
