//go:build darwin || linux

package main

import (
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Archiving on a disk that would be left under the pool's floor is refused before anything is written, with the numbers
// and what sets the floor, and so is one whose floor can't be read. A floor of 0 is no floor.
func TestAnArchiveThatWouldLeaveTooLittleDiskIsRefusedBeforeItIsWritten(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("draft")
	before := fixture.readBefore(path)
	fixture.ageWhole(path, 8*24*time.Hour)
	roomy := fixture.environment
	for floor, want := range map[string][]string{
		floorOverAnyDisk: {" free, and archiving it needs up to ",
			"the 1000000000.0 GB floor (" + freeFloorVariable + ")",
			" MB for the archive in " + fixture.archives, " MB for a restored copy in "},
		"-1": {freeFloorVariable + ` is "-1"`},
	} {
		fixture.environment = append(slices.Clone(roomy), freeFloorVariable+"="+floor)
		said := fixture.asksToArchive("draft", 2)
		for _, part := range want {
			if !strings.Contains(said, part) {
				test.Errorf("with a floor of %s it doesn't say %q:\n%s", floor, part, said)
			}
		}
		fixture.leftWhole(path, before, said)
		if exists(filepath.Join(fixture.archives, "draft")) {
			test.Errorf("with a floor of %s it wrote before it looked:\n%s", floor, said)
		}
	}
	fixture.environment = append(slices.Clone(roomy), freeFloorVariable+"=0")
	fixture.asksToArchive("draft", 0)
}

// The archive and the restored copy are counted against the volume each goes to, and both against one they share, to
// the byte: what leaves the floor whole has room, and a byte less hasn't. Before the copies only they are still to
// come. Free space that can't be read is no room, and with no floor nothing is asked.
func TestTheRoomCountsWhatGoesToEachVolume(test *testing.T) {
	test.Parallel()
	unread := errors.New("the volume doesn't answer")
	for name, one := range map[string]struct {
		same     bool
		archives int64
		scratch  int64
		copies   bool
		failing  string
		noFloor  bool
		room     bool
	}{
		"one volume with room":              {same: true, archives: 140, scratch: 140, room: true},
		"one volume a byte short":           {same: true, archives: 139, scratch: 139},
		"two volumes with room":             {archives: 110, scratch: 130, room: true},
		"the archives' a byte short":        {archives: 109, scratch: 900},
		"the copies' a byte short":          {archives: 900, scratch: 129},
		"before the copies with room":       {same: true, archives: 130, scratch: 130, copies: true, room: true},
		"before the copies, a byte short":   {same: true, archives: 129, scratch: 129, copies: true},
		"the archives' volume unread":       {archives: 900, scratch: 900, failing: "archives"},
		"the copies' volume unread":         {archives: 900, scratch: 900, failing: "scratch"},
		"no floor, and nothing is measured": {noFloor: true, failing: "archives", room: true},
	} {
		room := archiveRoom{floor: 100, archives: "archives", scratch: "scratch", sameVolume: one.same,
			need: archiveNeed{archive: 10, copies: 30}, free: func(directory string) (int64, error) {
				if directory == one.failing {
					return 0, unread
				}
				return map[string]int64{"archives": one.archives, "scratch": one.scratch}[directory], nil
			}}
		if one.noFloor {
			room.floor = 0
		}
		look := room.beforeWriting
		if one.copies {
			look = room.beforeCopies
		}
		roomError := look()
		if (roomError == nil) != one.room {
			test.Errorf("%s: it answers %v, want room: %v", name, roomError, one.room)
		}
		if one.failing != "" && !one.room && !errors.Is(roomError, unread) {
			test.Errorf("%s: it answers %v, want why it wasn't read", name, roomError)
		}
	}
}

// standingDraft is the named worktree as an archive takes it, read here without a steward.
func (fixture *repositoryFixture) standingDraft(name string) standingCheckout {
	fixture.test.Helper()
	path := fixture.namedWorktreePath(name)
	return standingCheckout{directory: path, repository: filepath.Join(fixture.repository, ".git"),
		left: fixture.git(path, "merge-base", originMain, "HEAD"), reading: fixture.readBefore(path), holdsWork: true}
}

// The disk is looked at again once the archive is written and before the restored copy is made: here another program
// fills it meanwhile, so the archive's files are there, no copy is made, and archiving stops with the numbers.
func TestTheRoomIsLookedAtAgainBeforeTheRestoredCopy(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	fixture.makeDraft("draft")
	making, scratch := test.TempDir(), test.TempDir()
	looks := 0
	room := archiveRoom{floor: 1 << 30, archives: making, scratch: scratch, sameVolume: true,
		need: archiveNeed{archive: 1 << 20, copies: 1 << 20}, free: func(string) (int64, error) {
			looks++
			if !exists(filepath.Join(making, archivedUntracked)) {
				test.Error("the disk was looked at before the archive was written")
			}
			return 1 << 30, nil
		}}
	_, writeError := writeArchive(making, worktreeArchive{Name: "draft"}, []standingCheckout{
		fixture.standingDraft("draft")}, room)
	if writeError == nil || !strings.Contains(writeError.Error(), "1.0 GB free, and archiving it needs up to 1.00 MB") {
		test.Errorf("with the disk filled meanwhile it answers %v, want a refusal with the numbers", writeError)
	}
	if entries, readError := os.ReadDir(scratch); readError != nil || len(entries) > 0 || looks == 0 {
		test.Errorf("after %d looks a restored copy was made anyway: %v (%v)", looks, entries, readError)
	}
}

// bytesBeneath is the size of every file beneath folder together.
func bytesBeneath(test *testing.T, folder string) int64 {
	test.Helper()
	total := int64(0)
	walkError := filepath.WalkDir(folder, func(_ string, entry fs.DirEntry, walkError error) error {
		if walkError != nil || entry.IsDir() {
			return walkError
		}
		information, informationError := entry.Info()
		if informationError == nil {
			total += information.Size()
		}
		return informationError
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return total
}

// What archiving is said to need covers what it writes, and isn't a wild guess: a draft with a committed file, a
// changed one and an untracked one, each a megabyte or more that doesn't compress, is archived and restored, and each
// part is measured beside what was counted for it.
func TestWhatArchivingNeedsCoversWhatItWrites(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("draft")
	random := rand.New(rand.NewPCG(1, 2))
	noise := func(size int) string {
		contents := make([]byte, size)
		for index := range contents {
			contents[index] = byte(random.Uint32())
		}
		return string(contents)
	}
	fixture.commitOn(path, map[string]string{"committed.bin": noise(1 << 20)}, "base: noise")
	writeFiles(test, path, map[string]string{"binary.bin": noise(1 << 20), "notes/trace.bin": noise(3 << 20)})
	if removeError := os.Remove(filepath.Join(path, "gone.txt")); removeError != nil {
		test.Fatal(removeError)
	}
	draft := fixture.standingDraft("draft")
	need, needError := archiveNeedOf([]standingCheckout{draft})
	if needError != nil {
		test.Fatal(needError)
	}
	making, scratch := test.TempDir(), test.TempDir()
	archived, writeError := writeCheckout(making, draft)
	if writeError != nil {
		test.Fatal(writeError)
	}
	if proofError := proveCheckout(making, archived, draft, scratch); proofError != nil {
		test.Fatal(proofError)
	}
	for part, counted := range map[string]struct{ need, written int64 }{
		"the archive":       {need.archive, bytesBeneath(test, making)},
		"the restored copy": {need.copies, bytesBeneath(test, scratch)},
	} {
		if counted.need < counted.written || counted.need > 2*counted.written {
			test.Errorf("%s took %d bytes, and %d were counted for it", part, counted.written, counted.need)
		}
	}

	// A file that can't be measured is no small one.
	if removeError := os.Remove(filepath.Join(path, "notes", "trace.bin")); removeError != nil {
		test.Fatal(removeError)
	}
	if _, unreadError := archiveNeedOf([]standingCheckout{draft}); !errors.Is(unreadError, fs.ErrNotExist) {
		test.Errorf("with a file it can't measure it answers %v, want why", unreadError)
	}
}

// An edit to a file git was told to pass changes to by, skip-worktree or assume-unchanged, shows in no status, so its
// worktree is refused for that, by the file and the flag, a landed one too, whose removal would take the edit. With the
// flag cleared as the refusal says, the edit is archived and comes back.
func TestAnEditGitWasToldToPassByKeepsItsWorktree(test *testing.T) {
	test.Parallel()
	for flag, landed := range map[string]bool{"skip-worktree": false, "assume-unchanged": true} {
		test.Run(flag, func(test *testing.T) {
			test.Parallel()
			fixture := newArchiveFixture(test)
			fixture.makeNamedWorktrees("draft")
			path := fixture.namedWorktreePath("draft")
			if !landed {
				fixture.commit(path, "draft.txt")
			}
			fixture.git(path, "update-index", "--"+flag, "script.sh")
			writeFixtureFile(test, filepath.Join(path, "script.sh"), "#!/bin/sh\necho edited\n")
			if status := fixture.git(path, "status", "--porcelain"); status != "" {
				test.Fatalf("git shows the edit, so this shows nothing: %s", status)
			}
			before := fixture.readBefore(path)
			fixture.ageWhole(path, 8*24*time.Hour)
			said := fixture.asksToArchive("draft", 2)
			fixture.leftWhole(path, before, said)
			if !strings.Contains(said, "git was told to pass by changes to script.sh ("+flag+")") ||
				!strings.Contains(said, " update-index --no-"+flag+" 'script.sh'") {
				test.Errorf("it doesn't say which file, which flag and what clears it:\n%s", said)
			}
			fixture.git(path, "update-index", "--no-"+flag, "script.sh")
			fixture.archive("draft")
			fixture.makes("draft")
			if contents, readError := os.ReadFile(filepath.Join(path, "script.sh")); readError != nil ||
				string(contents) != "#!/bin/sh\necho edited\n" {
				test.Errorf("the edit came back as %q (%v)", contents, readError)
			}
		})
	}
}
