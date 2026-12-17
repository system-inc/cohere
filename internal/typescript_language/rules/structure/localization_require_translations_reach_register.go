package structure

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers structure/localization-require-translations-reach.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. The name is Structure's one spelling, so an option to allow another would be
// a second spelling; a binding that must keep its name carries a reasoned disable.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: LocalizationRequireTranslationsReach})
}
