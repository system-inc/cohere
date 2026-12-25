package imports

import (
	"strings"

	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
)

// headerWord is the word every import header opens with, which IsHeaderComment reads misspellings of.
const headerWord = "dependencies"

// IsHeaderComment reports a line comment that heads a group of imports, or was written to: `// Dependencies - Nexus`,
// a header naming a heading structure/consistency-require-organized-imports no longer writes, a bare
// `// Dependencies`, and a misspelling within three edits of the word, `// Depdencies - Utilities` or
// `// Dependency - Nexus`, each followed by nothing or by a hyphen. That rule's rendering drops every one of them and
// writes its own (OrganizedGroupHeader), so no stray header survives a fix.
func IsHeaderComment(comment comments.Comment) bool {
	if comment.IsBlock {
		return false
	}
	inner := text.TrimWhitespace(strings.TrimPrefix(comment.Text, "//"))
	wordEnd := 0
	for wordEnd < len(inner) && isLetter(inner[wordEnd]) {
		wordEnd++
	}
	if wordEnd == 0 || text.MinimumEditDistance(strings.ToLower(inner[:wordEnd]), headerWord) > 3 {
		return false
	}
	rest := strings.TrimLeft(inner[wordEnd:], " \t")
	return rest == "" || strings.HasPrefix(rest, "-")
}

// isLetter reports an ASCII letter.
func isLetter(character byte) bool {
	return (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z')
}
