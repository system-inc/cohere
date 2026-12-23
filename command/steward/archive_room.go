package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Archiving frees a disk only at its end: before the worktree goes, its archive is written and a whole restored copy
// beside it, and an untracked trace alone can be gigabytes. So it is refused when what it would write leaves less than
// the pool's floor of free space (freeFloorBytes) on a volume it writes to, looked at before the first file and again
// before the restored copy. Every size here is counted high rather than low, and one that can't be read refuses, since
// an unread size may be any.
//
// Two `APFS` volumes of one disk share its free space and read as two volumes here, so what is written to each is
// counted against its own alone. A Mac's home and its temporary folder are on one volume.

// archiveDiskBlock is the least a file takes on the disk, and what its size is rounded up to: the block of `APFS` and
// of ext4.
const archiveDiskBlock = 4096

// tarBlock is the block a tar is written in. Each file in one has a header of a block, and two more and its name's
// when its name is long, and two empty blocks end it.
const tarBlock = 512

// archiveNeed is the most bytes archiving a worktree writes: its archive's files, and the restored copies its proof
// makes, which stand together until the last is compared.
type archiveNeed struct {
	archive int64
	copies  int64
}

// archiveRoom is what archiving a worktree needs and where it goes: the floor to leave free, 0 for none, the folder the
// archives are in and the one the restored copies are made in, whether the two are on one volume, and how a folder's
// free space is read.
type archiveRoom struct {
	floor      int64
	archives   string
	scratch    string
	sameVolume bool
	need       archiveNeed
	free       func(directory string) (int64, error)
}

// newArchiveRoom is the room archiving checkouts into archives needs. With no floor nothing is measured, as the pool
// measures nothing then.
func newArchiveRoom(archives string, checkouts []standingCheckout) (archiveRoom, error) {
	room := archiveRoom{archives: archives, scratch: os.TempDir(), free: freeSpace}
	floor, floorError := freeFloorBytes()
	if floorError != nil || floor == 0 {
		return room, floorError
	}
	room.floor = floor
	same, volumeError := onOneVolume(room.archives, room.scratch)
	if volumeError != nil {
		return room, volumeError
	}
	room.sameVolume = same
	need, needError := archiveNeedOf(checkouts)
	if needError != nil {
		return room, fmt.Errorf("how much archiving it would write can't be told: %w", needError)
	}
	room.need = need
	return room, nil
}

// onOneVolume reports whether two folders are on one volume, and so share its free space. Where a file's volume isn't
// read they are taken to be, which counts what is written to each against both.
func onOneVolume(first string, second string) (bool, error) {
	firstInformation, firstError := os.Stat(first)
	if firstError != nil {
		return false, firstError
	}
	secondInformation, secondError := os.Stat(second)
	if secondError != nil {
		return false, secondError
	}
	firstLook, firstHeld := goWorkLookOf(firstInformation)
	secondLook, secondHeld := goWorkLookOf(secondInformation)
	return !firstHeld || !secondHeld || firstLook.device == secondLook.device, nil
}

// beforeWriting is why there is no room for the archive and its restored copies, or nil when there is.
func (room archiveRoom) beforeWriting() error {
	return room.look(room.need.archive)
}

// beforeCopies is why there is no room for the restored copies now that the archive is written, or nil when there is:
// other programs write to the disk too, and the archive took what it took.
func (room archiveRoom) beforeCopies() error {
	return room.look(0)
}

// look is why writing archive bytes more to the archives and the restored copies to their folder would leave less than
// the floor free, with the numbers, or that the free space can't be read. It is nil when there is room or no floor.
func (room archiveRoom) look(archive int64) error {
	if room.floor == 0 {
		return nil
	}
	toArchives, toScratch := archive, room.need.copies
	if room.sameVolume {
		toArchives, toScratch = archive+room.need.copies, archive+room.need.copies
	}
	for _, volume := range []struct {
		directory string
		written   int64
	}{{room.archives, toArchives}, {room.scratch, toScratch}} {
		free, freeError := room.free(volume.directory)
		if freeError != nil {
			return fmt.Errorf("the free space of %s can't be read: %w", volume.directory, freeError)
		}
		if free-volume.written < room.floor {
			return fmt.Errorf("the disk of %s has %s free, and archiving it needs up to %s there and must leave "+
				"the %s floor (%s): %s for the archive in %s, and %s for a restored copy in %s, which goes once it is "+
				"compared",
				volume.directory, gigabytes(free), megabytes(volume.written), gigabytes(room.floor), freeFloorVariable,
				megabytes(archive), room.archives, megabytes(room.need.copies), room.scratch)
		}
	}
	return nil
}

// archiveNeedOf is what archiving checkouts writes, those that hold work. The index, the refs and the folders of a
// restored copy aren't counted: its objects are counted unpacked (objectBytes), and git writes them packed.
func archiveNeedOf(checkouts []standingCheckout) (archiveNeed, error) {
	need := archiveNeed{}
	for _, checkout := range checkouts {
		if !checkout.holdsWork {
			continue
		}
		commits, standing, objectsError := checkoutObjectBytes(checkout)
		if objectsError != nil {
			return need, objectsError
		}
		sizes, sizesError := restoredFileBytes(checkout)
		if sizesError != nil {
			return need, sizesError
		}
		untracked := int64(2 * tarBlock)
		for _, name := range checkout.reading.untracked {
			untracked += 3*tarBlock + roundedUp(2*int64(len(name)), tarBlock) + roundedUp(sizes[name], tarBlock)
		}
		need.archive += roundedUp(commits, archiveDiskBlock) + roundedUp(untracked, archiveDiskBlock) +
			roundedUp(int64(len(checkout.reading.patch)), archiveDiskBlock)
		// The copy's repository holds the commits again, and the commits of main they stand on.
		need.copies += roundedUp(commits, archiveDiskBlock) + roundedUp(standing, archiveDiskBlock)
		for _, size := range sizes {
			need.copies += roundedUp(size, archiveDiskBlock)
		}
	}
	return need, nil
}

// roundedUp is size rounded up to a whole number of blocks.
func roundedUp(size int64, block int64) int64 {
	return (size + block - 1) / block * block
}

// checkoutObjectBytes is the size of the objects of checkout's commits past the one it left main at, which its bundle
// holds, and of everything in the commits of main they stand on, which its restored copy is given.
func checkoutObjectBytes(checkout standingCheckout) (int64, int64, error) {
	if checkout.reading.head == checkout.left {
		standing, standingError := objectBytes(checkout.directory, "--no-walk", checkout.left)
		return 0, standing, standingError
	}
	commits, commitsError := objectBytes(checkout.directory, "HEAD", "^"+checkout.left)
	if commitsError != nil {
		return 0, 0, commitsError
	}
	listed, listError := quietGit(checkout.directory, "rev-list", "--boundary", "HEAD", "^"+checkout.left)
	if listError != nil {
		return 0, 0, listError
	}
	boundaries := []string{"--no-walk"}
	for line := range strings.SplitSeq(string(listed), "\n") {
		if boundary, isBoundary := strings.CutPrefix(line, "-"); isBoundary {
			boundaries = append(boundaries, boundary)
		}
	}
	if len(boundaries) == 1 {
		return 0, 0, fmt.Errorf("the commits of %s stand on none of main's", checkout.directory)
	}
	standing, standingError := objectBytes(checkout.directory, boundaries...)
	return commits, standing, standingError
}

// objectPackOverhead is more than the header git's packs add to an object, and a pack also grows bytes that don't
// compress by under a thousandth.
const objectPackOverhead = 64

// objectBytes is the most a pack takes of the objects `git rev-list --objects` lists for revisions in directory: each
// once and as large as it is unpacked, with what a pack adds to one that doesn't compress, and a block for the pack's
// own header, or a bundle's.
func objectBytes(directory string, revisions ...string) (int64, error) {
	objects, listError := quietGit(directory, append([]string{"rev-list", "--objects", "--no-object-names"},
		revisions...)...)
	if listError != nil {
		return 0, listError
	}
	command := exec.Command("git", "cat-file", "--batch-check=%(objectsize)")
	command.Dir = directory
	command.Stdin = bytes.NewReader(objects)
	sizes, sizesError := command.Output()
	if sizesError != nil {
		return 0, fmt.Errorf("git cat-file in %s: %w", directory, sizesError)
	}
	total, read := int64(archiveDiskBlock), 0
	for line := range strings.Lines(string(sizes)) {
		size, parseError := strconv.ParseInt(strings.TrimSpace(line), 10, 64)
		if parseError != nil {
			return 0, fmt.Errorf("git tells no size of an object in %s: %q", directory, strings.TrimSpace(line))
		}
		total += size + size/1000 + objectPackOverhead
		read++
	}
	if listed := bytes.Count(objects, []byte("\n")); read != listed {
		return 0, fmt.Errorf("git told the size of %d of %d objects in %s", read, listed, directory)
	}
	return total, nil
}

// restoredFileBytes is how large each file of checkout's restored copy is at its largest, by its path: a tracked one is
// first written as its head holds it and then as its changes leave it, and one deleted since is written before it goes.
func restoredFileBytes(checkout standingCheckout) (map[string]int64, error) {
	listed, listError := quietPaths(checkout.directory, "ls-tree", "-r", "-l", "-z", "HEAD")
	if listError != nil {
		return nil, listError
	}
	sizes := map[string]int64{}
	for _, entry := range listed {
		// A mode, a kind, an object and its size, a tab, and the path.
		described, name, _ := strings.Cut(entry, "\t")
		fields := strings.Fields(described)
		if len(fields) == 4 && fields[1] == "commit" {
			// A submodule's place, an empty folder in the copy.
			continue
		}
		size, parseError := int64(0), error(nil)
		if len(fields) == 4 {
			size, parseError = strconv.ParseInt(fields[3], 10, 64)
		}
		if len(fields) != 4 || parseError != nil {
			return nil, fmt.Errorf("git lists a file of %s as %q, with no size", checkout.directory, entry)
		}
		sizes[name] = size
	}
	for name := range checkout.reading.files {
		information, statError := os.Lstat(filepath.Join(checkout.directory, filepath.FromSlash(name)))
		if statError != nil {
			return nil, statError
		}
		sizes[name] = max(sizes[name], information.Size())
	}
	return sizes, nil
}
