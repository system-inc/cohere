package main

import (
	"fmt"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// proveWholeTree holds each due reader's test log to its key, and every test log to the list (#zwaj870), reads the
// plain parts' and raceReads the -race parts', once the tests ran: a read its key can't vouch for refuses the job, and
// so does a package the list doesn't name that read the root, or a keyed reader that no longer did
// (wholeTreeWalkersUnlisted). Each due reader's plain run is proven by the readers' stage (proveDue), after the list.
// A reader due for its -race run only (dueWholeTreeReader.race) is proven by proveWholeTreeRaces.
//
// A gated reader keyed this job (wholeTreeGating.keyed) has two logs, which wholeTreeGating.runs holds apart: its Tests
// run's is held to the list (gatedWalkers), and its keyed run's to its key (proveDue).
func (job *integrateJobRun) proveWholeTree(
	readers []whole_tree_readers.Reader,
	due []dueWholeTreeReader,
	reads map[string][]string,
	raceReads map[string][]string,
	failed func(importPath string) bool,
) error {
	listing, listError := readTreeListing(job.tree, "HEAD")
	if listError != nil {
		return fmt.Errorf("the copied tree couldn't be listed to prove the whole tree readers' reads: %w", listError)
	}
	modules, modulesError := listing.modules(job.tree)
	if modulesError != nil {
		return fmt.Errorf("the copied tree's modules couldn't be read to prove the whole tree readers' reads: %w",
			modulesError)
	}
	walkerReaders, walkerReads := gatedWalkers(readers, reads, job.readers.gating.keyed, job.readers.gating.runs)
	refusals := wholeTreeWalkersUnlisted(job.tree, walkerReads, raceReads, walkerReaders,
		func(importPath string) (string, bool) { return ourDirectory(modules, importPath) })
	dueRefusals, proveError := job.readers.proveDue(listing, due, reads, failed)
	if proveError != nil {
		return proveError
	}
	return refusalsError(append(refusals, dueRefusals...))
}
