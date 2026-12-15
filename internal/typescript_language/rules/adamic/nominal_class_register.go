package adamic

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers adamic/nominal-class. Its one option names the dependency declarations whose arguments it leaves
// unjudged; a bare severity names none.
func init() {
	rule.Register(rule.Registration[NominalClassOptions]{
		Rule:   NominalClass,
		Decode: DecodeNominalClassOptions,
	})
}
