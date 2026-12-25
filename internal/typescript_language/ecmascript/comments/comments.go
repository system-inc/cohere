package comments

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comment_ranges"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// All returns every comment in a file, in source order, no two of them overlapping.
//
// They are the ones comment_ranges.Of finds, wherever in the file they stand. The tree of a file with a syntax error
// can take code for an element's text and text for code, so there they are scanned for instead (scanned).
func All(sourceFile *ast.SourceFile) []Comment {
	if sourceFile == nil {
		return nil
	}
	if len(sourceFile.Diagnostics()) > 0 {
		return scanned(sourceFile)
	}
	ranges := comment_ranges.Of(sourceFile)
	comments := make([]Comment, len(ranges))
	for index, comment := range ranges {
		comments[index] = commentAt(sourceFile, core.NewTextRange(comment.Start, comment.End), comment.IsBlock)
	}
	return comments
}

// commentAt is the comment of a file that stands at a range.
func commentAt(sourceFile *ast.SourceFile, textRange core.TextRange, isBlock bool) Comment {
	startLine, startColumn := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile, textRange.Pos())
	endLine, _ := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile, textRange.End())
	return Comment{
		Range:       textRange,
		IsBlock:     isBlock,
		Text:        sourceFile.Text()[textRange.Pos():textRange.End()],
		StartLine:   startLine,
		StartColumn: startColumn,
		EndLine:     endLine,
	}
}

// scanned is the comments of a file with a syntax error, in source order: those that begin at a position of the tree's
// nodes, or just inside an empty pair of delimiters (collectListInteriors).
//
// It misses a comment between two tokens where no node starts or ends, such as `catch /* here */ (error)`. Each
// position is one the parser gave, since a search of the text for slashes would find a comment in `'http://x'`.
func scanned(sourceFile *ast.SourceFile) []Comment {
	text := sourceFile.Text()

	var factory ast.NodeFactory
	var comments []Comment
	record := func(comment ast.CommentRange) {
		comments = append(comments,
			commentAt(sourceFile, comment.TextRange, comment.Kind == ast.KindMultiLineCommentTrivia))
	}

	// A comment behind code on its line is trailing trivia, which the scan for leading comments passes over.
	collectAt := func(position int) {
		for comment := range scanner.GetLeadingCommentRanges(&factory, text, position) {
			record(comment)
		}
		for comment := range scanner.GetTrailingCommentRanges(&factory, text, position) {
			record(comment)
		}
	}

	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		// A node's Pos() is where the trivia in front of it begins, and its End() where a comment behind it would.
		collectAt(node.Pos())
		collectAt(node.End())
		collectListInteriors(node, collectAt)
		node.ForEachChild(visit)
		return false
	}
	visit(sourceFile.AsNode())
	collectAt(sourceFile.EndOfFileToken.Pos())

	slices.SortFunc(comments, func(first, second Comment) int { return first.Range.Pos() - second.Range.Pos() })
	return withoutOverlaps(comments)
}

// withoutOverlaps drops each comment that starts before the one kept above it ends, from comments in source order.
//
// A node and its first child start at one position, so the scan comes by a comment many times. And in a JSX file some
// positions stand in an element's text, so text that opens as a comment does can seem to hold a real one.
//
// Mutates: comments the ones kept move up in the slice it was given
func withoutOverlaps(comments []Comment) []Comment {
	end := 0
	return slices.DeleteFunc(comments, func(comment Comment) bool {
		if comment.Range.Pos() < end {
			return true
		}
		end = comment.Range.End()
		return false
	})
}

// collectListInteriors offers the scan the positions a node's children don't have: just inside an empty pair of
// delimiters, and behind a list's trailing comma.
//
// A node's Pos() is before its opening token and its End() after its closing one, so neither reaches a comment that
// stands alone between the two. The parser's NodeList does: it has a position of its own there, with elements or
// without.
func collectListInteriors(node *ast.Node, collectAt func(int)) {
	offer := func(list *ast.NodeList) {
		if list == nil {
			return
		}
		// The End() of a list with elements is behind its trailing comma, where the last element's own stops short.
		if len(list.Nodes) > 0 {
			collectAt(list.End())
			return
		}
		collectAt(list.Pos())
	}

	if functionLike := node.FunctionLikeData(); functionLike != nil {
		offer(functionLike.Parameters)
	}
	if classLike := node.ClassLikeData(); classLike != nil {
		offer(classLike.Members)
	}

	switch node.Kind {
	case ast.KindBlock:
		offer(node.AsBlock().Statements)
	case ast.KindCaseBlock:
		offer(node.AsCaseBlock().Clauses)
	case ast.KindCaseClause, ast.KindDefaultClause:
		offer(node.StatementList())
	case ast.KindModuleBlock:
		offer(node.AsModuleBlock().Statements)
	case ast.KindInterfaceDeclaration:
		offer(node.AsInterfaceDeclaration().Members)
	case ast.KindEnumDeclaration:
		offer(node.AsEnumDeclaration().Members)
	case ast.KindTypeLiteral:
		offer(node.AsTypeLiteralNode().Members)
	case ast.KindObjectLiteralExpression:
		offer(node.AsObjectLiteralExpression().Properties)
	case ast.KindArrayLiteralExpression:
		offer(node.AsArrayLiteralExpression().Elements)
	case ast.KindCallExpression:
		offer(node.AsCallExpression().Arguments)
	case ast.KindNewExpression:
		offer(node.AsNewExpression().Arguments)
	case ast.KindObjectBindingPattern, ast.KindArrayBindingPattern:
		offer(node.AsBindingPattern().Elements)
	case ast.KindNamedImports:
		offer(node.AsNamedImports().Elements)
	case ast.KindNamedExports:
		offer(node.AsNamedExports().Elements)

	case ast.KindJsxExpression:
		// `{/* comment */}` in JSX is a pair of delimiters with no list inside.
		if expression := node.AsJsxExpression(); expression != nil && expression.Expression == nil {
			collectAt(node.Pos() + 1)
		}
	}
}

// LeadingRunFor returns the contiguous run of comments immediately above a node, in source order.
//
// A rule asking "does the comment above this say X" wants the run rather than the nearest comment,
// because a multi-line explanation is several comment nodes and only its first line makes the claim.
// Requiring every line to carry the prefix would forbid explaining anything in a second sentence.
//
// Contiguity is decided by reading the gap between two comments rather than by comparing line
// numbers, which needs no line map: two comments are adjacent exactly when the text between them is
// whitespace containing one newline. Two newlines means a blank line, which ends the run, and
// anything else means code between them.
//
// A block comment holds its whole text in one node and so ends any run.
//
// The scan is the shared per-file one, so a rule reaching for this pays for it once across the whole
// run rather than once per node it asks about. That is not a micro-optimization: three rules calling
// a well-factored scan directly each rescanned the file, measured at 807ms, 619ms and 601ms while
// visiting exactly one node per file.
func LeadingRunFor(ruleContext rule.Context, node *ast.Node) []Comment {
	if node == nil || ruleContext.SourceFile == nil {
		return nil
	}

	all := ForFile(ruleContext)
	if len(all) == 0 {
		return nil
	}

	// The comments above the node are those ending at or before where its own text begins. The
	// token position is used rather than Pos(), since Pos() sits before the leading trivia and would
	// place the node before its own comments.
	nodeStart := rule.TokenRange(ruleContext.SourceFile, node).Pos()

	last := -1
	for index, comment := range all {
		if comment.Range.End() <= nodeStart {
			last = index
			continue
		}
		break
	}
	if last < 0 {
		return nil
	}

	// Only a comment the node actually follows counts. A comment separated from it by code belongs
	// to that code, and one separated by a blank line is a passage of its own.
	text := ruleContext.SourceFile.Text()
	if !isAdjacentGap(text, all[last].Range.End(), nodeStart) {
		return nil
	}

	first := last
	for first > 0 {
		previous, current := all[first-1], all[first]
		if previous.IsBlock || current.IsBlock {
			break
		}
		if !isAdjacentGap(text, previous.Range.End(), current.Range.Pos()) {
			break
		}
		first--
	}
	return all[first : last+1]
}

// isAdjacentGap reports whether two source positions are separated by nothing but one line break.
//
// The gap between a comment and whatever follows it is whitespace containing exactly one newline
// when the two are on consecutive lines with nothing between them. Zero newlines means they share a
// line, which is a trailing comment rather than a leading one; two means a blank line, which ends a
// passage.
func isAdjacentGap(text string, from int, to int) bool {
	if from > to || to > len(text) {
		return false
	}
	gap := text[from:to]
	if strings.TrimSpace(gap) != "" {
		return false
	}
	return strings.Count(gap, "\n") == 1
}
