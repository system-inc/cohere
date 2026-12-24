// Package import_closure is every file some files reach through their imports, and a hash of what those files hold.
// A rule judging by a type another file declares depends on more than that file: the type's members, its supertypes
// and what its aliases name can each sit in a file it imports, or in one that file imports. So a rule's program
// fingerprint covers the closure of the files it reads (Fingerprint), never those files' text alone, which would
// replay a clean verdict after a supertype in another file changed (#d7vh72f). adamic/no-unchecked-cast also asks
// whether one module reaches another (Reaches). The files themselves are never handed out, since a caller hashing them
// could leave out where each import resolved.
//
// The walk follows what the compiler resolved each import to: an import and a re-export, one written for types alone, a
// type's `import('./a')`, a dynamic import, a `require`, a JSON module, an installed declaration file, the JSX runtime
// a TSX file imports without writing it, a module the file augments and a `/// <reference types>`. It goes on out of
// every file it reaches, one the tsconfig doesn't name among them. It doesn't follow a `/// <reference path>`. What one
// brings into a type is declared globally, with no import to follow, and the type fingerprint folds every file that
// declares a global, and all it imports, into the key of each rule that reads types (program.Graph.TypeFingerprints).
// That fingerprint shows a file that only augments modules of the project to those who see one of them alone, and a
// rule may ask of a type its judged file never imports, so the hash goes on from each file it reached to the ones that
// augment it (program_facts.Augmenting, #whk2bgh). Reaches doesn't, since it answers whether one module imports
// another. So a rule asking for a closure, here or through mapped_module, declares
// NeedsTypeChecker, and the guard TestARuleReadingAnImportClosureReadsTypes refuses one that doesn't.
//
// The hash holds each file's text, or its shape in place of the text for a rule that claims to read no more of another
// file than that (rule.TypeReachShapes, Program.FileShape), so an edit to a plain comment in one of them leaves that
// rule's fingerprint where it was.
//
// The hash holds what no text does as well, from the place the type fingerprint reads it (package program_facts): each
// file's module format and how its imports resolved, and the order the program loaded the closure's files in, to each
// other and to every file whose types all files see. Each can change a mapped module's type for a judged file that
// never imports it and whose own type fingerprint holds still (#d7vh72f).
//
// It sits on type_checking's shelf because rule packages in three namespaces reach it, and a rule package imports only
// leaf packages (TestRulePackagesStayLeaves). It imports packages rule and program_facts alone of ours, so package
// program can import it. A caller declares ReadsModuleResolution and ReadsOtherFiles, since the file a rule was handed
// may be among those the walk enters, and ReadsCompilerOptions to name files from the root.
package import_closure

import (
	"bytes"
	"crypto/sha256"
	"slices"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/program_facts"
)

// importingFile is one file as the walk reads it: the files its imports resolve to, and a hash of its module format and
// how each import resolved.
type importingFile struct {
	imported    []*ast.SourceFile
	resolutions [sha256.Size]byte
}

// importingFiles holds what the walk read of one program's files, the closure of each file Reaches was asked about, the
// hash of each file Fingerprint was asked about, and the order the program loaded its files in. Many rules'
// fingerprints ask for closures that overlap, so each file is resolved and hashed once per program.
var importingFiles struct {
	sync.Mutex
	program  rule.ProgramIdentity
	byFile   map[*ast.SourceFile]*importingFile
	closures map[*ast.SourceFile]map[*ast.SourceFile]bool
	sums     map[sumKey][sha256.Size]byte
	order    *program_facts.LoadOrder

	// augmenting is program_facts.Augmenting, nil until a hash first asks for it.
	augmenting map[tspath.PathKey][]*ast.SourceFile
}

// sumKey is a file and which of its two sums is meant: the one holding its shape, or the one holding its text.
type sumKey struct {
	file     *ast.SourceFile
	isShaped bool
}

// Fingerprint is a hash of everything roots' import closure holds, the roots among it whether or not any file imports
// them: each file's path from the root, its text or its shape (sumOf), its module format and how each of its imports
// resolved (program_facts.FileResolutions), and the order the program loaded them in. So an import that starts to
// resolve elsewhere moves it with every text unchanged. The order of roots doesn't move it.
func Fingerprint(program rule.Program, roots []*ast.SourceFile) [sha256.Size]byte {
	importingFiles.Lock()
	defer importingFiles.Unlock()
	forgetOtherPrograms(program)
	files := closureOf(program, roots, augmentingIn(program))
	order := loadOrderOf(program)
	held := order.NewFileSet()
	sums := make([][sha256.Size]byte, 0, len(files))
	for file := range files {
		sums = append(sums, sumOf(program, file))
		held.Add(order.Place(file.PathKey()))
	}
	slices.SortFunc(sums, func(left [sha256.Size]byte, right [sha256.Size]byte) int {
		return bytes.Compare(left[:], right[:])
	})
	hash := sha256.New()
	for _, sum := range sums {
		hash.Write(sum[:])
	}
	loaded := order.Of(held)
	hash.Write(loaded[:])
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}

// Reaches is whether from is to, or imports it, transitively, by where the compiler resolved each import, never by path
// text. Each file's closure is walked once per program.
func Reaches(program rule.Program, from *ast.SourceFile, to *ast.SourceFile) bool {
	importingFiles.Lock()
	defer importingFiles.Unlock()
	forgetOtherPrograms(program)
	closure, walked := importingFiles.closures[from]
	if !walked {
		closure = closureOf(program, []*ast.SourceFile{from}, nil)
		importingFiles.closures[from] = closure
	}
	return closure[to]
}

// closureOf is every file of roots, every file those import and every file augmenting says augments one, transitively.
// The caller holds importingFiles' lock.
func closureOf(
	program rule.Program,
	roots []*ast.SourceFile,
	augmenting map[tspath.PathKey][]*ast.SourceFile,
) map[*ast.SourceFile]bool {
	reached := make(map[*ast.SourceFile]bool, len(roots))
	var queue []*ast.SourceFile
	reach := func(file *ast.SourceFile) {
		if !reached[file] {
			reached[file] = true
			queue = append(queue, file)
		}
	}
	for _, root := range roots {
		reach(root)
	}
	for next := 0; next < len(queue); next++ {
		for _, imported := range readImports(program, queue[next]).imported {
			reach(imported)
		}
		for _, file := range augmenting[queue[next].PathKey()] {
			reach(file)
		}
	}
	return reached
}

// augmentingIn is the files that augment each file of program, read once per program. The caller holds
// importingFiles' lock.
func augmentingIn(program rule.Program) map[tspath.PathKey][]*ast.SourceFile {
	if importingFiles.augmenting == nil {
		importingFiles.augmenting = program.Augmentations()
	}
	return importingFiles.augmenting
}

// forgetOtherPrograms drops what was read of any program but this one. The caller holds importingFiles' lock.
func forgetOtherPrograms(program rule.Program) {
	if importingFiles.byFile == nil || importingFiles.program != program.Identity() {
		importingFiles.program = program.Identity()
		importingFiles.byFile = map[*ast.SourceFile]*importingFile{}
		importingFiles.closures = map[*ast.SourceFile]map[*ast.SourceFile]bool{}
		importingFiles.sums = map[sumKey][sha256.Size]byte{}
		importingFiles.order = nil
		importingFiles.augmenting = nil
	}
}

// readImports is file as the walk reads it, read once per program. The caller holds importingFiles' lock.
func readImports(program rule.Program, file *ast.SourceFile) *importingFile {
	if read, found := importingFiles.byFile[file]; found {
		return read
	}
	resolutions, imported := program.FileResolutions(file)
	read := &importingFile{imported: imported, resolutions: resolutions}
	importingFiles.byFile[file] = read
	return read
}

// sumOf is a hash of file's path, what the rule asking may read of it, and what readImports read of it, made once per
// program for each of the two answers: the file's shape where the program hands the rule one, and its text otherwise.
// The caller holds importingFiles' lock.
func sumOf(program rule.Program, file *ast.SourceFile) [sha256.Size]byte {
	shape, isShaped := program.FileShape(file)
	key := sumKey{file: file, isShaped: isShaped}
	if sum, found := importingFiles.sums[key]; found {
		return sum
	}
	hash := sha256.New()
	hash.Write([]byte(rule.FingerprintPath(program, file.FileName().AsString())))
	hash.Write([]byte{0})
	held := shape
	if !isShaped {
		held = file.Text()
	}
	contents := sha256.Sum256([]byte(held))
	hash.Write(contents[:])
	resolutions := readImports(program, file).resolutions
	hash.Write(resolutions[:])
	var sum [sha256.Size]byte
	copy(sum[:], hash.Sum(nil))
	importingFiles.sums[key] = sum
	return sum
}

// loadOrderOf is the order program loaded its files in, read once per program. The files every file sees the types of
// are those whose declarations the compiler merges beyond their imports, every augmenting file among them, and what
// they import. The caller holds importingFiles' lock.
func loadOrderOf(program rule.Program) *program_facts.LoadOrder {
	if importingFiles.order != nil {
		return importingFiles.order
	}
	files := program.SourceFiles()
	var beyond []*ast.SourceFile
	for _, file := range files {
		if program_facts.DeclaresBeyondItsImports(file) {
			beyond = append(beyond, file)
		}
	}
	shared := map[tspath.PathKey]bool{}
	for file := range closureOf(program, beyond, nil) {
		shared[file.PathKey()] = true
	}
	importingFiles.order = program_facts.NewLoadOrder(files, shared, func(file *ast.SourceFile) string {
		return rule.FingerprintPath(program, file.FileName().AsString())
	})
	return importingFiles.order
}
