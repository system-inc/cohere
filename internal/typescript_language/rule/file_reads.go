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
	finished bool
	failure  any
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
	if reads.failure != nil {
		// Invariant: a reader reads any file the compiler parsed, so one that panicked is a bug in its rule.
		panic(fmt.Sprintf("a read of the program's files this rule waits on panicked: %v", reads.failure))
	}
}

// ReadEachFile returns once every file of reads has been read, each by the checker that owns it. Files already read
// are not read again, so a rule calls it on every ask.
//
// The asking worker reads its own checker's files, then waits while the others read theirs, each at the end of the
// file it is on. So the caller must hold nothing another worker can wait on while it walks a file: no lock, and no
// sync.Once or cache fill it is inside of. A worker blocked on one never reaches the end of its file.
//
// Without a walk (a test harness, --explain) every file is read through this file's checker. The rule must declare
// NeedsTypeChecker.
func (ruleContext Context) ReadEachFile(reads *FileReads) {
	defer reads.requireWhole()
	if reads.Ended() {
		return
	}
	if ruleContext.TypeChecker == nil {
		// Invariant: a rule that reads through checkers declares NeedsTypeChecker, so it always holds one.
		panic("ReadEachFile was called by a rule with no checker; declare NeedsTypeChecker")
	}
	if ruleContext.ReadFiles != nil {
		ruleContext.ReadFiles(reads)
	} else {
		reads.alone.Do(func() {
			var failure any
			defer func() { reads.Finish(failure) }()
			defer func() { failure = recover() }()
			read := reads.NewReader(ruleContext.TypeChecker)
			for _, sourceFile := range reads.Files {
				read(sourceFile)
			}
		})
	}
}
