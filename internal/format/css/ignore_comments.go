package css

import (
	"fmt"
	"strings"

	"github.com/system-inc/cohere/internal/format/estree"
	"github.com/system-inc/cohere/internal/format/printing"
)

// IgnoreComments is every format-ignore directive among a CSS file's comments: each comment node printSequence
// would honor before the node after it, a next-node directive in either words, in the order of the text. The text
// is the one Format is handed, its byte order mark taken off as Format takes it off.
func IgnoreComments(text string) (ignores []printing.IgnoreComment, parseError error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			ignores, parseError = nil, fmt.Errorf("css: %v", recovered)
		}
	}()
	unmarkedText := strings.TrimPrefix(text, "\ufeff")
	if trim(unmarkedText) == "" {
		return nil, nil
	}
	root, parseError := parse(unmarkedText)
	if parseError != nil {
		return nil, parseError
	}
	offset := len(text) - len(unmarkedText)
	var walk func(node *estree.Node)
	walk = func(node *estree.Node) {
		for _, child := range node.List("nodes") {
			if child.Type() == "css-comment" {
				if ignore, isIgnore := printing.ParseFormatIgnore(child.String("text")); isIgnore &&
					ignore.Scope == printing.FormatIgnoreNext {
					ignores = append(ignores, printing.IgnoreComment{
						Start:        offset + locStart(child),
						End:          offset + locEnd(child),
						FormatIgnore: ignore,
					})
				}
			}
			walk(child)
		}
	}
	walk(root)
	return ignores, nil
}
