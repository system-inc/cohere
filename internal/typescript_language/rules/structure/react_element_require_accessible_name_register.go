package structure

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers structure/react-element-require-accessible-name.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// Its one option, components, lists a project's own components that draw a button or a link, each refused at load where
// it names no module or no export, and a bare severity judges the plain `button` and `a` and Structure's four.
func init() {
	rule.Register(rule.Registration[ReactElementRequireAccessibleNameOptions]{
		Rule:   ReactElementRequireAccessibleName,
		Decode: decodeReactElementRequireAccessibleNameOptions,
	})
}
