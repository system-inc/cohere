package eslint_corpus

import (
	"fmt"
	"strings"
)

// vendoredRow is a row as it is written: its code as text, or, for a row too long for a part, as CodePieces.
type vendoredRow struct {
	Row
	CodePieces []codePiece `json:"codePieces"`
}

// row is the vendored row as it reads, its pieces joined into its code.
func (vendored vendoredRow) row() (Row, error) {
	if vendored.CodePieces == nil {
		return vendored.Row, nil
	}
	if vendored.Code != "" {
		return Row{}, fmt.Errorf("a row has both code and codePieces: %.80q", vendored.Code)
	}
	var code strings.Builder
	for _, piece := range vendored.CodePieces {
		if piece.Repeat != "" {
			code.WriteString(strings.Repeat(piece.Repeat, piece.Count))
			continue
		}
		code.WriteString(piece.Text)
	}
	row := vendored.Row
	row.Code = code.String()
	return row, nil
}
