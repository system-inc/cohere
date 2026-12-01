package front_door

import "os"

// TakeVerdictFile listens for nothing on Windows, where a child cannot inherit a descriptor beyond its
// standard three, so the dispatcher there waits for the child as it always did.
func TakeVerdictFile(string) *os.File {
	return nil
}
