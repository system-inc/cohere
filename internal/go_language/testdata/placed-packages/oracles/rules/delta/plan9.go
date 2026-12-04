//go:build placedoracle

package main

import "example.com/tool/internal/thing"

// planNineID is in a file named plan9.go, which go would build on plan9 alone by its name, and which the placed
// package compiles on every host: its initialism is the planted finding that shows it was linted.
var planNineID = "plan9"

func init() {
	thing.Register(planNineID)
}
