package driver

import (
	"fmt"
	"path/filepath"
	"strings"
)

// projectLocation is where a run is anchored, and which directory each kind of path resolves against.
//
// Two directories, because there are two kinds of path and they mean different things. A path the
// project supplies by default (its tsconfig, its lint config) belongs to the project and resolves
// against its root. A path the caller typed (a file to check, a config named by flag) belongs to the
// shell it was typed in and resolves against the working directory. Collapsing the two is what made
// `cohere` usable only from the root: the defaults were resolved against wherever the caller stood.
type projectLocation struct {
	// Root is the project's directory: the program's current directory, where git is asked what
	// changed, and where the format walk starts.
	//
	// A TypeScript project's is its real path, every symbolic link on the way resolved (locateProject), so the
	// program, its settings and the walk name each file one way. See GivenRoot for the spelling the person typed.
	Root string

	// GivenRoot is Root as the run was given it, a link to the project's directory when it was reached through one,
	// and empty when the two are one. The run prints paths under it (respellOutput), and the run cache replays under
	// it, so a person sees the path they typed whichever spelling the program used.
	GivenRoot string

	// Kind is which language checks the project at Root, decided by the marker that made it the root.
	Kind projectKind

	// ConfigurationFileName is the absolute path of the tsconfig that defines the program, and empty for a
	// Swift package, which has none.
	ConfigurationFileName string

	// LintConfigurationFileName is the absolute path of the lint config.
	LintConfigurationFileName string

	// EnclosingRoot is the run's own Root when this is a repository nested in it that the run loads, whose library an
	// AliasRoot row recognizes through the run's own tsconfig (settings_file.DetectionFor), and empty for the run's own
	// project.
	EnclosingRoot string

	// LintConfigurationFileNameGiven is whether `--lint-configuration` named it. A named file that is missing is an
	// error; the default one missing is zero config, the detected sets (#bfxz13m).
	LintConfigurationFileNameGiven bool

	// ArgumentBase is the directory a path typed on the command line resolves against.
	ArgumentBase string

	// WorkingDirectory is where the process was started, kept so the report can say when the root
	// it checked is somewhere else.
	WorkingDirectory string
}

// rootNote is the sentence the report carries when the root is not where the run started, and empty
// when it is.
//
// Silent in the ordinary case, because a line on every run is one people learn to skip. When the two
// differ it is the most important context in the output: a green run from `modules/tasks` that
// checked the whole project and a green run that checked only `modules/tasks` would otherwise print
// the same verdict, and only one of them is what the caller probably assumed.
//
// The two are compared as real paths, so a run that starts in the link to its project's directory started where it
// checked. The sentence names the root as the run was given it, the spelling the rest of the report prints.
func (location projectLocation) rootNote() string {
	if resolvedPath(location.Root) == resolvedPath(location.WorkingDirectory) {
		return ""
	}
	return fmt.Sprintf(
		"checked the project at %s (the run started in %s)", location.givenRoot(), location.WorkingDirectory)
}

// givenRoot is the root as the run was given it.
func (location projectLocation) givenRoot() string {
	if location.GivenRoot == "" {
		return location.Root
	}
	return location.GivenRoot
}

// placedUnderRoot is path moved from under the root as given to the same place under the real root, and path itself
// when it is under neither or the root has one spelling. Only a whole path component matches, so /work/link-other
// stays where it was when the root is /work/link.
func (location projectLocation) placedUnderRoot(path string) string {
	if location.GivenRoot == "" {
		return path
	}
	return placedUnder(path, location.GivenRoot, location.Root)
}

// absoluteArgument is a path typed on the command line made absolute against ArgumentBase, then placed under the real
// root when it names a place under the root as given, so a named `link/source/a.ts` is the file the program holds as
// `real/source/a.ts` and not a path outside it.
//
// A path named through another link to the root is under neither spelling, so it falls back to its real path when that
// is under the root.
func (location projectLocation) absoluteArgument(name string) string {
	placed := location.placedUnderRoot(absoluteFrom(location.ArgumentBase, name))
	if location.GivenRoot == "" || placed == location.Root ||
		strings.HasPrefix(placed, location.Root+string(filepath.Separator)) {
		return placed
	}
	if resolved := resolvedPath(placed); resolved == location.Root ||
		strings.HasPrefix(resolved, location.Root+string(filepath.Separator)) {
		return resolved
	}
	return placed
}

// placedUnder is path moved from under given to the same place under resolved, and path itself when it is not under
// given as a whole path.
func placedUnder(path string, given string, resolved string) string {
	cleanedGiven, cleaned := filepath.Clean(given), filepath.Clean(path)
	if cleaned == cleanedGiven {
		return resolved
	}
	if relative, inside := strings.CutPrefix(cleaned, cleanedGiven+string(filepath.Separator)); inside {
		return filepath.Join(resolved, relative)
	}
	return path
}

// resolveRoot makes a TypeScript project's root its real path, every symbolic link on the way resolved, and moves each
// path the run holds under the root as given, the tsconfig and the directory typed paths resolve against, to the same
// place under the real one, as the Go engine does for its root (go_language's resolveRoot, #yyv7nr2). The program, its
// settings and the walk then name every file one way: the compiler names a file a link leads to by its real path, so a
// project reached through a link held files under two spellings, and a runtime's type root and what it imports were
// not the project's files (#r7zqw26). The root as given is kept in GivenRoot, for the run to print and replay under.
//
// A root that does not resolve stays as given, for the graph builder to refuse in its own words, and a path outside
// the root stays as given, for the scope to refuse. Go and Swift roots stay as given: their children resolve their
// own. A link inside the tree below the root is not resolved, here or anywhere else.
func (location *projectLocation) resolveRoot() {
	if location.Kind != projectKindTypeScriptProgram {
		return
	}
	resolved, resolveSymlinksError := filepath.EvalSymlinks(location.Root)
	if resolveSymlinksError != nil || resolved == filepath.Clean(location.Root) {
		return
	}
	location.GivenRoot = filepath.Clean(location.Root)
	location.Root = resolved
	location.ConfigurationFileName = location.placedUnderRoot(location.ConfigurationFileName)
	location.ArgumentBase = location.placedUnderRoot(location.ArgumentBase)
}
