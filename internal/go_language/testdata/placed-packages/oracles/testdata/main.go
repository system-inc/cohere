//go:build placedoracle

// The oracles' main, which runs every oracle the tool registered. Its initialism is a planted finding in a placed file
// that is not ours, which the run never writes.
package main

import "example.com/tool/internal/thing"

var harnessURL = "harness"

func main() {
	thing.Register(harnessURL)
	thing.RunAll()
}
