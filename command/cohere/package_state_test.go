package main

import (
	"os"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/types/program"
)

// packageState is what one run of cohere writes to testInvocation, the run state the in-process tests share,
// everything a test that drives a run in-process leaves behind it. The seams a test swaps on purpose
// (newIgnoreScope, parallelFormatWorkers, swiftBinaryPlatform and the like) are not here: each test that swaps one
// restores it beside the swap, and resetProgramBuilds keeps the record of builds.
type packageState struct {
	summary                   runSummary
	output                    outputSettings
	streams                   *runStreams
	runCache                  *runCacheSession
	runCacheClock             time.Time
	runCacheClockUnstamped    string
	runCacheCheckStats        *program.StatSnapshot
	pendingTypes              *typesRecord
	cacheOff                  bool
	open                      *openReport
	contentPack               *program.ContentPack
	contentPackRoot           string
	aheadFormatWalk           *formatWalkAhead
	discoveredIgnores         []ignoreAccount
	discoveredIgnoresWritten  bool
	discoveredListings        *program.DirectoryListings
	namedRunLeftOutExtensions []string
	folderCheckSkipped        string
	adamicReadinessRequested  bool
	summaryWritten            bool
	verdictSent               bool
	verdictFile               *os.File
	workingDirectory          string
	started                   time.Time
	environment               []string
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

// capturePackageState reads each field of testInvocation packageState names, as it stands now.
func capturePackageState() packageState {
	return packageState{
		summary:                   testInvocation.summary,
		output:                    testInvocation.output,
		streams:                   testInvocation.streams,
		runCache:                  testInvocation.runCache,
		runCacheClock:             testInvocation.runCacheClock,
		runCacheClockUnstamped:    testInvocation.runCacheClockUnstamped,
		runCacheCheckStats:        testInvocation.runCacheCheckStats,
		pendingTypes:              testInvocation.pendingTypes,
		cacheOff:                  testInvocation.cacheOff,
		open:                      testInvocation.open,
		contentPack:               testInvocation.contentPack,
		contentPackRoot:           testInvocation.contentPackRoot,
		aheadFormatWalk:           testInvocation.aheadFormatWalk,
		discoveredIgnores:         testInvocation.discoveredIgnores,
		discoveredIgnoresWritten:  testInvocation.discoveredIgnoresWritten,
		discoveredListings:        testInvocation.discoveredListings,
		namedRunLeftOutExtensions: testInvocation.namedRunLeftOutExtensions,
		folderCheckSkipped:        testInvocation.folderCheckSkipped,
		adamicReadinessRequested:  testInvocation.adamicReadinessRequested,
		summaryWritten:            testInvocation.summaryWritten,
		verdictSent:               testInvocation.verdictSent,
		verdictFile:               testInvocation.verdictFile,
		workingDirectory:          testInvocation.workingDirectory,
		started:                   testInvocation.started,
		environment:               testInvocation.environment,
	}
}

// restore puts each field of testInvocation back as the state read it.
func (state packageState) restore() {
	testInvocation.summary = state.summary
	testInvocation.output = state.output
	testInvocation.streams = state.streams
	testInvocation.runCache = state.runCache
	testInvocation.runCacheClock = state.runCacheClock
	testInvocation.runCacheClockUnstamped = state.runCacheClockUnstamped
	testInvocation.runCacheCheckStats = state.runCacheCheckStats
	testInvocation.pendingTypes = state.pendingTypes
	testInvocation.cacheOff = state.cacheOff
	testInvocation.open = state.open
	testInvocation.contentPack = state.contentPack
	testInvocation.contentPackRoot = state.contentPackRoot
	testInvocation.aheadFormatWalk = state.aheadFormatWalk
	testInvocation.discoveredIgnores = state.discoveredIgnores
	testInvocation.discoveredIgnoresWritten = state.discoveredIgnoresWritten
	testInvocation.discoveredListings = state.discoveredListings
	testInvocation.namedRunLeftOutExtensions = state.namedRunLeftOutExtensions
	testInvocation.folderCheckSkipped = state.folderCheckSkipped
	testInvocation.adamicReadinessRequested = state.adamicReadinessRequested
	testInvocation.summaryWritten = state.summaryWritten
	testInvocation.verdictSent = state.verdictSent
	testInvocation.verdictFile = state.verdictFile
	testInvocation.workingDirectory = state.workingDirectory
	testInvocation.started = state.started
	testInvocation.environment = state.environment
}
