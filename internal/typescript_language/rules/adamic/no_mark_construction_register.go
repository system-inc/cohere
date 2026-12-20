package adamic

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers adamic/no-mark-construction. No decoder: adamic/no-unchecked-cast admits a marked object's mint only
// while nothing else makes a marked value, so no setting may let one through.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: NoMarkConstruction})
}
