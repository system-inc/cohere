package markdown

import (
	"regexp"
	"strings"

	"github.com/system-inc/cohere/internal/format/arena"
	"github.com/system-inc/cohere/internal/format/markdown/mdast"
)

// preprocess is src/language-markdown/print/preprocess.js for the markdown parser (the MDX branches are
// not ported: no corpus holds .mdx).
func preprocess(ast *Node, originalText string, tabWidth int, nodes *arena.Arena[Node]) *Node {
	withRaw := addRawToText(ast, originalText)
	withMergedTexts := mergeContinuousTexts(withRaw, nodes)
	withIndentedCode := transformIndentedCodeblock(withMergedTexts, originalText)
	withOriginalAlt := markOriginalImageAndLinkAlt(withIndentedCode, originalText)
	withAlignedLists := markAlignedList(withOriginalAlt, originalText, tabWidth)
	return splitTextIntoSentences(withAlignedLists, originalText, nodes)
}

func addRawToText(ast *Node, originalText string) *Node {
	return mapAst(ast, func(node *Node, _ int, _ []*Node) *Node {
		if node.NodeType == "text" {
			// https://github.com/remarkjs/remark-gfm/issues/16
			raw := originalText[node.Position.Start.Offset:node.Position.End.Offset]
			node.Raw = &raw
		}
		return node
	})
}

func mergeChildren(
	ast *Node,
	shouldMerge func(previous *Node, node *Node) bool,
	mergeNode func(previous *Node, node *Node) *Node,
) *Node {
	return mapAst(ast, func(node *Node, _ int, _ []*Node) *Node {
		if node.Children == nil {
			return node
		}

		var children []*Node
		var lastChild *Node
		changed := false
		for _, child := range node.Children {
			if lastChild != nil && shouldMerge(lastChild, child) {
				child = mergeNode(lastChild, child)
				// Replace the previous node
				children[len(children)-1] = child
				changed = true
			} else {
				children = append(children, child)
			}

			lastChild = child
		}

		if !changed {
			return node
		}
		copied := *node
		copied.Children = children
		return &copied
	})
}

func mergeContinuousTexts(ast *Node, nodes *arena.Arena[Node]) *Node {
	return mergeChildren(ast,
		func(previous *Node, node *Node) bool { return previous.NodeType == "text" && node.NodeType == "text" },
		func(previous *Node, node *Node) *Node {
			// The merged node has no `raw`, as upstream's has none.
			return nodes.New(Node{
				NodeType:  "text",
				IsLiteral: true,
				Value:     previous.Value + node.Value,
				Position:  &mdast.Position{Start: previous.Position.Start, End: node.Position.End},
			})
		})
}

// htmlWhitespace is Prettier's html-whitespace utility: https://infra.spec.whatwg.org/#ascii-whitespace.
const htmlWhitespace = "\t\n\f\r "

func splitTextIntoSentences(ast *Node, originalText string, nodes *arena.Arena[Node]) *Node {
	canOpenAccidentalWikiLink := map[*Node]bool{}
	// We can't use nodes themselves because they will be cloned.
	riskyParagraphPositions := map[*mdast.Position]bool{}

	markAncestors := func(parentStack []*Node) {
		for _, ancestor := range parentStack {
			if ancestor.NodeType == "paragraph" && canOpenAccidentalWikiLink[ancestor] {
				riskyParagraphPositions[ancestor.Position] = true
			}
		}
	}

	var walkAst func(node *Node, parentStack []*Node)
	walkAst = func(node *Node, parentStack []*Node) {
		if node.NodeType == "wikiLink" {
			// word wrapping can accidentally merge nodes like `[[foo\n[[wiki link]]`
			markAncestors(parentStack)
		} else if node.NodeType == "text" {
			raw := rawOf(node)
			if strings.Contains(raw, "[[") {
				for _, ancestor := range parentStack {
					if ancestor.NodeType == "paragraph" {
						canOpenAccidentalWikiLink[ancestor] = true
					}
				}
			}

			if strings.Contains(raw, "]]") {
				markAncestors(parentStack)
			}
		}
		if node.Children != nil {
			stack := append([]*Node{node}, parentStack...)
			for _, child := range node.Children {
				walkAst(child, stack)
			}
		}
	}
	walkAst(ast, nil)

	return mapAst(ast, func(node *Node, index int, parentStack []*Node) *Node {
		if node.NodeType == "break" {
			keepBreakIndentation(node, originalText, parentStack)
			return node
		}
		if node.NodeType != "text" {
			return node
		}

		// NOTE: there's trade-off between using `node.value` or `node.raw` here. Using `node.raw`, we can
		// better preserve the original text, especially escaped characters. Using `node.value`, we don't
		// need to care about markers like `\n > ` in `blockquote`s.
		text := rawOf(node)

		paragraphIndex := -1
		for stackIndex, ancestor := range parentStack {
			if ancestor != nil && ancestor.NodeType == "paragraph" {
				paragraphIndex = stackIndex
				break
			}
		}

		var paragraphNode *Node
		if paragraphIndex != -1 {
			paragraphNode = parentStack[paragraphIndex]
		}

		quoteDepth := 0
		if paragraphNode != nil {
			for _, ancestor := range parentStack[paragraphIndex+1:] {
				if ancestor != nil && ancestor.NodeType == "blockquote" {
					quoteDepth++
				}
			}
			if quoteDepth > 0 {
				text = getBlockquoteRawText(text, node)
			}

			parentNode := parentStack[0]

			if parentNode != nil && parentNode.NodeType == "paragraph" {
				if index == 0 {
					text = strings.TrimLeft(text, htmlWhitespace)
				}
				if index == len(parentNode.Children)-1 {
					text = strings.TrimRight(text, htmlWhitespace)
				}
			}
		}

		if paragraphNode != nil && riskyParagraphPositions[paragraphNode.Position] {
			return nodes.New(Node{NodeType: "text", IsLiteral: true, Position: node.Position, Value: text})
		}

		children := nonNil(splitText(text, nodes))
		if paragraphNode != nil {
			var container *Node
			if paragraphIndex+1 < len(parentStack) {
				container = parentStack[paragraphIndex+1]
			}
			keepLineIndentations(children, originalText, node, paragraphNode, container, quoteDepth)
		}
		return nodes.New(Node{
			NodeType: "sentence",
			Position: node.Position,
			IsParent: true,
			Children: children,
		})
	})
}

// keepLineIndentations gives each line break among a paragraph text's split children the indentation the
// source wrote before the next line's text (#jpejr6y), which the printer keeps under proseWrap preserve.
// Markdown drops that indentation from a paragraph's content, and upstream prints none, but prose is read as raw
// text too, where a line's indentation is part of what it says.
//
// The indentation is measured past the column the printer aligns the paragraph's lines to: where its first
// line's text starts, or for a footnote's first paragraph four past the footnote's own column, since a footnote's
// lines continue there. So a list item's, block quote's or footnote's prefix, which the printer writes itself, is
// not counted twice, and a line indented to that column gains nothing. A lazy line, indented less, gains nothing
// either: the printer aligns it to its container, as upstream does. A paragraph at the left edge keeps each line's
// whitespace as written, tabs included; inside a container the indentation is spaces, by column.
//
// The k-th line break of the node's source is the k-th line break child: a paragraph's text holds no blank line,
// so a whitespace run holds at most one line break. Where the counts differ, nothing is kept.
//
// Mutates: children each line break's Indentation
func keepLineIndentations(
	children []*Node,
	originalText string,
	text *Node,
	paragraph *Node,
	container *Node,
	quoteDepth int,
) {
	start, end := text.Position.Start.Offset, text.Position.End.Offset
	var lineBreaks []*Node
	for _, child := range children {
		if child.NodeType == "whitespace" && child.Value == "\n" {
			lineBreaks = append(lineBreaks, child)
		}
	}
	if len(lineBreaks) != strings.Count(originalText[start:end], "\n") {
		return
	}
	paragraphColumn := alignedColumn(originalText, paragraph, container)
	index := 0
	for offset := start; offset < end; offset++ {
		if originalText[offset] != '\n' {
			continue
		}
		lineBreaks[index].Indentation = lineIndentation(lineAt(originalText, offset+1), paragraphColumn, quoteDepth)
		index++
	}
}

// keepBreakIndentation gives a hard break the indentation the source wrote before the next line's text, as
// keepLineIndentations gives a paragraph's line breaks theirs (#jpejr6y). Markdown drops it after a hard break as
// well, and a hard break is a line break under every proseWrap, so the printer keeps it under every one.
//
// Mutates: node its Indentation
func keepBreakIndentation(node *Node, originalText string, parentStack []*Node) {
	quoteDepth := 0
	var paragraph *Node
	var container *Node
	for index, ancestor := range parentStack {
		switch {
		case paragraph == nil && ancestor.NodeType == "paragraph":
			paragraph = ancestor
			if index+1 < len(parentStack) {
				container = parentStack[index+1]
			}
		case paragraph != nil && ancestor.NodeType == "blockquote":
			quoteDepth++
		}
	}
	if paragraph == nil {
		return
	}
	node.Indentation = lineIndentation(
		lineAt(originalText, node.Position.End.Offset),
		alignedColumn(originalText, paragraph, container),
		quoteDepth,
	)
}

// alignedColumn is the column the printer aligns a paragraph's lines to, in the source: where its first line's
// text starts, or for a footnote's first paragraph four past the footnote's own column.
func alignedColumn(originalText string, paragraph *Node, container *Node) int {
	alignedStart := paragraph.Position.Start.Offset
	footnoteColumnPast := 0
	if container != nil && container.NodeType == "footnoteDefinition" &&
		container.Children[0].Position == paragraph.Position {
		alignedStart, footnoteColumnPast = container.Position.Start.Offset, 4
	}
	alignedLineStart := strings.LastIndexByte(originalText[:alignedStart], '\n') + 1
	return visualWidth(originalText[alignedLineStart:alignedStart], 0) + footnoteColumnPast
}

// lineAt is the line of text that starts at offset, without its line ending.
func lineAt(text string, offset int) string {
	line := text[offset:]
	if lineEnd := strings.IndexByte(line, '\n'); lineEnd >= 0 {
		return line[:lineEnd]
	}
	return line
}

// lineIndentation is the indentation of line, a paragraph's continuation in quoteDepth block quotes, past
// paragraphColumn: see keepLineIndentations.
func lineIndentation(line string, paragraphColumn int, quoteDepth int) string {
	position, column := 0, 0
	for range quoteDepth {
		markerPosition, markerColumn := position, column
		for markerPosition < len(line) && (line[markerPosition] == ' ' || line[markerPosition] == '\t') {
			markerColumn = visualWidth(line[markerPosition:markerPosition+1], markerColumn)
			markerPosition++
		}
		if markerPosition >= len(line) || line[markerPosition] != '>' {
			break
		}
		position, column = markerPosition+1, markerColumn+1
	}
	whitespaceStart := position
	for position < len(line) && (line[position] == ' ' || line[position] == '\t') {
		column = visualWidth(line[position:position+1], column)
		position++
	}
	whitespace := line[whitespaceStart:position]
	switch {
	case position >= len(line) || column <= paragraphColumn:
		// A line at or short of the column gains nothing; a line of whitespace alone ends the paragraph, so it is
		// never expected here.
		return ""
	case paragraphColumn == 0 && quoteDepth == 0:
		return whitespace
	default:
		return strings.Repeat(" ", column-paragraphColumn)
	}
}

// visualWidth is the column text ends at when it starts at column, a tab advancing to the next multiple of four as
// CommonMark counts it.
func visualWidth(text string, column int) int {
	endColumn := column
	for _, character := range text {
		if character == '\t' {
			endColumn += 4 - endColumn%4
		} else {
			endColumn++
		}
	}
	return endColumn
}

// rawOf reads node.raw, which upstream's merged text nodes lack: reading it there throws a TypeError, so
// a file that reaches it is a file Prettier cannot format.
func rawOf(node *Node) string {
	if node.Raw == nil {
		// Invariant: mdast's onEnterData extends the tail text rather than open a second one, and nothing
		// else in the parser makes a text, so no two texts stand side by side for mergeContinuousTexts to
		// merge, and every text keeps the raw addRawToText gave it.
		panic("markdown: Cannot read properties of undefined (reading 'includes')")
	}
	return *node.Raw
}

func nonNil(nodes []*Node) []*Node {
	if nodes == nil {
		return []*Node{}
	}
	return nodes
}

var angleBracketsPattern = regexp.MustCompile(`^([ \t]*>[ \t]*)*`)

func getBlockquoteRawText(text string, node *Node) string {
	rawLines := strings.Split(text, "\n")
	valueLines := strings.Split(node.Value, "\n")
	resultLines := make([]string, len(rawLines))
	for index, rawLine := range rawLines {
		valueLine := ""
		if index < len(valueLines) {
			valueLine = valueLines[index]
		}
		leadingTextAngleBrackets := angleBracketsPattern.FindString(valueLine)
		// rawLine.replace(regex, string): the replacement string's `$` patterns would be expanded, and
		// brackets and spaces contain none.
		resultLines[index] = leadingTextAngleBrackets + rawLine[len(angleBracketsPattern.FindString(rawLine)):]
	}
	return strings.Join(resultLines, "\n")
}

var indentedCodePattern = regexp.MustCompile(`^\n?(?: {4,}|\t)`)

func transformIndentedCodeblock(ast *Node, originalText string) *Node {
	return mapAst(ast, func(node *Node, _ int, _ []*Node) *Node {
		if node.NodeType != "code" {
			return node
		}
		// the first char may point to `\n`, e.g. `\n\t\tbar`, just ignore it
		node.IsIndented = indentedCodePattern.MatchString(
			originalText[node.Position.Start.Offset:node.Position.End.Offset],
		)
		return node
	})
}

// markOriginalImageAndLinkAlt: remark 11 removes nested links so we need to recover the original alt
// text. Upstream also stashes `originalLabelText` on links, which nothing reads, so it is not kept.
func markOriginalImageAndLinkAlt(ast *Node, originalText string) *Node {
	return mapAst(ast, func(node *Node, _ int, _ []*Node) *Node {
		if node.NodeType == "image" || node.NodeType == "imageReference" {
			node.OriginalAltText = getBracketContent(originalText, node.Position.Start.Offset, node.Position.End.Offset)
		}
		return node
	})
}

// getBracketContent walks bytes where upstream walks UTF-16 units. Every character it compares is ASCII,
// and a skipped escape lands inside a multi-byte character only on continuation bytes, which are never
// ASCII, so the two walks agree.
func getBracketContent(text string, startOffset int, endOffset int) *string {
	firstBracket := strings.Index(text[startOffset:], "[")
	if firstBracket != -1 {
		firstBracket += startOffset
	}

	if firstBracket == -1 || firstBracket >= endOffset {
		return nil
	}

	depth := 1
	index := firstBracket + 1

	for index < endOffset {
		character := text[index]

		if character == '\\' {
			index += 2
			continue
		}

		if character == '[' {
			depth++
		} else if character == ']' {
			depth--
			if depth == 0 {
				content := text[firstBracket+1 : index]
				return &content
			}
		}

		index++
	}

	return nil
}

func markAlignedList(ast *Node, originalText string, tabWidth int) *Node {
	getListItemStart := func(listItem *Node) int {
		if len(listItem.Children) == 0 {
			return -1
		}
		return listItem.Children[0].Position.Start.Column - 1
	}

	isAligned := func(list *Node) bool {
		if !list.Ordered {
			// - 123
			// - 123
			return true
		}

		firstItem := list.Children[0]
		var secondItem *Node
		if len(list.Children) > 1 {
			secondItem = list.Children[1]
		}

		firstInformation := getOrderedListItemInformation(firstItem, originalText)

		if utf16Length(firstInformation.leadingSpaces) > 1 {
			// 1.   123
			//
			// 1.   123
			// 1. 123
			return true
		}

		firstStart := getListItemStart(firstItem)

		if firstStart == -1 {
			// 1.
			//
			// 1.
			// 1.
			return false
		}

		if len(list.Children) == 1 {
			// aligned:
			//
			// 11. 123
			//
			// not aligned:
			//
			// 1. 123
			return firstStart%tabWidth == 0
		}

		secondStart := getListItemStart(secondItem)

		if firstStart != secondStart {
			// 11. 123
			// 1. 123
			//
			// 1. 123
			// 11. 123
			return false
		}

		if firstStart%tabWidth == 0 {
			// 11. 123
			// 12. 123
			return true
		}

		// aligned:
		//
		// 11. 123
		// 1.  123
		//
		// not aligned:
		//
		// 1. 123
		// 2. 123
		secondInformation := getOrderedListItemInformation(secondItem, originalText)
		return utf16Length(secondInformation.leadingSpaces) > 1
	}

	return mapAst(ast, func(node *Node, index int, parentStack []*Node) *Node {
		if node.NodeType == "list" && len(node.Children) > 0 {
			// if one of its parents is not aligned, it's not possible to be aligned in sub-lists
			for _, parent := range parentStack {
				if parent.NodeType == "list" && !parent.IsAligned {
					node.IsAligned = false
					return node
				}
			}

			if len(parentStack) > 0 && index+1 < len(parentStack[0].Children) {
				next := parentStack[0].Children[index+1]
				if next.NodeType == "code" && next.IsIndented {
					// hard to align in this case
					node.IsAligned = false
					return node
				}
			}

			node.IsAligned = isAligned(node)
		}

		return node
	})
}
