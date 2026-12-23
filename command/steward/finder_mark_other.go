//go:build !darwin

package main

import "time"

// finderLastWrote is false off macOS, the one system with a Finder.
func finderLastWrote(string, time.Time) bool { return false }
