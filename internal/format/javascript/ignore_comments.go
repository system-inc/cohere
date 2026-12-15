package javascript

import (
	"fmt"

	"github.com/system-inc/cohere/internal/format/estree"
	"github.com/system-inc/cohere/internal/format/printing"
)

// IgnoreComments is every format-ignore directive among a file's comments, as the parser named reads them: the
// comments isPrettierIgnoreComment honors, a next-node directive in either words, in the order of the text. parser
// is the one Format, FormatJavaScript or FormatJson would pick, "typescript", "babel", "json", "jsonc" or
// "json-stringify", whose JSON holds no comment.
func IgnoreComments(
	fileName string,
	text string,
	parser string,
) (ignores []printing.IgnoreComment, parseError error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			ignores, parseError = nil, fmt.Errorf("reading the comments of %s: %v", fileName, recovered)
		}
	}()
	nodes := estree.AcquireArena()
	defer nodes.Release()
	var comments []*estree.Node
	switch parser {
	case "typescript":
		_, comments, _, parseError = estree.ParseTypeScriptFrom(fileName, text, nil, nodes)
	case "babel":
		_, comments, _, parseError = estree.ParseJavaScript(fileName, text, nodes)
	case "json":
		_, comments, parseError = estree.ParseJson(text, estree.JsonOptions{AllowComments: true})
	case "jsonc":
		_, comments, parseError = estree.ParseJson(text, estree.JsonOptions{AllowComments: true, AllowEmpty: true})
	case "json-stringify":
		return nil, nil
	default:
		return nil, fmt.Errorf("no parser %q", parser)
	}
	if parseError != nil {
		return nil, parseError
	}
	for _, comment := range comments {
		ignore, isIgnore := printing.ParseFormatIgnore(comment.String("value"))
		if !isIgnore || ignore.Scope != printing.FormatIgnoreNext {
			continue
		}
		ignores = append(ignores, printing.IgnoreComment{
			Start:        estree.LocStart(comment),
			End:          estree.LocEnd(comment),
			FormatIgnore: ignore,
		})
	}
	return ignores, nil
}
