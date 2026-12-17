//go:build !unix

package main

import "os"

// takeRunnerEnd is an end of the runner's at number as a file named name, marking nothing: the runner's ends are a
// Unix runner's alone, and a descriptor here is no handle to mark.
func takeRunnerEnd(number int, name string) *os.File {
	return os.NewFile(uintptr(number), name)
}

// datagramEndRefusal refuses no end: the runner's ends are a Unix runner's alone, and a descriptor here is no socket
// to read the type of.
func datagramEndRefusal(*os.File) error {
	return nil
}

// markRunnerEnd marks nothing, for the same reason.
func markRunnerEnd(int) {
	// The runner's ends are a Unix runner's alone, so there is no descriptor here to mark.
}
