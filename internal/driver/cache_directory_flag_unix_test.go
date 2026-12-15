//go:build unix

// The stand-in cohere-swift and the stand-in `swift` here are /bin/sh scripts, as run_root_cache_unix_test.go's are,
// so the file builds on Unix.

package driver

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// scratchUnlessNoCache is runRootScratch as cohere-swift keeps it: under `--no-cache` it writes no scratch in the
// folder it was handed, keeping one of its own that it removes, so a run under `--no-cache` leaves that folder unmade.
// The stand-in has shifted its arguments away by then, so it reads them as the script began (swiftWithArguments).
const scratchUnlessNoCache = `case "$arguments" in *" --no-cache "*) ;; *) ` + runRootScratch + ` ;; esac
`

// swiftWithArguments is swiftReplayBinary keeping its arguments, as scratchUnlessNoCache reads them.
const swiftWithArguments = `arguments=" $* "
` + swiftReplayBinary

// TestARunGivenACacheDirectoryWritesNothingIntoTheTree is #hc8kmzc through the real driver: a planted mixed
// repository, Go at its root, a Swift package and a TypeScript program below it, the root's format project, and a
// declared submodule whose drift the nested pass reads, run with `--cache-directory` naming a folder outside it, leaves
// the tree byte for byte as it was, the format records included, keeps every project's cache under the folder as For
// spells it under `<root>/.cache/cohere`, and the second run replays every project from there. Under `--no-cache` the
// folder is never made.
func TestARunGivenACacheDirectoryWritesNothingIntoTheTree(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatalf("resolving the temporary directory: %v", resolveError)
	}
	writeTree(test, root, map[string]string{
		goModuleMarker:                   "module example.com/mixed\n\ngo 1.27\n",
		"alpha/alpha.go":                 "// Package alpha is one.\npackage alpha\n\n// MaximumSize is a size.\nconst MaximumSize = 1\n",
		"README.md":                      "# Mixed\n",
		"swift/Package.swift":            "// swift-tools-version:6.2\nimport PackageDescription\n",
		"swift/Sources/App/App.swift":    "let value: Int? = 1\nlet forced = value!\n",
		"swift/Sources/App/Second.swift": "struct Second {}\n",
		"web/tsconfig.json":              `{"compilerOptions":{"strict":true,"noEmit":true},"include":["source"]}`,
		"web/source/Tidy.ts":             "export const tidy = 1;\n",
		".gitmodules":                    "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
		"library/.git":                   "gitdir: ../.git/modules/library\n",
		"library/README.md":              "#   Library\n",
	})
	tools := test.TempDir()
	swiftBinary := filepath.Join(test.TempDir(), "cohere-swift")
	starts := filepath.Join(test.TempDir(), "starts")
	swiftScript := strings.Replace(swiftWithArguments, "listed() {", scratchUnlessNoCache+"listed() {", 1)
	for path, body := range map[string]string{
		swiftBinary:                   swiftScript,
		filepath.Join(tools, "swift"): swiftReplayVersion("swiftlang-6.4.0.34.1"),
	} {
		if writeError := executable_testing.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); writeError != nil {
			test.Fatal(writeError)
		}
	}
	environment := append(withoutVariable(os.Environ(), cache_directory.Variable),
		"PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"),
		"COHERE_SWIFT_BINARY="+swiftBinary,
		"COHERE_TEST_SWIFT_STARTS="+starts,
		goChildVariable+"=",
	)
	run := func(arguments ...string) (string, string) {
		test.Helper()
		command := exec.Command(binary, arguments...)
		command.Dir = root
		command.Env = environment
		var standardOutput bytes.Buffer
		var standardError bytes.Buffer
		command.Stdout, command.Stderr = &standardOutput, &standardError
		var exited *exec.ExitError
		if runError := command.Run(); runError != nil && !errors.As(runError, &exited) {
			test.Fatalf("cohere did not run: %v\n%s", runError, standardError.String())
		}
		return standardOutput.String(), standardError.String()
	}
	before := treeSnapshot(test, root)
	assertTreeAsItWas := func(label string, output string) {
		test.Helper()
		after := treeSnapshot(test, root)
		if !maps.Equal(before, after) {
			for path := range after {
				if _, existed := before[path]; !existed {
					test.Errorf("%s wrote %s into the tree", label, path)
				}
			}
			assertTreeUnchanged(test, root, before, output)
		}
		walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkError error) error {
			if walkError != nil {
				return walkError
			}
			if entry.IsDir() && entry.Name() == ".cache" {
				test.Errorf("%s made %s in the tree", label, path)
			}
			return nil
		})
		if walkError != nil {
			test.Fatal(walkError)
		}
	}

	// Under `--no-cache` nothing is read or written, so the folder is never made.
	unused := filepath.Join(test.TempDir(), "unused")
	output, errors := run("--no-fix", "--no-cache", "--cache-directory", unused)
	assertTreeAsItWas("a run under --no-cache", output+errors)
	if _, statError := os.Stat(unused); !os.IsNotExist(statError) {
		test.Errorf("a run under --no-cache made its cache directory %s (%v)", unused, statError)
	}

	folder := filepath.Join(test.TempDir(), "cache")
	firstOutput, firstErrors := run("--no-fix", "--json", "--cache-directory", folder)
	assertTreeAsItWas("the first run", firstOutput+firstErrors)
	if !strings.Contains(firstOutput, `"messageId":"nested-drift"`) {
		test.Fatalf("the nested pass reported no drift in the submodule, so its record proves nothing:\n%s%s",
			firstOutput, firstErrors)
	}
	for _, project := range []string{"swift", "web"} {
		tables, globError := filepath.Glob(filepath.Join(cache_directory.Under(folder, project), "*.gob"))
		if globError != nil || len(tables) == 0 {
			test.Errorf("%s's run kept no table in %s (%v)\n%s%s", project, cache_directory.Under(folder, project),
				globError, firstOutput, firstErrors)
		}
	}
	if _, statError := os.Stat(
		filepath.Join(cache_directory.Under(folder, "swift"), "swift", "build.db"),
	); statError != nil {
		test.Errorf("the Swift child was not handed its folder under the given one for its scratch: %v", statError)
	}

	secondOutput, secondErrors := run("--no-fix", "--json", "--cache-directory", folder)
	assertTreeAsItWas("the second run", secondOutput+secondErrors)
	replayed := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(secondOutput), "\n") {
		var record struct {
			Kind  string `json:"kind"`
			Label string `json:"label"`
			Cache struct {
				Replayed bool `json:"replayed"`
			} `json:"cache"`
		}
		if decodeError := json.Unmarshal([]byte(line), &record); decodeError == nil && record.Kind == "summary" {
			replayed[record.Label] = record.Cache.Replayed
		}
	}
	for _, label := range []string{".", ". (Formats)", "swift", "web"} {
		if wasReplayed, found := replayed[label]; !found || !wasReplayed {
			test.Errorf("the second run did not replay %s from the given folder (summaries %v):\n%s%s", label,
				replayed, secondOutput, secondErrors)
		}
	}
}

// A relative `--cache-directory` is refused before anything is read or written, naming the flag and its value: a
// relative folder would follow the directory each process runs in, so each project's run would keep its cache
// somewhere else, inside the tree.
func TestARelativeCacheDirectoryIsRefused(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": "{ \"compilerOptions\": { \"strict\": true, \"noEmit\": true }, \"files\": [\"Root.ts\"] }\n",
		"Root.ts":       "export const root = 1;\n",
	})
	before := treeSnapshot(test, root)
	output, code := runCohereInProcess(test, root, "--no-fix", "--cache-directory", "cache")
	if code == 0 || !strings.Contains(output, `--cache-directory is "cache", a relative path, and must be absolute`) {
		test.Errorf("a relative cache directory was not refused by name, exit %d:\n%s", code, output)
	}
	assertTreeUnchanged(test, root, before, output)
}
