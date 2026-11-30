package guard

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/testing/go_types"
)

// listedDirectoriesChildVariable names the loader and the fixture module TestListedDirectoriesChild loads.
const listedDirectoriesChildVariable = "COHERE_LISTED_DIRECTORIES_CHILD"

// Both loaders a test reaches packages through, the language's load and the tests' go_types, read in the test's own
// process every directory their go list read, so Go's test cache keys a test's result on its fixtures (#cmpsz8p).
// Before, go list read them in its own process and nothing was keyed: a rule's planted fixture file, which fails the
// rule's test when run uncached, read `ok (cached)` after it was added.
//
// What Go keys a result on is what the test binary logs under -test.testlogfile, so this reads that log. It runs itself
// again as a child with the flag set, the child loads a fixture through one loader, and the log must read each fixture
// package's directory, and each directory below a wildcard, the one that holds no package among them, where a new
// package would appear. A stat reads it as well as an open, since it keys a file added, removed or renamed there
// (#pp8rm6e), as `GOPATH` mode's alpha is read, and as go_types' walk reads each directory below `./...` (#grd6pka).
// The file alpha's constraint leaves out must be opened, since an edit in place that flips it in moves no directory's
// stat. Three ways in: go_types, which always asks go list; load on a module, which its in-process lister answers and
// which keys itself; and load in `GOPATH` mode, as the rule fixtures' analysistest loads, where go list answers.
func TestEveryLoaderOpensWhatItsGoListRead(test *testing.T) {
	test.Parallel()
	for _, loader := range []string{"load", "go_types", "load-gopath"} {
		test.Run(loader, func(test *testing.T) {
			test.Parallel()
			module := test.TempDir()
			// In `GOPATH` mode the packages live under src, and an import names its path there.
			packages, importPrefix := "", "example.com/fixture/"
			files := map[string]string{"go.mod": "module example.com/fixture\n\ngo 1.27\n"}
			if loader == "load-gopath" {
				packages, importPrefix, files = "src/", "", map[string]string{}
			}
			files[packages+"alpha/alpha.go"] = "package alpha\n"
			files[packages+"alpha/excluded.go"] = "//go:build ignore\n\npackage alpha\n"
			files[packages+"alpha/excluded_test.go"] = "//go:build ignore\n\npackage alpha\n"
			files[packages+"beta/gamma/gamma.go"] = "package gamma\n\nimport _ \"" + importPrefix + "alpha\"\n"
			files[packages+"beta/notes.txt"] = "a directory with no Go file, where a new package would appear\n"
			for name, contents := range files {
				path := filepath.Join(module, name)
				if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
					test.Fatal(makeError)
				}
				if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
			log := filepath.Join(test.TempDir(), "testlog")
			child := exec.Command(os.Args[0], "-test.run=^TestListedDirectoriesChild$", "-test.testlogfile="+log)
			child.Env = append(os.Environ(), listedDirectoriesChildVariable+"="+loader+":"+module)
			if output, childError := child.CombinedOutput(); childError != nil {
				test.Fatalf("the child that loads through %s failed: %v\n%s", loader, childError, output)
			}
			contents, readError := os.ReadFile(log)
			if readError != nil {
				test.Fatal(readError)
			}
			opened, stated := map[string]bool{}, map[string]bool{}
			for _, line := range strings.Split(string(contents), "\n") {
				// os/exec opens the null device for a child's empty stdin, which is no file go list could name.
				if line == "open "+os.DevNull || line == "stat "+os.DevNull {
					continue
				}
				if path, isOpen := strings.CutPrefix(line, "open "); isOpen {
					opened[resolvedPath(path)] = true
				}
				if path, isStat := strings.CutPrefix(line, "stat "); isStat {
					stated[resolvedPath(path)] = true
				}
			}
			alpha := resolvedPath(filepath.Join(module, packages+"alpha"))
			if !opened[alpha] && !stated[alpha] {
				test.Errorf("%s's go list read alpha, and the test process never read it, so Go's cache cannot key on "+
					"it", loader)
			}
			if !opened[resolvedPath(filepath.Join(alpha, "excluded.go"))] {
				test.Errorf("%s's go list left out alpha/excluded.go by its constraint, and the test process never "+
					"opened it, so Go's cache cannot key on its constraint flipped in place", loader)
			}
			// go_types loads here without tests and walks `./...`, and opens alpha's excluded_test.go all the same: go
			// list's go/build reads every test file's header whether or not tests are loaded, since a directory of test
			// files alone is a package and a test file's package clause names it, so the go child depends on it. A load
			// without tests opened no test file while it read nothing the child depended on, a package named outright,
			// whose ignored test files decide nothing (#pp8rm6e); below a wildcard they do (the Go Square's ruling on
			// #242).
			if loader == "go_types" && !opened[resolvedPath(filepath.Join(alpha, "excluded_test.go"))] {
				test.Error("go_types walked alpha below ./... and never opened its excluded_test.go, whose header " +
					"go/build read, so its constraint flipped in place replays the pass it gave without it")
			}
			for _, wanted := range []string{"beta", "beta/gamma"} {
				walked := resolvedPath(filepath.Join(module, packages+wanted))
				if !opened[walked] && !stated[walked] {
					test.Errorf("%s's go list walked %s below a wildcard, and the test process never read it, so "+
						"Go's cache cannot key on a package appearing there", loader, wanted)
				}
			}
		})
	}
}

// TestListedDirectoriesChild is TestEveryLoaderOpensWhatItsGoListRead's child, and does nothing in any other run.
// Not parallel: it is the whole of the child's run, which logs everything the process opens.
func TestListedDirectoriesChild(test *testing.T) {
	loader, module, isChild := strings.Cut(os.Getenv(listedDirectoriesChildVariable), ":")
	if !isChild {
		return
	}
	var loadError error
	switch loader {
	case "load":
		_, loadError = load.Packages(module, []string{"./..."}, []string{"GOWORK=off"}, nil)
	case "load-gopath":
		_, loadError = load.Packages(module, []string{"alpha", "beta/..."},
			[]string{"GOPATH=" + module, "GO111MODULE=off", "GOWORK=off"}, nil)
	case "go_types":
		_, loadError = go_types.Load(
			go_types.Configuration{Directory: module, Environment: []string{"GOWORK=off"}},
			"./...",
		)
	default:
		loadError = fmt.Errorf("no loader named %q", loader)
	}
	if loadError != nil {
		test.Fatal(loadError)
	}
}

// resolvedPath is path with its symbolic links followed, so /var and /private/var are the same directory.
func resolvedPath(path string) string {
	if resolved, resolveError := filepath.EvalSymlinks(path); resolveError == nil {
		return resolved
	}
	return path
}
