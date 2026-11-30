package eslint_corpus

import (
	"fmt"
	"strings"
)

// vendoredRow is a row as it is written: its code as text, or, for a row too long for a part, as CodePieces.
// Code shadows the embedded Row's, so the decoder fills it and says whether the row wrote code at all: a row
// must write exactly one of code and codePieces.
type vendoredRow struct {
	Row
	Code       *string     `json:"code"`
	CodePieces []codePiece `json:"codePieces"`
}

// row is the vendored row as it reads, its pieces joined into its code.
func (vendored vendoredRow) row() (Row, error) {
	row := vendored.Row
	switch {
	case vendored.Code != nil && vendored.CodePieces != nil:
		return Row{}, fmt.Errorf("a row has both code and codePieces: %.80q", *vendored.Code)
	case vendored.Code != nil:
		row.Code = *vendored.Code
		return row, nil
	case len(vendored.CodePieces) == 0:
		return Row{}, fmt.Errorf("a row has neither code nor codePieces")
	}
	var code strings.Builder
	for _, piece := range vendored.CodePieces {
		if piece.Repeat != "" {
			code.WriteString(strings.Repeat(piece.Repeat, piece.Count))
			continue
		}
		code.WriteString(piece.Text)
	}
	row.Code = code.String()
	return row, nil
}
