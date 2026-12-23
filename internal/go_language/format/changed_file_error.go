package format

import "fmt"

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
