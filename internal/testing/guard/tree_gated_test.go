package guard

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/testing/repository"
	"github.com/system-inc/cohere/internal/testing/tree_gate"
)

// readersFile is the file holding steward's list of the whole tree readers, from this package's directory.
var readersFile = filepath.Join("..", "..", "..", "command", "steward", "internal", "whole_tree_readers", "reader.go")

// Every package whose tests skip unless a gate is 1, by a call of tree_gate.SkipUnlessOpen, has exactly one entry in
// steward's list of the whole tree readers with that gate, and every gated entry there is a package whose tests call
// it with its gate (#yr0b52d): the integrate job runs a package's gated tests apart only through its entry, so one
// left off would skip them in Tests and run them nowhere, a green over tests nothing ran. It walks the whole module, so
// it lives here, with the guards that read the whole tree by design, as the -race list's guard does. The list is read
// from its file, parsed (tree_gate.Registered), so this package needs nothing of the command, and command/steward's
// TestTheParsedGatesAreTheReadersGates holds the parse equal to the list the job runs.
func TestEveryGatedTestPackageHasOneReaderEntryWithItsGate(test *testing.T) {
	test.Parallel()
	module := filepath.Join("..", "..", "..")
	opened, unresolved, openedError := tree_gate.Opened(module, repository.OurTestFiles(test, module))
	if openedError != nil {
		test.Fatal(openedError)
	}
	for _, call := range unresolved {
		test.Error(call)
	}
	// A walk that found none would hold the list to a tree nobody examined.
	if len(opened) == 0 {
		test.Fatal("no test file of the module calls tree_gate.SkipUnlessOpen, so the list was held to nothing")
	}
	registered, registeredError := tree_gate.Registered(module, readersFile)
	if registeredError != nil {
		test.Fatal(registeredError)
	}
	for _, finding := range tree_gate.Unheld(opened, registered) {
		test.Error(finding)
	}
}
