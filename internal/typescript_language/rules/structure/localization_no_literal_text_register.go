package structure

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers structure/localization-no-literal-text.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// Its one option, names, extends the attribute and property names whose value a person reads, each refused at load
// where it is empty or holds whitespace, and a bare severity reads the rule's own list. There is no option to allow
// a literal or exempt a folder, since that would be an allowance; a literal that must stay is wrapped in Nexus's
// untranslated, which says why at the value.
func init() {
	rule.Register(rule.Registration[LocalizationNoLiteralTextOptions]{
		Rule:   LocalizationNoLiteralText,
		Decode: decodeLocalizationNoLiteralTextOptions,
	})
}
