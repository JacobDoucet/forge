package model_template_go

import (
	"fmt"
	"sort"
	"strings"

	"github.com/JacobDoucet/forge/types"
)

// Explicit where is the full predicate. Do not silently conjoin the legacy
// optional-key filter: a caller can request that behavior with exists: true.
func mongoIndexOptions(idx types.Index) string {
	var opts []string
	if idx.Unique {
		opts = append(opts, "SetUnique(true)")
	}
	if idx.Where != nil {
		paths := make([]string, 0, len(idx.Where))
		for p := range idx.Where {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		var terms []string
		for _, p := range paths {
			key := types.IndexField{Name: p}
			v := idx.Where[p]
			// validateMongoOptions admits only typed literals or exists:true.
			value := fmt.Sprintf("%#v", v)
			if _, exists := v.(map[string]any); exists {
				value = `bson.D{{Key:"$exists",Value:true}}`
			}
			terms = append(terms, fmt.Sprintf("{Key:%q, Value:%s}", key.MongoPath(), value))
		}
		opts = append(opts, "SetPartialFilterExpression(bson.D{"+strings.Join(terms, ",")+"})")
	}
	if idx.ExpireAfterSeconds != nil {
		opts = append(opts, fmt.Sprintf("SetExpireAfterSeconds(%d)", *idx.ExpireAfterSeconds))
	}
	if len(opts) == 0 {
		return ""
	}
	return "." + strings.Join(opts, ".\n")
}
