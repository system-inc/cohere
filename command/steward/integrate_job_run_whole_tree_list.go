package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/package_closure"
)

// proveWholeTree holds each due reader's test log to its key, and every test log to the list (#zwaj870), from runs,
// what the tests' run said of the readers, its plain parts' logs and its -race parts', once the tests ran: a read its
// key can't vouch for refuses the job, and so does a package the list doesn't name that read the root, or a keyed
// reader that no longer did (wholeTreeWalkersUnlisted). Each due reader's run is proven by the readers' stage, after
// the list: its plain runs (provePlain), whose refusals are said with the list's, then its -race runs (proveRaces),
// apart, proven whatever the plain half returned, so an error there leaves no -race run's line unsaid, and the two
// halves' errors joined.
//
// A gated reader keyed this job (wholeTreeGating.keyed) has two logs, which gatedRuns holds apart: its Tests run's is
// held to the list (gatedWalkers), and its keyed run's to its key (provePlain).
func (job *integrateJobRun) proveWholeTree(
	readers []whole_tree_readers.Reader,
	due []dueWholeTreeReader,
	runs wholeTreeRunsRead,
) error {
	plainError := job.proveWholeTreePlain(readers, due, runs)
	raceRefusals, raceError := job.readers.proveRaces(due, runs)
	if raceError == nil {
		raceError = refusalsError(raceRefusals)
	}
	return errors.Join(plainError, raceError)
}

// proveWholeTreePlain is proveWholeTree's plain half: the list held to every log, and each due reader's plain run to
// its key, their refusals joined. A due reader whose run a red stopped partway may leave part of its log, which says
// nothing of what its whole run reads, so the list is never held to it.
func (job *integrateJobRun) proveWholeTreePlain(
	readers []whole_tree_readers.Reader,
	due []dueWholeTreeReader,
	runs wholeTreeRunsRead,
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
	walkerReaders, walkerReads := gatedWalkers(readers, runs.reads, job.readers.gating.keyed, runs.gated)
	for _, each := range due {
		// A gated reader's log here is its Tests run's, which its keyed run's stop says nothing of.
		if !each.race && each.reader.Gate == "" && runs.ends.stopped(each) {
			delete(walkerReads, each.importPath)
		}
	}
	refusals := wholeTreeWalkersUnlisted(job.tree, walkerReads, runs.raceReads, walkerReaders,
		func(importPath string) (string, bool) { return package_closure.OurDirectory(modules, importPath) })
	dueRefusals, proveError := job.readers.provePlain(due, runs)
	if proveError != nil {
		return proveError
	}
	return refusalsError(append(refusals, dueRefusals...))
}

// wholeTreeScriptLine is the tests' script's whole tree line (macBoxWholeTreeLine) for due, the readers stage found
// due: the line as it is when none is due, and otherwise the line naming each due reader's plain run and each due race
// token, with the wrappers stage wrote for them. plan has refused due readers beside no package left already.
func wholeTreeScriptLine(stage *wholeTreeStage, due []dueWholeTreeReader) string {
	if len(due) == 0 {
		return macBoxWholeTreeLine
	}
	return wholeTreeDueLine(stage, due)
}

// wholeTreeDueLine is the script's whole tree line (macBoxWholeTreeLine) naming each of due's plain runs and each of
// its race tokens, with the wrappers stage wrote for them: the line the integrate job's tests run with
// (wholeTreeScriptLine), and the one a run of the due readers alone does (wholeTreeStage.wholeTreeOnlyScript).
func wholeTreeDueLine(stage *wholeTreeStage, due []dueWholeTreeReader) string {
	paths := []string{}
	for _, each := range due {
		if !each.race {
			paths = append(paths, each.importPath)
		}
	}
	return "wholeTreeDue=" + shellQuoted(strings.Join(paths, " ")) + "; wholeTreeExec=" +
		shellQuoted(stage.wholeTreeWrapperPath(false)) + `; wholeTreeBuild=""; wholeTreeRaceDue=` +
		shellQuoted(strings.Join(dueRaceTokens(due), ",")) + "; wholeTreeRaceExec=" +
		shellQuoted(stage.wholeTreeWrapperPath(true)) + `; wholeTreeRaceBuild=""`
}
