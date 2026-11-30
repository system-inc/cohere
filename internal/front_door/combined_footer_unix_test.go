//go:build unix

// The stand-in cohere-swift here is a /bin/sh script, so the file builds on Unix.

package front_door

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// A real run at a root holding a TypeScript program and a Swift package ends its default view on one footer line,
// the two projects' rules summed, and no line of its own per project; `--verbose` keeps each project's (#d2xga9h).
// The one line exists only when each project's run hands its summary back, so this goes red if a child prints its
// own footer instead or the root stops reading what it was handed.
func TestAMixedRootEndsOnOneFooterLine(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	fixture, absoluteError := filepath.Abs(filepath.Join(contractFixtureDirectory, "Clean.jsonl"))
	if absoluteError != nil {
		test.Fatal(absoluteError)
	}
	swiftBinary := filepath.Join(test.TempDir(), "cohere-swift")
	if writeError := executable_testing.WriteFile(
		swiftBinary,
		[]byte("#!/bin/sh\ncat '"+fixture+"'\n"),
		0o755,
	); writeError != nil {
		test.Fatal(writeError)
	}
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		".gitignore": ".cache/\n",
		// Formatted, so the root's format project has nothing to say and the line is green.
		"tsconfig.json":       "{ \"compilerOptions\": { \"strict\": true, \"noEmit\": true }, \"include\": [\"source\"] }\n",
		"source/Tidy.ts":      "export const tidy = 1;\n",
		"swift/Package.swift": "// swift-tools-version: 6.0\n",
	})
	run := func(arguments ...string) []string {
		// In process, with the built binary as its children: a root of two projects starts a cohere child for each.
		output, code := runInProcessAs(test, inProcessRun{children: binary}, root,
			[]string{"COHERE_SWIFT_BINARY=" + swiftBinary}, append([]string{"--no-fix"}, arguments...)...)
		// A failing run is read from its lines like a passing one: which footers it printed is the question.
		if code != 0 {
			test.Logf("cohere %s ended %d", strings.Join(arguments, " "), code)
		}
		footers := []string{}
		for _, line := range strings.Split(output, "\n") {
			if strings.Contains(line, "✓ 💎") || strings.Contains(line, "✗ ☠️") {
				footers = append(footers, line)
			}
		}
		return footers
	}
	footers := run()
	if len(footers) != 1 || !strings.HasPrefix(footers[0], "✓ 💎 ") || strings.Contains(footers[0], "projects") {
		test.Fatalf("the default view printed %d footer lines, want one combined line:\n%s", len(footers),
			strings.Join(footers, "\n"))
	}
	verbose := run("--verbose")
	if len(verbose) != 3 || !strings.Contains(verbose[2], "2 projects") {
		test.Errorf("--verbose printed %d footer lines, want each project's and the line counting them:\n%s",
			len(verbose), strings.Join(verbose, "\n"))
	}
}
