//go:build !unix

package main

import "os"

// takeGoTestEnd is the verb's end at number as a file, marking nothing: the runner's go-test verb is a Unix runner's
// alone, and a descriptor here is no handle to mark.
func takeGoTestEnd(number int) *os.File {
	return os.NewFile(uintptr(number), "the runner's go-test verb's end")
}
