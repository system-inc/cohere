package adamic

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers adamic/no-private-state-clone. No decoder: a class's private fields are lost to every clone alike.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: NoPrivateStateClone})
}
