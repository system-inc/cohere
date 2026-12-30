package driver

import (
	"fmt"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// The content pack's command half: open the project's pack before a build reads anything, and keep what
// the run read from disk on the way out, after the caller has its answer. See program.ContentPack.

// openContentPack returns the project's content pack for a build, opening it once per run, or nil with
// the cache off. A pack it cannot trust is said once and read around: every file then comes from disk.
//
// Mutates: invocation the pack is the run's, opened once and saved by saveContentPack
func openContentPack(invocation *cohereInvocation, root string) *program.ContentPack {
	if invocation.cacheOff {
		return nil
	}
	if invocation.contentPack != nil && invocation.contentPackRoot == root {
		return invocation.contentPack
	}
	// Created before anything is read, for the reason prepareCacheDirectory gives.
	prepareCacheDirectory(invocation, root)
	pack, openContentPackError := program.OpenContentPack(invocation.cacheDirectory(root), program.NewPathAnchor(root))
	if openContentPackError != nil {
		// A fact about this invocation, never about the tree, so a replay never says it again.
		printInvocation(
			invocation,
			accountOutput(invocation, invocation.streams.errors),
			"note: %v\n",
			openContentPackError,
		)
		showWarning(invocation)
	}
	pack.TrustStats(invocation.runCacheCheckStats)
	invocation.contentPack, invocation.contentPackRoot = pack, root
	return pack
}

// distrustCheckStats has the rest of the run stat what it reads afresh rather than trust the run cache's check. The
// fix phase calls it before rebuilding the graph: a file it rewrote still matches its stat from the check, taken
// before the rewrite, and so does its entry in the pack when nothing else changed it since the last run, so the
// rebuilt graph was served the bytes the fixer had just replaced (#kdee854).
//
// Mutates: invocation the check's stats are the run's, and stale once its fix phase rewrote a file
func distrustCheckStats(invocation *cohereInvocation) {
	invocation.runCacheCheckStats = nil
	if invocation.contentPack != nil {
		invocation.contentPack.TrustStats(nil)
	}
}

// saveContentPack keeps what this run read from disk, under the cache directory's lock so it never
// interleaves with another run's write. It runs after the verdict, so a run that answered early pays
// nothing for it, and what goes wrong is said to the next run.
//
// Mutates: invocation the run's content pack is saved once, here
func saveContentPack(invocation *cohereInvocation) {
	pack := invocation.contentPack
	if pack == nil {
		return
	}
	invocation.contentPack = nil
	directory := invocation.cacheDirectory(invocation.contentPackRoot)
	if _, _, damaged := pack.Counts(); damaged > 0 {
		cacheNote(invocation, directory, fmt.Sprintf(
			"%d files in the content pack failed their checksum or bounds and were read from disk; the pack is rewritten without them",
			damaged,
		))
	}
	if !pack.HasUnsaved() {
		return
	}
	release, isHeld := invocation.writeTable(directory)
	if !isHeld {
		cacheNote(invocation, directory, "the content pack was not written: "+tableHeld)
		return
	}
	saveError := pack.Save()
	release()
	if saveError != nil {
		cacheNote(
			invocation,
			directory,
			fmt.Sprintf("the content pack could not be written: %v", firstLine(saveError.Error())),
		)
	}
}
