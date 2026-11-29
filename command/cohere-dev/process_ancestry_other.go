//go:build !darwin

package main

import (
	"fmt"
	"runtime"
)

// processAncestry reads no process's start here: the integrate job runs on Shackler, a Mac, and the clock line says
// it was unread anywhere else.
func processAncestry() ([]processStart, error) {
	return nil, fmt.Errorf("no process's start is read on %s", runtime.GOOS)
}
