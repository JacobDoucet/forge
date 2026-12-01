package capability_ceiling

import (
	"go.mongodb.org/mongo-driver/bson"
)

type Projection struct {
	Label    bool `json:"label"`
	MaxLevel bool `json:"maxLevel"`
	Regions  bool `json:"regions"`
}

func NewProjection(defaultVal bool) Projection {
	return Projection{
		Label:    defaultVal,
		MaxLevel: defaultVal,
		Regions:  defaultVal,
	}
}

func (p Projection) ToBson() bson.M {
	projection := bson.M{}
	if p.Label {
		projection["label"] = 1
	}
	if p.MaxLevel {
		projection["maxLevel"] = 1
	}
	if p.Regions {
		projection["regions"] = 1
	}
	return projection
}
