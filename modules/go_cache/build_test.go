package go_cache

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Positive control on a real cache: the go command fills it, a trim to nothing removes every entry, and
// the go command opens the trimmed cache and builds again with no error.
func TestTheGoCommandBuildsFromATrimmedCache(test *testing.T) {
	test.Parallel()
	if _, lookPathError := exec.LookPath("go"); lookPathError != nil {
		test.Skip("no go command")
	}
	cache := test.TempDir()
	module := test.TempDir()
	if writeError := os.WriteFile(
		filepath.Join(module, "go.mod"),
		[]byte("module trimmed\n\ngo 1.21\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	if writeError := os.WriteFile(
		filepath.Join(module, "main.go"),
		[]byte("package main\n\nfunc main() {}\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	build := func() {
		test.Helper()
		command := exec.Command("go", "build", "-o", filepath.Join(test.TempDir(), "trimmed"), ".")
		command.Dir = outsideModule(test, module)
		command.Env = append(ownCacheEnvironment(os.Environ(), cache), "GOFLAGS=", "GOWORK=off")
		if output, outputError := command.CombinedOutput(); outputError != nil {
			test.Fatalf("go build: %v: %s", outputError, output)
		}
	}
	build()

	// A day from now nothing is in use, so a target of zero takes every entry.
	trimmed, trimError := Trim(cache, Limit{Cap: 0, Target: 0, Spare: MinimumSpare}, time.Now().Add(24*time.Hour))
	if trimError != nil {
		test.Fatal(trimError)
	}
	if trimmed.Removed == 0 || trimmed.After != 0 {
		test.Fatalf("trimmed %+v, want every entry gone", trimmed)
	}
	build()
}

// ownCacheEnvironment is environment with its Go cache set to cache alone: any `GOCACHE` and `GOCACHEPROG` dropped,
// then `GOCACHE` naming cache and `GOCACHEPROG` empty, since with a cache program named go reads and writes through it
// and leaves cache empty, as Loom's runner names one for an integrate job (#e94a6r4). It is cohere's
// own_go_cache.Environment, which this module cannot import.
func ownCacheEnvironment(environment []string, cache string) []string {
	own := make([]string, 0, len(environment)+2)
	for _, entry := range environment {
		if !strings.HasPrefix(entry, "GOCACHE=") && !strings.HasPrefix(entry, "GOCACHEPROG=") {
			own = append(own, entry)
		}
	}
	return append(own, "GOCACHE="+cache, "GOCACHEPROG=")
}

// outsideModule returns directory, a place a test runs the go command, after failing the test unless
// it lies outside the module the test runs in, symbolic links followed. Go keys a cached test result
// only on files inside that module, so a go command run on a module the test wrote somewhere of its
// own reads nothing the cache could miss. It is cohere's build_inputs.OutsideModule, which this
// module cannot import, as go_listing's is; cohere's guard accepts a go command whose directory is set
// from it, here in a nested module alone, and this makes that claim checked rather than trusted.
//
// It never stats the module's own directory, since Go's test cache keys a directory's stat on its size
// and time, which any new entry there moves, and steward refuses a test log that stats the repository's
// root. Resolving a path stats every directory from `/` down, so nothing is resolved. The module is
// found by its go.mod, a file stat keyed on that file alone, and directory is refused when its own
// go.mod or a parent's is that same file. Each parent is named by appending "..", which the file system
// resolves from wherever a symbolic link led, so the walk follows links as resolving them would, and it
// stops at `/` before it would stat the module's root.
func outsideModule(test testing.TB, directory string) string {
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
				"%s is inside the module at %s, so the go command run there reads this module's code",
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

// outsideModuleChildVariable, set, makes TestOutsideModuleStatsNoDirectoryAboveThePackage a child that
// checks a temporary directory of its own and ends, so its test log says what outsideModule read.
const outsideModuleChildVariable = "GO_CACHE_OUTSIDE_MODULE_CHILD"

// outsideModule reads neither the package's directory nor any directory above it but `/`, so a test
// that calls it is keyed on no entry at the repository's root, and steward, which refuses a test log
// that stats the root, accepts this package's. The test reads the test log Go would key a child of this
// binary on.
func TestOutsideModuleStatsNoDirectoryAboveThePackage(test *testing.T) {
	test.Parallel()
	if os.Getenv(outsideModuleChildVariable) != "" {
		outsideModule(test, test.TempDir())
		return
	}
	workingDirectory, workingDirectoryError := os.Getwd()
	if workingDirectoryError != nil {
		test.Fatal(workingDirectoryError)
	}
	logPath := filepath.Join(test.TempDir(), "testlog")
	child := exec.Command(os.Args[0], "-test.run=^TestOutsideModuleStatsNoDirectoryAboveThePackage$",
		"-test.testlogfile="+logPath)
	child.Env = append(os.Environ(), outsideModuleChildVariable+"=1")
	if output, childError := child.CombinedOutput(); childError != nil {
		test.Fatalf("the outsideModule child: %v\n%s", childError, output)
	}
	log, logError := os.ReadFile(logPath)
	if logError != nil {
		test.Fatal(logError)
	}
	// `/` is left out: outsideModule stats it to know where its walk ends, and an entry there moves no
	// repository's root.
	above := map[string]bool{}
	for directory := workingDirectory; filepath.Dir(directory) != directory; directory = filepath.Dir(directory) {
		above[directory] = true
	}
	var read []string
	for _, line := range strings.Split(string(log), "\n") {
		for _, operation := range []string{"stat ", "open "} {
			if path, found := strings.CutPrefix(line, operation); found && above[path] {
				read = append(read, line)
			}
		}
	}
	if len(read) > 0 {
		test.Errorf("outsideModule read the package's directory or one above it, %q, in:\n%s", read, log)
	}
}
