package rule

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/vfs"
)

// PathKinds is what can be at a path, as a set: nothing, a file, a directory, or more than one of them while no answer
// has told them apart.
type PathKinds uint8

const (
	NothingThere PathKinds = 1 << iota
	FileThere
	DirectoryThere

	anythingThere = NothingThere | FileThere | DirectoryThere
)

// PathKindOf is what is at a path that found was said of: nothing when it is nil.
func PathKindOf(found vfs.FileInfo) PathKinds {
	switch {
	case found == nil:
		return NothingThere
	case found.IsDir():
		return DirectoryThere
	default:
		return FileThere
	}
}

// FileRead is one path a reader asked the file system about, and every answer it was given.
//
// Absence is recorded as carefully as presence: a design system that looked for an entry point and did
// not find it depends on that file staying absent, since creating it changes the design system.
//
// The answers are kept so that a cache hashing the path afterwards can tell that what it hashes is what its reader was
// told, and decline to record a path that moved in between (#nc01k2q). A file's size and time aren't among them, since
// a save can leave both as they were.
type FileRead struct {
	Path string

	// Kinds is what was there, going by every answer: "no file" leaves nothing and a directory. It is empty when no one
	// thing at the path gives every answer, because it changed while it was asked about, or because it was asked
	// something that these fields don't hold.
	Kinds PathKinds

	// IsRead is whether a reader asked for the file's text, and Text the hash of what it was given (HashReadText), zero
	// where it was given none.
	IsRead bool
	Text   [sha256.Size]byte
}

// HashReadText is FileRead.Text for a file whose reader was given text.
func HashReadText(text string) [sha256.Size]byte {
	return sha256.Sum256([]byte(text))
}
