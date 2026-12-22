package cgo_translation

import "go/token"

// Mismatch is why a translation was not read as its author's file: at At of the file as written, the two trees differ
// by more than an edit of the cgo tool's this package knows.
type Mismatch struct {
	At     token.Pos
	Reason string
}

// Error is the reason alone, since a position reads as a line and column only beside its file set.
func (mismatch *Mismatch) Error() string {
	return mismatch.Reason
}
