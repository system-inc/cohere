package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// proveWholeTree holds each due reader's test log to its key, and every test log to the list (#zwaj870), from runs,
// what the tests' run said of the readers, its plain parts' logs and its -race parts', once the tests ran: a read its
// key can't vouch for refuses the job, and so does a package the list doesn't name that read the root, or a keyed
// reader that no longer did (wholeTreeWalkersUnlisted). Each due reader's run is proven by the readers' stage (prove),
// after the list, whose plain refusals are said with the list's and its -race refusals apart.
//
// A gated reader keyed this job (wholeTreeGating.keyed) has two logs, which gatedRuns holds apart: its Tests run's is
// held to the list (gatedWalkers), and its keyed run's to its key (prove).
func (job *integrateJobRun) proveWholeTree(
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
	refusals := wholeTreeWalkersUnlisted(job.tree, walkerReads, runs.raceReads, walkerReaders,
		func(importPath string) (string, bool) { return ourDirectory(modules, importPath) })
	dueRefusals, raceRefusals, proveError := job.readers.prove(due, runs)
	if proveError != nil {
		return proveError
	}
	return errors.Join(refusalsError(append(refusals, dueRefusals...)), refusalsError(raceRefusals))
}

// wholeTreeScriptLine is the tests' script's whole tree line (macBoxWholeTreeLine) for due, the readers stage found
// due, kept being the packages it left to the module's go test: the line as it is when none is due, and otherwise the
// line naming each due reader's plain run and each due race token, with the wrappers stage wrote for them. Due readers
// beside no package left are refused, since the module's go test would have nothing to test.
func wholeTreeScriptLine(stage *wholeTreeStage, kept []string, due []dueWholeTreeReader) (string, error) {
	if len(due) == 0 {
		return macBoxWholeTreeLine, nil
	}
	if len(kept) == 0 {
		return "", fmt.Errorf("every package the gate lists is a whole tree reader, which leaves its own go test " +
			"nothing to test")
	}
	return wholeTreeDueLine(stage, due), nil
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
