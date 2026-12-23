package global_rename

import (
	"errors"
	"go/ast"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// outsideFiles is what the Go files the load does not type-check can name. A file excluded by a build
// constraint (a _windows.go file, a //go:build tag) belongs to a loaded package yet is never checked, so any
// identifier in it may name a declaration a rename would move; so may a file outside every package (testdata,
// the compiler submodule) that imports a workspace package.
type outsideFiles struct {
	// names maps an identifier name to the files outside the load that spell it, relative to the root. A
	// selector on a package the file imports from outside the workspace, `runtime.GOOS`, spells that package's
	// name, not ours, and is not counted.
	names map[string][]string
	// files describes each file whose identifiers were read, by its relative name, and ordered is those names in order.
	files   map[string]*outsideFile
	ordered []string
	// fileSet positions the files read.
	fileSet *token.FileSet
	// seenFrom maps a workspace package path to a file outside the load that imports it, directly or through
	// other workspace packages, when that file's identifiers were not read.
	seenFrom map[string]string
	// direct maps a workspace package path to a file that imports it itself, among those seenFrom tells of.
	direct map[string]string
	// scanned counts the files read.
	scanned int
	// assembly holds the assembly files under the root, by folder.
	assembly map[string][]*assemblyFile
	// directed says which directive names a declaration of its own file's package, in the files the load holds too, by
	// the package's seerKey and the name.
	directed map[string]string
	// generated says which //go:generate directive spells each word, in the files the load holds too.
	generated map[string]string
	// symbols holds each symbol a directive or assembly names, in the files the load holds too, by every word of it.
	symbols map[string][]symbolUse
	// examples says which Example function's name refers to each declaration, which go vet checks, in the files the
	// load holds too, by the declaration's folder and its name.
	examples map[string]string
	// links holds, by the real path of a Go file or a folder, each link under the root that leads to it.
	links map[string][]string
	// resolved holds the real path of each file asked about.
	resolved map[string]string
	// unread is the first folder or file under the root that could not be read, with why, or "".
	unread string
}

func newOutsideFiles() *outsideFiles {
	return &outsideFiles{
		names:     map[string][]string{},
		files:     map[string]*outsideFile{},
		fileSet:   token.NewFileSet(),
		seenFrom:  map[string]string{},
		direct:    map[string]string{},
		assembly:  map[string][]*assemblyFile{},
		directed:  map[string]string{},
		generated: map[string]string{},
		symbols:   map[string][]symbolUse{},
		examples:  map[string]string{},
		links:     map[string][]string{},
		resolved:  map[string]string{},
	}
}

// index orders the files, records what names each spells, and finds each that declares a struct whose methods are its
// own and one's it embeds, whichever file of the package declares them.
func (outside *outsideFiles) index() {
	outside.ordered = slices.Sorted(maps.Keys(outside.files))
	receivers := map[string]bool{}
	for _, relative := range outside.ordered {
		file := outside.files[relative]
		for name := range file.spellings {
			outside.names[name] = append(outside.names[name], relative)
		}
		for name := range file.receivers {
			receivers[seerKey(file.directory, file.packageName)+"\x00"+name] = true
		}
	}
	for _, file := range outside.files {
		for name, isEmbedding := range file.embedding {
			file.isJoining = file.isJoining ||
				isEmbedding && receivers[seerKey(file.directory, file.packageName)+"\x00"+name]
		}
	}
}

// addAssembly reads the assembly file at filename.
func (outside *outsideFiles) addAssembly(filename string, relative string) {
	assembly, readError := readAssembly(filename, relative)
	if readError != nil {
		outside.noteUnread(relative, readError)
		return
	}
	directory := filepath.Dir(filename)
	outside.assembly[directory] = append(outside.assembly[directory], assembly)
	for _, symbol := range assembly.symbols {
		outside.addSymbol(symbol, classOutside, "named in "+relative+", and nothing type-checks assembly")
	}
}

// addExamples records what the Example functions of a test file refer to.
func (outside *outsideFiles) addExamples(file *ast.File, filename string) {
	if !strings.HasSuffix(filename, "_test.go") {
		return
	}
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Recv != nil || !isExampleName(function.Name.Name) {
			continue
		}
		for _, part := range strings.Split(strings.TrimPrefix(function.Name.Name, "Example"), "_") {
			if part != "" {
				outside.examples[filepath.Dir(filename)+"\x00"+part] = "named by the example function " +
					function.Name.Name + ", which go vet checks against the package"
			}
		}
	}
}

// realPath is filename with every link in it followed.
func (outside *outsideFiles) realPath(filename string) (string, error) {
	if known := outside.resolved[filename]; known != "" {
		return known, nil
	}
	target, resolveError := filepath.EvalSymlinks(filename)
	if resolveError != nil {
		return "", resolveError
	}
	outside.resolved[filename] = target
	return target, nil
}

// noteUnread keeps the first thing the walk could not read: what it holds could name anything. A link to nothing holds
// nothing.
func (outside *outsideFiles) noteUnread(relative string, cause error) {
	if outside.unread == "" && !errors.Is(cause, fs.ErrNotExist) {
		outside.unread = relative + " could not be read"
	}
}

// addSymbol records that symbol is named, as clause says, for a refusal of class.
func (outside *outsideFiles) addSymbol(symbol string, class string, clause string) {
	for _, word := range identifierWords(symbol) {
		outside.symbols[word] = append(outside.symbols[word], symbolUse{symbol: symbol, class: class, clause: clause})
	}
}

// addDirectives records what the directives of file, in directory, name: the declaration of its own a //go:linkname or
// a cgo //export is for, the symbol the first links it to, and each word a //go:generate hands its generator.
func (outside *outsideFiles) addDirectives(file *ast.File, relative string, directory string) {
	for _, group := range file.Comments {
		for _, comment := range group.List {
			fields := strings.Fields(comment.Text)
			if len(fields) < 2 || !slices.Contains([]string{"//go:linkname", "//export", "//go:generate"}, fields[0]) {
				continue
			}
			where := "a " + fields[0] + " directive at " + relative
			own := seerKey(directory, file.Name.Name) + "\x00"
			if fields[0] == "//go:generate" {
				for _, word := range identifierWords(comment.Text) {
					outside.directed[own+word], outside.generated[word] = "named by "+where, "named by "+where
				}
				continue
			}
			outside.directed[own+fields[1]] = "named by " + where
			if fields[0] == "//go:linkname" && len(fields) > 2 {
				outside.addSymbol(fields[2], classDirective, "the target of "+where)
			}
		}
	}
}
