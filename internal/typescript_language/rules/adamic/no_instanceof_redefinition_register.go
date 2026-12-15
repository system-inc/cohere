package adamic

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers adamic/no-instanceof-redefinition. No decoder: no-type-predicate's trust in a built-in's
// `instanceof` holds only while every redefinition is reported, so none can be turned off by a setting.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: NoInstanceofRedefinition})
}
