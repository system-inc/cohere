//go:build placedoracle

package main

import "example.com/tool/internal/thing"

// Oracle is the gamma oracle, the one type its file serves, which a rule judging file names reads against oracle.go,
// the file's own name, never the name go list reads it at.
type Oracle struct {
	name string
}

// Register registers the oracle by its name.
func (oracle Oracle) Register() {
	thing.Register(oracle.name)
}

func init() {
	Oracle{name: "gamma"}.Register()
}
