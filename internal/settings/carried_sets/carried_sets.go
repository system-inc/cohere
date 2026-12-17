// Package carried_sets installs the rule sets cohere carries into the settings reader. A package of its own, the one
// that links both the sets' bytes and settings_chain, so a package that reads settings without ever reading a set
// links no set, and an edit to a set reruns only the tests of the programs and packages that install them
// (#fhsb5ay).
package carried_sets

import (
	"sync"

	"github.com/system-inc/cohere/internal/settings/sets"
	"github.com/system-inc/cohere/internal/settings/settings_chain"
)

// installed makes Install's write the process's first and only one.
var installed sync.Once

// Install hands settings_chain the sets cohere carries. Every program that reads settings calls it first in its main,
// and every test package that reads a set calls it in its TestMain, before anything reads settings. A program that
// never calls it reads no set: a chain naming one is refused, naming the set and saying none were installed.
//
// It writes once per process, whoever calls it and however often: cohere.Run calls it on every run, and an embedder
// may start two Runs at once, so a second write would race the first and every read of the sets (Driver's must on
// #fhsb5ay), and a later one would put the carried sets back over a test's own, swapped in through
// settings_chain.ReplaceSetFilesForTest. Every call returns only once the write is done, so a read after it sees it.
func Install() {
	installed.Do(func() { settings_chain.UseSets(sets.Files) })
}
