package imports

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
)

// A header is known by its word, near enough, with nothing or a hyphen behind it.
func TestIsHeaderComment(test *testing.T) {
	test.Parallel()
	for commentText, want := range map[string]bool{
		OrganizedGroupHeader(LocalHeading): true,
		"// Dependencies":                  true,
		"//dependencies - Utilities":       true,
		"// Depdencies - Utilities":        true,
		"// Dependency - Nexus":            true,
		"// Dependencies are listed here":  false,
		"// Departures - Local":            false,
		"// - Dependencies":                false,
		"//":                               false,
		"/* Dependencies - Local */":       false,
	} {
		comment := comments.Comment{Text: commentText, IsBlock: strings.HasPrefix(commentText, "/*")}
		if got := IsHeaderComment(comment); got != want {
			test.Errorf("%q is a header: %v, want %v", commentText, got, want)
		}
	}
}
