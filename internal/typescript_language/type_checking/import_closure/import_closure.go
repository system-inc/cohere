// Package import_closure is every file some files reach through their imports, and a hash of what those files hold.
// A rule judging by a type another file declares depends on more than that file: the type's members, its supertypes
// and what its aliases name can each sit in a file it imports, or in one that file imports. So a rule's program
// fingerprint covers the closure of the files it reads (Fingerprint), never those files' text alone, which would
// replay a clean verdict after a supertype in another file changed (#d7vh72f). adamic/no-unchecked-cast also asks
// whether one module reaches another (Reaches). The files themselves are never handed out, since a caller hashing them
// could leave out where each import resolved.
//
// The walk follows what the compiler resolved each import to: an import and a re-export, one written for types alone, a
// type's `import('./a')`, a dynamic import, a `require`, a JSON module, an installed declaration file, and the JSX
// runtime a TSX file imports without writing it. It goes on out of every file it reaches, one the tsconfig doesn't name
// among them. It doesn't follow a `/// <reference>` or look for a file that augments one it reached. What those bring
// into a type is declared globally or in a `declare module`, with no import to follow, and the type fingerprint folds
// every file declaring so into the key of each rule that reads types (program.Graph.TypeFingerprints). So a rule asking
// for a closure, here or through mapped_module, declares NeedsTypeChecker, and the guard
// TestARuleReadingAnImportClosureReadsTypes refuses one that doesn't.
//
// The hash does not hold a module format, the `type` of the package.json a file is under. Flipping one can change what
// a default import of the file is, and so a mapped module's type, for a judged file whose type fingerprint holds still
// (#d7vh72f).
//
// It sits on type_checking's shelf because rule packages in three namespaces reach it, and a rule package imports only
// leaf packages (TestRulePackagesStayLeaves). It imports package rule alone of ours, so package program can import it.
// A caller declares ReadsModuleResolution and ReadsOtherFiles, since the file a rule was handed may be among those the
// walk enters, and ReadsCompilerOptions to name files from the root.
package import_closure

import (
	"bytes"
	"crypto/sha256"
	"slices"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// importingFile is one file as the walk reads it: the files its imports resolve to, and a hash of its path, its text
// and what each import resolved to.
type importingFile struct {
	imported []*ast.SourceFile
	sum      [sha256.Size]byte
}

// importingFiles holds what the walk read of one program's files, and the closure of each file Reaches was asked about.
// Many rules' fingerprints ask for closures that overlap, so each file is resolved and hashed once per program.
var importingFiles struct {
	sync.Mutex
	program  rule.ProgramIdentity
	byFile   map[*ast.SourceFile]*importingFile
	closures map[*ast.SourceFile]map[*ast.SourceFile]bool
}

// Fingerprint is a hash of everything roots' import closure holds, the roots among it whether or not any file imports
// them: each file's path from the root, its text, and what each of its imports resolved to, the file and whether the
// compiler calls it an installed package's, or nothing. So an import that starts to resolve elsewhere moves it with
// every text unchanged. The order of roots doesn't move it.
func Fingerprint(program rule.Program, roots []*ast.SourceFile) [sha256.Size]byte {
	importingFiles.Lock()
	defer importingFiles.Unlock()
	forgetOtherPrograms(program)
	files := closureOf(program, roots)
	sums := make([][sha256.Size]byte, 0, len(files))
	for file := range files {
		sums = append(sums, readImports(program, file).sum)
	}
	slices.SortFunc(sums, func(left [sha256.Size]byte, right [sha256.Size]byte) int {
		return bytes.Compare(left[:], right[:])
	})
	hash := sha256.New()
	for _, sum := range sums {
		hash.Write(sum[:])
	}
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
		closure = closureOf(program, []*ast.SourceFile{from})
		importingFiles.closures[from] = closure
	}
	return closure[to]
}

// closureOf is every file of roots and every file those import, transitively. The caller holds importingFiles' lock.
func closureOf(program rule.Program, roots []*ast.SourceFile) map[*ast.SourceFile]bool {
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
	}
	return reached
}

// forgetOtherPrograms drops what was read of any program but this one. The caller holds importingFiles' lock.
func forgetOtherPrograms(program rule.Program) {
	if importingFiles.byFile == nil || importingFiles.program != program.Identity() {
		importingFiles.program = program.Identity()
		importingFiles.byFile = map[*ast.SourceFile]*importingFile{}
		importingFiles.closures = map[*ast.SourceFile]map[*ast.SourceFile]bool{}
	}
}

// readImports is file as the walk reads it, read once per program. The caller holds importingFiles' lock.
func readImports(program rule.Program, file *ast.SourceFile) *importingFile {
	if read, found := importingFiles.byFile[file]; found {
		return read
	}
	read := &importingFile{}
	hash := sha256.New()
	hash.Write([]byte(rule.FingerprintPath(program, file.FileName().AsString())))
	hash.Write([]byte{0})
	text := sha256.Sum256([]byte(file.Text()))
	hash.Write(text[:])
	specifiers := file.Imports()
	if runtime := program.JsxRuntimeSpecifier(file); runtime != nil {
		specifiers = append(slices.Clone(specifiers), runtime)
	}
	for _, specifier := range specifiers {
		resolved := program.ResolveModule(file, specifier)
		if resolved.IsResolved() {
			hash.Write([]byte(rule.FingerprintPath(program, resolved.ResolvedFileName)))
			// Whether a target is an installed package's turns on where the tree sits, which its name leaves out.
			if resolved.IsExternalLibraryImport {
				hash.Write([]byte{1})
			}
			if target := program.GetSourceFileForResolvedModule(resolved.ResolvedFileName); target != nil {
				read.imported = append(read.imported, target)
			}
		}
		hash.Write([]byte{0})
	}
	copy(read.sum[:], hash.Sum(nil))
	importingFiles.byFile[file] = read
	return read
}
