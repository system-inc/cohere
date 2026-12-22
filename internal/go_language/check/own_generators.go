package check

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/disk_reads"
)

// generatorWords is what a generated file's header says wrote it: the words between `// Code generated ` and
// ` DO NOT EDIT.` on the first line before the package clause that holds both, read exactly as go/ast.IsGenerated
// reads the header, which keeps them to itself. It is empty for a file that is not generated.
func generatorWords(file *ast.File) string {
	for _, group := range file.Comments {
		for _, comment := range group.List {
			// The groups are in order of position, so every later comment is past the clause too.
			if comment.Pos() > file.Package {
				return ""
			}
			for line := range strings.SplitSeq(comment.Text, "\n") {
				if rest, isHeader := strings.CutPrefix(line, "// Code generated "); isHeader {
					if words, closes := strings.CutSuffix(rest, " DO NOT EDIT."); closes {
						return words
					}
				}
			}
		}
	}
	return ""
}

// generatorName is the generator generator words name, `by <name>` with a leading `go run ./` dropped and the
// punctuation that closes the sentence trimmed, as `by internal/types/tools/generate_shims.` names
// internal/types/tools/generate_shims, `by go run ./internal/documentation_data/tools/generate.` names
// internal/documentation_data/tools/generate and `by generate_symbols from GOROOT/api` names generate_symbols. Words
// that do not open with `by`, as `from typescript-eslint v8.71.0's tests` do, name none.
func generatorName(words string) (string, bool) {
	rest, isBy := strings.CutPrefix(words, "by ")
	if !isBy {
		return "", false
	}
	rest = strings.TrimPrefix(rest, "go run ")
	name, _, _ := strings.Cut(rest, " ")
	name = strings.TrimPrefix(strings.TrimRight(name, ".;,"), "./")
	return name, name != ""
}

// ownGenerators judges, for one run, whether a generated file was written by a generator of the run's own (#fbvjw2m):
// one whose header names a directory inside root holding a main package. Our own rules are judged in such a file, since
// its cure is the generator, which is ours to change; a file whose header names a third party's tool (goyacc, stringer,
// cmd/cgo), says it in prose ("by hand for the parity tests"), or names a tool the root does not hold, is withheld and
// counted, as every generated file was before, so a name that cannot be resolved fails toward withholding.
//
// A name with a slash is read as a path from root. A bare name is looked for as tools/<name> in the generated file's
// directory and each above it up to the root of the file's own module, where our generators sit beside what they
// write: internal/format/doc/tools/generate_string_width writes internal/format/doc. The walk never leaves the file's
// module, since a third party's module copied inside root keeps its tools beside it: typescript-go's
// tsc/internal/ls/lsutil/userpreferences_generated.go names gen-preferences, which typescript-go's own tools module
// holds as tools/gen-preferences, one directory above the tsc module, and that is Microsoft's generator, not ours.
//
// Either way the generator is ours only in the generated file's own repository, and never below a `vendor`
// directory: a directory below root holding a `.git`, a checked-out submodule or a clone, is a repository of its own
// (project.InRepositoryOfItsOwn), and its generators are its own. A path naming a module of root's own reaches across
// modules, as internal/types/tools/generate_shims, in the root module, writes libraries/typescript_shim/ast, a
// module of its own in the same repository. A directory, or a Go file in it, that a symbolic link takes out of root
// is not ours, however its path reads.
//
// What no directory marks stays judged: a third party's tree copied into plain folders inside root, its generator a
// main package in the generated file's own module, reads as ours, as nothing on disk tells it from root's own modules.
//
// The run calls it from one goroutine, after the rules, so its directories are read once each, unlocked.
type ownGenerators struct {
	// root is Options.Root, empty for a run that names none, in which no generator is its own. resolvedRoot is root
	// with its symbolic links resolved, once a run, which every directory and file judged must resolve inside; empty
	// when root cannot be resolved, so nothing is.
	root         string
	resolvedRoot string

	// reads is what every look at the disk goes through, so a recorded run is replayed only while what each found is
	// unmoved: a generator may lie in a module the run's load never enters (#954wsqn). Nil names nothing.
	reads *disk_reads.Reads

	// holdsMain is, by directory, whether it holds a main package, read once each run.
	holdsMain map[string]bool

	// holds is, by path, whether something is there, a go.mod or a `.git` read without following it, read once each
	// run.
	holds map[string]bool
}

// newOwnGenerators is the run's judgment over root, asking the disk through reads.
func newOwnGenerators(root string, reads *disk_reads.Reads) *ownGenerators {
	own := &ownGenerators{reads: reads, holdsMain: map[string]bool{}, holds: map[string]bool{}}
	if root == "" {
		return own
	}
	own.root = filepath.Clean(root)
	// Unresolved, the root holds nothing judged ours, so every generated file is withheld, as with no root.
	if resolved, resolveError := reads.EvalSymlinks(own.root); resolveError == nil {
		own.resolvedRoot = resolved
	}
	return own
}

// writes reports whether file is generated by a generator of the run's own: a main package inside root, in the file's
// own repository.
func (own *ownGenerators) writes(file storedFile) bool {
	if own.resolvedRoot == "" || !file.Generated {
		return false
	}
	name, named := generatorName(file.Generator)
	if !named {
		return false
	}
	from := filepath.Dir(file.Name)
	repository := own.repositoryOf(from)
	for _, directory := range own.candidates(name, from) {
		// The package first: most candidates are not there, and whose repository one that is not there would be in is
		// a question about every directory above it, each look an input the run's replay is held to.
		if own.isMainPackage(directory) && own.repositoryOf(directory) == repository {
			return true
		}
	}
	return false
}

// candidates are the directories name may be, as ownGenerators reads it: for a path, the one it names from root; for a
// bare name, tools/<name> in from and each directory above it up to the one holding from's go.mod, or up to root
// where none below it does, none when from is outside root. A candidate a `..` or a symbolic link takes out of root is
// refused as it is read (readMainPackage).
func (own *ownGenerators) candidates(name string, from string) []string {
	if strings.Contains(name, "/") {
		return []string{filepath.Join(own.root, filepath.FromSlash(name))}
	}
	var found []string
	for directory := filepath.Clean(from); ; directory = filepath.Dir(directory) {
		if _, inside := own.relative(directory); !inside {
			break
		}
		found = append(found, filepath.Join(directory, "tools", name))
		if directory == own.root || own.has(filepath.Join(directory, "go.mod")) {
			break
		}
	}
	return found
}

// repositoryOf is the repository directory is in, as the run sees it: the nearest directory at or above it and below
// root that holds a `.git`, a repository of its own, or root itself where none does; empty when directory is outside
// root. The paths are read as written, as candidates reads them.
func (own *ownGenerators) repositoryOf(directory string) string {
	for ancestor := filepath.Clean(directory); ; ancestor = filepath.Dir(ancestor) {
		relative, inside := own.relative(ancestor)
		if !inside {
			return ""
		}
		if relative == "." {
			return own.root
		}
		if own.has(filepath.Join(ancestor, ".git")) {
			return ancestor
		}
	}
}

// has reports whether something is at path, a file, a directory or a link, read without following it.
func (own *ownGenerators) has(path string) bool {
	if held, read := own.holds[path]; read {
		return held
	}
	_, statError := own.reads.Lstat(path)
	own.holds[path] = statError == nil
	return statError == nil
}

// relative is directory's path from root, and whether directory is root or below it, as the path reads.
func (own *ownGenerators) relative(directory string) (string, bool) {
	return within(own.root, directory)
}

// resolvesInside reports whether path, its symbolic links resolved, is resolvedRoot or below it, false for a path that
// cannot be resolved.
func (own *ownGenerators) resolvesInside(path string) bool {
	resolved, resolveError := own.reads.EvalSymlinks(path)
	if resolveError != nil {
		return false
	}
	_, inside := within(own.resolvedRoot, resolved)
	return inside
}

// within is path's path from base, and whether path is base or below it, read from the two paths alone.
func within(base string, path string) (string, bool) {
	relative, relativeError := filepath.Rel(base, path)
	return relative, relativeError == nil && (relative == "." || filepath.IsLocal(relative))
}

// isMainPackage reports whether directory holds a Go package named main: a .go file not a test's whose package clause
// says main. A directory go never builds, one under testdata or whose name opens with a dot or an underscore, holds
// no package, and neither does one with no Go file, as one holding only testdata, or one that cannot be read. A
// directory below a `vendor` directory holds another party's code, so it is no generator of the run's. A directory,
// or a file of it, that resolves outside root is not the run's, so it counts for nothing.
func (own *ownGenerators) isMainPackage(directory string) bool {
	if held, read := own.holdsMain[directory]; read {
		return held
	}
	held := own.readMainPackage(directory)
	own.holdsMain[directory] = held
	return held
}

// readMainPackage is isMainPackage's read of directory, uncached.
func (own *ownGenerators) readMainPackage(directory string) bool {
	// The directories go never builds are read off the path as written, and where it leads is read resolved.
	relative, relativeError := filepath.Rel(own.root, directory)
	if relativeError != nil || !own.resolvesInside(directory) {
		return false
	}
	for _, element := range strings.Split(filepath.ToSlash(relative), "/") {
		if element == "testdata" || element == "vendor" || (strings.HasPrefix(element, ".") && element != ".") ||
			strings.HasPrefix(element, "_") {
			return false
		}
	}
	entries, readError := own.reads.ReadDirectory(directory)
	if readError != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(directory, name)
		if !own.resolvesInside(path) {
			continue
		}
		contents, contentsError := own.reads.ReadFile(path)
		if contentsError != nil {
			continue
		}
		parsed, parseError := parser.ParseFile(token.NewFileSet(), path, contents, parser.PackageClauseOnly)
		if parseError == nil && parsed.Name.Name == "main" {
			return true
		}
	}
	return false
}
