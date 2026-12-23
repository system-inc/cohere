package adamic

import (
	"crypto/sha256"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// copyIndex is what every file of one program says to adamic/no-prototype-member-copy, joined from their parts: the
// classes holding an accessor with the roads their values take, and how each function and const is used.
type copyIndex struct {
	flow *flowAdmissions
	uses *joinedUses
}

/*
 * copyIndexBuild is the index being made for one program: the reads that give each file its part, by the checker that
 * owns the file, so none is checked again for the index (rule.FileReads), and the index joined from them once all are
 * read. Where the run keeps parts, a file is read only when its part isn't kept already.
 *
 * A file is one of three to the run that keeps parts:
 *
 *   - the project's own, whose part is kept under all that its types can depend on, when the checker that owns the file
 *     read it. Another checker may infer a type otherwise, by the order it met the files in, so what one reads serves
 *     this run alone;
 *   - a declaration file outside the project. All of them make one part, kept whoever read them, since what it holds is
 *     declared: the classes, and no road;
 *   - a source file outside the project, one the configuration doesn't name and the project imports. It may import the
 *     project's own files, and the outside part's key holds only its text, so its part could move with no key moved. It
 *     is read on every run that needs the index.
 */
type copyIndexBuild struct {
	reads rule.FileReads

	// kept is what the run keeps, nil for one that keeps nothing. isProjects is each file it keeps a part of, and
	// isOutsideKept whether the outside part is joined already.
	kept          rule.KeptParts
	isProjects    map[*ast.SourceFile]bool
	isOutsideKept bool

	adding sync.Mutex
	joined *copyJoin
	// outside is the classes of the declaration files outside the project, on a run that keeps parts.
	outside []copyClass

	joining sync.Once
	index   *copyIndex
}

// JoinsKeptParts says the build is a rule.KeptIndex.
func (build *copyIndexBuild) JoinsKeptParts() {}

// copyIndexes holds the index for one program on a run that keeps no parts. A run that does holds it with them
// (rule.KeptParts.Index). What it holds is the names flowTypeNames gives types and declarationNames gives classes and
// functions, which every checker of the program reads alike.
var copyIndexes struct {
	sync.Mutex
	program rule.ProgramIdentity
	build   *copyIndexBuild
}

// copyIndexOf is the program's index, each file that has to be read by readEachFile, the asking file's
// rule.Context.ReadEachFile.
func copyIndexOf(
	program rule.Program,
	kept rule.KeptParts,
	readEachFile func(reads *rule.FileReads),
) *copyIndex {
	build := copyIndexBuildOf(program, kept)
	// ReadEachFile waits on every other worker, and one walking a file may ask for the index too, so nothing is held
	// here: copyIndexBuildOf has let go of its lock, and nothing up the call chain holds one. The rule's listeners
	// reach here through a question (copyQuestions), and the walk through the rule's AnswerKept.
	readEachFile(&build.reads)
	// Every file is read by now, so a worker waiting here waits only on the one joining, which waits on nobody.
	build.joining.Do(build.join)
	if build.index == nil {
		// Invariant: the join ends for any parts, so one that panicked is a bug in it, and each file that asks says so.
		panic("adamic/no-prototype-member-copy's index was never joined, since the first join of it panicked")
	}
	return build.index
}

// copyIndexBuildOf is the program's index as far as it is made, the same one for every file that asks.
func copyIndexBuildOf(program rule.Program, kept rule.KeptParts) *copyIndexBuild {
	if kept != nil {
		return kept.Index(func() rule.KeptIndex { return newCopyIndexBuild(program, kept) }).(*copyIndexBuild)
	}
	cache := &copyIndexes
	cache.Lock()
	defer cache.Unlock()
	if cache.build == nil || cache.program != program.Identity() {
		cache.program, cache.build = program.Identity(), newCopyIndexBuild(program, nil)
	}
	return cache.build
}

// newCopyIndexBuild is a program's index with each kept part in it and nothing read yet. A part whose bytes are damaged
// is read again.
func newCopyIndexBuild(program rule.Program, kept rule.KeptParts) *copyIndexBuild {
	build := &copyIndexBuild{kept: kept}
	sourceFiles := program.SourceFiles()
	// parts is each file's kept part, nil for one with none, and after them the outside's.
	parts := make([][]byte, len(sourceFiles)+1)
	if kept != nil {
		build.isProjects = make(map[*ast.SourceFile]bool, len(sourceFiles))
		for _, sourceFile := range kept.Moved() {
			build.isProjects[sourceFile] = true
		}
		for place, sourceFile := range sourceFiles {
			if encoded, isKept := kept.Part(sourceFile); isKept {
				build.isProjects[sourceFile] = true
				parts[place] = encoded
			}
		}
		if encoded, isKept := kept.Outside(); isKept {
			parts[len(sourceFiles)] = encoded
		}
	}
	build.joined = newCopyJoin(parts)
	build.isOutsideKept = build.joined.add(parts[len(sourceFiles)])
	for place, sourceFile := range sourceFiles {
		if !build.joined.add(parts[place]) && !(build.isOutsideKept && build.isOutsideDeclarations(sourceFile)) {
			build.reads.Files = append(build.reads.Files, sourceFile)
		}
	}
	build.reads.NewReader = func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile) {
		// The asking file's view of the program is good for the whole read, since that ask waits for its end.
		reading := newFlowReading(typeChecker, program)
		return func(sourceFile *ast.SourceFile) { build.add(sourceFile, reading.partOf(sourceFile)) }
	}
	return build
}

// isOutsideDeclarations is whether a file's classes go in the one part for every declaration file outside the project.
func (build *copyIndexBuild) isOutsideDeclarations(sourceFile *ast.SourceFile) bool {
	return build.kept != nil && !build.isProjects[sourceFile] && sourceFile.IsDeclarationFile
}

// add puts one file's part in the index, and in what the run keeps where it may be kept. One that may not is in this
// run's index all the same.
func (build *copyIndexBuild) add(sourceFile *ast.SourceFile, part copyPart) {
	encoded := part.encode()
	if build.isProjects[sourceFile] {
		if build.reads.ReadByOwner(sourceFile) {
			build.kept.Keep(sourceFile, encoded)
		} else {
			build.kept.Refuse(sourceFile)
		}
	}
	build.adding.Lock()
	defer build.adding.Unlock()
	if build.isOutsideDeclarations(sourceFile) {
		build.outside = append(build.outside, part.classes...)
		return
	}
	build.addRead(encoded)
}

// addRead joins a part this run read.
func (build *copyIndexBuild) addRead(encoded []byte) {
	if !build.joined.add(encoded) {
		// Invariant: these are encode's own bytes, which a join reads back whole.
		panic("adamic/no-prototype-member-copy's index can't read a part it just wrote")
	}
}

// join makes the index of every part, keeping the outside one where the run read it.
func (build *copyIndexBuild) join() {
	if build.kept != nil && !build.isOutsideKept {
		outside := outsidePart(build.outside)
		encoded := outside.encode()
		build.kept.KeepOutside(encoded)
		build.addRead(encoded)
	}
	build.index = &copyIndex{flow: build.joined.flow(), uses: build.joined.joinedUses()}
	build.index.flow.declarations = &classDeclarations{}
	build.joined, build.outside = nil, nil
}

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
