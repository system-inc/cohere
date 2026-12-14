//go:build !darwin && !linux

package main

import (
	"errors"
	"runtime"
)

// readProcessTable answers an error where no reader of the process table is written, so the Swift tests sample
// nothing and say why.
func readProcessTable() ([]processSighting, error) {
	return nil, errors.New("reading the process table isn't written for " + runtime.GOOS)
}

// processCommand reads nothing where no reader of the process table is written.
func processCommand(pid int) string {
	return ""
}
