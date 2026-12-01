package tenant_record_mongo

import (
	"github.com/JacobDoucet/forge/example/apps/backend/generated/tenant_record"
)

type Model struct {
	tenant_record.MongoRecord `bson:",inline"`
}

type QueryResult struct {
	Data  []Model `bson:"data"`
	Count int     `bson:"count"`
	Skip  int     `bson:"skip"`
}
