package driver

import (
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// readsSavedFindings reports whether this run only fixes and replays what runs before it found: its command line is
// `--fix`, with or without `--types`, and otherwise one the run cache serves (runCacheAdmits), `--profile` aside as in
// runCacheMeasures.
//
// Such a run asks every rule about every file to learn what to fix. The runs people make all day have already recorded
// those answers, so it replays the ones that still hold by the same keys any run looks one up by, and walks the rest.
//
// It records none, and the run cache neither replays nor records it whole. A run that records findings type-checks each
// file before a rule runs on it, so what a rule asks a checker is always asked of one that has checked the file
// (program.FusedCheck). `--fix` alone checks nothing first, so what it found is not something a later run may trust.
func readsSavedFindings(invocation *cohereInvocation) bool {
	if invocation.cacheOff || invocation.runCache != nil {
		return false
	}
	arguments, _ := withoutProfile(invocation.commandArguments())
	judged := runCacheArguments(arguments, invocation.environmentValue(projectKindVariable) != "")
	others := slices.DeleteFunc(slices.Clone(judged), func(argument string) bool {
		return argument == "--fix" || argument == "--types"
	})
	return slices.Contains(judged, "--fix") && runCacheAdmits(others)
}

// attachSavedFindings gives a run that only fixes the findings on record, to replay and never to record
// (readsSavedFindings), with the shapes some of them are keyed on and the types section, read together.
//
// Mutates: graph its walk consults the findings on record
//
// Mutates: invocation the slot holding them is the run's, whose types and shapes finishRunCache writes
func attachSavedFindings(invocation *cohereInvocation, graph *program.Graph, location projectLocation) {
	if graph == nil || !readsSavedFindings(invocation) {
		return
	}
	attachTypesCache(invocation, graph, location)
	if caches := invocation.pendingTypes; caches != nil {
		caches.findingsReadOnly = true
		reuseFindings(invocation, graph, location, caches)
	}
}

// sayFindingsReplayedByFixing says how many files' findings the last walk of a run that only fixes took from the cache,
// which no lint line says for it, so a remembered answer is told from a walked one there too.
//
// Mutates: invocation its summary counts the files replayed
func sayFindingsReplayedByFixing(invocation *cohereInvocation, walk program.Result) {
	replayed := replayedFromCache(walk)
	if replayed == "" || !readsSavedFindings(invocation) {
		return
	}
	invocation.summary.Cache.FilesReplayed = walk.FilesReplayed
	printInvocation(invocation, accountOutput(invocation, invocation.streams.output), "fix: %s\n",
		strings.TrimPrefix(replayed, "; "))
}
