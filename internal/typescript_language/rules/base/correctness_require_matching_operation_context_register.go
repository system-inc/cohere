package base

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers base/correctness-require-matching-operation-context.
//
// On at error in the sets that judge Base and the projects built on it,
// cohere:system-inc/base-library and cohere:system-inc/base.
//
// No Decode entry: the original's `schema: []` means no option surface.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: GraphQlOperationContextMatchesReturn})
}
