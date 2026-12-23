package global_rename

import (
	"errors"
	"go/ast"
	"go/token"
	"io/fs"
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
	// files describes each file whose identifiers were read, by its relative name.
	files map[string]*outsideFile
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
	// links holds, by the real path of a Go file or a folder, each link under the root that leads to it.
	links map[string][]string
	// unread is the first folder or file under the root that could not be read, with why, or "".
	unread string
}

// noteUnread keeps the first thing the walk could not read: what it holds could name anything. A link to nothing holds
// nothing.
func (outside *outsideFiles) noteUnread(relative string, cause error) {
	if outside.unread == "" && !errors.Is(cause, fs.ErrNotExist) {
		outside.unread = relative + " could not be read"
	}
}

// addSymbol records that symbol is named, as clause says.
func (outside *outsideFiles) addSymbol(symbol string, clause string) {
	for _, word := range identifierWords(symbol) {
		outside.symbols[word] = append(outside.symbols[word], symbolUse{symbol: symbol, clause: clause})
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
				outside.addSymbol(fields[2], "the target of "+where)
			}
		}
	}
}
