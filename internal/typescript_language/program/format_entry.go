package program

import (
	"os"
	"time"
)

// FormatEntry is one file's format status: Sum is the SHA-256 of a text the formatter left unchanged under the options
// Options fingerprints, and the rest is the file's signature when its bytes last matched Sum, all of it zero for a file
// not signed yet.
//
// A signature is what a stat gives, so an unchanged file is a stat rather than a read. Size and modification time alone
// are not enough: `cp -p`, `rsync -t` and `touch -r` put other bytes under the ones a file had. Nothing puts back a
// change time. Where a platform gives neither it nor an inode (changeTimeAndInode), a file is known by the other two.
type FormatEntry struct {
	Sum                 string
	Options             string
	Size                int64
	ModifiedNanoseconds int64
	ChangedNanoseconds  int64
	Inode               uint64
}

// Signed is entry with the signature of the file at path, whose stat is information.
func (entry FormatEntry) Signed(path string, information os.FileInfo) FormatEntry {
	entry.Size = information.Size()
	entry.ModifiedNanoseconds = information.ModTime().UnixNano()
	entry.ChangedNanoseconds, entry.Inode = changeTimeAndInode(path, information)
	return entry
}

// IsSignedAs is whether entry was signed, and with the signature the file at path has now, whose stat is information.
func (entry FormatEntry) IsSignedAs(path string, information os.FileInfo) bool {
	// Size and time first, since a change time costs an open on Windows.
	return entry.ModifiedNanoseconds != 0 && entry.Size == information.Size() &&
		entry.ModifiedNanoseconds == information.ModTime().UnixNano() && entry == entry.Signed(path, information)
}

// LastMoved is the later of a signed entry's two times.
func (entry FormatEntry) LastMoved() time.Time {
	return time.Unix(0, max(entry.ModifiedNanoseconds, entry.ChangedNanoseconds))
}
