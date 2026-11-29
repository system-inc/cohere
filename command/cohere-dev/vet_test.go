//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// unkeyedLiteral is a module whose package user builds another package's struct with unkeyed fields, which
// go vet's composites check reports and go test's curated vet does not (#kr2yp54). keyed is the same
// literal with its fields named, which passes both.
var (
	unkeyedLiteral = map[string]string{
		"go.mod":            "module example.com/root\n\ngo 1.21\n",
		"other/other.go":    "package other\n\ntype Range struct{ Start, End int }\n",
		"user/user.go":      "package user\n\nimport \"example.com/root/other\"\n\nvar Span = other.Range{1, 2}\n",
		"user/user_test.go": "package user\n\nimport \"testing\"\n\nfunc TestUser(t *testing.T) {}\n",
	}
	keyed = "package user\n\nimport \"example.com/root/other\"\n\nvar Span = other.Range{Start: 1, End: 2}\n"
)

func writeFiles(test *testing.T, directory string, files map[string]string) {
	test.Helper()
	for name, contents := range files {
		path := filepath.Join(directory, name)
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// The gate runs every check plain go vet runs: an unkeyed literal of another package's struct refuses the landing,
// named as go vet names it, and the same tree passes once its fields are keyed. This runs the real go.
// Not parallel: the vet writes the package-wide streams, and the test swaps os.Stdout and os.Stderr to read them.
func TestTheGateRefusesWhatPlainGoVetReports(test *testing.T) {
	fixture := newRepositoryFixture(test)
	// The real go: the stand-in's directory comes off the front of PATH.
	environment := gateEnvironment(append(fixture.environment, "PATH="+os.Getenv("PATH"), "GOWORK=off"))
	worktreeA := fixture.worktree("a")
	writeFiles(test, worktreeA, unkeyedLiteral)
	code := 0
	said := capturedTerminal(test, func() { code = goVet(worktreeA, []string{"./..."}, environment) })
	if code == 0 {
		test.Fatalf("an unkeyed literal of another package's struct passed the gate's go vet:\n%s", said)
	}
	if !strings.Contains(said, "struct literal uses unkeyed fields") {
		test.Errorf("the gate's go vet refused the unkeyed literal without naming it:\n%s", said)
	}
	writeFiles(test, worktreeA, map[string]string{"user/user.go": keyed})
	if code := goVet(worktreeA, []string{"./..."}, environment); code != 0 {
		test.Errorf("the gate's go vet exited %d once the fields were keyed", code)
	}
}

// cohere-dev test vets with every check the gate's go vet runs, not go test's curated subset, so the edit
// loop fails where the gate would: 130 unkeyed literals passed cohere-dev test and failed plain go vet
// (#kr2yp54). A caller's own -vet is kept.
func TestCohereDevTestVetsWithEveryCheck(test *testing.T) {
	test.Parallel()
	wrapper := filepath.Join(test.TempDir(), "cohere-dev")
	build_inputs.Record(test, ".", ".")
	if output, outputError := exec.Command("go", "build", "-o", wrapper, ".").CombinedOutput(); outputError != nil {
		test.Fatalf("building: %v\n%s", outputError, output)
	}
	module := test.TempDir()
	writeFiles(test, module, unkeyedLiteral)
	home := privatePool(test)
	runTest := func(arguments ...string) (string, error) {
		command := exec.Command(wrapper, append([]string{"test"}, arguments...)...)
		command.Dir = module
		command.Env = append(outsideThePool(os.Environ()), homeVariable+"="+home, "GOWORK=off")
		output, outputError := command.CombinedOutput()
		return string(output), outputError
	}
	if output, testError := runTest(
		"./user",
	); testError == nil || !strings.Contains(output, "struct literal uses unkeyed fields") {
		test.Errorf("cohere-dev test passed an unkeyed literal that go vet reports (%v):\n%s", testError, output)
	}
	if output, testError := runTest("-vet=off", "./user"); testError != nil {
		test.Errorf("cohere-dev test did not keep the caller's -vet=off (%v):\n%s", testError, output)
	}
}
