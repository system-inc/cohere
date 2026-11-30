package listed_directories

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// openChildVariable names the pattern and the workspace TestOpenChild hands Open.
const openChildVariable = "COHERE_LISTED_DIRECTORIES_OPEN_CHILD"

// A package a pattern names outright is keyed by its directory's stat, so an edit to a file in it moves nothing Open
// read, and a file added there moves the directory's stat (#pp8rm6e). Before, Open opened the directory, which keys
// every entry's size and time, and a test that type-checks command/cohere reran on an edit to a test file there.
func TestAListedDirectoryIsStatedNotOpened(test *testing.T) {
	test.Parallel()
	workspace := fixtureModule(test)
	// One run's log, keyed before each change and after it, as cmd/go looks a cached result up: by the reads the run
	// that cached it logged, read again against the tree as it stands.
	log := childReads(test, "./alpha", workspace)
	before := KeyedReads(log, workspace)
	writeFile(test, filepath.Join(workspace, "alpha", "alpha.go"), "package alpha\n\n// An edit.\n")
	edited := KeyedReads(log, workspace)
	if edited != before {
		test.Errorf("an edit to a file in a listed directory moved what Open read, so its test reruns on an edit it "+
			"never judges:\nbefore:\n%s\nafter:\n%s", before, edited)
	}
	writeFile(test, filepath.Join(workspace, "alpha", "added.go"), "package alpha\n")
	added := KeyedReads(log, workspace)
	if added == edited {
		test.Errorf("a file added to a listed directory moved nothing Open read, so its test replays a pass:\n%s",
			added)
	}
}

// A file the build constraints leave out is opened, so its constraint flipped in place, which makes it one of the
// package's files with none added or removed, moves what Open read (#pp8rm6e). The directory's stat alone would
// not move, and a loader that type-checks the package replayed the pass it gave without the file.
func TestAConstraintFlippedInPlaceMovesWhatOpenRead(test *testing.T) {
	test.Parallel()
	workspace := fixtureModule(test)
	// The run before the flip is the one whose cached result the flip must not replay.
	log := childReads(test, "./alpha", workspace)
	before := KeyedReads(log, workspace)
	writeFile(test, filepath.Join(workspace, "alpha", "excluded.go"), "//go:build !ignore\n\npackage alpha\n")
	after := KeyedReads(log, workspace)
	if after == before {
		test.Errorf("alpha/excluded.go's constraint flipped in place, so it is built now, and nothing Open read "+
			"moved:\n%s", after)
	}
}

// A `/...` pattern judges which packages exist below it, so its walk states every directory it looks in, one with no
// package among them, and opens none: a file added, removed or renamed there moves the directory's stat, and an edit
// in place to a file go/build never reads, a Markdown file beside the code, moves nothing (#grd6pka). Before, the walk
// opened each directory, which keys every entry's size and time, and the Windows check of `./...` reran on any edit
// anywhere in the module. It looks where go's walk looks: in vendor and not below it, and never in a directory named
// with a dot or an underscore first, testdata, or one holding a module of its own, whose go.mod it states.
func TestAWildcardStatesEveryDirectoryItsWalkLooksIn(test *testing.T) {
	test.Parallel()
	workspace := fixtureModule(test)
	log := childReads(test, "./...", workspace)
	opened, stated := logged(log)
	for _, directory := range []string{"", "alpha", "beta", "beta/gamma", "vendor"} {
		path := filepath.Join(workspace, directory)
		if !slices.Contains(stated, path) {
			test.Errorf("the walk of ./... looks in %q, and Open never stated it (it opened %v)", directory, opened)
		}
		if slices.Contains(opened, path) {
			test.Errorf("the walk of ./... opened %q, which keys every entry's size and time, so an edit to a file "+
				"go/build never reads reruns the test", directory)
		}
	}
	for _, directory := range []string{"_hidden", ".dot", "testdata", "vendor/example.com", "nested"} {
		path := filepath.Join(workspace, directory)
		if slices.Contains(stated, path) || slices.Contains(opened, path) {
			test.Errorf("the walk of ./... read %q, where go's walk never looks", directory)
		}
	}
	if path := filepath.Join(workspace, "nested", "go.mod"); !slices.Contains(stated, path) {
		test.Errorf("the walk never stated %s, so a module of its own added or removed there moves nothing", path)
	}
	before := KeyedReads(log, workspace)
	writeFile(test, filepath.Join(workspace, "beta", "notes.txt"), "a directory with no Go file, edited in place\n")
	edited := KeyedReads(log, workspace)
	if edited != before {
		test.Errorf("an edit to a file go/build never reads moved what Open read, so a wildcard's test reruns on an "+
			"edit it never judges:\nbefore:\n%s\nafter:\n%s", before, edited)
	}
	if renameError := os.Rename(
		filepath.Join(workspace, "beta", "notes.txt"),
		filepath.Join(workspace, "beta", "notes.go"),
	); renameError != nil {
		test.Fatal(renameError)
	}
	renamed := KeyedReads(log, workspace)
	if renamed == edited {
		test.Errorf("beta/notes.txt was renamed to notes.go, a package where there was none, and nothing Open read "+
			"moved, so a wildcard's test replays a pass:\n%s", renamed)
	}
}

// A wildcard's walk opens each file go/build reads the header of, so each one's contents changed in place, which moves
// no directory's stat, moves what Open read. Open carries the key itself: the child hands it none of these files,
// as no loader opens a .s or .syso file, and a load without tests opens no test file. A test file is among them for
// every caller, since go/build reads its header whether or not the caller loads tests: beta holds one test file its
// constraint leaves out, and flipped in, beta is a package (the Go Square's ruling on #242). A .syso go/build takes
// whole and never reads, but it is one of the files fileListForExt matches, so it is opened all the same.
func TestAFileGoBuildReadsTheHeaderOfMovesWhatAWildcardRead(test *testing.T) {
	test.Parallel()
	for name, change := range map[string][2]string{
		"an assembly constraint flipped in place": {"beta/gamma/gamma.s", "//go:build !ignore\n"},
		"an object rewritten in place":            {"beta/gamma/gamma.syso", "other bytes\n"},
		"a test file's constraint flipped in place": {
			"beta/beta_test.go",
			"//go:build !ignore\n\npackage beta\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			workspace := fixtureModule(test)
			log := childReads(test, "./...", workspace)
			before := KeyedReads(log, workspace)
			writeFile(test, filepath.Join(workspace, filepath.FromSlash(change[0])), change[1])
			if after := KeyedReads(log, workspace); after == before {
				test.Errorf("%s changed in place, which go list reads, and nothing Open read moved:\n%s", change[0],
					after)
			}
		})
	}
}

// Open opens a main module's go.sum, go.work and go.work.sum beside its go.mod, so each edited in place, which moves
// no directory's stat, moves what it read: a go.sum line removed fails go list for the module it pinned, and a go.work
// edited changes the workspace (the Go Square's review of #242). Before #grd6pka the walk opened the module's root,
// which keyed them as entries; a stat of it keys none.
func TestAModuleFileEditedInPlaceMovesWhatOpenRead(test *testing.T) {
	test.Parallel()
	for _, name := range []string{"go.sum", "go.work", "go.work.sum"} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			workspace := fixtureModule(test)
			log := childReads(test, "./...", workspace)
			before := KeyedReads(log, workspace)
			writeFile(test, filepath.Join(workspace, name), "edited in place\n")
			if after := KeyedReads(log, workspace); after == before {
				test.Errorf("%s edited in place moved nothing Open read:\n%s", name, after)
			}
		})
	}
}

// A directory the walk cannot read without the log seeing it is read as os reads it, its open logged, never passed
// over: a directory left out of the walk keys nothing, and a package that appears there replays a pass (the Go
// Square's mutant on #242). beta/gamma, made unreadable, fails the unlogged read, so the walk falls back to opening
// each directory, the one it could not read among them.
func TestADirectoryTheWalkCannotReadIsOpenedAsOsOpensIt(test *testing.T) {
	test.Parallel()
	workspace := fixtureModule(test)
	locked := filepath.Join(workspace, "beta", "gamma")
	if changeModeError := os.Chmod(locked, 0o000); changeModeError != nil {
		test.Fatal(changeModeError)
	}
	test.Cleanup(func() {
		// Put back so the temporary directory's removal can list it.
		if changeModeError := os.Chmod(locked, 0o755); changeModeError != nil {
			test.Error(changeModeError)
		}
	})
	if entries, readError := os.ReadDir(locked); readError == nil {
		test.Skipf("this user can read a mode-000 directory (%d entries), so the fixture cannot make one unreadable",
			len(entries))
	}
	opened, _ := logged(childReads(test, "./...", workspace))
	if !slices.Contains(opened, locked) {
		test.Errorf("the walk could not read %s unlogged, and never opened it as os does, so nothing of it is keyed "+
			"(it opened %v)", locked, opened)
	}
}

// TestOpenChild is the child the tests above read, and does nothing in any other run.
// Not parallel: it is the whole of the child's run, which logs everything the process reads.
func TestOpenChild(test *testing.T) {
	pattern, workspace, isChild := strings.Cut(os.Getenv(openChildVariable), ":")
	if !isChild {
		return
	}
	// The fixture holds a listing for these two alone, so any other would read nothing the parent could judge.
	if pattern != "./alpha" && pattern != "./..." {
		test.Fatalf("the child has no listing of %q", pattern)
	}
	// What go list would say of the fixture, so Open reads as a loader's listing hands it: alpha's excluded.go is
	// the file its constraint leaves out. Once flipped in, a loader would read it itself, an open just the same.
	packages := []Package{
		{ImportPath: "example.com/fixture/alpha", Directory: filepath.Join(workspace, "alpha"), Root: true,
			MainModule: true, MainGoMod: filepath.Join(workspace, "go.mod"), IgnoredFiles: []string{"excluded.go"}},
	}
	if pattern == "./..." {
		packages = append(packages, Package{ImportPath: "example.com/fixture/beta/gamma",
			Directory: filepath.Join(workspace, "beta", "gamma"), Root: true, MainModule: true,
			MainGoMod: filepath.Join(workspace, "go.mod")})
	}
	Open(workspace, []string{pattern}, packages)
}

// logged is the paths a child's log says it opened and stated, in its order.
func logged(log string) ([]string, []string) {
	opened, stated := []string{}, []string{}
	for line := range strings.SplitSeq(log, "\n") {
		if path, isOpen := strings.CutPrefix(line, "open "); isOpen {
			opened = append(opened, path)
		}
		if path, isStat := strings.CutPrefix(line, "stat "); isStat {
			stated = append(stated, path)
		}
	}
	return opened, stated
}

// childReads runs TestOpenChild on pattern in workspace and returns its log of what it read.
func childReads(test *testing.T, pattern string, workspace string) string {
	test.Helper()
	log := filepath.Join(test.TempDir(), "testlog")
	child := exec.Command(os.Args[0], "-test.run=^TestOpenChild$", "-test.testlogfile="+log)
	child.Env = append(os.Environ(), openChildVariable+"="+pattern+":"+workspace)
	if output, childError := child.CombinedOutput(); childError != nil {
		test.Fatalf("the child that opens %s failed: %v\n%s", pattern, childError, output)
	}
	contents, readError := os.ReadFile(log)
	if readError != nil {
		test.Fatal(readError)
	}
	return string(contents)
}

// fixtureModule is a module of two packages, alpha, with a file its constraint leaves out, and beta/gamma, with a .s
// file its constraint leaves out and a .syso, and beta between them a directory of no package, whose one test file
// its constraint leaves out; with a go.sum, a go.work and a go.work.sum beside its go.mod; and with directories go's
// walk looks in but not below, vendor, or never, _hidden, .dot, testdata and nested, a module of its own; at its path
// with symbolic links followed, as Open's log names it.
func fixtureModule(test *testing.T) string {
	test.Helper()
	workspace, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	for name, contents := range map[string]string{
		"go.mod":                    "module example.com/fixture\n\ngo 1.27\n",
		"alpha/alpha.go":            "package alpha\n",
		"alpha/excluded.go":         "//go:build ignore\n\npackage alpha\n",
		"beta/notes.txt":            "a directory with no Go file, where a new package would appear\n",
		"beta/beta_test.go":         "//go:build ignore\n\npackage beta\n",
		"beta/gamma/gamma.go":       "package gamma\n",
		"beta/gamma/gamma.s":        "//go:build ignore\n",
		"beta/gamma/gamma.syso":     "an object go/build takes whole\n",
		"go.sum":                    "example.com/pinned v1.0.0 h1:pinned=\n",
		"go.work":                   "go 1.27\n\nuse .\n",
		"go.work.sum":               "example.com/pinned v1.0.0/go.mod h1:pinned=\n",
		"vendor/example.com/v/v.go": "package v\n",
		"_hidden/hidden.go":         "package hidden\n",
		".dot/dot.go":               "package dot\n",
		"testdata/fixture.go":       "package fixture\n",
		"nested/go.mod":             "module example.com/nested\n\ngo 1.27\n",
		"nested/nested.go":          "package nested\n",
	} {
		writeFile(test, filepath.Join(workspace, name), contents)
	}
	return workspace
}

// writeFile writes contents to path in place, its directory made first.
func writeFile(test *testing.T, path string, contents string) {
	test.Helper()
	if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}
