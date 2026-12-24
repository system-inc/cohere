package program

import (
	"math"
	"os"
	"path/filepath"
	"time"
)

// RunStart is what a run knew of its place before it read any input: the time its inputs must not have changed since,
// and the folders on the way to its project.
type RunStart struct {
	// Clock is when the run began reading, as the filesystem stamps time (FilesystemClock).
	Clock time.Time
	// folders is each folder on the way to the project, the project's own among them, by its path free of links. One
	// that has gained something by the time the run ends may be told from one put there since (stepsPlacedSince).
	folders map[string]folderIdentity
}

// folderIdentity is which folder is at a path: its inode on its device. The device counts, since the top folder of
// every file system of a kind has the same inode, and a disk mounted in another's place mid-run is another folder.
type folderIdentity struct {
	device uint64
	inode  uint64
}

// folderIdentityOf is the identity of the folder whose stat is information and whose inode is inode. A platform that
// gives an inode and no device, as Windows does here, is asked for the inode alone.
func folderIdentityOf(information os.FileInfo, inode uint64) folderIdentity {
	identity, _ := identityFromInformation(information)
	return folderIdentity{device: identity.device, inode: inode}
}

// NewRunStart is the start of a run whose clock is clock and whose project is directory, an absolute path, taken before
// the run reads any input.
func NewRunStart(clock time.Time, directory string) RunStart {
	start := RunStart{Clock: clock, folders: map[string]folderIdentity{}}
	// Nothing is after this time, so the walk goes all the way whatever moved a moment ago.
	walk := pathWalk{since: math.MaxInt64, reached: map[string]pathStep{}, passed: start.folders}
	walk.reach(filepath.Clean(directory))
	return start
}

// onlyGained is whether the folder at path, both of whose times may have moved since the run began, is the one that was
// there then and has only gained or lost entries since. information, changed and inode are its stat, and holdingDevice
// is the device of the folder holding it. See stepsPlacedSince for the moves it can't tell.
func (start RunStart) onlyGained(
	path string,
	information os.FileInfo,
	changed int64,
	inode uint64,
	holdingDevice uint64,
) bool {
	// A link made where a folder was deleted can be given the folder's inode, and its two times are equal too.
	if !information.IsDir() || inode == 0 || information.ModTime().UnixNano() != changed {
		return false
	}
	// The top folder of a mounted file system is never let through: one mounted after another has left can be given its
	// device number as well as its inode.
	identity := folderIdentityOf(information, inode)
	return identity.device == holdingDevice && identity == start.folders[path]
}
