package rule

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// KeptParts is what a rule keeps of each project file from one run to the next, for a rule whose verdict on one file
// rests on an index over all of them. Read whole on every run such an index costs a check of the program, so the rule
// keeps what each file gave it, its part, and a run reads only the files whose types moved.
//
// The findings cache holds the parts and never reads one: a part is the rule's own bytes. A part counts only while the
// file's path, everything its types reach by shape, the rule's options and the running cohere are what they were, so it
// may hold anything the file's checker says of the file but a plain comment, spacing or a place in the file, which a
// shape leaves out, and nothing of this process or of where the tree sits: no address, no identifier the compiler
// numbered, no path that isn't spelled from the root (FingerprintPath).
//
// It is shared by every worker of a walk and safe for concurrent use.
type KeptParts interface {
	// Moved is every project file with no part that counts this run, the files to read.
	Moved() []*ast.SourceFile

	// Part is file's part, kept from an earlier run or by this one, and whether it has one. One that no longer counts
	// is never handed out.
	Part(file *ast.SourceFile) ([]byte, bool)

	// Keep is file's part, read this run. Empty bytes are a part: the file gives the index nothing.
	Keep(file *ast.SourceFile, part []byte)

	// Refuse says file was read and its part can't be kept: its reader panicked, or read it on a checker that doesn't
	// own it. The next run reads it again.
	Refuse(file *ast.SourceFile)

	// Outside is the one part for every file that isn't the project's, and KeepOutside keeps it. It counts while all of
	// them, and everything any file can see without importing it, are what they were.
	Outside() ([]byte, bool)
	KeepOutside(part []byte)

	// WhenJudged has the walk call questions once the rule has judged file whole, and never after a crash there. It
	// gives what judging the file asked the index, in the rule's own bytes, and the digest of what it was answered. The
	// next run replays the file's findings only while AnswerKept gives the same digest, so the digest covers each
	// question with its whole answer, nothing found included. Empty bytes say the file asked nothing, so nothing
	// another file does can change its findings. A file the rule judges and never calls this for is judged again.
	WhenJudged(file *ast.SourceFile, questions func() (asked []byte, digest [sha256.Size]byte))

	// Index is the one index join made for this program. join runs once however many workers ask, while the others
	// wait, so it reads parts and never files.
	Index(join func() KeptIndex) KeptIndex
}

// KeptIndex is what a rule joins from every file's part, in a type of its own. The method says a type is one, so
// nothing else is handed to KeptParts.Index by mistake.
type KeptIndex interface {
	JoinsKeptParts()
}
