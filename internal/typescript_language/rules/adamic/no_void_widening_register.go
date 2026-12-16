package adamic

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers adamic/no-void-widening. Its one option names the dependency functions whose result is proven by
// their first argument; a bare severity names none.
func init() {
	rule.Register(rule.Registration[NoVoidWideningOptions]{
		Rule:   NoVoidWidening,
		Decode: DecodeNoVoidWideningOptions,
	})
}
