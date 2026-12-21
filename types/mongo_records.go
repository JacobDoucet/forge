package types

// MongoRecords is an explicit opt-in for internal, service-owned operations.
// It does not add any transport endpoint or change generated API permissions.
type MongoRecords struct {
	Fields          []string `yaml:"fields"`
	Patch           []string `yaml:"patch"`
	Replace         bool     `yaml:"replace"`
	Delete          bool     `yaml:"delete"`
	InsertMissingBy string   `yaml:"insertMissingBy"`
}
