package adamic

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers adamic/no-value-class-key. No decoder: a value class is read from its type, so there is nothing a
// setting could name.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: NoValueClassKey})
}
