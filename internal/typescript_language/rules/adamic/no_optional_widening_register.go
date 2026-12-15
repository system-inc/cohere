package adamic

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers adamic/no-optional-widening. Its one option names the dependency members it leaves unjudged when
// they are missing; a bare severity names none.
func init() {
	rule.Register(rule.Registration[NoOptionalWideningOptions]{
		Rule:   NoOptionalWidening,
		Decode: DecodeNoOptionalWideningOptions,
	})
}
