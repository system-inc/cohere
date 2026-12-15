package markdown

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/system-inc/cohere/internal/format/arena"
	"github.com/system-inc/cohere/internal/format/doc"
	"github.com/system-inc/cohere/internal/format/printing"
)

// src/language-markdown/print/mdast.js, for the markdown parser.

type (
	astPath       = printing.AstPath[*Node, *settings]
	options       = printing.Options[*Node, *settings, printing.NoArguments]
	printFunction = printing.PrintFunction[printing.NoArguments]
)

// settings are the Prettier options the markdown printer reads, carried on options.Settings.
type settings struct {
	proseWrap   string
	singleQuote bool
	tabWidth    int
	printWidth  int
	useTabs     bool

	// nodes is the arena this format's split text comes from, released once the file is printed.
	nodes *arena.Arena[Node]
}

func settingsOf(options *options) *settings { return options.Settings }

func currentNode(path *astPath) *Node {
	node, _ := path.Node()
	return node
}

func previousNode(path *astPath) *Node {
	node, _ := path.Previous()
	return node
}

func nextNode(path *astPath) *Node {
	node, _ := path.Next()
	return node
}

func parentNode(path *astPath) *Node {
	node, _ := path.Parent()
	return node
}

func pathIndex(path *astPath) int {
	index, _ := path.Index()
	return index
}

// siblingAt is path.siblings[index], nil when out of range or not in a list.
func siblingAt(path *astPath, index int) *Node {
	if index < 0 || index >= len(path.Siblings()) {
		return nil
	}
	return path.Siblings()[index]
}

func hasFakeWhitespaceAfterNextToken(path *astPath) bool {
	if !path.IsInArray() {
		return false
	}
	if _, present := path.Index(); !present {
		return false
	}
	afterNext := siblingAt(path, pathIndex(path)+2)
	return afterNext != nil && afterNext.NodeType == "whitespace" && afterNext.Value == ""
}

func isNextTokenFakeSetextH2Line(path *astPath) bool {
	next := nextNode(path)
	if !isNewLine(currentNode(path)) || next == nil || next.Value != "-" {
		return false
	}

	afterNext := siblingAt(path, pathIndex(path)+2)
	return afterNext == nil || isNewLine(afterNext)
}

var syntaxLeadingPattern = regexp.MustCompile(`^>|^(?:[*+-]|#{1,6}|\d+[).])$`)

var (
	tabsAndNewlinesPattern = regexp.MustCompile(`[\t\n]+`)
	htmlCommentPattern     = regexp.MustCompile(`(?s)^<!--.*-->$`)
	javaScriptSpaceRuns    = regexp.MustCompile(`[` + javaScriptSpace + `]+`)
)

func printMdast(path *astPath, options *options, print printFunction, _ *printing.NoArguments) doc.Doc {
	node := currentNode(path)
	settings := settingsOf(options)

	if node.NodeType == "frontMatter" {
		// The core's front matter support prints it raw (src/main/front-matter/print.js).
		return doc.Text(node.FrontMatter.Raw)
	}

	if shouldRemainTheSameContent(path) {
		// We assume parts always meet following conditions:
		// - parts.length is odd
		// - odd (0-indexed) elements are line-like doc
		parts := []doc.Doc{doc.Text("")}
		textsNodes := splitText(
			options.OriginalText[node.Position.Start.Offset:node.Position.End.Offset],
			settings.nodes,
		)
		for _, textNode := range textsNodes {
			if textNode.NodeType == "word" {
				parts[len(parts)-1] = doc.Concat{parts[len(parts)-1], doc.Text(textNode.Value)}
				continue
			}
			printed := printWhitespace(path, textNode.Value, textNode.Spacing, "", settings.proseWrap, true, options)
			if _, isText := printed.(doc.Text); isText {
				parts[len(parts)-1] = doc.Concat{parts[len(parts)-1], printed}
				continue
			}
			// In this path, doc is line. To meet the condition, we need additional element "".
			parts = append(parts, printed, doc.Text(""))
		}
		return doc.NewFill(parts)
	}

	switch node.NodeType {
	case "root":
		if len(node.Children) == 0 {
			return doc.Text("")
		}
		return doc.Concat{printRoot(path, options, print), lineBreakAfterNode(node)}
	case "paragraph":
		return printParagraph(path, print)
	case "sentence":
		return printSentence(path, print)
	case "word":
		return printWord(path, options)
	case "whitespace":
		next := nextNode(path)

		proseWrap := settings.proseWrap
		if next != nil &&
			// leading char that may cause different syntax
			syntaxLeadingPattern.MatchString(next.Value) &&
			// Avoid https://github.com/prettier/prettier/issues/18861
			!hasFakeWhitespaceAfterNextToken(path) &&
			// Next fake setext h2 `-` is going to be escaped, so no need to join adjacent words
			!(settings.proseWrap == "preserve" && isNextTokenFakeSetextH2Line(path)) {
			proseWrap = "never"
		}

		return printWhitespace(path, node.Value, node.Spacing, node.Indentation, proseWrap, false, options)
	case "emphasis":
		marker := sourceMarker(node, options.OriginalText, "*", "_")
		return doc.Concat{doc.Text(marker), printChildren(path, options, print, nil), doc.Text(marker)}
	case "strong":
		marker := sourceMarker(node, options.OriginalText, "**", "__")
		return doc.Concat{doc.Text(marker), printChildren(path, options, print, nil), doc.Text(marker)}
	case "delete":
		return doc.Concat{doc.Text("~~"), printChildren(path, options, print, nil), doc.Text("~~")}
	case "inlineCode":
		code := node.Value
		if settings.proseWrap != "preserve" {
			code = strings.ReplaceAll(node.Value, "\n", " ")
		}
		if path.HasAncestor(func(node *Node) bool { return node.NodeType == "tableCell" }) {
			code = strings.ReplaceAll(code, "|", `\|`)
		}
		backtickString := strings.Repeat("`", writtenBacktickCount(node, options.OriginalText, code))
		padding := ""
		if strings.HasPrefix(code, "`") || strings.HasSuffix(code, "`") ||
			(len(code) > 0 && strings.ContainsAny(code[:1], "\n ") && strings.ContainsAny(code[len(code)-1:], "\n ") &&
				strings.ContainsFunc(
					code,
					func(character rune) bool { return character != '\n' && character != ' ' },
				)) {
			padding = " "
		}
		return doc.Concat{
			doc.Text(backtickString),
			doc.Text(padding),
			doc.Text(code),
			doc.Text(padding),
			doc.Text(backtickString),
		}
	case "wikiLink":
		if node.ValueNull {
			// Upstream prints a null value into the doc, which the doc printer rejects.
			// Invariant: the wiki link syntax refuses a link without target data, and the target's exit in
			// wikiLinkFromMarkdown sets the value, so a parsed wiki link always has one.
			panic("markdown: a wiki link with no target")
		}
		contents := node.Value
		if settings.proseWrap != "preserve" {
			contents = tabsAndNewlinesPattern.ReplaceAllString(node.Value, " ")
		}

		return doc.Concat{doc.Text("[["), doc.Text(contents), doc.Text("]]")}
	case "link":
		switch options.OriginalText[node.Position.Start.Offset] {
		case '<':
			mailto := "mailto:"
			link := node.Url
			// <hello@example.com> is parsed as { url: "mailto:hello@example.com" }
			start := node.Position.Start.Offset + 1
			end := min(start+len(mailto), len(options.OriginalText))
			if strings.HasPrefix(node.Url, mailto) && options.OriginalText[start:end] != mailto {
				link = node.Url[len(mailto):]
			}
			return doc.Concat{doc.Text("<"), doc.Text(link), doc.Text(">")}
		case '[':
			destination := doc.Text("<>")
			if node.Url != "" {
				destination = doc.Text(printUrl(node.Url, ")"))
			}
			return doc.Concat{
				doc.Text("["),
				printChildren(path, options, print, nil),
				doc.Text("]("),
				destination,
				doc.Text(printTitle(node.Title, settings, true)),
				doc.Text(")"),
			}
		default:
			return doc.Text(options.OriginalText[node.Position.Start.Offset:node.Position.End.Offset])
		}
	case "image":
		destination := "<>"
		if node.Url != "" {
			destination = printUrl(node.Url, ")")
		}
		return doc.Concat{
			doc.Text("!["),
			doc.Text(printImageAlt(node)),
			doc.Text("]("),
			doc.Text(destination),
			doc.Text(printTitle(node.Title, settings, true)),
			doc.Text(")"),
		}
	case "blockquote":
		return doc.Concat{doc.Text("> "), doc.AlignWithString("> ", printChildren(path, options, print, nil))}
	case "heading":
		return printHeading(path, options, print)
	case "code":
		if node.IsIndented {
			// indented code block
			alignment := strings.Repeat(" ", 4)
			return doc.AlignWithString(
				alignment,
				doc.Concat{doc.Text(alignment), printLinesAsWritten(node.Value)},
			)
		}

		// fenced code block
		style := fenceStyle(node.Value)
		lang := ""
		if node.Lang != nil {
			lang = *node.Lang
		}
		meta := ""
		if node.Meta != nil && *node.Meta != "" {
			meta = " " + *node.Meta
		}
		return doc.Concat{
			doc.Text(style),
			doc.Text(lang),
			doc.Text(meta),
			doc.Hardline,
			printLinesAsWritten(node.Value),
			lineBreakAfter(lastLine(node.Value)),
			doc.Text(style),
		}
	case "html":
		parent := parentNode(path)
		value := htmlValueInCohereWords(node)
		if parent.NodeType == "root" && path.IsLast() {
			value = strings.TrimRight(value, javaScriptSpaceText)
		}
		if htmlCommentPattern.MatchString(value) {
			return printLinesAsWritten(value)
		}
		return replaceEndOfLine(value, doc.MarkAsRoot(doc.Literalline))
	case "list":
		return printList(path, options, print)
	case "thematicBreak":
		ancestors := path.Ancestors()
		counter := -1
		for index, ancestor := range ancestors {
			if ancestor.NodeType == "list" {
				counter = index
				break
			}
		}
		if counter == -1 {
			return doc.Text("---")
		}
		nthSiblingIndex := getNthListSiblingIndex(ancestors[counter], ancestors[counter+1])
		if nthSiblingIndex%2 == 0 {
			return doc.Text("***")
		}
		return doc.Text("---")
	case "linkReference":
		suffix := ""
		switch node.ReferenceType {
		case "full":
			suffix = printLinkReference(node)
		case "collapsed":
			suffix = "[]"
		}
		return doc.Concat{doc.Text("["), printChildren(path, options, print, nil), doc.Text("]"), doc.Text(suffix)}
	case "imageReference":
		alt := printImageAlt(node)

		if node.ReferenceType == "full" {
			return doc.Concat{doc.Text("!["), doc.Text(alt), doc.Text("]"), doc.Text(printLinkReference(node))}
		}
		suffix := ""
		if node.ReferenceType == "collapsed" {
			suffix = "[]"
		}
		return doc.Concat{doc.Text("!"), doc.Text(printLinkReference(node)), doc.Text(suffix)}
	case "definition":
		var lineOrSpace doc.Doc = doc.Text(" ")
		if settings.proseWrap == "always" {
			lineOrSpace = doc.LineDoc
		}
		destination := doc.Text("<>")
		if node.Url != "" {
			destination = doc.Text(printUrl(node.Url, ""))
		}
		var title doc.Doc = doc.Text("")
		if node.Title != nil {
			title = doc.Concat{lineOrSpace, doc.Text(printTitle(node.Title, settings, false))}
		}
		return doc.NewGroup(doc.Concat{
			doc.Text(printLinkReference(node)),
			doc.Text(":"),
			doc.NewIndent(doc.Concat{lineOrSpace, destination, title}),
		}, doc.GroupOptions{})
	case "footnoteReference":
		return doc.Text(printFootnoteReference(node))
	case "footnoteDefinition":
		shouldInlineFootnote := len(node.Children) == 1 &&
			node.Children[0].NodeType == "paragraph" &&
			(settings.proseWrap == "never" ||
				(settings.proseWrap == "preserve" &&
					node.Children[0].Position.Start.Line == node.Children[0].Position.End.Line))
		if shouldInlineFootnote {
			return doc.Concat{
				doc.Text(printFootnoteReference(node)),
				doc.Text(": "),
				printChildren(path, options, print, nil),
			}
		}
		return doc.Concat{
			doc.Text(printFootnoteReference(node)),
			doc.Text(": "),
			doc.NewGroup(doc.Concat{
				// align(" ".repeat(4), ...): a string, not a width.
				doc.AlignWithString("    ", printChildren(path, options, print, func(path *astPath) (doc.Doc, bool) {
					if path.IsFirst() {
						return doc.NewGroup(doc.Concat{doc.Softline, print("", nil)}, doc.GroupOptions{}), true
					}
					return print("", nil), true
				})),
			}, doc.GroupOptions{}),
		}
	case "table":
		return printTable(path, options, print)
	case "tableCell":
		return printChildren(path, options, print, nil)
	case "break":
		// The next line keeps the indentation the source wrote (#jpejr6y; see keepBreakIndentation).
		if isJavaScriptSpace(firstRuneAt(options.OriginalText, node.Position.Start.Offset)) {
			return doc.Concat{doc.Text("  "), doc.MarkAsRoot(doc.Literalline), doc.Text(node.Indentation)}
		}
		return doc.Concat{doc.Text(`\`), doc.Hardline, doc.Text(node.Indentation)}
	case "liquidNode":
		return printLinesAsWritten(node.Value)
	case "math":
		meta := ""
		if node.Meta != nil && *node.Meta != "" {
			meta = " " + *node.Meta
		}
		var value doc.Doc = doc.Text("")
		if node.Value != "" {
			value = doc.Concat{printLinesAsWritten(node.Value), lineBreakAfter(lastLine(node.Value))}
		}
		return doc.Concat{doc.Text("$$"), doc.Text(meta), doc.Hardline, value, doc.Text("$$")}
	case "inlineMath":
		// remark-math trims content but we don't want to remove whitespaces since it's very possible
		// that it's recognized as math accidentally
		return doc.Text(options.OriginalText[locStart(node):locEnd(node)])
	case "text":
		return replaceEndOfLine(node.Value, doc.Hardline)
	default:
		// tableRow is handled in "table" and listItem in "list".
		// Invariant: mdast builds only the node types above, a fragment never outlives the resume that
		// pops it, and table and list print their rows and items themselves.
		panic("markdown: unexpected node type " + node.NodeType)
	}
}

// sourceMarker is the delimiter an emphasis or strong node opened with in the source, asterisks or
// underscores, so the printer keeps it as written (#ztfxyw0). Both mean the same thing in markdown, so
// choosing one, as Prettier does, buys nothing and rewrites text kept verbatim, such as a stored quote.
// Writing the source's own marker back beside the same characters parses the same way it did there.
//
// A node always starts at its opening delimiter, so the asterisks fallback is never expected; it is the
// one to fall back on because an asterisk opens and closes emphasis inside a word as well as beside
// spaces, where an underscore cannot.
func sourceMarker(node *Node, originalText string, asterisks string, underscores string) string {
	start := node.Position.Start.Offset
	if start+len(asterisks) <= len(originalText) {
		switch written := originalText[start : start+len(asterisks)]; written {
		case asterisks, underscores:
			return written
		}
	}
	return asterisks
}

// writtenBacktickCount is how many backticks opened an inline code span in the source, which the printer keeps
// (#jpejr6y). Upstream prints the fewest the code does not hold, which can pair with a lone backtick in the text
// before the span, so the code moves onto other text. The source's own count closed the span where it did there,
// beside the same text, and does again: the code holds no run of exactly that many backticks, or the span would
// have closed sooner.
//
// A span always starts at its opening backticks, so the fallback, upstream's count, is never expected.
func writtenBacktickCount(node *Node, originalText string, code string) int {
	count := 0
	for offset := node.Position.Start.Offset; offset < len(originalText) && originalText[offset] == '`'; offset++ {
		count++
	}
	if count == 0 {
		return getMinNotPresentContinuousCount(code, "`")
	}
	return count
}

func isJavaScriptSpace(character rune) bool {
	return character >= 0 && strings.ContainsRune(javaScriptSpaceText, character)
}

func firstRuneAt(text string, offset int) rune {
	if offset >= len(text) {
		return -1
	}
	return []rune(text[offset:min(offset+4, len(text))])[0]
}

// fenceStyle is the fence for a code block: at least three backticks, one more than the longest run in
// the value.
func fenceStyle(value string) string {
	return strings.Repeat("`", max(3, getMaxContinuousCount(value, "`")+1))
}

// replaceEndOfLine is the doc utility for a string: the lines joined with the replacement.
func replaceEndOfLine(text string, replacement doc.Doc) doc.Doc {
	lines := strings.Split(text, "\n")
	parts := make([]doc.Doc, len(lines))
	for index, line := range lines {
		parts[index] = doc.Text(line)
	}
	return doc.Join(replacement, parts)
}

// printLinesAsWritten is text's lines, each kept as written (#jpejr6y): a code block's, math's, an html comment's
// or a liquid tag's, whose characters are what the document says. Upstream joins them with hardlines, and the doc
// printer trims the spaces and tabs before every hardline, so Prettier drops those a line ends in. Here a line
// ending in either is followed by lineBreakAfter's literal line, which nothing trims.
func printLinesAsWritten(text string) doc.Doc {
	lines := strings.Split(text, "\n")
	parts := make(doc.Concat, 0, 2*len(lines)-1)
	for index, line := range lines {
		if index > 0 {
			parts = append(parts, lineBreakAfter(lines[index-1]))
		}
		parts = append(parts, doc.Text(line))
	}
	return parts
}

// lineBreakAfter is the line break that follows line as written. After a line ending in a space or a tab it is a
// literal line marked as the root, which breaks to the indentation a hardline would and trims nothing. After any
// other line it is a hardline, whose trim then removes only the indentation written before an empty line, so an
// empty line in a code block inside a list or a quote gains no trailing whitespace.
func lineBreakAfter(line string) doc.Doc {
	if strings.HasSuffix(line, " ") || strings.HasSuffix(line, "\t") {
		return doc.MarkAsRoot(doc.Literalline)
	}
	return doc.Hardline
}

// lastLine is text's last line.
func lastLine(text string) string {
	return text[strings.LastIndexByte(text, '\n')+1:]
}

// lineBreakAfterNode is the line break that follows a block. An indented code block or an html block prints its
// last line as written and ends there, so the break after it, from its container, is the one that would trim that
// line: it is lineBreakAfter its last line. A container ends where its last child does.
func lineBreakAfterNode(node *Node) doc.Doc {
	switch node.NodeType {
	case "code":
		if node.IsIndented {
			return lineBreakAfter(lastLine(node.Value))
		}
	case "html":
		return lineBreakAfter(lastLine(node.Value))
	case "root", "list", "listItem", "blockquote", "footnoteDefinition":
		if len(node.Children) > 0 {
			return lineBreakAfterNode(node.Children[len(node.Children)-1])
		}
	}
	return doc.Hardline
}

func printRoot(path *astPath, options *options, print printFunction) doc.Doc {
	type ignorePosition struct{ index, offset int }
	type ignoreRange struct{ start, end ignorePosition }
	var ignoreRanges []ignoreRange

	var ignoreStart *ignorePosition

	children := currentNode(path).Children
	for index, childNode := range children {
		switch isPrettierIgnore(childNode) {
		case printing.FormatIgnoreStart:
			if ignoreStart == nil {
				ignoreStart = &ignorePosition{index: index, offset: childNode.Position.End.Offset}
			}
		case printing.FormatIgnoreEnd:
			if ignoreStart != nil {
				ignoreRanges = append(ignoreRanges, ignoreRange{
					start: *ignoreStart,
					end:   ignorePosition{index: index, offset: childNode.Position.Start.Offset},
				})
				ignoreStart = nil
			}
		}
	}

	return printChildren(path, options, print, func(path *astPath) (doc.Doc, bool) {
		index := pathIndex(path)
		if len(ignoreRanges) > 0 {
			ignoreRange := ignoreRanges[0]

			if index == ignoreRange.start.index {
				return doc.Concat{
					doc.Text(htmlValueInCohereWords(children[ignoreRange.start.index])),
					doc.Text(options.OriginalText[ignoreRange.start.offset:ignoreRange.end.offset]),
					doc.Text(htmlValueInCohereWords(children[ignoreRange.end.index])),
				}, true
			}

			if ignoreRange.start.index < index && index < ignoreRange.end.index {
				return nil, false
			}

			if index == ignoreRange.end.index {
				ignoreRanges = ignoreRanges[1:]
				return nil, false
			}
		}

		return print("", nil), true
	})
}

// shouldRemainTheSameContent: text inside a reference's label prints as written, because the label is
// matched against a definition by its normalized text.
func shouldRemainTheSameContent(path *astPath) bool {
	node, found := path.FindAncestor(func(node *Node) bool {
		return node.NodeType == "linkReference" || node.NodeType == "imageReference"
	})
	return found && (node.NodeType != "linkReference" || node.ReferenceType != "full")
}

// encodeUrl is encodeUrl: each character replaced by its encodeURIComponent.
func encodeUrl(link string, characters string) string {
	encoded := link
	for _, character := range characters {
		encoded = strings.ReplaceAll(encoded, string(character), url.PathEscape(string(character)))
	}
	return encoded
}

// printUrl is printUrl: wrap the url in `<>` when it holds a space or the dangerous character.
func printUrl(link string, dangerousCharacter string) string {
	dangerous := strings.Contains(link, " ") || (dangerousCharacter != "" && strings.Contains(link, dangerousCharacter))
	if dangerous {
		return "<" + encodeUrl(link, "<>") + ">"
	}
	return link
}

func printTitle(title *string, settings *settings, printSpace bool) string {
	if title == nil || *title == "" {
		return ""
	}
	if printSpace {
		return " " + printTitle(title, settings, false)
	}

	value := *title
	if strings.Contains(value, `"`) && strings.Contains(value, "'") && !strings.Contains(value, ")") {
		return "(" + value + ")" // avoid escaped quotes
	}
	quote := getPreferredQuote(value, settings.singleQuote)
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, quote, `\`+quote)
	return quote + value + quote
}

func printLinkReference(node *Node) string {
	// `remark-parse` lowercase the `label` as `identifier`, we don't want do that
	label := ""
	if node.Label != nil {
		label = javaScriptSpaceRuns.ReplaceAllString(*node.Label, " ")
	}
	var builder strings.Builder
	for _, character := range label {
		if character == '\\' || character == '[' || character == ']' {
			builder.WriteByte('\\')
		}
		builder.WriteRune(character)
	}
	return "[" + builder.String() + "]"
}

func printFootnoteReference(node *Node) string {
	label := ""
	if node.Label != nil {
		label = *node.Label
	}
	return "[^" + label + "]"
}

func printImageAlt(node *Node) string {
	if node.OriginalAltText != nil && *node.OriginalAltText != "" {
		return *node.OriginalAltText
	}
	if node.Alt != nil {
		return *node.Alt
	}
	return ""
}

// getPreferredQuote is src/utilities/get-preferred-quote.js: the preferred quote unless the text holds
// more of it than of the alternate.
func getPreferredQuote(text string, preferSingleQuote bool) string {
	preferred, alternate := `"`, "'"
	if preferSingleQuote {
		preferred, alternate = "'", `"`
	}
	if strings.Count(text, preferred) > strings.Count(text, alternate) {
		return alternate
	}
	return preferred
}

// getMaxContinuousCount is src/utilities/get-max-continuous-count.js for a one-character search.
func getMaxContinuousCount(text string, search string) int {
	maximum, current := 0, 0
	for index := 0; index < len(text); index++ {
		if text[index] == search[0] {
			current++
			maximum = max(maximum, current)
		} else {
			current = 0
		}
	}
	return maximum
}

// getMinNotPresentContinuousCount is src/utilities/get-min-not-present-continuous-count.js for a
// one-character search: the smallest run length (from 1) that does not occur.
func getMinNotPresentContinuousCount(text string, search string) int {
	present := map[int]bool{}
	maximum, current := 0, 0
	flush := func() {
		if current > 0 {
			present[current] = true
			maximum = max(maximum, current)
		}
		current = 0
	}
	for index := 0; index < len(text); index++ {
		if text[index] == search[0] {
			current++
		} else {
			flush()
		}
	}
	flush()

	if maximum == 0 {
		return 1
	}
	for count := 1; count < maximum; count++ {
		if !present[count] {
			return count
		}
	}
	return maximum + 1
}
