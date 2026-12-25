package suppression

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/directives"
)

// The names of a disable directive are found where the parser reads them, and are the only bytes a fix that drops one
// may write over. A comment that names no rule has none.
func TestNamesSpanIsTheNamesAsWritten(test *testing.T) {
	test.Parallel()
	for _, fixture := range []struct{ name, comment, names string }{
		{"one name", "// eslint-disable-next-line no-var", "no-var"},
		{"a reason after them", "/* cohere-disable no-var, eqeqeq -- why */", "no-var, eqeqeq"},
		{"a reason after a star", "/* eslint-disable no-var\n * -- why\n */", "no-var"},
		{"names on lines of their own", "/* eslint-disable no-var,\n * eqeqeq\n */", "no-var,\n * eqeqeq"},
		{"the directive on the second line", "/*\r\n * eslint-disable no-var\r\n */", "no-var"},
		{"the names on the line after the directive", "/* eslint-disable\n * no-var\n */", "no-var"},
		{"dashes that open no reason", "// eslint-disable-line no-var --why", "no-var --why"},
		{"a character of several bytes last", "// eslint-disable-line no-var, é -- why", "no-var, é"},
		{"no names", "/* eslint-disable */", ""},
		{"no names before a reason", "// eslint-disable-line -- why", ""},
		{"a longer word", "/* eslint-disabled no-var */", ""},
		{"a comma against the word", "// eslint-disable-next-line, no-var", ""},
		{"words about a directive", "// see eslint-disable no-var", ""},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			start, end, found := directives.NamesSpan(fixture.comment)
			if names := fixture.comment[start:end]; names != fixture.names || found != (fixture.names != "") {
				test.Errorf("the names are %q, found %t, want %q", names, found, fixture.names)
			}
		})
	}
}
