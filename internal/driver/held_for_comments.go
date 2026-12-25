package driver

import (
	"fmt"
	"strings"

	"github.com/system-inc/cohere/internal/text"
)

// A fix that would delete a comment somebody wrote is held (comment_guard), and its finding says which comment. A
// suggestion that would is still offered, since a person reads what it does before making it, and says that it does.

// commentExcerptLength is how many bytes of a comment a finding quotes. More would hide the finding's own words
// behind a long comment, and the reader finds the whole one at the finding's place.
const commentExcerptLength = 60

// heldForComments is why a fix was held that would have deleted the comments whose texts are deleted, the zero fixHeld
// for none.
func heldForComments(deleted []string) fixHeld {
	switch len(deleted) {
	case 0:
		return fixHeld{}
	case 1:
		return fixHeld{Reason: "the fix would delete the comment `" + commentExcerpt(deleted[0]) + "`"}
	default:
		return fixHeld{Reason: fmt.Sprintf("the fix would delete %d comments, the first `%s`", len(deleted),
			commentExcerpt(deleted[0]))}
	}
}

// commentExcerpt is a comment on one line, a long one's start.
func commentExcerpt(comment string) string {
	words := strings.Join(text.WhitespaceFields(comment), " ")
	if len(words) <= commentExcerptLength {
		return words
	}
	return strings.TrimSuffix(text.Shorten(words, commentExcerptLength), " ") + "…"
}

// sayingItDeletes is a suggestion's message with a sentence after it for the comments it deletes, as it is when it
// deletes none.
func sayingItDeletes(message string, deleted []string) string {
	if len(deleted) == 0 {
		return message
	}
	said := strings.TrimSuffix(message, ".") + ". It also deletes "
	if len(deleted) == 1 {
		return said + "a comment."
	}
	return said + fmt.Sprintf("%d comments.", len(deleted))
}
