package go_language

import (
	"bytes"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/go_language/bounded"
	"github.com/system-inc/cohere/internal/go_language/staticcheck_configuration"
)

// clauseFiles says where a run's Go files are, each named by where its package clause is, a `//line` directive above
// it followed, as staticcheck's config analyzer names them to find a staticcheck.conf (#ks3p7rc). The run keys every
// package of every build by it, so the files it holds are read for it once, all together, and since nearly none has a
// directive, only those that name another place are kept. A nil clauseFiles, as in a test of the inputs alone, holds
// nothing, and reads each file from disk as it is asked for.
type clauseFiles struct {
	// held is the bytes the run holds for each file (described.contents), which every package it analyzes has a file
	// among, its files in scope, a Go file or its assembly (described.hasFileInScope).
	held map[string][]byte

	// elsewhere is each held file whose clause says it is another, to that other, read once.
	elsewhere func() map[string]string
}

// newClauseFiles is held's files, read when the first is asked for, so no writer of held may write it after that: the
// run starts another at every change to the bytes it holds (pipeline.heldChanged).
func newClauseFiles(held map[string][]byte, singleThreaded bool) *clauseFiles {
	return &clauseFiles{held: held, elsewhere: sync.OnceValue(func() map[string]string {
		files := make([]string, 0, len(held))
		for file := range held {
			files = append(files, file)
		}
		named := make([]string, len(files))
		bounded.ForEach(len(files), singleThreaded, func(index int) {
			named[index] = packageClauseFile(files[index], held[files[index]])
		})
		elsewhere := map[string]string{}
		for index, file := range files {
			if named[index] != file {
				elsewhere[file] = named[index]
			}
		}
		return elsewhere
	})}
}

// configurationStarts are the directories the config analyzer may start from for a package of files, its GoFiles, with
// others, its OtherFiles, beside them, each once in their order. It starts from the first of the files a package
// compiles that is outside every build cache, named by where its package clause is, `//line` directives followed
// (staticcheck_configuration.Directory). A file that imports "C" is compiled as the cgo tool's translation in the build
// cache, whose clause names the file it was translated from, so the package's own files stand for what it compiles.
// Every file's directory is one, not the first file's alone, since which translation comes first is go list's to say:
// one more than the analyzer reads only costs a miss, and nearly every package has one.
//
// Only a package with a file the run holds is ever analyzed, one whose Go files are all out of scope for its assembly
// alone, so any other's files are taken where they are, unread: what its key says of a staticcheck.conf decides no
// finding.
func (clauses *clauseFiles) configurationStarts(files []string, others []string) []string {
	isHeld := func(file string) bool {
		_, held := clauses.held[file]
		return held
	}
	analyzed := clauses == nil || slices.ContainsFunc(files, isHeld) || slices.ContainsFunc(others, isHeld)
	var starts []string
	last := ""
	for _, file := range files {
		named := file
		if analyzed {
			named = clauses.nameOf(file)
		}
		// Nearly every file is beside the one before it, which answered for their directory.
		if rest, below := strings.CutPrefix(named, last); below && last != "" &&
			strings.LastIndexByte(rest, filepath.Separator) == 0 {
			continue
		}
		last = filepath.Dir(named)
		if !staticcheck_configuration.InBuildCache(named) && !slices.Contains(starts, last) {
			starts = append(starts, last)
		}
	}
	return starts
}

// nameOf is file as its package clause names it (packageClauseFile), and file itself when it cannot be read, which the
// load says of it.
func (clauses *clauseFiles) nameOf(file string) string {
	if clauses != nil {
		if _, isHeld := clauses.held[file]; isHeld {
			if named, isElsewhere := clauses.elsewhere()[file]; isElsewhere {
				return named
			}
			return file
		}
	}
	contents, readError := os.ReadFile(file)
	if readError != nil {
		return file
	}
	return packageClauseFile(file, contents)
}

// packageClauseFile is the file name go/token gives the package clause of file, holding contents, a `//line` directive
// above it followed, as a parser generated from a grammar names the grammar: file itself when no directive is above
// the clause, or when it holds no clause.
func packageClauseFile(file string, contents []byte) string {
	if !hasLineDirectiveAboveClause(contents) {
		return file
	}
	fileSet := token.NewFileSet()
	// Ignored: a file that does not parse to its clause has no clause to read, which is asked next.
	parsed, _ := parser.ParseFile(fileSet, file, contents, parser.PackageClauseOnly)
	if parsed == nil || !parsed.Package.IsValid() {
		return file
	}
	return fileSet.PositionFor(parsed.Package, true).Filename
}

// hasLineDirectiveAboveClause reports whether a comment above a Go file's first word opens as a `//line` or a `/*line`
// directive does. It reads those comments alone, so a file without one, nearly every file, is never parsed for it. Some
// it answers for are no directive, one indented or naming no line, which go's own scanner then says.
func hasLineDirectiveAboveClause(contents []byte) bool {
	rest := bytes.TrimPrefix(contents, []byte("\uFEFF"))
	for {
		rest = bytes.TrimLeft(rest, " \t\r\n")
		end := []byte("\n")
		switch {
		case bytes.HasPrefix(rest, []byte("//line ")), bytes.HasPrefix(rest, []byte("/*line ")):
			return true
		case bytes.HasPrefix(rest, []byte("//")):
		case bytes.HasPrefix(rest, []byte("/*")):
			end = []byte("*/")
		default:
			return false
		}
		_, after, closes := bytes.Cut(rest, end)
		if !closes {
			return false
		}
		rest = after
	}
}
