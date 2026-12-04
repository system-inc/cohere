package main

import "os"

// errorsNow writes to whichever file os.Stderr names at the moment of the write, as the job's errors stream does
// (keepingErrors).
type errorsNow struct{}

// Write writes data to os.Stderr.
func (errorsNow) Write(data []byte) (int, error) {
	return os.Stderr.Write(data)
}
