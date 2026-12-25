package main

import (
	"io/fs"
	"time"
)

// testsAfter is what the tests' account after their run reads beside the run itself (testsAccount), on either road:
// gated, the listing the tests ran; dueReaders, the whole tree readers whose runs were due; share, the step's
// environment; cacheBefore, verdictsBefore and swiftBefore, the Go cache, the verdict cache's counts and the Swift
// engines' layer as they stood before the run, and started when it began; trees, the copied tree and its submodules,
// walked for the stamp; testWork, the folder the go tests' work directories are moved into; and phases, where the
// step's time goes.
type testsAfter struct {
	gated          gatedPackages
	dueReaders     []dueWholeTreeReader
	share          func(string) []string
	cacheBefore    cacheReading
	verdictsBefore verdictCountsStart
	swiftBefore    map[string]fs.FileInfo
	started        time.Time
	trees          []string
	testWork       string
	phases         *testsPhases
}
