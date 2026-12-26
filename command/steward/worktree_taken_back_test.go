//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These tests take a worktree back from a retirement (#fdzey9j): its owner works in it or asks for it by its name while
// steward judges it, or while it is out of its place for the last look. A retirement is held where a test needs it by
// the step it tells (worktreeRemoval.reached), or by a git standing in for the machine's.

// waitsUntil returns once ready is, and fails the test when it isn't in five minutes: a bound only for what never
// comes, said as awaited.
func waitsUntil(test *testing.T, awaited string, ready func() bool) {
	test.Helper()
	for deadline := time.Now().Add(5 * time.Minute); !ready(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			test.Errorf("waited 5 minutes for %s, and it never came", awaited)
			return
		}
	}
}

// folderAt is the folder at path itself, which a worktree made in its place is not (os.SameFile).
func folderAt(test *testing.T, path string) os.FileInfo {
	test.Helper()
	information, statError := os.Stat(path)
	if statError != nil {
		test.Fatal(statError)
	}
	return information
}

// A worktree touched after a retirement judged it stands: touched before it is moved it is never moved, and touched
// once it is out of its place it goes back, whole. Untouched it goes, so what keeps the others is the touch.
//
// Not parallel: the removal runs in this process, and may write the package-wide streams.
func TestAWorktreeTakenBackAfterItWasJudgedStands(test *testing.T) {
	for name, one := range map[string]struct {
		touched removalStep
		moved   bool
		stands  bool
	}{
		"before it is moved":              {removalPlaced, false, true},
		"out of its place":                {removalRegistered, true, true},
		"as the last look asked who's in": {removalAsked, true, true},
		"never":                           {"", true, false},
	} {
		// Not parallel: as the test above, the removal runs in this process.
		test.Run(name, func(test *testing.T) {
			fixture := newRepositoryFixture(test)
			library := fixture.pinLibrary()
			fixture.withOrigin()
			path := fixture.makesWithCopy("used")
			before := fixture.readBefore(path)
			fixture.ageWorktree(path, 3*time.Hour)
			gitDirectory := fixture.git(path, "rev-parse", "--absolute-git-dir")
			removal := fixture.removalOf("used")
			removal.idle = stillIdle
			moved := false
			removal.reached = func(step removalStep) error {
				moved = moved || step == removalMoved
				if step != one.touched {
					return nil
				}
				// As git writes the log of the head at a commit in it.
				now := time.Now()
				return os.Chtimes(filepath.Join(gitDirectory, "logs", "HEAD"), now, now)
			}
			gone, removalError := removal.run()
			var refused *removalRefused
			if gone == one.stands || one.stands && (!errors.As(removalError, &refused) ||
				!strings.HasPrefix(removalError.Error(), "it was touched at ")) || !one.stands && removalError != nil {
				test.Errorf("it is gone: %v, with %v, want it standing: %v", gone, removalError, one.stands)
			}
			if moved != one.moved {
				test.Errorf("it was moved out of its place: %v, want %v", moved, one.moved)
			}
			fixture.standsAfter("used", one.stands, "")
			if one.stands {
				fixture.leftWhole(path, before, "")
				fixture.copiedAt(path, library, fixture.git(filepath.Join(path, "library"), "rev-parse", "HEAD"))
			}
			if left := fixture.attempts(); len(left) > 0 {
				test.Errorf("%q is left where worktrees leave", left)
			}
		})
	}
}

// Whether a worktree is idle is asked as its own turn comes, not once for all before the first: here a git standing in
// for the machine's holds the judging of the first while the owner of the second asks for it by its name. The first is
// retired, and the second is neither taken out nor spoken of. The ceiling is the two that stand, so the make judges
// them itself.
func TestAWorktreeTakenBackBeforeItsTurnIsNotJudged(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("first", "second")
	fixture.ageWorktree(fixture.namedWorktreePath("first"), 4*time.Hour)
	fixture.ageWorktree(fixture.namedWorktreePath("second"), 3*time.Hour)
	fixture.environment = append(fixture.environment, worktreeCeilingVariable+"=2")
	whole := fixture.environment
	held, once := filepath.Join(test.TempDir(), "held"), filepath.Join(test.TempDir(), "once")
	fixture.standInGit("*' --cherry-pick '*) if [ ! -e '" + once + "' ]; then : > '" + once + "'; : > '" + held +
		"'; while [ -f '" + held + "' ]; do sleep 0.05; done; fi ;;")
	making := asksForWorktree(fixture, "new")
	fixture.environment = whole
	waitsUntil(test, "the make to read the first worktree's commits", func() bool { return exists(held) })
	_, moved, movedCode := fixture.namedWorktree(fixture.repository, "second")
	if removeError := os.Remove(held); removeError != nil {
		test.Error(removeError)
	}
	_, said, code := making.ends()
	if movedCode != 0 || code != 0 {
		test.Errorf("the owner's move exited %d and the make %d, want 0 of both:\n%s\n%s", movedCode, code, moved, said)
	}
	fixture.standsAfter("first", false, said)
	fixture.standsAfter("second", true, said)
	if strings.Contains(said, worktreePrefix+"second") {
		test.Errorf("the make judged the worktree its owner took back:\n%s", said)
	}
}

// The owner who asks for a worktree while it is out of its place for the last look waits, saying so, and gets the
// worktree they had back, not a second one: their asking marks it where it lies, and the last look finds that. When it
// is on its way out for `worktree remove`, which doesn't ask, they wait as well, and then get a new one.
//
// Not parallel: the removal runs in this process, and may write the package-wide streams.
func TestTheOwnerWhoAsksWhileItIsOutGetsTheirOwnBack(test *testing.T) {
	for name, retired := range map[string]bool{"a retirement": true, "a removal by name": false} {
		// Not parallel: as the test above, the removal runs in this process.
		test.Run(name, func(test *testing.T) {
			fixture := newRepositoryFixture(test)
			fixture.withOrigin()
			fixture.makeNamedWorktrees("used")
			path := fixture.namedWorktreePath("used")
			fixture.ageWorktree(path, 3*time.Hour)
			before := folderAt(test, path)
			removal := fixture.removalOf("used")
			if retired {
				removal.idle = stillIdle
			}
			var asked *askedNamedWorktree
			removal.reached = func(step removalStep) error {
				if step == removalRegistered {
					asked = asksForWorktree(fixture, "used")
					// One that doesn't wait prints its path, which ends this wait as well.
					waitsUntil(test, "the owner's steward to say it waits", func() bool {
						return strings.Contains(asked.said(), "; waiting until it is back or gone\n") ||
							asked.printed() != ""
					})
				}
				return nil
			}
			gone, removalError := removal.run()
			if gone == retired || retired != (removalError != nil) {
				test.Errorf("it is gone: %v, with %v, want it gone: %v", gone, removalError, !retired)
			}
			output, said, code := asked.ends()
			if code != 0 || !sameFile(test, strings.TrimSuffix(output, "\n"), path) {
				test.Fatalf("the owner's steward exited %d with %q, want 0 with its path:\n%s", code, output, said)
			}
			if own := os.SameFile(before, folderAt(test, path)); own != retired ||
				strings.Contains(said, "steward: created ") == retired {
				test.Errorf("the owner got their own worktree: %v, want %v:\n%s", own, retired, said)
			}
			if strings.Count(said, "waiting until it is back or gone") != 1 {
				test.Errorf("the owner's steward doesn't say once that it waits:\n%s", said)
			}
			if listed := fixture.git(fixture.repository, "worktree", "list"); strings.Count(listed,
				worktreePrefix+"used") != 1 {
				test.Errorf("the repository doesn't register the one worktree of the name:\n%s", listed)
			}
			if left := fixture.attempts(); len(left) > 0 {
				test.Errorf("%q is left where worktrees leave:\n%s", left, said)
			}
		})
	}
}

// The wait for a worktree that is out of its place ends in words once its bound is up. When the steward that had it out
// has ended, whoever waits puts it back.
//
// Not parallel: the removal runs in this process, and the wait writes the package-wide streams.
func TestTheWaitForAWorktreeThatIsOutEnds(test *testing.T) {
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("used")
	path := fixture.namedWorktreePath("used")
	fixture.stopsAt(fixture.removalOf("used"), removalRegistered, nil)
	attempts := fixture.attempts()
	if len(attempts) != 1 {
		test.Fatalf("%q are leaving, want one", attempts)
	}
	release, held, holdError := holdAttempt(attempts[0])
	if holdError != nil || !held {
		test.Fatalf("holding the attempt as its steward does: %v, %v", held, holdError)
	}
	waitError := waitUntilDecided(fixture.repository, path, time.Millisecond)
	if waitError == nil || !strings.Contains(waitError.Error(), path+" has been out of its place for 1ms") {
		test.Errorf("past its bound the wait ends with %v, want it to say how long it was", waitError)
	}
	fixture.standsAfter("used", false, "")
	release()
	if waitError := waitUntilDecided(fixture.repository, path, time.Millisecond); waitError != nil {
		test.Errorf("with its steward ended the wait ends with %v", waitError)
	}
	fixture.standsAfter("used", true, "")
}

// Asking for a worktree by its name marks it active before the fetch, so a move refused there has marked it all the
// same: here a git standing in for the machine's looks for the marker as it is asked to fetch, and fails. A worktree
// just made has the marker, and one brought back from its archive.
func TestAskingForAWorktreeMarksItActiveFirst(test *testing.T) {
	test.Parallel()
	test.Run("moved", func(test *testing.T) {
		test.Parallel()
		fixture := newRepositoryFixture(test)
		fixture.withOrigin()
		fixture.makeNamedWorktrees("used")
		marker := fixture.markerOf("used", stewardActiveMarker)
		if removeError := os.Remove(marker); removeError != nil {
			test.Fatalf("a worktree just made has no marker: %v", removeError)
		}
		seen := filepath.Join(test.TempDir(), "seen")
		fixture.standInGit("*' fetch '*) [ -f '" + marker + "' ] && : > '" + seen + "'; exit 1 ;;")
		_, said, code := fixture.namedWorktree(fixture.repository, "used")
		if code != 1 || !exists(seen) {
			test.Errorf("the move exited %d, want 1 for the fetch with the marker there before it: %v\n%s", code,
				exists(seen), said)
		}
	})
	test.Run("brought back", func(test *testing.T) {
		test.Parallel()
		fixture := newArchiveFixture(test)
		fixture.makeDraft("draft")
		fixture.archive("draft")
		said := fixture.makes("draft")
		if !strings.Contains(said, "was archived") || !exists(fixture.markerOf("draft", stewardActiveMarker)) {
			test.Errorf("a worktree brought back has no marker:\n%s", said)
		}
	})
}

// `worktree remove` is asked for by name, so it takes a worktree its owner asked for a moment ago.
func TestRemoveTakesAWorktreeTouchedAMomentAgo(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("used")
	fixture.makeNamedWorktrees("used")
	_, said, code := fixture.namedWorktree(fixture.repository, "remove", "used")
	if code != 0 {
		test.Errorf("removing it exited %d:\n%s", code, said)
	}
	fixture.standsAfter("used", false, said)
}
