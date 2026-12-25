package driver

import (
	"fmt"
	"path/filepath"
	"slices"
)

// drawScope decides which files the run may format, once, and what the format record may forget. Drawn on the main
// goroutine: by the fix phase before its walk, or after it where an early format pass is still enumerating the tree.
//
// Mutates: invocation the run cache is declined where the scope rests on what it can't observe, and the summary says
// which files joined or were left out
func (fixing *fixPhase) drawScope(
	invocation *cohereInvocation,
	options *runOptions,
	location projectLocation,
	pipeline *runPipeline,
	formatter fileFormatter,
	early *earlyFormat,
) {
	if fixing.scopeDrawn {
		return
	}
	fixing.scopeDrawn = true
	switch {
	case formatter == nil && pipeline.writeScope.Everything:
		// Nothing will be formatted, so there is nothing to find. This used to ask git what changed on
		// every bare run, which was about half of a cached replay, and every file it found then reported
		// as not formatted because nobody asked: a cost and a count that were both about nothing.
		description := "nothing, since formatting was not requested"
		if fixing.formatLeftOut != "" {
			description = "nothing: " + fixing.formatLeftOut
		}
		fixing.scope = formatScope{index: map[string]struct{}{}, Description: description}

	case formatter == nil:
		// No formatter, and paths were named. The scope keeps its type-graph narrowing so the fix
		// phase's own reporting is unchanged.
		//
		// Narrowed against the whole program rather than against the named scope, because the format
		// phase has its own universe: reporting the intersection with the scope instead made `7 changed
		// files, 0 of them in the program` on a tree where three of them were.
		wholeProgram := pipeline.graph.ProjectFiles()
		inProgram := make(map[string]struct{}, len(wholeProgram))
		for _, sourceFile := range wholeProgram {
			// Cleaned to the form the named paths have, which on Windows is the `\` the compiler's
			// names do not use.
			inProgram[filepath.Clean(sourceFile.FileName().AsString())] = struct{}{}
		}
		fixing.scope = pipeline.writeScope.narrowTo(inProgram)

	case !pipeline.writeScope.Everything && len(pipeline.writeScope.FileNames) == 0:
		// Named paths that hold no file, so the walk cannot affect the outcome. The scope already names
		// where it looked, which is the honest thing to print here.
		fixing.scope = pipeline.writeScope

	case !pipeline.writeScope.Everything || options.formatAll:
		// A caller who named paths has already said which files this run is about, and formatting
		// files they did not name would be a surprise in the one mode where they were explicit. It reads
		// the write scope and not the check scope: the check scope becomes the whole tree past the
		// closure limit, and keying on it sent a named run down to the default below, formatting every
		// changed file in every submodule. It also comes before `--format-all`, because with paths
		// stated, all of them is all of the stated paths.
		//
		// `--format-all` alone is the whole walk, asked for by name.
		//
		// The enumeration walks the tree through ignore layers, which are inputs the run cache does not
		// observe. Declining here costs a miss in this configuration and never a stale hit.
		fixing.scope = wholeTreeScope()
		if !pipeline.writeScope.Everything {
			fixing.scope = pipeline.writeScope
		}
		declineRunCache(invocation, "a formatter enumerated the tree")
		enumeration, enumerateError := enumerateFormatTree(invocation, formatter, pipeline.repositoryRoot)
		if enumerateError != nil {
			// A failed walk withholds formatting and says why, rather than falling back to a universe
			// that would format the wrong set. Fixing still runs.
			fixing.scope = formatScope{
				Description: fmt.Sprintf("nothing (could not enumerate the tree: %v)", enumerateError),
				failure:     enumerateError,
			}
		} else {
			fixing.scope = fixing.scope.narrowToEnumeration(enumeration)
		}

	default:
		// What changed since cohere last looked: every file the formatter handles, here and in each
		// declared submodule, whose bytes are not on record as formatted. Measured on a project of 3,084
		// formattable files, the native printers format the whole tree in about 10 seconds, which the
		// first run with no record pays once; every run after formats what was edited.
		//
		// The walk declares what it read, so a run that only checks can be replayed (#13a63n3). The scope it
		// draws also reads the format record, which changes nothing a replay could print wrongly: an entry is
		// a proof that bytes are already formatted, so the record decides how much is formatted again, never
		// what would change.
		if early != nil {
			fixing.scope, fixing.recordUniverse = early.formatScopeOf()
		} else {
			fixing.scope, fixing.recordUniverse = unformattedScope(invocation, formatter, fixing.record,
				pipeline.repositoryRoot)
		}
	}

	// The Adamic `.a` files the program holds join the format scope now that there is a program to ask
	// (#6mhafvb). The walk held every `.a` back, since one could as well be a static library, and the early
	// pass never saw one. A held `.a` git ignores is checked and not formatted, and the run says so. A nested
	// repository's drift check has no program to ask, so it reads none of a library's `.a` files: their
	// drift is the library's own run to find, not this one's.
	if formatter != nil {
		held := adamicHeld(pipeline.graph)
		if pipeline.graph == nil && len(fixing.scope.adamic) > 0 {
			// The tsconfig is an input this run declared it never reads, so it is not replayed.
			declineRunCache(invocation, "the tsconfig says which .a files are source")
			included, includedError := adamicIncluded(location.ConfigurationFileName)
			if includedError != nil {
				// Said rather than swallowed: the `.a` files stay out of the scope, and the reason is the
				// run's.
				fmt.Fprintf(
					invocation.streams.errors,
					"⚠ the Adamic .a files were not formatted: reading the tsconfig to see which are source: %v\n",
					includedError,
				)
			}
			held = included
		}
		var claimedAdamic []string
		fixing.scope, claimedAdamic = fixing.scope.claimAdamic(held)
		if fixing.recordUniverse != nil {
			fixing.recordUniverse = slices.Concat(fixing.recordUniverse, claimedAdamic)
		}
		// The program's files under testdata join as the walk would have offered them, had it entered testdata.
		var joinedFixtures []string
		fixing.scope, joinedFixtures = joinFixtures(invocation, fixing.scope, formatter, location, pipeline.graph)
		invocation.summary.FormatJoinedFromTestdata = fixing.scope.fixturesJoined
		if fixing.recordUniverse != nil {
			fixing.recordUniverse = slices.Concat(fixing.recordUniverse, joinedFixtures)
		}
		invocation.summary.Gaps.AdamicIgnored = reportIgnoredAdamic(
			invocation.streams.errors,
			pipeline.repositoryRoot,
			held,
		)
		showWarning(invocation)
	}
}
