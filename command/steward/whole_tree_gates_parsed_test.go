package main

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/tree_gate"
)

// The gated entries internal/testing/guard reads by parsing reader.go (tree_gate.Registered) are the ones the
// integrate job runs apart: each gated reader of whole_tree_readers.Readers as this binary holds it, its directory and
// its gate, in order (#yr0b52d). The guard holds every package whose tests call tree_gate.SkipUnlessOpen to that
// parse, so a list built otherwise than the parse reads, or a gate the parse resolves to another string, would leave
// the guard holding the module to one list while the job ran another. It reads reader.go and the packages its gates
// are declared in, never the module's root.
func TestTheParsedGatesAreTheReadersGates(test *testing.T) {
	test.Parallel()
	parsed, parseError := tree_gate.Registered(filepath.Join("..", ".."),
		filepath.Join("internal", "whole_tree_readers", "reader.go"))
	if parseError != nil {
		test.Fatal(parseError)
	}
	running := []tree_gate.GatedPackage{}
	for _, reader := range whole_tree_readers.Readers {
		if reader.Gate != "" {
			running = append(running, tree_gate.GatedPackage{Directory: reader.Directory, Gate: reader.Gate})
		}
	}
	if len(running) == 0 {
		test.Fatal("whole_tree_readers.Readers names no gate, so the parse was held to nothing")
	}
	if !slices.Equal(parsed, running) {
		test.Errorf("reader.go's gated readers parse as %v, and the job runs %v", parsed, running)
	}
}
