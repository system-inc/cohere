//go:build placedoracle

package main

import "example.com/tool/internal/thing"

// testID is in a file named test.go, which no name rule makes a test file, and its initialism is the planted finding
// that shows the placed package compiled and linted it.
var testID = "test"

func init() {
	thing.Register(testID)
}
