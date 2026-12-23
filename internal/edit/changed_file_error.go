package edit

import "fmt"

// ChangedFileError is a write refused because the file no longer holds the text its new text was made from: somebody
// saved it, or removed it, while the run worked on it, and what they saved is kept (WriteAtomically).
type ChangedFileError struct {
	// File is the file as the run named it.
	File string
}

func (changed *ChangedFileError) Error() string {
	return fmt.Sprintf("%s changed while this run worked on it, so it was left as it is now", changed.File)
}
