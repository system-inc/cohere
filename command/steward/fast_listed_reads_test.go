package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// modulePackagesInChildVariable names the fixture module TestModulePackagesInChild lists.
const modulePackagesInChildVariable = "COHERE_MODULE_PACKAGES_IN_CHILD"

// Whether a directory is a package of the module, which the landing gate's test judges of each pattern, moves with a
// file its constraints leave out flipped in place, so modulePackagesIn opens each such file of the package's own,
// and none of its tests', which never decide it (#pp8rm6e).
func TestModulePackagesInOpensThePackagesIgnoredFilesAndNotItsTests(test *testing.T) {
	test.Parallel()
	fixture, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	for name, contents := range map[string]string{
		"go.mod":                 "module example.com/fixture\n\ngo 1.27\n",
		"alpha/alpha.go":         "package alpha\n",
		"alpha/excluded.go":      "//go:build ignore\n\npackage alpha\n",
		"alpha/excluded_test.go": "//go:build ignore\n\npackage alpha\n",
		"alpha/alpha_test.go":    "package alpha\n",
	} {
		path := filepath.Join(fixture, name)
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	log := filepath.Join(test.TempDir(), "testlog")
	child := exec.Command(os.Args[0], "-test.run=^TestModulePackagesInChild$", "-test.testlogfile="+log)
	child.Env = append(os.Environ(), modulePackagesInChildVariable+"="+fixture)
	if output, childError := child.CombinedOutput(); childError != nil {
		test.Fatalf("the child that lists %s failed: %v\n%s", fixture, childError, output)
	}
	contents, readError := os.ReadFile(log)
	if readError != nil {
		test.Fatal(readError)
	}
	opened := map[string]bool{}
	for line := range strings.SplitSeq(string(contents), "\n") {
		if path, isOpen := strings.CutPrefix(line, "open "); isOpen {
			opened[path] = true
		}
	}
	if !opened[filepath.Join(fixture, "alpha", "excluded.go")] {
		test.Error("modulePackagesIn listed alpha, whose excluded.go its constraint leaves out, and never opened it, " +
			"so its constraint flipped in place would replay the landing gate's pass")
	}
	if opened[filepath.Join(fixture, "alpha", "excluded_test.go")] {
		test.Error("modulePackagesIn opened alpha's excluded_test.go, so an edit to a test file that never decides " +
			"whether alpha is a package reruns the landing gate's test")
	}
}

// TestModulePackagesInChild is TestModulePackagesInOpensThePackagesIgnoredFilesAndNotItsTests's child, and does
// nothing in any other run.
// Not parallel: it is the whole of the child's run, which logs everything the process reads.
func TestModulePackagesInChild(test *testing.T) {
	fixture := os.Getenv(modulePackagesInChildVariable)
	if fixture == "" {
		return
	}
	environment := []string{}
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "GOFLAGS=") {
			environment = append(environment, variable)
		}
	}
	// Last, so they win over any the process carries: the fixture alone, no proxy to reach, no toolchain to fetch.
	packages, modulePackagesInError := modulePackagesIn(fixture,
		append(environment, "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local"), []string{"./alpha"})
	if modulePackagesInError != nil {
		test.Fatal(modulePackagesInError)
	}
	if !packages["./alpha"] {
		test.Fatalf("modulePackagesIn found %v in the fixture, without ./alpha", packages)
	}
}
