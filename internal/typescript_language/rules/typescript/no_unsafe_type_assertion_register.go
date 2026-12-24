package typescript

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers @typescript-eslint/no-unsafe-type-assertion.
//
// Off in typescript.json, since adamic/no-unchecked-cast reports every assertion this rule does.
// Measured against one of our own repositories with the installed 8.67.0 build, this rule reports
// thousands of findings across hundreds of files, it ships no fixer, and each site is a judgment
// about what the code actually guarantees.
//
// No Decode entry: upstream's `schema: []` means the rule has no option surface at all.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: NoUnsafeTypeAssertion})
}
