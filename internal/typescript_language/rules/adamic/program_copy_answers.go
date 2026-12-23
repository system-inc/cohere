package adamic

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * programCopyAnswers answers one file's questions from its program's index, for the rule judging the file and for the
 * walk asking whether its findings still hold. It holds no checker, since the second has none. The index is made at the
 * first question, so a program in which no file asks one never makes it.
 */
type programCopyAnswers struct {
	program              rule.Program
	kept                 rule.KeptParts
	readEachFile         func(reads *rule.FileReads)
	componentFingerprint func(sourceFile *ast.SourceFile) [sha256.Size]byte
	packages             *packageReach
	// index is nil until the first question.
	index *copyIndex
}

// newProgramCopyAnswers answers for one file by its rule.Context: the program, what the run keeps, ReadEachFile and
// ComponentFingerprint. They are handed on without the context so each read of the program is named in the rule.
func newProgramCopyAnswers(
	program rule.Program,
	kept rule.KeptParts,
	readEachFile func(reads *rule.FileReads),
	componentFingerprint func(sourceFile *ast.SourceFile) [sha256.Size]byte,
) *programCopyAnswers {
	return &programCopyAnswers{
		program:              program,
		kept:                 kept,
		readEachFile:         readEachFile,
		componentFingerprint: componentFingerprint,
		packages:             &packageReach{program: program},
	}
}

func (answers *programCopyAnswers) joined() *copyIndex {
	if answers.index == nil {
		answers.index = copyIndexOf(answers.program, answers.kept, answers.readEachFile)
	}
	return answers.index
}

func (answers *programCopyAnswers) classesHolding(accessor string) []string {
	holding := answers.joined().flow.classes[accessor]
	names := make([]string, len(holding))
	for place, class := range holding {
		names[place] = class.name
	}
	return names
}

func (answers *programCopyAnswers) reaches(class string, keys []flowKey) bool {
	named, isFound := answers.joined().flow.named[class]
	return isFound && answers.index.flow.admits(named, keys, answers.packages)
}

func (answers *programCopyAnswers) fingerprintOf(file string) ([sha256.Size]byte, bool) {
	sourceFile := answers.joined().flow.declarations.file(answers.program, file)
	if sourceFile == nil || answers.componentFingerprint == nil {
		return [sha256.Size]byte{}, false
	}
	return answers.componentFingerprint(sourceFile), true
}

func (answers *programCopyAnswers) usesOf(name string) (allowed bool, rendering bool) {
	return answers.joined().uses.usesOf(name)
}
