package estree

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comment_ranges"
)

// collectComments returns the file's comments in source order, as ESTree comment nodes: upstream's convert-comments.js,
// over the comments comment_ranges.Of finds.
func collectComments(sourceFile *ast.SourceFile) []*Node {
	text := sourceFile.Text()
	ranges := comment_ranges.Of(sourceFile)
	comments := make([]*Node, 0, len(ranges))
	for _, comment := range ranges {
		commentType, value := "Line", text[comment.Start+2:comment.End]
		if comment.IsBlock {
			commentType, value = "Block", strings.TrimSuffix(value, "*/")
		}
		comments = append(
			comments,
			New(commentType, comment.Start, comment.End, []Property{{"value", String(value)}}),
		)
	}
	return comments
}
