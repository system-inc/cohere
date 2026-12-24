package base

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers base/consistency-require-pagination-argument-name.
//
// A file of its own rather than a line in a shared `register.go`, so two authors landing at once
// touch nothing in common.
//
// On at error in the sets that judge Base and the projects built on it,
// cohere:system-inc/base-library and cohere:system-inc/base.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyRequirePaginationArgumentName})
}
