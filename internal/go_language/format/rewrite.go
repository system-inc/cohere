package format

import "fmt"

// Rewrite is what a run would make of one file: the bytes it holds and the bytes it is to hold.
type Rewrite struct {
	// From is the bytes To was made from, as the run read them. The file is written only while it still holds them, so
	// a line somebody saved while the run was on is never written over by a run that did not read it.
	From []byte

	// To is the bytes the file is to hold.
	To []byte
}

// ChangedFileError is a write refused because its file no longer holds the bytes the write was made from: somebody
// saved it, or removed it, while the run was on. The file is left as they left it.
type ChangedFileError struct {
	// File is the file as the run names it.
	File string
}

// Error says which file changed, and that it was left alone.
func (changed *ChangedFileError) Error() string {
	return fmt.Sprintf("%s changed while this run was on, so it was left as it is now", changed.File)
}
