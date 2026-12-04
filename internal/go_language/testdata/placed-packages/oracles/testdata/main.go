//go:build placedoracle

// The oracles' main, which runs every oracle the tool registered.
package main

import "example.com/tool/internal/thing"

func main() {
	thing.RunAll()
}
