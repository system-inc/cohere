package base

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers base/correctness-require-graphql-nullable-parity.
//
// Registered and deliberately not enabled, like every base rule landing tonight: nothing in this
// tree carries `base/` keys, because base is the lint layer of projects built on Base, so where these run is
// a decision nobody has made.
//
// No Decode entry: the original's `schema: []` means no option surface.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: GraphQlNullableParity})
}
