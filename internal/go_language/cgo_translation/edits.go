package cgo_translation

import "go/token"

// Edits are where the cgo tool's edits of one file are, in the file as written. A nil Edits is a file's that has none.
type Edits struct {
	starts map[token.Pos]bool
}

// StartAt is whether what starts at position is of the tool's making: a name of C's or the import of "C". What a rule
// finds there it finds in the tool's code, as an unsafe conversion put around a function's address or a type C declares
// as `void *`, which is not the author's to change.
func (edits *Edits) StartAt(position token.Pos) bool {
	return edits != nil && edits.starts[position]
}
