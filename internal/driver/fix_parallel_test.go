package driver

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// Settling files side by side may only make the fix phase faster. So the phase runs twice over the same tree, one file
// at a time and then many at once, and the two must agree on everything: the summary, the would-change list, and in a
// writing run the bytes left on disk.
//
// The tree holds each kind of file the phase settles: formatted TypeScript (the majority), unformatted TypeScript (its
// formatting leads back to the rules), and markdown, CSS and JSON, which have no rules to ask. Files whose rules
// propose fixes are TestFixesOfSeveralPassesAreTheSameOnOneWorkerAndEight's, which runs real rules. Run under -race, it
// is also the race test: the printers run side by side here as they do on a first run.
//
// Not parallel: it sets the package-level parallelFormatWorkers, which the fix phase's format pass reads
func TestTheParallelFormatPassMatchesTheSerialOne(test *testing.T) {
	files := map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			"{ \"extends\": \"./NexusCohere.jsonc\", \"rules\": { \"no-debugger\": \"error\" } }\n",
		),
		"NexusCohere.jsonc": "{ \"format\": { \"ignore\": [] } }\n",
		"Ugly.ts":           "export const ugly   =   1\n",
		"Fixable.ts":        "export function fixable(): number {\n  debugger;\n  return 1;\n}\n",
		"FixableUgly.ts":    "export function both(): number {\n    debugger;\n    return 2\n}\n",
		"notes.md":          "#  Notes\n\nSome   text.\n",
		"tidy.md":           "# Tidy\n\nText.\n",
		"style.css":         ".a{color:red}\n",
		"data.json":         "{\"a\":1}\n",
	}
	for index := range 60 {
		files[fmt.Sprintf("source/Tidy%02d.ts", index)] = fmt.Sprintf("export const tidy%d = %d;\n", index, index)
	}

	for _, write := range []bool{false, true} {
		serial, serialDisk := fixTreeOn(test, files, 0, write)
		parallel, parallelDisk := fixTreeOn(test, files, 8, write)
		if serial != parallel {
			test.Errorf(
				"write=%v: the parallel pass reported differently:\n--- serial\n%s\n--- parallel\n%s",
				write,
				serial,
				parallel,
			)
		}
		if !reflect.DeepEqual(serialDisk, parallelDisk) {
			for name := range serialDisk {
				if serialDisk[name] != parallelDisk[name] {
					test.Errorf(
						"write=%v: %s differs on disk:\n--- serial\n%s--- parallel\n%s",
						write,
						name,
						serialDisk[name],
						parallelDisk[name],
					)
				}
			}
		}
		// The control that the comparison could fail: the tree must have had something to change.
		if write && serialDisk["Ugly.ts"] == files["Ugly.ts"] {
			test.Fatalf("the writing run changed nothing, so the comparison proves nothing:\n%s", serial)
		}
	}
}

// fixTreeOn runs the fix phase over a new tree of files, settling as many at once as workers says, and returns its
// summary with the files it changed, and what every file holds afterwards.
func fixTreeOn(test *testing.T, files map[string]string, workers int, write bool) (string, map[string]string) {
	test.Helper()
	graph, directory := buildNarrowFixtureGraph(test, files)
	location := projectLocation{
		Root:                      directory,
		ConfigurationFileName:     filepath.Join(directory, "tsconfig.json"),
		LintConfigurationFileName: filepath.Join(directory, "Cohere.ts"),
	}
	if _, configureLintError := configureLint(testInvocation, graph, location, nil); configureLintError != nil {
		test.Fatal(configureLintError)
	}
	formatter, newResolvingError := native.NewResolving(directory)
	if newResolvingError != nil {
		test.Fatal(newResolvingError)
	}
	enumeration, enumerateError := formatter.Enumerate(directory)
	if enumerateError != nil {
		test.Fatal(enumerateError)
	}

	previous := parallelFormatWorkers
	parallelFormatWorkers = func() int { return workers }
	defer func() { parallelFormatWorkers = previous }()

	fixed, applyProposedFixesError := applyProposedFixes(
		testInvocation,
		context.Background(),
		graph,
		graph.ProjectFiles(),
		registry.All(),
		func() (edit.Transform, []string) { return formatTransform(formatter), enumeration.Files },
		wholeTreeScope(),
		graph.Anchor.Root(),
		writeRootOf(test, graph.Anchor.Root()),
		0,
		write,
		nil,
		func() (runtimeFixHold, error) { return runtimeFixHold{}, nil },
		nil,
		nil,
	)
	if applyProposedFixesError != nil {
		test.Fatal(applyProposedFixesError)
	}
	summary := fixed.report(testInvocation, wholeTreeScope(), write)
	described := summary.String()
	for _, changed := range summary.ChangedFiles {
		described += fmt.Sprintf("\n%s: %v", relativeIn(test, directory, changed.FileName), changed.Changers)
	}
	// Absolute paths differ between the two trees, so the summary is compared with the root taken out.
	described = stripRoot(described, directory)

	onDisk := map[string]string{}
	for name := range files {
		contents, readError := os.ReadFile(filepath.Join(directory, name))
		if readError != nil {
			test.Fatal(readError)
		}
		onDisk[name] = string(contents)
	}
	return described, onDisk
}

func stripRoot(text string, root string) string {
	stripped := text
	if resolved, resolveSymlinksError := filepath.EvalSymlinks(root); resolveSymlinksError == nil {
		stripped = strings.ReplaceAll(text, resolved, "ROOT")
	}
	return strings.ReplaceAll(stripped, root, "ROOT")
}
