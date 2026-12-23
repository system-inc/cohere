package adamic

import (
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * classDeclarations finds a class's declaration in this program from its name and its file's path, which is all a part
 * holds of it. A judged file needs the declaration of each class that reaches its copy's type, to ask its checker
 * whether the class fits. A file's candidates are named once, when the first of its classes is asked for, so a program
 * reads as many files here as declare a class that reaches some copy. It serves one program, handed in with each ask,
 * since a rule.Program is good for the file being judged alone.
 */
type classDeclarations struct {
	mutex sync.Mutex
	// files is each file of the program by its path (rule.FingerprintPath), nil until one is asked for.
	files map[string]*ast.SourceFile
	// named is, for each file read so far, by its path, each candidate class by its name.
	named map[string]map[string]*ast.Node
}

// file is the program's file at this path, nil when it holds none.
func (declarations *classDeclarations) file(program rule.Program, path string) *ast.SourceFile {
	declarations.mutex.Lock()
	defer declarations.mutex.Unlock()
	return declarations.fileLocked(program, path)
}

// fileLocked is file with the mutex held.
func (declarations *classDeclarations) fileLocked(program rule.Program, path string) *ast.SourceFile {
	if declarations.files == nil {
		sourceFiles := program.SourceFiles()
		declarations.files = make(map[string]*ast.SourceFile, len(sourceFiles))
		declarations.named = map[string]map[string]*ast.Node{}
		names := declarationNamesOf(program)
		for _, sourceFile := range sourceFiles {
			declarations.files[names.of(program, sourceFile.AsNode())] = sourceFile
		}
	}
	return declarations.files[path]
}

// of is class's declaration in program.
func (declarations *classDeclarations) of(program rule.Program, class accessorClass) *ast.Node {
	declarations.mutex.Lock()
	defer declarations.mutex.Unlock()
	sourceFile := declarations.fileLocked(program, class.file)
	named, read := declarations.named[class.file]
	if !read {
		named = map[string]*ast.Node{}
		if sourceFile != nil {
			names := declarationNamesOf(program)
			for _, candidate := range accessorCandidatesIn(sourceFile) {
				named[names.of(program, candidate)] = candidate
			}
		}
		declarations.named[class.file] = named
	}
	declaration := named[class.name]
	if declaration == nil {
		// Invariant: a class in the index was read from the file it names, so a part of another text was joined.
		panic("the copy index holds a class its file doesn't declare: " + class.name)
	}
	return declaration
}
