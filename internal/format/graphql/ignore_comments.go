package graphql

import (
	"fmt"

	"github.com/system-inc/cohere/internal/format/printing"
)

// IgnoreComments is every format-ignore directive among a GraphQL file's comments: each comment hasPrettierIgnore
// would honor on the node it is attached to, a next-node directive in either words, in the order of the text.
func IgnoreComments(text string) (ignores []printing.IgnoreComment, parseError error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			ignores, parseError = nil, fmt.Errorf("graphql: %v", recovered)
		}
	}()
	_, comments, parseError := Parse(text)
	if parseError != nil {
		return nil, parseError
	}
	for _, comment := range comments {
		ignore, isIgnore := printing.ParseFormatIgnore(comment.String("value"))
		if !isIgnore || ignore.Scope != printing.FormatIgnoreNext {
			continue
		}
		ignores = append(ignores, printing.IgnoreComment{
			Start:        locStart(comment),
			End:          locEnd(comment),
			FormatIgnore: ignore,
		})
	}
	return ignores, nil
}
