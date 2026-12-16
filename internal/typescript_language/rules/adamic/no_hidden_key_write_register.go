package adamic

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers adamic/no-hidden-key-write. No decoder: single-spread's trust in an exact const's keys holds only
// while every key-adding write to a value that isn't fresh is reported, and no-type-predicate's object-shape proof
// only while no array or function carries a member beyond its own, so none can be turned off by a setting.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: NoHiddenKeyWrite})
}
