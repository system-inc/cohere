package structure

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers structure/react-hook-no-redundant-memoization.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. What it reports follows the project's own next.config and React
// Compiler's verdict, so there is nothing for a configuration to choose.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ReactHookNoRedundantMemoization})
}
