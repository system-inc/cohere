package write_root

import "fmt"

// ExcludedFileError is a write refused because the run declared the file not its own (WriteRoot.Excluding), as a
// file the settings file's ignorePatterns match: no fix or format writes what the project says is somebody else's.
type ExcludedFileError struct {
	// File is the file as the run named it, and Reason why the run left it out.
	File   string
	Reason string
}

func (excluded *ExcludedFileError) Error() string {
	return fmt.Sprintf("%s was not written, since the run left it out of what is its own (%s)", excluded.File,
		excluded.Reason)
}
