package rule

import "strings"

// ByteOrderMark is the mark a file opens with, which says how its bytes are read. It is no part of the text a rule is
// handed: the compiler's reader drops it, and so does every reader of cohere's, so an offset into a file's text counts
// from after the mark wherever it is measured.
type ByteOrderMark string

const (
	// ByteOrderMarkNone is a file that opens with its own text.
	ByteOrderMarkNone ByteOrderMark = ""
	// ByteOrderMarkUtf8 is a file that opens with ByteOrderMarkText.
	ByteOrderMarkUtf8 ByteOrderMark = "Utf8"
	// ByteOrderMarkUtf16 is a UTF-16 file, in either byte order. Without its mark no reader could tell what it is.
	ByteOrderMarkUtf16 ByteOrderMark = "Utf16"
)

// ByteOrderMarkText is the byte order mark as a UTF-8 file holds it, three bytes.
const ByteOrderMarkText = "\ufeff"

// CutByteOrderMark is text without the UTF-8 mark it opens with, and whether it had one. A file may hold two, and then
// the second is the first thing in its text.
func CutByteOrderMark(text string) (string, bool) {
	return strings.CutPrefix(text, ByteOrderMarkText)
}

// ByteOrderMarkEdit is what a Fix does to a file's mark, which no range of its text can name.
type ByteOrderMarkEdit string

const (
	// ByteOrderMarkKept is a fix that edits the text alone, as nearly every one does.
	ByteOrderMarkKept ByteOrderMarkEdit = ""
	// ByteOrderMarkInserted puts a UTF-8 mark at the start of a file that has none.
	ByteOrderMarkInserted ByteOrderMarkEdit = "Inserted"
	// ByteOrderMarkRemoved takes the UTF-8 mark a file opens with out of it.
	ByteOrderMarkRemoved ByteOrderMarkEdit = "Removed"
)

// InsertByteOrderMark proposes putting a byte order mark at the start of the file.
func InsertByteOrderMark() Fix {
	return Fix{ByteOrderMark: ByteOrderMarkInserted}
}

// RemoveByteOrderMark proposes taking the file's byte order mark out.
func RemoveByteOrderMark() Fix {
	return Fix{ByteOrderMark: ByteOrderMarkRemoved}
}
