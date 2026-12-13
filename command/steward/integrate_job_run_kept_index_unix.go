//go:build unix

package main

import (
	"crypto/sha1"
	"io"
	"os"
	"runtime"
	"strconv"
	"syscall"
	"time"

	treestamp "github.com/system-inc/steward-go/source/tree"
	"golang.org/x/sys/unix"
)

// verifyKeptFile proves the file named name in root, its directory's root (keptRoots), holds blob's bytes, and returns
// the stat its index entry holds, or false when it can't (writeCheckoutIndex). Every step is on one handle, opened
// through root, so every stat it takes is of the bytes it read, and nothing it reads or stamps can be outside the
// directory root held when the proof began, whatever is swapped above it since:
//
//   - The name must be a regular file, and the handle opened on it, never through a link, the one its lstat saw
//     (openKeptFile).
//   - A file off its blob's stamp (treestamp.ObjectTime) is stamped through its handle first (stampKeptHandle), and the
//     handle must then read the stamp. Stamped before its bytes are proven, a file that turns out to differ is
//     unproven, so the checkout writes it, and the stamp is gone with it.
//   - Its bytes are hashed, its change time must not be recent and its executable bit must be blob's (hashKeptHandle).
//
// The first of the hash's two stats is the last one taken before it, the open's, or the one after the stamp when the
// file was stamped: nothing is done to the file between that stat and the read, so a stat of its own would read the
// same, and the hash spares it, one fstat of every file the proof reads. The clock the recency refusal reads is read
// before the lstat, so before whichever stat is the first.
//
// The stat returned is the one after the read: the stamp moves a file's change time, which git compares too
// (core.trustctime), so the stamp comes before the hash here. A file the stamp just stamped is unproven by the recency
// refusal, so the checkout writes it and the stamp after the checkout stamps it (confirmKeptFile). between, nil in a
// run, is called with the file's path after the read and before the stat after it, so a test can change the file
// there. The file is read through buffer, a worker's own.
func verifyKeptFile(
	root *os.Root,
	name string,
	blob keptBlob,
	buffer []byte,
	between func(path string),
	now func() time.Time,
) (keptStat, bool) {
	looked := now()
	file, opened, openedSame := openKeptFile(root, name)
	if !openedSame {
		return keptStat{}, false
	}
	// Ignored: the file is only read and stamped.
	defer file.Close()
	stamp, timeError := treestamp.ObjectTime(blob.id)
	if timeError != nil {
		return keptStat{}, false
	}
	before := opened
	if !keptModifiedAt(opened, stamp) {
		if changeError := stampKeptHandle(file, stamp); changeError != nil {
			return keptStat{}, false
		}
		restamped, restampedError := keptFileStat(file)
		if restampedError != nil || !keptModifiedAt(restamped, stamp) {
			return keptStat{}, false
		}
		before = restamped
	}
	return hashKeptHandle(file, before, looked, blob, buffer, between, false)
}

// confirmKeptFile proves the file named name in root, its directory's root, one the checkout wrote, holds blob's bytes,
// stamping it before its hash, as verifyKeptFile does, so a write landing after the hash is never stamped over: its
// modification time moves off the stamp, which no write lands at, so Go's test cache reads the file as changed. A
// write landing between the stamp and the read moves it too, and the hash's stats, the first of them the one after the
// stamp, must agree with each other and so with the stamp, or the file misses. Its handle is opened as verifyKeptFile
// opens one (openKeptFile), the clock read before the lstat, and a file off its stamp is stamped through the handle
// (stampKeptHandle), which must then read the stamp. A file that turns out to differ has been stamped, and every miss
// is a doubt the tree is copied afresh for, so the stamp goes with it.
//
// The recency refusal reads the open's stat, the file as the checkout left it, since the stamp moves its change time
// to now, and is passed over when recentWaived says so. The hash's own refusal is passed over: the stamp holds what it
// would, a write in the read's tick moving the modification time off the stamp. hashed, nil in a run, is called with
// the file's path once its hash is done, so a test can write it there.
func confirmKeptFile(
	root *os.Root,
	name string,
	blob keptBlob,
	buffer []byte,
	between func(path string),
	hashed func(path string),
	now func() time.Time,
	recentWaived bool,
) bool {
	looked := now()
	file, opened, openedSame := openKeptFile(root, name)
	if !openedSame {
		return false
	}
	// Ignored: the file is only read and stamped.
	defer file.Close()
	stamp, timeError := treestamp.ObjectTime(blob.id)
	if timeError != nil || !recentWaived && !keptChangedBefore(opened, looked) {
		return false
	}
	before := opened
	if !keptModifiedAt(opened, stamp) {
		if stampError := stampKeptHandle(file, stamp); stampError != nil {
			return false
		}
		stamped, statError := keptFileStat(file)
		if statError != nil || !keptModifiedAt(stamped, stamp) {
			return false
		}
		before = stamped
	}
	_, proven := hashKeptHandle(file, before, looked, blob, buffer, between, true)
	if hashed != nil {
		hashed(file.Name())
	}
	return proven
}

// openKeptFile opens the regular file named name in root, its directory's root, to be proven, never through a link,
// and returns its handle and the handle's stat, or false when name is no regular file or the handle isn't the file
// the lstat before it saw. Both go through root by name alone, one element, so neither can reach past the directory
// root holds. Root's open adds `O_NOFOLLOW` itself, the flag here only saying so, and a link at name it reads and
// follows while it stays inside root; what refuses a link swapped in after the lstat is the handle's device and inode,
// which must be the lstat's.
func openKeptFile(root *os.Root, name string) (*os.File, keptStat, bool) {
	information, statError := root.Lstat(name)
	if statError != nil || !information.Mode().IsRegular() {
		return nil, keptStat{}, false
	}
	seen, isStat := information.Sys().(*syscall.Stat_t)
	if !isStat {
		return nil, keptStat{}, false
	}
	// Not blocking, so a fifo swapped in after the lstat can't hold the worker; a regular file reads the same.
	file, openError := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if openError != nil {
		return nil, keptStat{}, false
	}
	opened, openedError := keptFileStat(file)
	if openedError != nil || opened.mode&unix.S_IFMT != unix.S_IFREG || opened.device != uint64(seen.Dev) ||
		opened.inode != uint64(seen.Ino) {
		// Ignored: the file was only opened.
		_ = file.Close()
		return nil, keptStat{}, false
	}
	return file, opened, true
}

// hashKeptHandle proves file, a handle openKeptFile opened, holds blob's bytes, and returns its stat after the read,
// or false. before is the handle's last stat, taken after anything its caller did to the file, so it reads the file as
// the read finds it, and looked the clock, read before that stat:
//
//   - Its bytes are hashed as git hashes a blob between two stats of the handle, before and after the read, and the
//     file is proven only when they agree in size, both times and inode, the bytes read are the size the first said,
//     and the hash is blob's id. A stat taken once, after the read, could match bytes that changed before it (the Go
//     Square's condition on #qwm3wc2).
//   - Its change time must be at least keptRecentChange before looked (keptChangedBefore): a write in the read's own
//     tick of a coarse clock leaves both stats alike, and one landing after looked was read moves the change time past
//     it. recentWaived passes over this alone, true only in the stamp after the checkout (confirmKeptFile), whose stamp
//     before the hash holds what it would.
//   - Its owner's executable bit must be the one blob's mode says, as git's core.filemode reads it.
//
// between, nil in a run, is called with the file's path after the read and before the stat after it.
func hashKeptHandle(
	file *os.File,
	before keptStat,
	looked time.Time,
	blob keptBlob,
	buffer []byte,
	between func(path string),
	recentWaived bool,
) (keptStat, bool) {
	hash := sha1.New()
	hash.Write([]byte("blob " + strconv.FormatInt(before.size, 10) + "\x00"))
	// Wrapped, so the copy reads through buffer rather than the file's own WriteTo, which allocates for every file.
	read, readError := io.CopyBuffer(hash, struct{ io.Reader }{file}, buffer)
	if between != nil {
		between(file.Name())
	}
	after, afterError := keptFileStat(file)
	if readError != nil || afterError != nil || read != before.size || after.size != before.size ||
		after.modifiedSeconds != before.modifiedSeconds || after.modifiedNanoseconds != before.modifiedNanoseconds ||
		after.changedSeconds != before.changedSeconds || after.changedNanoseconds != before.changedNanoseconds ||
		after.inode != before.inode || [sha1.Size]byte(hash.Sum(nil)) != blob.object {
		return keptStat{}, false
	}
	if !recentWaived && !keptChangedBefore(after, looked) {
		return keptStat{}, false
	}
	if executable := after.mode&0o100 != 0; executable != (blob.mode == 0o100755) {
		return keptStat{}, false
	}
	return after, true
}

// keptChangedBefore says whether stat's change time is at least keptRecentChange before looked, the recency refusal's
// test.
func keptChangedBefore(stat keptStat, looked time.Time) bool {
	return time.Unix(stat.changedSeconds, stat.changedNanoseconds).Before(looked.Add(-keptRecentChange))
}

// stampKeptHandle gives the file file's handle holds its stamp as its modification and access times, to the nanosecond,
// through the handle's own name in the kernel's descriptor directory (keptDescriptorDirectory), which names the open
// file whatever now stands at its path. Futimes takes only microseconds, and a stamp is nanoseconds. That a stamp
// through /dev/fd/N lands on the open file on the Mac, to the nanosecond, is what two tests read there:
// TestAFileRewrittenAfterTheCheckoutHasTheTreeCopiedAfresh's file left alone is at its blob's stamp after the stamp,
// and TestAKeptTreeMovesOntoTheNextMerge's changed.txt, which the checkout wrote, carries its new blob's stamp; and
// this function's own fstat after the stamp must read it, or the file is a miss.
func stampKeptHandle(file *os.File, stamp time.Time) error {
	connection, connectionError := file.SyscallConn()
	if connectionError != nil {
		return connectionError
	}
	stamped := unix.NsecToTimespec(stamp.UnixNano())
	var stampError error
	if controlError := connection.Control(func(descriptor uintptr) {
		stampError = unix.UtimesNano(keptDescriptorDirectory()+strconv.FormatUint(uint64(descriptor), 10),
			[]unix.Timespec{stamped, stamped})
	}); controlError != nil {
		return controlError
	}
	return stampError
}

// keptDescriptorDirectory is where the kernel names this process's open descriptors: Linux's /proc/self/fd, whose
// entries resolve to the open file as x/sys's own Futimes there uses them, and /dev/fd on the Mac and the BSDs.
func keptDescriptorDirectory() string {
	if runtime.GOOS == "linux" {
		return "/proc/self/fd/"
	}
	return "/dev/fd/"
}

// keptChangedAt is the change time of the path, by lstat, or false when it can't be read: what the stamp after the
// checkout waits on before it hashes with the recency refusal on (stampSettledFiles).
func keptChangedAt(path string) (time.Time, bool) {
	var status unix.Stat_t
	if statError := unix.Lstat(path, &status); statError != nil {
		return time.Time{}, false
	}
	kept := keptStatOf(&status)
	return time.Unix(kept.changedSeconds, kept.changedNanoseconds), true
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
