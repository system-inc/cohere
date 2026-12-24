package rule

import (
	"fmt"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// FileReads is a read of many files through their checkers that a rule needs whole before it can judge one: an index
// of the program, made once and shared by every file the rule runs on. A rule keeps one for each program, beside
// what the read fills, and hands it to Context.ReadEachFile wherever it needs the answer.
//
// A checker that answers about a file it doesn't own checks what that file holds for itself, and the owner checks it
// again. For an index over every file that is the program checked nearly twice (#8a1cf03), so the walk has each file
// read by the checker that owns it.
type FileReads struct {
	// Files are the files to read, each once.
	Files []*ast.SourceFile

	// NewReader makes one checker's reader, called once for each checker that reads and again only where a checker
	// comes back for more. Readers of different checkers run at once, so whatever they share is theirs to guard. A
	// reader calls none of its rule's Context: it runs on other workers, between their files.
	NewReader func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile)

	// alone reads every file when no walk is there to share them out.
	alone sync.Once

	mutex    sync.Mutex
	owned    map[*ast.SourceFile]bool
	finished bool
	failure  any
}

// Begin says which of the files their own checkers will read. The walk calls it before the first is read.
func (reads *FileReads) Begin(owned map[*ast.SourceFile]bool) {
	reads.mutex.Lock()
	defer reads.mutex.Unlock()
	reads.owned = owned
}

// ReadByOwner is whether the checker that reads sourceFile is the one that owns it, for a reader that keeps what it
// read past this run. It isn't where no worker walks on the owner (a run of a few files), nor with no walk at all.
func (reads *FileReads) ReadByOwner(sourceFile *ast.SourceFile) bool {
	reads.mutex.Lock()
	defer reads.mutex.Unlock()
	return reads.owned[sourceFile]
}

// Finish says every file has been read, or that a reader panicked with failure, which is nil for none. The walk
// calls it once, and every later ask is answered from it.
func (reads *FileReads) Finish(failure any) {
	reads.mutex.Lock()
	defer reads.mutex.Unlock()
	reads.finished, reads.failure = true, failure
}

// Ended is whether the reads are over: every file read, or a reader panicked.
func (reads *FileReads) Ended() bool {
	reads.mutex.Lock()
	defer reads.mutex.Unlock()
	return reads.finished
}

// requireWhole panics when a reader did, since an index with a hole in it would answer as if the hole held nothing:
// each rule that asks crashes on its file, and the run names it.
func (reads *FileReads) requireWhole() {
	reads.mutex.Lock()
	defer reads.mutex.Unlock()
	if reads.failure == any(ErrorTypesRanOut) {
		// Invariant: only the walk fails a read with this, and it contains every panic of the rules it runs, so the
		// rule that waits ends on its file in these words and nothing else stops.
		panic(ErrorTypesRanOut)
	}
	if reads.failure != nil {
		// Invariant: a reader reads any file the compiler parsed, so one that panicked is a bug in its rule.
		panic(fmt.Sprintf("a read of the program's files this rule waits on panicked: %v", reads.failure))
	}
}
