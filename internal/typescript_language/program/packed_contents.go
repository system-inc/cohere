package program

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// The pack keeps a file's text and the size the file had, and those two say which byte order mark the file opened with,
// so the index needs no field for it. A UTF-8 file is kept as its own bytes, its mark included, and is as long as the
// file. A UTF-16 file is kept decoded, which nearly always gives another length.
//
// A text three bytes short of its file is one a build that kept no marks left: a UTF-8 file without the mark it had. It
// isn't served, so such a file is read once more and then kept with its mark.

// packedContents is what the pack keeps of a file of size bytes, read as text behind mark, and whether it can. A UTF-16
// file whose text is as long as the file would be taken for a UTF-8 one, so each run reads it again instead. One whose
// text is three bytes short is read again too, since it is taken for a file that lacksItsMark.
func packedContents(text string, mark rule.ByteOrderMark, size int64) (string, bool) {
	switch mark {
	case rule.ByteOrderMarkUtf8:
		return rule.ByteOrderMarkText + text, true
	case rule.ByteOrderMarkUtf16:
		return text, int64(len(text)) != size
	}
	return text, true
}

// unpackedContents is the text and the mark of a file of size bytes, kept as contents. An entry that lacksItsMark is
// never handed here.
func unpackedContents(contents string, size int64) (string, rule.ByteOrderMark) {
	if int64(len(contents)) != size {
		return contents, rule.ByteOrderMarkUtf16
	}
	if text, isMarked := rule.CutByteOrderMark(contents); isMarked {
		return text, rule.ByteOrderMarkUtf8
	}
	return contents, rule.ByteOrderMarkNone
}

// lacksItsMark is whether a text short bytes shorter than its file is short by a UTF-8 mark.
func lacksItsMark(short int64) bool {
	return short == int64(len(rule.ByteOrderMarkText))
}
