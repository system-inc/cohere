//go:build !windows

package driver

import (
	"crypto/sha256"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// A run that only fixes reads the findings on record and saves none, so over a warm cache it has nothing to save.
// Beside a run that holds the cache's lock it leaves no note of something unwritten, whether that run is reading the
// cache or is stuck writing it. The same run with a file edited since computes that file's shape, which it would save,
// so there it does leave the note.
func TestARunThatOnlyFixesLeavesNoNoteBesideARunHoldingTheCache(test *testing.T) {
	test.Parallel()
	for _, holder := range []struct {
		name string
		hold takeTableLock
		// letsRead is whether a run may read the cache beside it, so nothing is waited for before the report either.
		letsRead bool
	}{
		{"reading", holdTableReadLock, true},
		{"stuck writing", holdTableLock, false},
	} {
		for _, arguments := range [][]string{{"--fix"}, {"--fix", "--types"}} {
			for _, isEdited := range []bool{false, true} {
				name := strings.Join(arguments, " ") + " beside a run " + holder.name
				if isEdited {
					name += ", with a file edited"
				}
				test.Run(name, func(test *testing.T) {
					test.Parallel()
					fixture := newRunCacheFixture(test)
					// Every run that formats saves the format record, whatever is new in it, which is another wait.
					fixing := append([]string{"--json", "--no-format"}, arguments...)
					for range 3 {
						fixture.runAs(inProcessRun{}, fixture.root, nil, "--no-fix", "--json")
						fixture.runAs(inProcessRun{}, fixture.root, nil, fixing...)
					}
					directory := tableDirectoryUnder(test, fixture.root)
					if isEdited {
						fixture.write("source/a.ts", "export const a: number = 1;\nexport const late = 2;\n")
					}
					release, isHeld := holder.hold(directory, time.Second)
					if !isHeld {
						test.Fatal("nobody holds the lock, and it was not taken")
					}
					output, exitCode := fixture.runAs(inProcessRun{}, fixture.root, nil, fixing...)
					notes, isLeft := treeOf(test, directory)["notes-after-return.txt"]
					release()

					if exitCode != 0 {
						test.Errorf("the run exits %d, want 0:\n%s", exitCode, output)
					}
					if isLeft != isEdited || isLeft && !strings.Contains(notes, tableNotWritten()) {
						test.Errorf("the run left a note %t, want %t: %q", isLeft, isEdited, notes)
					}
					cache := summaryOfRun(test, output).Cache
					if cache.Held == holder.letsRead {
						test.Errorf("the run says the cache was held %t, want %t", cache.Held, !holder.letsRead)
					}
					if !isEdited && holder.letsRead && cache.FilesReplayed == 0 {
						test.Errorf("no file's findings were replayed, so this proves nothing: %+v", cache)
					}
				})
			}
		}
	}
}

// A slot's findings are something to save only when the run records them. A run that only read them never asks for the
// lock another run holds, and one that records them waits for it as long as a run may.
func TestARunThatOnlyFixesWaitsForNobodyToSaveFindings(test *testing.T) {
	test.Parallel()
	for _, isReadOnly := range []bool{true, false} {
		root := test.TempDir()
		invocation := newCohereInvocation(ownRunStreams(), nil, nil, processStart)
		prepareCacheDirectory(invocation, root)
		directory := invocation.cacheDirectory(root)
		anchor := program.NewPathAnchor(root)
		invocation.pendingTypes = &programCaches{
			directory:        directory,
			anchor:           anchor,
			findings:         program.NewFindingsReuse([sha256.Size]byte{}, nil, anchor),
			findingsReadOnly: isReadOnly,
		}
		release := heldTableLock(test, directory)
		finishRunCache(invocation, 0)
		_, isLeft := treeOf(test, directory)["notes-after-return.txt"]
		release()
		if hasWaited := invocation.tableWaits.spent > 0; hasWaited == isReadOnly || isLeft == isReadOnly ||
			invocation.tableWaits.hasGivenUp() == isReadOnly {
			test.Errorf("with findings only read %t the run waited %s, gave up %t and left a note %t", isReadOnly,
				invocation.tableWaits.spent, invocation.tableWaits.hasGivenUp(), isLeft)
		}
	}
}
