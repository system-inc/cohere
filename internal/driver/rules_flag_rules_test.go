//go:build cohere_rules

package driver

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// The flag exists so a caller can tell a binary that lacks a rule from one whose rule found
// nothing. Those produce identical finding lists, and only this can separate them.
//
// The run is in process, so the list it prints is this test binary's registry, and the binary's is the same only if
// the two link the same rule registrations: every rule package registers its own in its `init`, so a package only a
// test of this command imports would register a rule the test binary has and the binary lacks. So the list is checked
// twice: printed against the registry, and the registry's packages against the binary's (testOnlyRegistrants).
func TestRulesFlagListsEveryRegisteredRule(test *testing.T) {
	test.Parallel()
	if registrants := testOnlyRegistrants(test); len(registrants) > 0 {
		test.Errorf("only this command's tests link %s, which register rules the binary does not have, so the "+
			"list below is the test binary's and not the binary's", strings.Join(registrants, ", "))
	}

	// Run outside every project: this package's directory is inside cohere's own Go workspace, and `-rules`
	// there lists cohere-go's rules, as it lists Swift's in a Swift package. This test is about the
	// TypeScript registry, which a run in no project lists.
	output, _, code := runInProcessApart(test, test.TempDir(), nil, "-rules")
	if code != 0 {
		test.Fatalf("running -rules: exit %d", code)
	}
	printed := strings.Fields(output)

	expected := make([]string, 0, len(registry.All()))
	for _, registered := range registry.All() {
		expected = append(expected, registered.Name)
	}
	sort.Strings(expected)

	if len(printed) != len(expected) {
		test.Fatalf("printed %d rules, registry has %d", len(printed), len(expected))
	}
	for index := range expected {
		if printed[index] != expected[index] {
			test.Fatalf("at %d: printed %q, registry has %q", index, printed[index], expected[index])
		}
	}
	if len(printed) == 0 {
		test.Fatal("printed nothing, which would pass every comparison vacuously")
	}
}

// testOnlyRegistrants is each package this package's test binary links that the cohere binary (command/cohere, which
// imports every_rule for the driver) does not and that registers rules (rule.Register in a file of its own), by import
// path, from go list over this package with its tests and over the binary, its inputs recorded so Go's test cache keys
// the result on every file the listing reads.
func testOnlyRegistrants(test *testing.T) []string {
	test.Helper()
	build_inputs.Record(test, ".", "-tags", "cohere_rules", ".", "../../command/cohere")
	list := func(arguments ...string) map[string]string {
		test.Helper()
		// A worktree's VCS state can't be read in every checkout, and listing what links needs none of it.
		// Under the tag this file is built with, which leaves out the test files that link stub rules in its place.
		command := exec.Command("go", append([]string{"list", "-buildvcs=false", "-tags", "cohere_rules", "-deps",
			"-f", "{{.ImportPath}}\t{{.Dir}}\t{{join .GoFiles \" \"}}"}, arguments...)...)
		var standardError bytes.Buffer
		command.Stderr = &standardError
		output, outputError := command.Output()
		if outputError != nil {
			test.Fatalf("go list %s: %v\n%s", strings.Join(arguments, " "), outputError, standardError.String())
		}
		packages := map[string]string{}
		for line := range strings.SplitSeq(strings.TrimSpace(string(output)), "\n") {
			fields := strings.SplitN(line, "\t", 3)
			if len(fields) != 3 {
				test.Fatalf("go list printed %q, not an import path, a directory and its files", line)
			}
			// A package the tests recompile is listed as `path [path.test]`, the same package.
			importPath, _, _ := strings.Cut(fields[0], " ")
			packages[importPath] = fields[1] + "\t" + fields[2]
		}
		return packages
	}
	binary := list("../../command/cohere")
	registrants := []string{}
	for importPath, files := range list("-test", ".") {
		directory, names, _ := strings.Cut(files, "\t")
		if _, isLinked := binary[importPath]; isLinked || strings.HasSuffix(importPath, ".test") {
			continue
		}
		for _, name := range strings.Fields(names) {
			source, readError := os.ReadFile(filepath.Join(directory, name))
			if readError != nil {
				test.Fatal(readError)
			}
			if bytes.Contains(source, []byte("rule.Register(")) {
				registrants = append(registrants, importPath)
				break
			}
		}
	}
	slices.Sort(registrants)
	return registrants
}
