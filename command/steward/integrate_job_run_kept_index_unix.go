//go:build unix

package main

import (
	"crypto/sha1"
	"io"
	"os"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// verifyKeptFile proves the file at path holds blob's bytes, and returns the stat its index entry holds, or false
// when it can't (writeCheckoutIndex). Every step is on one handle, so every stat it takes is of the bytes it read:
//
//   - The path must be a regular file, and the handle opened on it, never through a link, the one its lstat saw.
//   - A file off its blob's stamp (objectTime) is stamped by path first, as stampTreeTimes stamps one, and its handle
//     must then read the stamp, or the path names another file now. Stamped before its bytes are proven, a file that
//     turns out to differ is unproven, so the checkout writes it, and the stamp is gone with it.
//   - Its bytes are hashed as git hashes a blob between two stats of the handle, before and after the read, and the
//     file is proven only when they agree in size, both times and inode, the bytes read are the size the first said,
//     and the hash is blob's id. A stat taken once, after the read, could match bytes that changed before it (the Go
//     Square's condition on #qwm3wc2).
//   - Its change time must be at least keptRecentChange before the clock, now, read just before the first of the two
//     stats: a write in the read's own tick of a coarse clock leaves both stats alike. A file the stamp above just
//     stamped is unproven by this too, so the checkout writes it and the stamp step stamps it again.
//   - Its owner's executable bit must be the one blob's mode says, as git's core.filemode reads it.
//
// The stat returned is the one after the read: the stamp moves a file's change time, which git compares too
// (core.trustctime). between, nil in a run, is called after the read and before that stat, so a test can change the
// file there. The file is read through buffer, a worker's own.
func verifyKeptFile(
	path string,
	blob keptBlob,
	buffer []byte,
	between func(path string),
	now func() time.Time,
) (keptStat, bool) {
	var seen unix.Stat_t
	if statError := unix.Lstat(path, &seen); statError != nil || seen.Mode&unix.S_IFMT != unix.S_IFREG {
		return keptStat{}, false
	}
	// Not blocking, so a fifo swapped in after the lstat can't hold the worker; a regular file reads the same.
	file, openError := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if openError != nil {
		return keptStat{}, false
	}
	// Ignored: the file is only read.
	defer file.Close()
	opened, openedError := keptFileStat(file)
	if lstat := keptStatOf(&seen); openedError != nil || opened.mode&unix.S_IFMT != unix.S_IFREG ||
		opened.device != lstat.device || opened.inode != lstat.inode {
		return keptStat{}, false
	}
	stamp, timeError := objectTime(blob.id)
	if timeError != nil {
		return keptStat{}, false
	}
	if !keptModifiedAt(opened, stamp) {
		stamped := unix.NsecToTimespec(stamp.UnixNano())
		if changeError := unix.UtimesNanoAt(unix.AT_FDCWD, path, []unix.Timespec{stamped, stamped},
			unix.AT_SYMLINK_NOFOLLOW); changeError != nil {
			return keptStat{}, false
		}
		if restamped, restampedError := keptFileStat(file); restampedError != nil ||
			!keptModifiedAt(restamped, stamp) {
			return keptStat{}, false
		}
	}
	looked := now()
	before, beforeError := keptFileStat(file)
	if beforeError != nil {
		return keptStat{}, false
	}
	hash := sha1.New()
	hash.Write([]byte("blob " + strconv.FormatInt(before.size, 10) + "\x00"))
	// Wrapped, so the copy reads through buffer rather than the file's own WriteTo, which allocates for every file.
	read, readError := io.CopyBuffer(hash, struct{ io.Reader }{file}, buffer)
	if between != nil {
		between(path)
	}
	after, afterError := keptFileStat(file)
	if readError != nil || afterError != nil || read != before.size || after.size != before.size ||
		after.modifiedSeconds != before.modifiedSeconds || after.modifiedNanoseconds != before.modifiedNanoseconds ||
		after.changedSeconds != before.changedSeconds || after.changedNanoseconds != before.changedNanoseconds ||
		after.inode != before.inode || [sha1.Size]byte(hash.Sum(nil)) != blob.object {
		return keptStat{}, false
	}
	if !time.Unix(after.changedSeconds, after.changedNanoseconds).Before(looked.Add(-keptRecentChange)) {
		return keptStat{}, false
	}
	if executable := after.mode&0o100 != 0; executable != (blob.mode == 0o100755) {
		return keptStat{}, false
	}
	return after, true
}

// verifyKeptLink proves the symbolic link at path names blob's bytes exactly, and returns the stat its index entry
// holds, or false when it can't: an lstat before and after its target is read, which must agree in inode and change
// time, so the target read is the link's the stat describes.
func verifyKeptLink(path string, blob keptBlob) (keptStat, bool) {
	var first unix.Stat_t
	if statError := unix.Lstat(path, &first); statError != nil || first.Mode&unix.S_IFMT != unix.S_IFLNK {
		return keptStat{}, false
	}
	target, linkError := os.Readlink(path)
	if linkError != nil {
		return keptStat{}, false
	}
	var second unix.Stat_t
	if statError := unix.Lstat(path, &second); statError != nil || second.Mode&unix.S_IFMT != unix.S_IFLNK {
		return keptStat{}, false
	}
	before, after := keptStatOf(&first), keptStatOf(&second)
	if after.device != before.device || after.inode != before.inode || after.changedSeconds != before.changedSeconds ||
		after.changedNanoseconds != before.changedNanoseconds || gitBlobHash([]byte(target)) != blob.object {
		return keptStat{}, false
	}
	return after, true
}

// keptFileStat is the stat of file's handle (fstat).
func keptFileStat(file *os.File) (keptStat, error) {
	connection, connectionError := file.SyscallConn()
	if connectionError != nil {
		return keptStat{}, connectionError
	}
	var status unix.Stat_t
	var statError error
	if controlError := connection.Control(func(descriptor uintptr) {
		statError = unix.Fstat(int(descriptor), &status)
	}); controlError != nil {
		return keptStat{}, controlError
	}
	if statError != nil {
		return keptStat{}, statError
	}
	return keptStatOf(&status), nil
}

// keptStatOf is status as a keptStat, its fields as wide as each platform's, so nothing is cut until the index is
// written.
func keptStatOf(status *unix.Stat_t) keptStat {
	changedSeconds, changedNanoseconds := status.Ctim.Unix()
	modifiedSeconds, modifiedNanoseconds := status.Mtim.Unix()
	return keptStat{
		changedSeconds:      changedSeconds,
		changedNanoseconds:  changedNanoseconds,
		modifiedSeconds:     modifiedSeconds,
		modifiedNanoseconds: modifiedNanoseconds,
		device:              uint64(status.Dev),
		inode:               uint64(status.Ino),
		user:                status.Uid,
		group:               status.Gid,
		size:                status.Size,
		mode:                uint32(status.Mode),
	}
}
