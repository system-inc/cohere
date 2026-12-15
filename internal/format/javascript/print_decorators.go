package javascript

import (
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/format/estree"
	"github.com/system-inc/cohere/internal/format/printing"
)

// print/decorators.js and print/ignored.js.

// printClassMemberDecorators is upstream's printClassMemberDecorators.
func printClassMemberDecorators(path *Path, options *Options, print PrintFunction) Doc {
	current := node(path)
	separator := line
	if hasNewlineBetweenOrAfterDecorators(current, options) {
		separator = hardline
	}
	return groupIn(path, concatIn(path, join(line, printAll(path, print, "decorators")), separator))
}

// printDecoratorsBeforeExport is upstream's printDecoratorsBeforeExport.
func printDecoratorsBeforeExport(path *Path, options *Options, print PrintFunction) Doc {
	if !hasDecoratorsBeforeExport(node(path)) {
		return emptyDoc
	}
	return concatIn(path, join(hardline, printAll(path, print, "declaration", "decorators")), hardline)
}

// printDecorators is upstream's printDecorators.
func printDecorators(path *Path, options *Options, print PrintFunction) Doc {
	current := node(path)
	parent := parentOf(path)
	decorators := current.List("decorators")
	if len(decorators) == 0 || hasDecoratorsBeforeExport(parent) || isIgnored(path) {
		return emptyDoc
	}
	shouldBreak := current.Is("ClassExpression", "ClassDeclaration") ||
		hasNewlineBetweenOrAfterDecorators(current, options)
	var leading Doc = emptyDoc
	switch {
	case keyOf(path) == "declaration" && isExportDeclaration(parent):
		leading = hardline
	case shouldBreak:
		leading = breakParent
	}
	return concatIn(path, leading, join(line, printAll(path, print, "decorators")), line)
}

// hasNewlineBetweenOrAfterDecorators is upstream's hasNewlineBetweenOrAfterDecorators.
func hasNewlineBetweenOrAfterDecorators(node Node, options *Options) bool {
	for _, decorator := range node.List("decorators") {
		if hasNewline(options.OriginalText, locEnd(decorator)) {
			return true
		}
	}
	return false
}

// hasDecoratorsBeforeExport is upstream's hasDecoratorsBeforeExport.
func hasDecoratorsBeforeExport(node Node) bool {
	if !node.Is("ExportDefaultDeclaration", "ExportNamedDeclaration", "DeclareExportDeclaration") {
		return false
	}
	decorators := node.Child("declaration").List("decorators")
	return len(decorators) > 0 && locStart(node) == locStart(decorators[0])
}

// printIgnored is upstream's printIgnored, print/ignored.js, with the ignore inside the node spelled in cohere's
// words (ignoredSourceInCohereWords).
func printIgnored(path *Path, options *Options) Doc {
	current := node(path)
	text := ignoredSourceInCohereWords(current, options)
	if settingsOf(options).Semi && estree.ShouldIgnoredNodePrintSemicolon(current) {
		text += ";"
	} else if shouldExpressionStatementPrintLeadingSemicolon(path, options) {
		text = ";" + text
	}
	if current.Is("ClassExpression") && len(current.List("decorators")) > 0 {
		return concatIn(path, indentIn(path, concatIn(path, softline, textDoc(text))), softline)
	}
	return concatIn(path, textDoc(text))
}

// ignoredSourceInCohereWords is current's source with each prettier-ignore that ignores current from inside it
// spelled cohere-format-ignore, as printComment spells one outside it: the comment a JSX child's empty expression
// holds, attached to it, and the one handle-comments moved onto a mapped type, marked unignore. Any other comment
// inside covers nothing once current prints as written, and keeps its words.
func ignoredSourceInCohereWords(current Node, options *Options) string {
	start, end := locStart(current), locEnd(current)
	var builder strings.Builder
	cursor := start
	for _, comment := range options.Comments {
		commentStart, commentEnd := locStart(comment), locEnd(comment)
		if commentStart < cursor || commentEnd > end ||
			!comment.Bool("unignore") && !slices.Contains(current.Comments, comment) {
			continue
		}
		builder.WriteString(options.OriginalText[cursor:commentStart])
		builder.WriteString(printing.RewritePrettierIgnoreInComment(options.OriginalText[commentStart:commentEnd]))
		cursor = commentEnd
	}
	builder.WriteString(options.OriginalText[cursor:end])
	return builder.String()
}
