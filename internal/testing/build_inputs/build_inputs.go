// Package build_inputs makes Go's test cache see a binary a test builds and runs (#4p82x8d).
//
// Go keys a test's cached result on the linked test binary and on the files and environment variables the test
// process itself opens and reads. A test that builds one of our commands with a `go build` subprocess and judges
// that binary depends on every source file the subprocess reads, and Go sees none of them. An edit that only the
// built binary reaches is code the test binary's linker drops as dead, so the test binary is byte-identical, and
// Go replays the last pass without running the test: on 2026-11-07 a mutant of command/cohere's json_output.go
// read `ok (cached)` under `go test` and steward test alike, and so would the landing gate.
//
// Record, called before the build, opens in the test's own process every file the build reads and reads every
// environment variable that shapes it, so each one joins the cache key: an edit to any of them is a miss.
package build_inputs

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere/modules/go_listing"
)

// buildVariables are the environment variables that change what a go build of our code produces. Each is read
// with os.Getenv, set or not, so Go's test cache keys on its value.
var buildVariables = []string{
	"CGO_ENABLED",
	"GOARCH",
	"GOARM64",
	"GOAMD64",
	"GOEXPERIMENT",
	"GOFLAGS",
	"GOOS",
	"GOTOOLCHAIN",
	"GOWORK",
}

// listedFields are the fields of a go_listing.Package that name what a package's build reads, asked of go list so
// it prints nothing else.
var listedFields = []string{
	"Dir",
	"Standard",
	"GoFiles",
	"CgoFiles",
	"CFiles",
	"CXXFiles",
	"MFiles",
	"HFiles",
	"FFiles",
	"SFiles",
	"SwigFiles",
	"SwigCXXFiles",
	"SysoFiles",
	"IgnoredGoFiles",
	"IgnoredOtherFiles",
	"EmbedFiles",
	"Module",
}

// listedFiles are the lists a build reads: every list go_listing.BuildFileLists names, and the files a build
// constraint leaves out, so no build tag leaves a file out of the key.
var listedFiles = append(go_listing.BuildFileLists(), go_listing.IgnoredGoFiles, go_listing.IgnoredOtherFiles)

// recording is one Record of a build, made once per test process however many tests ask for it: what a process
// opened once is in its test log for the whole run. packages is the listing it was read from, which Listing hands
// back.
type recording struct {
	once     sync.Once
	opened   int
	packages []go_listing.Package
	failure  error
}

var recordings sync.Map

// Record opens, in the calling test's process, every file a go build of arguments run from directory reads, and
// reads the environment variables that shape that build, so Go's test cache keys the test's result on all of
// them. arguments are what the build is given after `go build`, less its -o: its flags and its packages, such as
// "-tags", "cohere_planted_panic", ".". For a `go test`, add -test, so the test files and what they import are
// listed too. It returns how many files it opened and directories it statted.
//
// Statted is every non-standard package's directory, whose size, mode and modification time Go hashes, and whose time
// moves when an entry is added, removed or renamed in it: a file system moves it so, and an integrate job's copied tree
// is stamped so (command/steward's directoryTimes). So a file added to a package is a miss, while an edit to a file
// the build doesn't read, a test file of a package only built, is not. Opening the directory instead would key on the
// time of every entry in it, so such an edit reran every test that recorded the package (#pp8rm6e). Opened are each of
// its Go, cgo, assembly, embedded and build-ignored files, the last so no build tag leaves a file out, and the go.mod,
// go.sum, go.work and go.work.sum the build resolves through. A standard package changes only with the toolchain, which
// the test binary carries. Go rechecks only files inside the test's own module, so a module from the module cache is
// covered by the go.sum that pins it.
func Record(test testing.TB, directory string, arguments ...string) int {
	test.Helper()
	return recorded(test, directory, nil, nil, arguments).opened
}

// RecordFor is Record of the build for platform: a test that judges what another platform's build reads, as a go
// command told that platform does, records what that build reads, the files only that platform's build constraints
// compile and the packages only they import, which the host's build never names.
func RecordFor(test testing.TB, platform Platform, directory string, arguments ...string) int {
	test.Helper()
	return recorded(test, directory, platform.Environment(), nil, arguments).opened
}

// Listing is Record for a test that reads go list's answer itself: it records what a go build of arguments run from
// directory reads, as Record does, and hands back the listing it recorded from, `go list -deps` of arguments, every
// package the build reads, the named ones and their dependencies alike, each with fields as well as what Record
// reads. A test that ran a go list of its own beside Record listed the same packages twice: for the module's
// listing, about a second of the guard package's longest test (#3tz0apw). The listing is shared by every test in the
// process that asks for the same directory, fields and arguments, so a test reads it and never writes it.
func Listing(test testing.TB, directory string, fields []string, arguments ...string) []go_listing.Package {
	test.Helper()
	return recorded(test, directory, nil, fields, arguments).packages
}

// recorded is the recording of a build of arguments from directory, under settings (Platform.Environment) or the
// host's when they are nil, listed with fields beside Record's own, made the first time any test in the process asks
// for it.
func recorded(test testing.TB, directory string, settings []string, fields []string, arguments []string) *recording {
	test.Helper()
	key := directory + "\x00" + strings.Join(settings, ",") + "\x00" + strings.Join(fields, ",") + "\x00" +
		strings.Join(arguments, "\x00")
	value, _ := recordings.LoadOrStore(key, &recording{})
	entry, isRecording := value.(*recording)
	if !isRecording {
		// Invariant: recordings holds nothing but what this function stores in it.
		test.Fatalf("recordings holds a %T", value)
	}
	entry.once.Do(func() {
		entry.opened, entry.packages, entry.failure = record(directory, settings, fields, arguments)
	})
	if entry.failure != nil {
		test.Fatalf(
			"recording what go build %s reads in %s: %v",
			strings.Join(append(slices.Clone(settings), arguments...), " "),
			directory,
			entry.failure,
		)
	}
	return entry
}

func record(directory string, settings []string, fields []string,
	arguments []string) (int, []go_listing.Package, error) {
	for _, name := range buildVariables {
		os.Getenv(name)
	}
	packages, listError := list(directory, settings, fields, arguments)
	if listError != nil {
		return 0, nil, listError
	}
	directories, paths := []string{}, []string{}
	modules := map[string]bool{}
	for _, listed := range packages {
		if listed.Standard {
			continue
		}
		directories = append(directories, listed.Directory)
		for _, file := range listed.SourceFiles(listedFiles) {
			// A test main go generates is named by its path in the build cache: go's own, not ours.
			if !filepath.IsAbs(file) {
				paths = append(paths, listed.Path(file))
			}
		}
		if listed.Module != nil && listed.Module.GoMod != "" && !modules[listed.Module.GoMod] {
			modules[listed.Module.GoMod] = true
			paths = append(paths, moduleFiles(listed.Module.GoMod)...)
		}
	}
	workspace, workspaceError := goEnvironment(directory, settings, "GOWORK")
	if workspaceError != nil {
		return 0, nil, workspaceError
	}
	if workspace != "" && workspace != "off" {
		paths = append(paths, workspace, workspace+".sum")
	}
	opened := 0
	// With -test a package is listed again as its test variant, so its files come twice.
	seen := map[string]bool{}
	for _, packageDirectory := range directories {
		if seen[packageDirectory] {
			continue
		}
		seen[packageDirectory] = true
		if _, statError := os.Stat(packageDirectory); statError != nil {
			return opened, nil, fmt.Errorf("statting %s: %w", packageDirectory, statError)
		}
		opened++
	}
	for _, path := range paths {
		if seen[path] {
			continue
		}
		seen[path] = true
		file, openError := os.Open(path)
		if errors.Is(openError, os.ErrNotExist) && isSumFile(path) {
			// A module with no requirements has no go.sum, and a workspace no go.work.sum. The failed open is
			// logged all the same, so one that appears later is a miss.
			continue
		}
		if openError != nil {
			return opened, nil, fmt.Errorf("opening %s: %w", path, openError)
		}
		opened++
		if closeError := file.Close(); closeError != nil {
			return opened, nil, fmt.Errorf("closing %s: %w", path, closeError)
		}
	}
	return opened, packages, nil
}

// OutsideModule returns directory, a place a test runs the go command, after failing the test unless it lies
// outside the module the test belongs to, symbolic links followed. Go rechecks only files inside that module, so a
// go command run on a module the test wrote somewhere of its own reads nothing the cache could miss, and needs no
// Record; one that runs inside the module reads our code, and does. The guard in internal/testing/guard accepts a go
// command whose directory is set from this in place of a Record, and this makes that claim checked rather than
// trusted.
//
// It never stats the module's own directory, since Go's test cache keys a directory's stat on its size and time, which
// any new entry at the module's root moves: a README in a new folder there would rerun every test that calls this.
// Resolving a path stats every directory from `/` down, so nothing is resolved. The module is found by its go.mod, a
// file stat keyed on that file alone, and directory is refused when its own go.mod or a parent's is that same file.
// Each parent is named by appending "..", which the file system resolves from wherever a symbolic link led, so the walk
// follows links as resolving them would, and it stops at `/` before it would stat the module's root.
func OutsideModule(test testing.TB, directory string) string {
	test.Helper()
	workingDirectory, workingDirectoryError := os.Getwd()
	if workingDirectoryError != nil {
		test.Fatal(workingDirectoryError)
	}
	module := workingDirectory
	var moduleFile os.FileInfo
	for {
		information, statError := os.Stat(filepath.Join(module, "go.mod"))
		if statError == nil {
			moduleFile = information
			break
		}
		parent := filepath.Dir(module)
		if parent == module {
			test.Fatalf("no go.mod above %s, so there is no module to be outside of", workingDirectory)
		}
		module = parent
	}
	absolute, absoluteError := filepath.Abs(directory)
	if absoluteError != nil {
		test.Fatal(absoluteError)
	}
	separator := string(filepath.Separator)
	fileSystemRoot, rootError := os.Stat(separator)
	if rootError != nil {
		test.Fatal(rootError)
	}
	// Joined by hand, since filepath.Join would clean each ".." away against the name instead of the link's target.
	for parent := absolute; ; parent += separator + ".." {
		information, statError := os.Stat(parent + separator + "go.mod")
		if statError == nil && os.SameFile(information, moduleFile) {
			test.Fatalf(
				"%s is inside the module at %s, so the go command run there reads our code: call Record for it",
				directory,
				module,
			)
		}
		reached, reachedError := os.Stat(parent)
		if reachedError != nil {
			test.Fatal(reachedError)
		}
		if os.SameFile(reached, fileSystemRoot) {
			break
		}
	}
	return directory
}

// moduleFiles are the files a build resolves a module through, from its GoMod as go list names it: that file, and a
// go.sum beside it when it is a module's own go.mod. A module from the module cache has its go.mod named by the cache's
// `<version>.mod` in its download directory, which holds no go.sum, so naming one there would open a path no module
// ever has; the go.sum of ours that pins it covers it.
func moduleFiles(goMod string) []string {
	if filepath.Base(goMod) != "go.mod" {
		return []string{goMod}
	}
	return []string{goMod, filepath.Join(filepath.Dir(goMod), "go.sum")}
}

func isSumFile(path string) bool {
	return strings.HasSuffix(path, "go.sum") || strings.HasSuffix(path, "go.work.sum")
}

// list is `go list -deps` of the build's packages, with its flags, from directory under settings, printing
// listedFields and fields. The build's arguments go after the listing's own flags as they are, flags and packages
// alike, which is how go list takes a build's.
//
// go is told directory with -C rather than started in it, because starting a process in a directory stats that
// directory in the test's own process, and Go's test cache keys that stat on the directory's size and time: a
// directory that is the module's root would rerun the test for any new entry there.
func list(directory string, settings []string, fields []string,
	arguments []string) ([]go_listing.Package, error) {
	printed := slices.Clone(listedFields)
	for _, field := range fields {
		if !slices.Contains(printed, field) {
			printed = append(printed, field)
		}
	}
	listArguments, argumentsError := go_listing.Arguments(go_listing.Request{
		Dependencies: true,
		Fields:       printed,
		BuildFlags:   arguments,
	})
	if argumentsError != nil {
		return nil, argumentsError
	}
	// -C must be go's first argument, before the subcommand.
	command := exec.Command("go", append([]string{"-C", directory}, listArguments...)...)
	environment, environmentError := workingEnvironment(directory, settings)
	if environmentError != nil {
		return nil, environmentError
	}
	command.Env = environment
	return go_listing.Run(command)
}

// goEnvironment is one of go env's values, as a build from directory under settings sees it. It names directory with
// -C, as list does, so the test's process stats no directory to start it.
func goEnvironment(directory string, settings []string, name string) (string, error) {
	command := exec.Command("go", "-C", directory, "env", name)
	environment, environmentError := workingEnvironment(directory, settings)
	if environmentError != nil {
		return "", environmentError
	}
	command.Env = environment
	output, outputError := command.Output()
	if outputError != nil {
		return "", fmt.Errorf("go env %s: %w", name, outputError)
	}
	return strings.TrimSpace(string(output)), nil
}

// workingEnvironment is the test's environment with settings after it and `PWD` naming directory, made absolute, for a
// go command told directory with -C. os/exec sets `PWD` so for a command started in a directory, and go names its
// working directory by a `PWD` that names the directory it is in. Left to the test's own `PWD`, which names another
// folder, go would name directory and every path under it with symbolic links resolved, so a caller comparing go
// list's Dir with the path it gave, such as a checkout reached through a link, would stop matching.
func workingEnvironment(directory string, settings []string) ([]string, error) {
	absolute, absoluteError := filepath.Abs(directory)
	if absoluteError != nil {
		return nil, absoluteError
	}
	return append(append(os.Environ(), settings...), "PWD="+absolute), nil
}
