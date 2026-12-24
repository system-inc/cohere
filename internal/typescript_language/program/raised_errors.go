package program

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// raisedErrors is how many of one checker's errors say it gave up on a question (givenUpCodes), kept from one reading
// to the next.
//
// A checker is asked for it at every call into a rule, and in a file whose errors nobody hears, each call can raise new
// ones. So a reading looks only at the errors of a file that has new ones. Reading the whole list each time, which the
// compiler hands out sorted, cost a project of 3,000 such files thirty times its run (#yt7tswg).
//
// It is read and kept under its checker's lock, as whatever raises an error is. It asks the checker nothing.
type raisedErrors struct {
	typeChecker *checker.Checker

	// held is how many errors the checker held when they were last read, and givenUp how many of them said it had given
	// up on a question.
	held    int
	givenUp int
	// byFile is the same of each file's errors, and inNoFile of those in none.
	byFile   map[tspath.PathKey]raisedInFile
	inNoFile raisedInFile
	// latest is the file the last new error was found in, looked at early for the next, and empty before there is one.
	latest tspath.PathKey

	// wasSpent is whether a rule's question ever spent its allowance on this checker (questionAllowance.isSpent).
	wasSpent bool
}

// raisedInFile is how many errors one file had when they were last read, and how many of them said the checker had
// given up on a question.
type raisedInFile struct {
	held    int
	givenUp int
}

// read counts what was raised since the last reading. An error is most often in sourceFile, the file being asked about,
// or where the last was, so those are looked at before the rest.
func (raised *raisedErrors) read(sourceFile *ast.SourceFile) {
	errors := checker.DiagnosticsOfChecker(raised.typeChecker)
	if ast.CountOfDiagnosticsCollection(errors) != raised.held {
		raised.readFrom(errors, sourceFile.PathKey())
	}
}

// readFrom is read of errors, the checker's, with the path of the file to look at first.
func (raised *raisedErrors) readFrom(errors *ast.DiagnosticsCollection, first tspath.PathKey) {
	unread := ast.CountOfDiagnosticsCollection(errors) - raised.held
	if unread == 0 {
		return
	}
	raised.held += unread
	inFiles := ast.FileDiagnosticsOfDiagnosticsCollection(errors)
	unread -= raised.readFile(first, inFiles[first])
	if unread > 0 && raised.latest != "" {
		unread -= raised.readFile(raised.latest, inFiles[raised.latest])
	}
	if unread > 0 {
		inNoFile, found := raised.countAgain(raised.inNoFile, ast.NonFileDiagnosticsOfDiagnosticsCollection(errors))
		raised.inNoFile = inNoFile
		unread -= found
	}
	for path, inFile := range inFiles {
		if unread == 0 {
			return
		}
		if found := raised.readFile(path, inFile); found > 0 {
			unread -= found
			raised.latest = path
		}
	}
}

// readFile counts one file's errors again if it has more than when it was last read, and says how many more.
func (raised *raisedErrors) readFile(path tspath.PathKey, errors []*ast.Diagnostic) int {
	now, found := raised.countAgain(raised.byFile[path], errors)
	if found > 0 {
		raised.byFile[path] = now
	}
	return found
}

// countAgain is what errors come to where they came to before at the last reading, and how many are new. The compiler
// sorts a file's errors when it is asked for them, so the new ones aren't always the last.
func (raised *raisedErrors) countAgain(before raisedInFile, errors []*ast.Diagnostic) (now raisedInFile, found int) {
	if len(errors) == before.held {
		return before, 0
	}
	now.held = len(errors)
	for _, diagnostic := range errors {
		if givenUpCodes[diagnostic.Code()] {
			now.givenUp++
		}
	}
	raised.givenUp += now.givenUp - before.givenUp
	return now, now.held - before.held
}

// givenUpOf is each of a checker's errors that says it gave up on a question, in no order.
func givenUpOf(errors *ast.DiagnosticsCollection) []*ast.Diagnostic {
	var givenUp []*ast.Diagnostic
	keep := func(inFile []*ast.Diagnostic) {
		for _, diagnostic := range inFile {
			if givenUpCodes[diagnostic.Code()] {
				givenUp = append(givenUp, diagnostic)
			}
		}
	}
	keep(ast.NonFileDiagnosticsOfDiagnosticsCollection(errors))
	for _, inFile := range ast.FileDiagnosticsOfDiagnosticsCollection(errors) {
		keep(inFile)
	}
	return slices.Clip(givenUp)
}
