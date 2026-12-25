package text

import "strings"

// byteOrderMark is the mark a file may open with, which belongs to the file and never to its first line.
const byteOrderMark = "\ufeff"

// WholeLines is the lines that source[start:end] stands on, each with its line ending, LF or CRLF, for taking out what
// is there and leaving no blank line behind. isAlone is false, and the lines are none, where anything but whitespace
// shares the first line or the last.
//
// Lines between two blank ones take one of them along, so what is around them stays one blank line apart rather than
// two, and so do the file's first lines and its last. A byte order mark stays.
func WholeLines(source string, start int, end int) (wholeStart int, wholeEnd int, isAlone bool) {
	lineStart := strings.LastIndexByte(source[:start], '\n') + 1
	if lineStart == 0 && strings.HasPrefix(source, byteOrderMark) {
		lineStart = len(byteOrderMark)
	}
	lineEnd := len(source)
	if newline := strings.IndexByte(source[end:], '\n'); newline >= 0 {
		lineEnd = end + newline + 1
	}
	if TrimWhitespace(source[lineStart:start]) != "" || TrimWhitespace(source[end:lineEnd]) != "" {
		return 0, 0, false
	}
	before := strings.TrimPrefix(source[:lineStart], byteOrderMark)
	isBlankBefore := before == "" || strings.HasSuffix(before, "\n\n") || strings.HasSuffix(before, "\n\r\n")
	switch {
	case isBlankBefore && strings.HasPrefix(source[lineEnd:], "\n"):
		lineEnd++
	case isBlankBefore && strings.HasPrefix(source[lineEnd:], "\r\n"):
		lineEnd += 2
	case lineEnd == len(source) && strings.HasSuffix(before, "\n\r\n"):
		lineStart -= 2
	case lineEnd == len(source) && strings.HasSuffix(before, "\n\n"):
		lineStart--
	}
	return lineStart, lineEnd, true
}
