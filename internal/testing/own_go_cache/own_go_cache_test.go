package own_go_cache

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// A go build handed an environment whose `GOCACHEPROG` names a program, as Loom's runner's does, builds into the
// test's own cache once Environment has set it, and never starts the program: here a program that doesn't exist,
// which go would fail to start, so the build passing and the cache filling show the program was never read.
func TestABuildOnItsOwnCacheIgnoresTheCallersCacheProgram(test *testing.T) {
	test.Parallel()
	module := test.TempDir()
	for name, contents := range map[string]string{
		"go.mod":  "module example.com/owncache\n\ngo 1.27\n",
		"main.go": "package main\n\nfunc main() {}\n",
	} {
		if writeError := os.WriteFile(filepath.Join(module, name), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	cache := test.TempDir()
	callers := append(os.Environ(), "GOCACHE="+test.TempDir(),
		"GOCACHEPROG="+filepath.Join(test.TempDir(), "no cache program here"), "GOFLAGS=", "GOWORK=off")
	build := exec.Command("go", "build", "-o", filepath.Join(test.TempDir(), "owncache"), ".")
	build.Dir = build_inputs.OutsideModule(test, module)
	build.Env = Environment(callers, cache)
	if output, buildError := build.CombinedOutput(); buildError != nil {
		test.Fatalf("go build on its own cache: %v\n%s", buildError, output)
	}
	entries, readError := os.ReadDir(cache)
	if readError != nil || len(entries) == 0 {
		test.Fatalf("the build left its own cache %s empty (%v), so it wrote somewhere else", cache, readError)
	}
}

// Environment leaves one `GOCACHE` and one `GOCACHEPROG`, its own, last, and the rest of the environment as it was,
// without writing into the slice it was handed.
func TestTheEnvironmentHoldsOneCacheOfItsOwn(test *testing.T) {
	test.Parallel()
	handed := []string{"HOME=/home", "GOCACHE=/caller", "GOCACHEPROG=program", "PATH=/bin"}
	kept := slices.Clone(handed)
	got := Environment(handed[:len(handed):len(handed)], "/own")
	want := []string{"HOME=/home", "PATH=/bin", "GOCACHE=/own", "GOCACHEPROG="}
	if !slices.Equal(got, want) {
		test.Errorf("Environment gave %q, want %q", got, want)
	}
	if !slices.Equal(handed, kept) {
		test.Errorf("Environment changed what it was handed to %q", handed)
	}
}

// Once Seal has run, a go command started with this process's environment, which every child inherits, reads the
// tests' shared cache, named for this toolchain under the temporary directory, names no cache program and reads only
// the house's `GOFLAGS`, though the process was handed all three, the flags both in the environment and in a go env
// file: here a program that doesn't exist, which go would fail to start, and flags go would refuse. The directory isn't
// made until go needs it, and a build fills it. Red with the program or the flags left as the process was handed
// them, with the go env file read, or with a cache of another name.
//
// Not parallel: Seal sets the process's own environment, which test.Setenv puts back after. The temporary directory
// is the test's own, so the shared cache this test names is too.
func TestASealedProcessHandsItsChildrenNoneOfTheMachinesGoConfiguration(test *testing.T) {
	temporary := test.TempDir()
	test.Setenv("TMPDIR", temporary)
	test.Setenv(TestsGoCacheVariable, "")
	test.Setenv("GOCACHE", test.TempDir())
	test.Setenv("GOCACHEPROG", filepath.Join(test.TempDir(), "no cache program here"))
	test.Setenv("GOFLAGS", "-no-such-flag")
	environmentFile := filepath.Join(test.TempDir(), "env")
	if writeError := os.WriteFile(environmentFile, []byte("GOFLAGS=-also-no-such-flag\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv("GOENV", environmentFile)
	if sealError := Seal(); sealError != nil {
		test.Fatal(sealError)
	}
	sealed := os.Getenv("GOCACHE")
	if want := filepath.Join(temporary, "cohere-test-go-cache", runtime.Version()); sealed != want {
		test.Errorf("Seal named the cache %s, want %s, the tests' shared cache for this toolchain", sealed, want)
	}
	if _, statError := os.Stat(sealed); !os.IsNotExist(statError) {
		test.Errorf("Seal made its cache %s before any go needed it: %v", sealed, statError)
	}
	output, environmentError := exec.Command("go", "env", "GOCACHE", "GOCACHEPROG", "GOFLAGS").CombinedOutput()
	if environmentError != nil {
		test.Fatalf("go env with the sealed environment: %v\n%s", environmentError, output)
	}
	if want := sealed + "\n\n" + TestsGoFlags + "\n"; string(output) != want {
		test.Errorf("go env read the cache, program and flags %q, want %q, the sealed cache and the house's flags",
			output, want)
	}
	module := test.TempDir()
	for name, contents := range map[string]string{
		"go.mod":  "module example.com/sealed\n\ngo 1.27\n",
		"main.go": "package main\n\nfunc main() {}\n",
	} {
		if writeError := os.WriteFile(filepath.Join(module, name), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	build := exec.Command("go", "build", "-o", filepath.Join(test.TempDir(), "sealed"), ".")
	build.Dir = build_inputs.OutsideModule(test, module)
	build.Env = append(os.Environ(), "GOWORK=off")
	if buildOutput, buildError := build.CombinedOutput(); buildError != nil {
		test.Fatalf("go build with the sealed environment: %v\n%s", buildError, buildOutput)
	}
	if entries, readError := os.ReadDir(sealed); readError != nil || len(entries) == 0 {
		test.Errorf("the build left the sealed cache %s empty or unmade (%v), so it wrote somewhere else", sealed,
			readError)
	}
}

// A run that keeps the tests' Go cache between runs names it in TestsGoCacheVariable, and Seal points `GOCACHE` there
// rather than under the temporary directory, which an integrate job empties at its start: the second job then reads
// what the first compiled. Red with the variable unread. A value that isn't an absolute path is refused in words
// naming the variable, and `GOCACHE` is left as it was.
//
// Not parallel: Seal sets the process's own environment, which test.Setenv puts back after.
func TestASealedProcessUsesTheKeptTestsCacheWhenOneIsNamed(test *testing.T) {
	kept := filepath.Join(test.TempDir(), "tests-go-cache")
	test.Setenv("TMPDIR", test.TempDir())
	test.Setenv(TestsGoCacheVariable, kept)
	test.Setenv("GOCACHE", test.TempDir())
	test.Setenv("GOCACHEPROG", "")
	test.Setenv("GOFLAGS", "")
	test.Setenv("GOENV", "off")
	if sealError := Seal(); sealError != nil {
		test.Fatal(sealError)
	}
	if sealed := os.Getenv("GOCACHE"); sealed != kept {
		test.Errorf("Seal named the cache %s, want the kept one %s", sealed, kept)
	}

	handed := test.TempDir()
	test.Setenv("GOCACHE", handed)
	test.Setenv(TestsGoCacheVariable, "tests-go-cache")
	sealError := Seal()
	if sealError == nil || !strings.Contains(sealError.Error(), TestsGoCacheVariable) {
		test.Errorf("Seal with a relative kept cache said %v, want a refusal naming %s", sealError,
			TestsGoCacheVariable)
	}
	if sealed := os.Getenv("GOCACHE"); sealed != handed {
		test.Errorf("a refused Seal left `GOCACHE` at %s, want it as it was, %s", sealed, handed)
	}
}
