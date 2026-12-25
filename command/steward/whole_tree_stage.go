package main

import (
	"fmt"
	"os"
	"slices"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// wholeTreeStage is the whole tree readers' stage of a run (#zwaj870): it plans which keyed readers replay and which
// run apart (plan), builds their binaries (buildWholeTreeReaders), proves each due run's log against its key
// (provePlain, proveRaces) and keeps the passes once the run has passed (keepWholeTreePasses). Its inputs are
// copied in once, where the run learns them (newWholeTreeStage), and never change after; its state is what those
// methods learn of the readers as the run goes.
type wholeTreeStage struct {
	// tree is the copied tree the readers are keyed and run in, merge the commit it holds, which the replay store's
	// records name as their recorder, and scratch the folder the binaries, wrappers and temporary roots are made in.
	tree    string
	merge   string
	scratch string
	// replay is the replay store's directory, the run's replayDirectory, empty when the run keeps none.
	replay string
	// verdictProgram is the command line of the runner's verdict-cache program the keyed whole tree readers' passes
	// travel through (verdictCacheProgram, #treeshare), empty when `GOCACHEPROG` is no such program and none travel.
	verdictProgram string
	// verdictWaits are the bounds on each session with that program, each 0 for its default, which a test shortens.
	verdictWaits verdictCacheWaits
	// execPrefix is the words a due reader's keyed binary runs behind in its wrapper, each an absolute path or a plain
	// word, such as a broker that runs it as another account and its verb (wholeTreeExecAt); empty, the binary runs
	// itself. Its wrappers and its runners read it, so every key holds it.
	execPrefix []string
	// testExecEnd is the end of the runner's test-exec that the exec prefix runs each binary through, handed to the run
	// of the due readers alone at testExecEndInScript (testExecHanded), nil when the prefix names no runner's verb.
	testExecEnd *os.File
	// moduleRun is whether the module's go test runs the packages plan leaves beside the due readers, as the
	// integrate job's tests do, so a gate of due readers alone, which would leave it nothing to test, is refused by
	// plan before it writes or says anything of them. steward whole-tree runs no module, so its stage leaves it unset.
	moduleRun bool
	// account prints one line of the run's account, which say formats.
	account func(line string)
	// builtBinaries is the sha256 of every binary, plain and -race, the build of the whole tree readers said, which
	// the sweep of the verdict store keeps the files of (sweepVerdictStore).
	builtBinaries []string
	// passes is each due whole tree reader whose test passed with its log proven, kept in the replay store only once
	// the job has passed (keepWholeTreePasses).
	passes []dueWholeTreeReader
	// skips is each keyed run plan skipped, its key matching a kept pass, in the order plan said them.
	skips []wholeTreeSkip
	// unkeyed is the directory of each reader plan was handed that has no key, which only a module run judges, and
	// unlisted each keyed one whose package the gate doesn't list, which nothing runs: steward whole-tree says each
	// (wholeTreeNotes).
	unkeyed  []string
	unlisted []string
	// unkept is what keepWholeTreePasses couldn't keep of a pass, its record or its verdicts, each as an outcome saying
	// why (wholeTreeUnkept), which steward whole-tree says beside the pass.
	unkept []wholeTreeOutcome
	// unproven is the refusal of each due whole tree reader's run that left no test log and that no kept pass proves
	// (unloggedRefusal), or a log that doesn't reach its end (wholeTreeLogEnded), which refuses the job once the tests'
	// verdict is green (wholeTreeUnprovenError).
	unproven []string
	// gating is what the job holds of its gated whole tree readers (#unexpl1).
	gating wholeTreeGating
	// taken is each keyed whole tree reader plan took out of the module's go test, by import path, the ones it skipped
	// and the ones it ran apart, which the why record lists beside the module's packages (#24pasb6): without them a
	// reader that ran apart was never in the last job's record, and read as new on every job.
	taken []string
	// keyed is each whole tree reader plan keyed for its plain run, by import path, gated or not, skipped or due, whose
	// patterns taken on trust the Tests step counts (writeUncontrolledCounts).
	keyed map[string]whole_tree_readers.Reader
	// racesTaken is each race token (racePatterns) whose reader's -race run plan keyed, skipped or due, so the job
	// takes it out of the -race run's tokens, and which the why record lists beside them (#24pasb6).
	racesTaken []string
	// ranApart is why each keyed whole tree reader plan found due runs apart, by its import path and raceSaid of its
	// run, as the line saying it runs apart puts it: `no pass at key <key>` and what moved since its last pass
	// (wholeTreeMissed). It is the whole of why that run ran (rerunCauseOf), since go never replays a run through the
	// wrapper (wholeTreeTestLogName).
	ranApart map[string]string
	// host is the system build the readers' build said (boxWholeTreeHostMarker), in every key; empty, none.
	host string
	// temporaryShape is the shape of the whole tree readers' binaries folder, which every reader's temporary root lies
	// in, as a key names it beside keyedTemporaryRoot (wholeTreeRootShape), read as the job keys them.
	temporaryShape string
	// goTool is the go the build of the whole tree readers said (readWholeTreeGo), nil when it said none: what a reader
	// that starts go is keyed by, runs, and may read under.
	goTool *wholeTreeGo
	// git is the git the build of the whole tree readers said (readWholeTreeGit), nil when it said none: what a reader
	// that starts git is keyed by and runs.
	git *wholeTreeGit
	// cc is the cc the build of the whole tree readers said (readWholeTreeCc), nil when it said none: what a reader
	// whose go child runs cc is keyed by and runs.
	cc *wholeTreeCc
}

// say prints one line of the run's account, format and what follows as fmt.Sprintf makes them.
func (stage *wholeTreeStage) say(format string, arguments ...any) {
	stage.account(fmt.Sprintf(format, arguments...))
}

// skipped notes that plan skipped directory's run, its -race run when race, and why, and says it on the account.
func (stage *wholeTreeStage) skipped(directory string, race bool, why string) {
	stage.skips = append(stage.skips, wholeTreeSkip{directory: directory, race: race, why: why})
	stage.say("skipped %s%s: %s", directory, raceSaid(race), why)
}

// wholeTreeNotes are the lines steward whole-tree says after its outcomes of the readers it judged nothing of, so the
// runner reading its output sees where each one's judging lies: each gated reader the stage keyed, of which only the
// gated tests ran, each unkeyed reader, which only the integrate job's module run judges, and each keyed reader the
// gate lists no package of, which nothing ran. Each kind is sorted by directory, each directory said once.
func (stage *wholeTreeStage) wholeTreeNotes() []string {
	gated := []string{}
	for _, reader := range stage.gating.keyed {
		gated = append(gated, reader.Directory)
	}
	notes := []string{}
	for _, kind := range []struct {
		directories []string
		said        string
	}{
		{gated, "gated %s: only its gated tests ran here; the list check, whether a package outside the census walks " +
			"the root, stays the integrate job's, since it needs every package's log"},
		{stage.unkeyed, "unkeyed %s: it has no key, so only the integrate job's module run judges it"},
		{stage.unlisted, "unlisted %s: the gate lists no package of it, so nothing here ran it"},
	} {
		for _, directory := range slices.Compact(slices.Sorted(slices.Values(kind.directories))) {
			notes = append(notes, fmt.Sprintf(kind.said, directory))
		}
	}
	return notes
}
