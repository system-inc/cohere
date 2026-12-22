//go:build unix

// It runs on goReplayFixture, whose file builds on Unix.

package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// unnamedInput is one input a Go verdict depends on that sits where a list of what was read could leave it out.
type unnamedInput struct {
	name string

	// files is every file of the scenario, by its path below the root cohere runs in.
	files map[string]string

	// environment is added to every run's, before and after the change alike.
	environment []string

	// change makes the one edit, in place, so no directory's time moves with it.
	change func(fixture *goReplayFixture)

	// finding is what a cold run says after the change and not before it, and stopsShort whether it is an error that
	// ends the run before it checked everything, which no run records.
	finding    string
	stopsShort bool
}

// unnamedInputs are one edit to each such input.
var unnamedInputs = []unnamedInput{
	// go/build reads the build line of a C file too, and with cgo on go refuses a package that builds one beside no
	// cgo file. The file is an input, so the run is made again, over the listing the last one kept.
	{
		name: "the build line of a C file removed",
		files: map[string]string{
			"go.mod":    "module example.com/module\n\ngo 1.27\n",
			"Cohere.ts": settings_fixture.CohereTypeScript(goReplaySettings),
			"a.go":      "package module\n\n// Answer answers.\nfunc Answer() int {\n\treturn 42\n}\n",
			"helper.c":  "//go:build ignore\n\nint helper(void) { return 1; }\n",
		},
		environment: []string{"CGO_ENABLED=1"},
		change: func(fixture *goReplayFixture) {
			fixture.write("helper.c", "int helper(void) { return 1; }\n")
		},
		finding:    "C source files not allowed",
		stopsShort: true,
	},
}

// An input that sits where a list of what was read could leave it out is still an input: a module that replays is
// edited in that input alone, and the next run says what a cold run says. Each scenario is held to its own claim
// first, on runs that keep nothing: the cold run says nothing of its finding before the edit and says it after, so a
// warm run without it is a stale clean and never a fixture that lost its finding.
func TestAnInputOutsideWhatTheRunListedIsNoticed(test *testing.T) {
	test.Parallel()
	for _, scenario := range unnamedInputs {
		test.Run(scenario.name, func(test *testing.T) {
			test.Parallel()
			parent := resolvedTemporaryDirectory(test)
			fixture := &goReplayFixture{test: test, children: buildCohere(test), parent: parent,
				root: filepath.Join(parent, "root"),
				environment: append([]string{"CGO_ENABLED=0", "GOENV=" + filepath.Join(parent, "go.env")},
					scenario.environment...)}
			writeTree(test, fixture.root, scenario.files)
			change := func(fixture *goReplayFixture) {
				before := fixture.run(false, staleInputArguments...)
				if before.exitCode != 0 || strings.Contains(before.stdout, scenario.finding) {
					test.Fatalf("want a clean cold run before the change, got exit %d:\n%s%s", before.exitCode,
						before.stdout, before.stderr)
				}
				scenario.change(fixture)
				after := fixture.run(false, staleInputArguments...)
				if after.exitCode == 0 || !strings.Contains(after.stdout, scenario.finding) {
					test.Fatalf("the edit proves nothing: want %q in a cold run after it, got exit %d:\n%s%s",
						scenario.finding, after.exitCode, after.stdout, after.stderr)
				}
			}
			if scenario.stopsShort {
				requireStaleInputSaid(fixture, change)
				return
			}
			requireStaleInputNoticed(fixture, change)
		})
	}
}
