package load

import (
	"path/filepath"

	"github.com/system-inc/cohere/internal/testing/verdict_store"
)

// headerVerdicts are the header differential's verdicts on one batch, by directory: a directory that read differently
// fails every batch file in it, and a difference that is no batch directory's alone, the listing's order, a
// dependent's Deps, or the census, fails every batch file, since only a batch file is cut and so only one can be why.
type headerVerdicts struct {
	// batch are the directories of the tree that hold a file of the batch, failed those that read differently, and
	// everything whether a difference failed every batch file.
	batch      map[string]bool
	failed     map[string]bool
	everything bool
}

// fail fails every batch file in directory, a directory of the tree, or every batch file when it holds none.
func (verdicts *headerVerdicts) fail(directory string) {
	if !verdicts.batch[directory] {
		verdicts.everything = true
		return
	}
	verdicts.failed[directory] = true
}

// failAll fails every batch file.
func (verdicts *headerVerdicts) failAll() {
	verdicts.everything = true
}

// passed are the paths of the files of batch, each by its slash path below root, whose directory nothing failed.
func (verdicts *headerVerdicts) passed(root string, batch []verdict_store.Covered) []string {
	var passed []string
	if verdicts.everything {
		return passed
	}
	for _, each := range batch {
		if !verdicts.failed[filepath.Dir(filepath.Join(root, filepath.FromSlash(each.Path)))] {
			passed = append(passed, each.Path)
		}
	}
	return passed
}
