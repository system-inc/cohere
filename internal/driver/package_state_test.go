package driver

import (
	"maps"
	"os"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/release/provenance"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// packageState is what one run of cohere writes to testInvocation, the run state the in-process tests share,
// everything a test that drives a run in-process leaves behind it. The seams a test swaps on purpose
// (newIgnoreScope, parallelFormatWorkers, swiftBinaryPlatform and the like) are not here: each test that swaps one
// restores it beside the swap, and resetProgramBuilds keeps the record of builds.
type packageState struct {
	summary                    runSummary
	outsideScopeReason         string
	output                     outputSettings
	streams                    *runStreams
	runCache                   *runCacheSession
	runCacheRefused            string
	runCacheStart              program.RunStart
	runCacheClockUnstamped     string
	runCacheCheckStats         *program.StatSnapshot
	pendingTypes               *programCaches
	runtimeCaches              []*programCaches
	cacheOff                   bool
	open                       *openReport
	contentPack                *program.ContentPack
	contentPackRoot            string
	aheadFormatWalk            *formatWalkAhead
	nestedSettingsAhead        *nestedSettingsAhead
	formatIgnores              *formatIgnores
	fixCrashes                 []runCrash
	unparsed                   []uncheckedFile
	discoveredIgnores          []ignoreAccount
	discoveredGoModulesIgnored []ignoredGoModule
	discoveredIgnoresWritten   bool
	discoveredListings         *program.DirectoryListings
	namedRunLeftOutExtensions  []string
	folderCheckSkipped         string
	testSupportFilesNotJudged  string
	untracedWorkers            []string
	knownBuilds                []string
	handedCacheDirectory       string
	handedCacheRoot            string
	cacheOutsideTree           bool
	adamicReadinessRequested   bool
	summaryWritten             bool
	verdictSent                bool
	lastRunNotes               []string
	verdictFile                *os.File
	releaseStandardFiles       func(crashPath string)
	crashPath                  string
	workingDirectory           string
	workingDirectoryError      error
	arguments                  []string
	executable                 string
	executableError            error
	parentProcess              int
	self                       []string
	runningExecutable          string
	cachesOffReason            string
	provenance                 provenance.Provenance
	started                    time.Time
	environment                []string
	suggestionsSaid            map[saidSuggestion]bool
}

// restorePackageStateAfter snapshots each field of testInvocation a run writes and puts each back when the test
// ends. A serial test that drives a run, or a piece of one, calls it first (#9b9d4x3). Go runs every serial
// top-level test before it releases the parallel ones, so whatever the last serial writer leaves is what every
// parallel reader sees, and once the tests are dealt round-robin across shards, which serial test runs last
// changes with the dealing: a test that restored nothing turned six parallel phase tests red under one shuffle
// seed, each reading a pattern timeout another test's lint report had left in the run's summary.
func restorePackageStateAfter(test *testing.T) {
	test.Helper()
	kept := capturePackageState()
	test.Cleanup(kept.restore)
}

// capturePackageState reads each field of testInvocation packageState names, as it stands now, the environment under
// its lock.
func capturePackageState() packageState {
	testInvocation.environmentLock.Lock()
	defer testInvocation.environmentLock.Unlock()
	return packageState{
		summary:                    testInvocation.summary,
		outsideScopeReason:         testInvocation.outsideScopeReason,
		output:                     testInvocation.output,
		streams:                    testInvocation.streams,
		runCache:                   testInvocation.runCache,
		runCacheRefused:            testInvocation.runCacheRefused,
		runCacheStart:              testInvocation.runCacheStart,
		runCacheClockUnstamped:     testInvocation.runCacheClockUnstamped,
		runCacheCheckStats:         testInvocation.runCacheCheckStats,
		pendingTypes:               testInvocation.pendingTypes,
		runtimeCaches:              testInvocation.runtimeCaches,
		cacheOff:                   testInvocation.cacheOff,
		open:                       testInvocation.open,
		contentPack:                testInvocation.contentPack,
		contentPackRoot:            testInvocation.contentPackRoot,
		aheadFormatWalk:            testInvocation.aheadFormatWalk,
		nestedSettingsAhead:        testInvocation.nestedSettingsAhead,
		formatIgnores:              testInvocation.formatIgnores,
		fixCrashes:                 testInvocation.fixCrashes,
		unparsed:                   testInvocation.unparsed,
		discoveredIgnores:          testInvocation.discoveredIgnores,
		discoveredGoModulesIgnored: testInvocation.discoveredGoModulesIgnored,
		discoveredIgnoresWritten:   testInvocation.discoveredIgnoresWritten,
		discoveredListings:         testInvocation.discoveredListings,
		namedRunLeftOutExtensions:  testInvocation.namedRunLeftOutExtensions,
		folderCheckSkipped:         testInvocation.folderCheckSkipped,
		testSupportFilesNotJudged:  testInvocation.testSupportFilesNotJudged,
		untracedWorkers:            testInvocation.untracedWorkers,
		knownBuilds:                testInvocation.knownBuilds,
		handedCacheDirectory:       testInvocation.handedCacheDirectory,
		handedCacheRoot:            testInvocation.handedCacheRoot,
		cacheOutsideTree:           testInvocation.cacheOutsideTree,
		adamicReadinessRequested:   testInvocation.adamicReadinessRequested,
		summaryWritten:             testInvocation.summaryWritten,
		verdictSent:                testInvocation.verdictSent,
		lastRunNotes:               testInvocation.lastRunNotes,
		verdictFile:                testInvocation.verdictFile,
		releaseStandardFiles:       testInvocation.releaseStandardFiles,
		crashPath:                  testInvocation.crashPath,
		workingDirectory:           testInvocation.workingDirectory,
		workingDirectoryError:      testInvocation.workingDirectoryError,
		arguments:                  testInvocation.arguments,
		executable:                 testInvocation.executable,
		executableError:            testInvocation.executableError,
		parentProcess:              testInvocation.parentProcess,
		self:                       testInvocation.self,
		runningExecutable:          testInvocation.runningExecutable,
		cachesOffReason:            testInvocation.cachesOffReason,
		provenance:                 testInvocation.provenance,
		started:                    testInvocation.started,
		environment:                testInvocation.environment,
		// A copy, since a run adds to the map in place.
		suggestionsSaid: maps.Clone(testInvocation.suggestionsSaid),
	}
}

// restore puts each field of testInvocation back as the state read it, the environment under its lock, and arms the
// run's onces afresh over it: a once a test fired published into the environment restore puts back, and left fired it
// would publish nothing again, so every later child would go without the Swift resolution.
func (state packageState) restore() {
	testInvocation.summary = state.summary
	testInvocation.outsideScopeReason = state.outsideScopeReason
	testInvocation.output = state.output
	testInvocation.streams = state.streams
	testInvocation.runCache = state.runCache
	testInvocation.runCacheRefused = state.runCacheRefused
	testInvocation.runCacheStart = state.runCacheStart
	testInvocation.runCacheClockUnstamped = state.runCacheClockUnstamped
	testInvocation.runCacheCheckStats = state.runCacheCheckStats
	testInvocation.pendingTypes = state.pendingTypes
	testInvocation.runtimeCaches = state.runtimeCaches
	testInvocation.cacheOff = state.cacheOff
	testInvocation.open = state.open
	testInvocation.contentPack = state.contentPack
	testInvocation.contentPackRoot = state.contentPackRoot
	testInvocation.aheadFormatWalk = state.aheadFormatWalk
	testInvocation.nestedSettingsAhead = state.nestedSettingsAhead
	testInvocation.formatIgnores = state.formatIgnores
	testInvocation.fixCrashes = state.fixCrashes
	testInvocation.unparsed = state.unparsed
	testInvocation.discoveredIgnores = state.discoveredIgnores
	testInvocation.discoveredGoModulesIgnored = state.discoveredGoModulesIgnored
	testInvocation.discoveredIgnoresWritten = state.discoveredIgnoresWritten
	testInvocation.discoveredListings = state.discoveredListings
	testInvocation.namedRunLeftOutExtensions = state.namedRunLeftOutExtensions
	testInvocation.folderCheckSkipped = state.folderCheckSkipped
	testInvocation.testSupportFilesNotJudged = state.testSupportFilesNotJudged
	testInvocation.untracedWorkers = state.untracedWorkers
	testInvocation.knownBuilds = state.knownBuilds
	testInvocation.handedCacheDirectory = state.handedCacheDirectory
	testInvocation.handedCacheRoot = state.handedCacheRoot
	testInvocation.cacheOutsideTree = state.cacheOutsideTree
	testInvocation.adamicReadinessRequested = state.adamicReadinessRequested
	testInvocation.summaryWritten = state.summaryWritten
	testInvocation.verdictSent = state.verdictSent
	testInvocation.lastRunNotes = state.lastRunNotes
	testInvocation.verdictFile = state.verdictFile
	testInvocation.releaseStandardFiles = state.releaseStandardFiles
	testInvocation.crashPath = state.crashPath
	testInvocation.workingDirectory = state.workingDirectory
	testInvocation.workingDirectoryError = state.workingDirectoryError
	testInvocation.arguments = state.arguments
	testInvocation.executable = state.executable
	testInvocation.executableError = state.executableError
	testInvocation.parentProcess = state.parentProcess
	testInvocation.self = state.self
	testInvocation.runningExecutable = state.runningExecutable
	testInvocation.cachesOffReason = state.cachesOffReason
	testInvocation.provenance = state.provenance
	testInvocation.started = state.started
	testInvocation.suggestionsSaid = state.suggestionsSaid
	testInvocation.environmentLock.Lock()
	testInvocation.environment = state.environment
	testInvocation.environmentLock.Unlock()
	testInvocation.armOnces()
}

// A restore puts testInvocation's environment back and arms its onces afresh over it, so a once a test fired, which
// read the environment the test changed, answers from the environment put back rather than the test's (#5e6zvke). The
// yield stands in for the onces: it reads the file the environment names, as swiftVersionOutput reads and writes the
// Swift resolution there.
// Not parallel: it sets testInvocation's environment and fires its yield, which every run in this process reads.
func TestARestoreArmsTheOncesAfreshOverTheEnvironmentItPutsBack(test *testing.T) {
	kept := capturePackageState()
	// Fresh, so a yield an earlier test fired without restoring answers nothing here; the restore arms them again.
	testInvocation.armOnces()
	yieldFile, writeError := writeProjectYield(projectYield{Directories: []string{"elsewhere"}}, test.TempDir())
	if writeError != nil {
		test.Fatal(writeError)
	}
	testInvocation.setEnvironment(projectYieldVariable, yieldFile)
	fired, firedError := testInvocation.yield()
	if firedError != nil || len(fired.Directories) != 1 {
		kept.restore()
		test.Fatalf("the yield the test named was not read (%v, %v), so this proves nothing", fired, firedError)
	}
	kept.restore()
	if after, afterError := testInvocation.yield(); afterError != nil || len(after.Directories) != 0 {
		test.Errorf("after the restore the yield still answers %v (%v), from the environment the test changed", after,
			afterError)
	}
}
