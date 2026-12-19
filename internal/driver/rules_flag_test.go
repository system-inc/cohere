package driver

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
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
	build_inputs.Record(test, ".", ".", "../../command/cohere")
	list := func(arguments ...string) map[string]string {
		test.Helper()
		// A worktree's VCS state can't be read in every checkout, and listing what links needs none of it.
		command := exec.Command("go", append([]string{"list", "-buildvcs=false", "-deps",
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
		// The stub table registers stubs, which is the point of the plain test binary, not a rule the binary lacks.
		if _, isLinked := binary[importPath]; isLinked || strings.HasSuffix(importPath, ".test") ||
			importPath == "github.com/system-inc/cohere/internal/typescript_language/stub_rules" {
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

// TestRulesFlagDisclosesADevelopmentBuildBesideTheList pins the qualification to the number.
//
// A development build implements whatever was on disk when it was compiled, which in a shared
// worktree includes other authors' uncommitted work. On one night three people read a count off
// this surface and reported it as the repository's; `-version` had carried the disclosure the whole
// time and nobody ran it. A disclosure one command to the side is a disclosure that gets skipped,
// so it has to travel with the number a reader carries away.
//
// The split matters as much as the note. The list stays on stdout so two binaries can still be
// diffed directly, and the note goes to stderr so it cannot corrupt that diff.
func TestRulesFlagDisclosesADevelopmentBuildBesideTheList(test *testing.T) {
	test.Parallel()

	// Outside every project, for the reason TestRulesFlagListsEveryRegisteredRule gives.
	standardOutput, note, code := runInProcessApart(test, test.TempDir(), nil, "-rules")
	if code != 0 {
		test.Fatalf("running -rules: exit %d", code)
	}

	// A test binary is built from the working tree, so it is always a development build. If this
	// ever stops holding, the assertion below is measuring nothing and should fail rather than pass
	// quietly.
	if note == "" {
		test.Fatal(
			"a locally built binary printed no provenance note, so the disclosure is not reaching the surface people quote",
		)
	}
	if !strings.Contains(note, "local build") {
		test.Fatalf("the note does not say the build is local: %q", note)
	}
	// Built from the working tree, the binary is either dirty (the disclaimer) or a clean named
	// commit (which reproduces it). Either way the note must say which, so one of the two must hold.
	if !strings.Contains(note, "not necessarily what is committed") && !strings.Contains(note, "reproduces them") {
		test.Fatalf(
			"the note says neither that the count may differ from the repository nor which commit reproduces it: %q",
			note,
		)
	}

	// The count has to appear in the note itself. A note that qualifies "the rules" in the abstract
	// is the same disclosure-to-the-side this exists to remove; the reader carries away a number.
	if !strings.Contains(note, strconv.Itoa(len(strings.Fields(standardOutput)))) {
		test.Fatalf("the note does not carry the rule count it qualifies: %q", note)
	}

	// stdout must remain exactly the list, or the diff-two-binaries use stops working.
	for _, line := range strings.Split(strings.TrimSpace(standardOutput), "\n") {
		if strings.Contains(line, "note:") || strings.Contains(line, "local build") {
			test.Fatalf("provenance leaked onto stdout and would corrupt a diff: %q", line)
		}
	}
}
