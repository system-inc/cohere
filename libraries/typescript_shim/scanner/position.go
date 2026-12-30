package scanner

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
)

// GetLineAndCharacterOfPosition turns a byte offset into the zero-based line and column a person is told: the column
// counts UTF-16 code units, as tsc and editors do, so an emoji before a place is two of them and an accented letter
// one.
//
// It is GetECMALineAndUTF16CharacterOfPosition with a plain int for the column, since our callers print it or keep it
// in a record. It is hand-written, since upstream has no function of this shape.
//
// Counting the column reads the line up to the position. A caller that wants the line alone asks GetECMALineOfPosition,
// and one that slices the line's text by the column asks GetECMALineAndByteOffsetOfPosition.
func GetLineAndCharacterOfPosition(sourceFile ast.SourceFileLike, position int) (line int, character int) {
	line, units := GetECMALineAndUTF16CharacterOfPosition(sourceFile, position)
	return line, int(units)
}
