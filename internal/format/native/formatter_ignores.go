package native

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/format/printing"
	ecmascripttext "github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

/*
 * The format phase's judgment of each format-ignore directive (#ft27ahs). A directive that gives no reason is a
 * finding, since a reader of `// cohere-format-ignore` alone cannot tell why the code beside it is laid out by
 * hand. A directive over a node the formatter prints the same is a finding too, and the one `--fix` removes: it
 * keeps nothing as written that formatting would change, and only hides that node from every later layout.
 *
 * Dead is decided by the printers. The directive is taken out of the formatted text, the comment and its line, or
 * a range's start and end, and the rest is formatted again: when that formats to itself, the node the directive
 * covered prints the same bytes without it, and the removal is exactly what `--fix` writes, already formatted.
 * The comparison is of the whole file, so a directive whose removal moves anything at all, a separator the
 * printer keeps only beside an ignore among them, reads as live: the judgment errs toward keeping a directive,
 * never toward removing one a node needs.
 *
 * Only a file whose text holds a directive's words is parsed for its comments, and only a directive is formatted
 * again, so the cost stays with the files that carry one.
 */

// IgnoreComments lists a file's format-ignore directives as its printer reads them (printing.IgnoreComment), from
// the text the printer is handed, with no byte order mark and with \n line endings.
type IgnoreComments func(fileName string, text string) ([]printing.IgnoreComment, error)

// ignoreReaders are the registered IgnoreComments, by lowercase extension, beside the printers.
var ignoreReaders = map[string]IgnoreComments{}

// RegisterIgnoreComments routes an extension to its printer's directive reader. Registering one twice panics at
// startup, as Register does.
func RegisterIgnoreComments(extension string, read IgnoreComments) {
	mutex.Lock()
	defer mutex.Unlock()
	lowercaseExtension := strings.ToLower(extension)
	if _, taken := ignoreReaders[lowercaseExtension]; taken {
		// Invariant: every caller is an init function in this package naming a fixed extension, so a second claim
		// fails at startup, never in a file being checked.
		panic(fmt.Sprintf("native: %s has two format-ignore readers", lowercaseExtension))
	}
	ignoreReaders[lowercaseExtension] = read
}

// IgnoreFindingKind is what is wrong with a format-ignore directive.
type IgnoreFindingKind string

const (
	// IgnoreWithoutReason is a directive that gives no reason after a colon.
	IgnoreWithoutReason IgnoreFindingKind = "WithoutReason"
	// IgnoreOverFormattedNode is a directive whose node, or range, the formatter prints the same without it.
	IgnoreOverFormattedNode IgnoreFindingKind = "OverFormattedNode"
)

// IgnoreFinding is one format-ignore directive the format phase reports: what is wrong with it, and where its
// comment starts in the text judged, a line and a byte column counted from 1 (or in the text the formatter was
// handed, once PlacedInSource has placed it there).
type IgnoreFinding struct {
	Kind   IgnoreFindingKind
	Line   int
	Column int

	// directive is the directive's place among the text's directives, in the order of the text, which the same
	// directive keeps in the text the formatter was handed.
	directive int

	// removal is the bytes `--fix` takes out for a directive over a formatted node, sorted and apart.
	removal []textSpan
}

// textSpan is a run of bytes in a text, from Start up to End.
type textSpan struct {
	Start int
	End   int
}

// directiveWords are the words that begin a directive in either spelling, so a text holding neither is never
// parsed for its comments.
var directiveWords = []string{"cohere-format-ignore", "prettier-ignore"}

// IgnoreFindings judges each format-ignore directive in text, a file's text as the formatter leaves it, which
// formats to itself: a directive without a reason, and a directive over a node the formatter prints the same.
// A range's end is judged with its start and needs no reason of its own. A directive inside a node or range another
// directive keeps as written is part of what that one keeps, and is neither judged nor ever taken out. A file of a
// type with no reader, or a text that does not parse, has none. A text with CRLF line endings is judged as the
// formatter reads it, its line endings LF.
//
// Each directive costs two formats of the whole file, one to ask whether another directive keeps it and one without
// it, and WithoutDeadIgnores judges the file again after each removal. That is acceptable for the handful of
// directives a repository holds today, and is where to look if a file ever holds many.
func (formatter Formatter) IgnoreFindings(fileName string, text string) ([]IgnoreFinding, error) {
	directives, readError := readDirectives(fileName, text)
	if readError != nil || len(directives) == 0 {
		return nil, readError
	}

	jsxBraces := javaScriptFamily(fileName)
	pairedStarts := pairedStartOf(directives)
	var findings []IgnoreFinding
	for index, directive := range directives {
		if pairedStarts[index] >= 0 || formatter.keptByAnother(fileName, text, directive) {
			continue
		}
		line, column := lineAndColumn(text, directive.Start)
		if directive.Reason == "" && directive.Scope != printing.FormatIgnoreEnd {
			findings = append(findings, IgnoreFinding{
				Kind:      IgnoreWithoutReason,
				Line:      line,
				Column:    column,
				directive: index,
			})
		}
		removal := []textSpan{removalSpan(text, directive, jsxBraces)}
		if directive.Scope == printing.FormatIgnoreStart {
			if end := pairedEnd(pairedStarts, index); end >= 0 {
				removal = append(removal, removalSpan(text, directives[end], jsxBraces))
			}
		}
		if formatsToItself(formatter, fileName, withoutSpans(text, removal)) {
			findings = append(findings, IgnoreFinding{
				Kind:      IgnoreOverFormattedNode,
				Line:      line,
				Column:    column,
				directive: index,
				removal:   removal,
			})
		}
	}
	return findings, nil
}

// readDirectives is the format-ignore directives in text as its printer's reader finds them, at their offsets in
// text, or none for a file of a type with no reader or a text holding neither spelling's words.
func readDirectives(fileName string, text string) ([]printing.IgnoreComment, error) {
	read, present := lookupIgnoreReader(fileName)
	if !present || !holdsDirectiveWords(text) {
		return nil, nil
	}
	// The reader is handed what the printer is handed, the byte order mark off, so its offsets move by the mark.
	unmarked := strings.TrimPrefix(text, byteOrderMark)
	offset := len(text) - len(unmarked)
	directives, readError := read(fileName, unmarked)
	if readError != nil {
		return nil, readError
	}
	for index := range directives {
		directives[index].Start += offset
		directives[index].End += offset
	}
	return directives, nil
}

// formatsToItself is whether text formats to itself, its line endings taken as the formatter reads them, LF.
func formatsToItself(formatter Formatter, fileName string, text string) bool {
	formatted, formatError := formatter.Format(fileName, text)
	return formatError == nil && formatted == strings.ReplaceAll(text, "\r\n", "\n")
}

// keptByAnother is whether directive sits inside a node or range another directive keeps as written. Two blank lines
// go in before its line, with the directive itself spoiled so it keeps nothing, and the printer is asked: a printer
// keeps every blank line inside what it prints as written and leaves at most one anywhere else, so the two survive
// only inside another directive's keeping. Spoiling the directive matters where it sits inside its own node, as one
// moved onto a mapped type does.
func (formatter Formatter) keptByAnother(fileName string, text string, directive printing.IgnoreComment) bool {
	comment := text[directive.Start:directive.End]
	spoiled := comment
	for _, words := range directiveWords {
		if at := strings.Index(comment, words); at >= 0 {
			// The last letter capitalized keeps every offset and is no directive's words.
			spoiled = comment[:at+len(words)-1] + "E" + comment[at+len(words):]
			break
		}
	}
	lineStart := strings.LastIndexByte(text[:directive.Start], '\n') + 1
	newline := "\n"
	if strings.HasSuffix(text[:lineStart], "\r\n") {
		newline = "\r\n"
	}
	probe := text[:lineStart] + newline + newline + text[lineStart:directive.Start] + spoiled + text[directive.End:]
	return formatsToItself(formatter, fileName, probe)
}

// PlacedInSource is findings, judged in formatted, the text the formatter returned for source, each placed at its
// directive in source instead: a check that writes nothing reports a directive where the file on disk holds it. The
// formatter keeps every comment and its order, so the same directive is at the same place among each text's
// directives. Where the two texts do not hold the same number, findings come back as judged.
func PlacedInSource(fileName string, source string, formatted string, findings []IgnoreFinding) []IgnoreFinding {
	if source == formatted || len(findings) == 0 {
		return findings
	}
	inSource, sourceError := readDirectives(fileName, source)
	inFormatted, formattedError := readDirectives(fileName, formatted)
	if sourceError != nil || formattedError != nil || len(inSource) != len(inFormatted) {
		return findings
	}
	placed := make([]IgnoreFinding, len(findings))
	for index, finding := range findings {
		placed[index] = finding
		placed[index].Line, placed[index].Column = lineAndColumn(source, inSource[finding.directive].Start)
	}
	return placed
}

// WithoutDeadIgnores is text, which formats to itself, with every directive over a node the formatter prints the
// same taken out, which is what `--fix` writes. One at a time, each judged again on the text the last left, since
// taking out one can leave another live: an outer directive whose node held an inner one. Each removal formats to
// itself, so the result does too.
func (formatter Formatter) WithoutDeadIgnores(fileName string, text string) (string, error) {
	current := text
	for {
		findings, findingsError := formatter.IgnoreFindings(fileName, current)
		if findingsError != nil {
			return "", findingsError
		}
		removed := false
		for _, finding := range findings {
			if finding.Kind == IgnoreOverFormattedNode {
				current, removed = withoutSpans(current, finding.removal), true
				break
			}
		}
		if !removed {
			return current, nil
		}
	}
}

func lookupIgnoreReader(fileName string) (IgnoreComments, bool) {
	mutex.RLock()
	defer mutex.RUnlock()
	read, present := ignoreReaders[strings.ToLower(filepath.Ext(fileName))]
	return read, present
}

func holdsDirectiveWords(text string) bool {
	for _, words := range directiveWords {
		if strings.Contains(text, words) {
			return true
		}
	}
	return false
}

// javaScriptFamily is whether a file's comments can sit in a JSX child's braces, `{/* cohere-format-ignore */}`.
func javaScriptFamily(fileName string) bool {
	// An Adamic `.a` file is TypeScript under its own name (source_name.TreatedAs), so it is asked about as `.ts`.
	switch strings.ToLower(filepath.Ext(source_name.TreatedAs(fileName))) {
	case ".tsx", ".jsx", ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts":
		return true
	}
	return false
}

// pairedEnd is the index of the end that closes the range the start at index opens, or -1 when it opens none: it is
// unclosed, or inside a range already open, where printRoot reads it as part of what the range keeps.
func pairedEnd(pairedStarts []int, index int) int {
	for later, start := range pairedStarts {
		if start == index {
			return later
		}
	}
	return -1
}

// pairedStartOf is, for each directive, the start whose range it closes when it is an end that closes one, as
// printRoot pairs them: the first start with no range open, and the first end after it. -1 for every other directive.
func pairedStartOf(directives []printing.IgnoreComment) []int {
	paired := make([]int, len(directives))
	open := -1
	for index, directive := range directives {
		paired[index] = -1
		switch directive.Scope {
		case printing.FormatIgnoreStart:
			if open < 0 {
				open = index
			}
		case printing.FormatIgnoreEnd:
			if open >= 0 {
				paired[index] = open
				open = -1
			}
		}
	}
	return paired
}

// removalSpan is the bytes that take a directive out of text: the comment, and the braces around it when it is a
// JSX child's, `{/* cohere-format-ignore */}`; then its whole line when nothing else is on it, with a blank line
// beside it when it stood between two, LF or CRLF, or else the blanks between it and what it trails.
func removalSpan(text string, directive printing.IgnoreComment, jsxBraces bool) textSpan {
	start, end := directive.Start, directive.End
	if jsxBraces {
		before := strings.TrimRight(text[:start], " \t")
		after := strings.TrimLeft(text[end:], " \t")
		if strings.HasSuffix(before, "{") && strings.HasPrefix(after, "}") {
			start, end = len(before)-1, len(text)-len(after)+1
		}
	}
	lineStart := strings.LastIndexByte(text[:start], '\n') + 1
	lineEnd := len(text)
	if newline := strings.IndexByte(text[end:], '\n'); newline >= 0 {
		lineEnd = end + newline
	}
	leading, trailing := text[lineStart:start], text[end:lineEnd]
	if ecmascripttext.TrimWhitespace(leading) == "" && ecmascripttext.TrimWhitespace(trailing) == "" {
		span := textSpan{Start: lineStart, End: min(lineEnd+1, len(text))}
		// A line between two blank lines takes one of them with it, so the blocks around it stay one blank line
		// apart rather than two, and so does a last line after a blank one.
		before := text[:lineStart]
		blankBefore := lineStart == 0 || strings.HasSuffix(before, "\n\n") || strings.HasSuffix(before, "\n\r\n")
		switch {
		case blankBefore && strings.HasPrefix(text[span.End:], "\n"):
			span.End++
		case blankBefore && strings.HasPrefix(text[span.End:], "\r\n"):
			span.End += 2
		case span.End == len(text) && lineStart > 0 && strings.HasSuffix(before, "\n\r\n"):
			span.Start -= 2
		case span.End == len(text) && lineStart > 0 && strings.HasSuffix(before, "\n\n"):
			span.Start--
		}
		return span
	}
	if ecmascripttext.TrimWhitespace(trailing) == "" {
		// A CRLF line keeps its carriage return.
		return textSpan{Start: lineStart + len(strings.TrimRight(leading, " \t")), End: end + len(trailing) -
			len(strings.TrimLeft(trailing, " \t"))}
	}
	return textSpan{Start: start, End: end + len(trailing) - len(strings.TrimLeft(trailing, " \t"))}
}

// withoutSpans is text with each span taken out. The spans are apart and in the order of the text.
func withoutSpans(text string, spans []textSpan) string {
	var builder strings.Builder
	cursor := 0
	for _, span := range spans {
		builder.WriteString(text[cursor:span.Start])
		cursor = span.End
	}
	builder.WriteString(text[cursor:])
	return builder.String()
}

// lineAndColumn is the line and byte column of offset in text, both counted from 1.
func lineAndColumn(text string, offset int) (int, int) {
	line := strings.Count(text[:offset], "\n") + 1
	return line, offset - (strings.LastIndexByte(text[:offset], '\n') + 1) + 1
}
