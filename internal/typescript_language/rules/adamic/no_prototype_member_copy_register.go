package adamic

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers adamic/no-prototype-member-copy. No decoder: what a copy can lose is read from the source's type and
// origin, so there is nothing a setting could name.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: NoPrototypeMemberCopy})
}
