package main

import (
	"os"
	"sync"
	"time"

	"github.com/system-inc/cohere/internal/types/program"
)

// cohereInvocation is one run's state (#5e6zvke): everything a run reads and writes that used to be package-level,
// handed down from main to every function that reaches it, so two runs in one process share none of it.
type cohereInvocation struct {
	// streams are the run's standard streams, the files main handed it and the writers over them.
	streams *runStreams
	// output is how the run prints: the human view, --verbose or --json, set from the flags.
	output outputSettings
	// summary is the run's summary, filled as the phases finish and rendered at the end.
	summary runSummary
	// open is the --open report, nil when the run was not asked to open files.
	open *openReport
	// cacheOff is `--no-cache`: no cache is read or written for the project. The run cache, the format record and
	// the types phase each consult it, and it has one writer, the flag.
	cacheOff bool
	// adamicReadinessRequested is --adamic-readiness: whether this run measures readiness at all.
	adamicReadinessRequested bool
	// summaryWritten is whether this run printed its summary line under `--json`, so a run that then fails
	// prints no second one. See writeFailedRunSummary.
	summaryWritten bool
	// profileFile is the open `--profile` file while the CPU profile is running, nil otherwise.
	profileFile *os.File
	// verdictFile is where this run's exit code goes the moment the report is out, nil when nobody listens.
	//
	// Taken by main before anything else, marked close-on-exec and removed from the environment, so a process this
	// one starts, cohere-swift or anything else, neither holds the descriptor nor finds the variable pointing at a
	// number that means something else in it.
	verdictFile *os.File
	// verdictSent is whether the caller has already been answered, so whatever this process says afterward
	// must go to the next run instead of to a terminal it no longer owns.
	verdictSent bool
	// discoveredIgnores are the root's ignorePatterns as this run's discovery counted them, then cohere's defaults,
	// nil when the run did not discover.
	discoveredIgnores []ignoreAccount
	// discoveredIgnoresWritten is whether this run has said them, which it does once (see writeDiscoveredIgnores).
	discoveredIgnoresWritten bool
	// discoveredListings are the directory listings discovery read, when the one project it found runs in this
	// process, for its build to serve the tsconfig's include enumeration from. Nil otherwise. See #bjv0tg4.
	discoveredListings *program.DirectoryListings
	// folderCheckSkipped is why this run's folder check judged no folder though its project turns the check on, for the
	// summary's gaps (runGaps.FolderCheckSkipped), and empty when the check ran or is off.
	folderCheckSkipped string
	// namedRunLeftOutExtensions are the extensions a run that names its project, rather than one discovery started,
	// leaves out of its format walk under the two flags, set by run; a project's run one of several reads its own from
	// its yield instead.
	namedRunLeftOutExtensions []string
	// aheadFormatWalk is the walk startFormatWalkAhead began, nil once taken or when none was.
	aheadFormatWalk *formatWalkAhead
	// programBuilds are this invocation's builds, in the order they ran.
	programBuilds struct {
		lock   sync.Mutex
		builds []programBuild
	}
	// contentPack is the pack this run's builds read through, and contentPackRoot the project it
	// belongs to. Nil when the cache is off or nothing was built.
	contentPack     *program.ContentPack
	contentPackRoot string
	// runCache is the recording in progress, nil when this run is not being recorded.
	runCache *runCacheSession
	// runCacheClock is when the run began reading its inputs, the time a recording's inputs must not have changed
	// since. Set by startRunCacheClock.
	runCacheClock time.Time
	// runCacheClockUnstamped is why runCacheClock is the process's clock rather than a filesystem stamp, empty when it
	// is a stamp. A run whose clock is not a stamp is never recorded (see runCacheSession.record).
	runCacheClockUnstamped string
	// runCacheCheckStats is what the run cache's check statted this run, nil when no check ran. A pack opened after
	// it validates against these rather than statting each file again. See program.StatSnapshot.
	runCacheCheckStats *program.StatSnapshot
	// pendingTypes is the types section of a run the run cache does not record, nil for every other run.
	pendingTypes *typesRecord
}

// newCohereInvocation is a run's state before anything has run: the streams it was handed, the human view until its
// flags say otherwise, and the verdict descriptor main took for it (takeVerdictFile), nil when nobody listens.
func newCohereInvocation(standardStreams *runStreams, verdictFile *os.File) *cohereInvocation {
	return &cohereInvocation{
		streams:     standardStreams,
		output:      outputSettings{Mode: outputHuman},
		verdictFile: verdictFile,
	}
}
