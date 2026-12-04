//go:build !(darwin || linux)

package main

import (
	"bufio"
	"errors"
	"syscall"
)

// processNoun is what a process limit would count here, where a bounded run is refused.
const processNoun = "processes"

// errorUnbounded says why a bounded run is refused here: it counts processes and holds them to a limit as
// macOS and Linux do, the machines the house develops and tests on.
var errorUnbounded = errors.New("a bounded run runs on macOS and Linux, which count an account's processes")

// backstopFactor is unused here, where a bounded run is refused.
const backstopFactor = 1

// kernelScopes is unused here, where a bounded run is refused.
const kernelScopes = false

// marginNoun is what a bounded run's margin would count here, where one is refused.
const marginNoun = "processes"

// platformBoundedMargin is unused here, where a bounded run is refused.
const platformBoundedMargin = defaultBoundedMargin

func groupProcessCount(int) (int, error) {
	return 0, errorUnbounded
}

func accountProcessCount() (int, error) {
	return 0, errorUnbounded
}

func holdProcessLimit(int) error {
	return errorUnbounded
}

// ownGroup is no group here, where begin refuses a bounded run before any command starts.
func ownGroup() *syscall.SysProcAttr {
	return nil
}

// ownProcessGroup is no group here, where begin refuses a bounded run; groupRefusal refuses 0 as 1 or less.
func ownProcessGroup() int {
	return 0
}

// signalGroup signals nothing here, where begin refuses a bounded run, so there is no group, and refuses what
// groupRefusal refuses, as it does on macOS and Linux.
func signalGroup(group int, _ syscall.Signal) error {
	return groupRefusal(group)
}

func groupAlive(int, *bufio.Writer) bool {
	return false
}
