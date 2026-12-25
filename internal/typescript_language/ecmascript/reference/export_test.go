package reference

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// HandedOut is how many identifiers the file's index has given the rules that asked it.
func HandedOut(ruleContext rule.Context) int {
	return identifierIndexOf(ruleContext).handedOut
}
