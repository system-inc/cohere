//go:build unix

// The stand-in cohere-swift and the stand-in `swift` here are /bin/sh scripts, as swift_run_cache_end_to_end_test.go's
// are, so the file builds on Unix.

package front_door

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// runRootScratch is what the stand-in cohere-swift adds to swiftReplayBinary, after it reads its root: it writes a
// build scratch where cohere-swift keeps one, `swift` in the folder it was handed (cache_directory.Variable) and in its
// root's own `.cache/cohere` when it was handed none, as Pipeline.scratchPath does.
const runRootScratch = `scratch="${COHERE_CACHE_DIRECTORY:-$root/.cache/cohere}/swift"
mkdir -p "$scratch" && echo built > "$scratch/build.db"
`

// TestEveryProjectsCacheIsInTheRunRootsOneFolder: a planted mixed repository, Go at its root, a Swift package and a
// TypeScript program below it, and the root's format project, run once through the real front door, leaves one
// `.cache` folder, the root's, holding each project below at its path under `projects/`, and the second run replays
// every project from there (#f2dnhaz). Each project kept a `.cache` of its own, so a job that kept only the root's
// folder ran swift_language's self-check cold every time.
//
// The Swift child is the stand-in the replay tests use (swiftReplayBinary), which names its inputs as cohere-swift
// does, writing a scratch where cohere-swift writes its (runRootScratch). It proves the front door's half: the folder
// each project's run is handed and keeps its table in, that the variable reaches the child the run starts, and that
// the replay is read from there. That cohere-swift's own scratch follows the variable is proved by its own tests
// (CacheDirectoryTests.swift).
func TestEveryProjectsCacheIsInTheRunRootsOneFolder(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatalf("resolving the temporary directory: %v", resolveError)
	}
	writeTree(test, root, map[string]string{
		goModuleMarker:                   "module example.com/mixed\n\ngo 1.27\n",
		"alpha/alpha.go":                 "// Package alpha is one.\npackage alpha\n\n// MaxSize is a size.\nconst MaxSize = 1\n",
		"README.md":                      "# Mixed\n",
		"swift/Package.swift":            "// swift-tools-version:6.2\nimport PackageDescription\n",
		"swift/Sources/App/App.swift":    "let value: Int? = 1\nlet forced = value!\n",
		"swift/Sources/App/Second.swift": "struct Second {}\n",
		"web/tsconfig.json":              `{"compilerOptions":{"strict":true,"noEmit":true},"include":["source"]}`,
		"web/source/Tidy.ts":             "export const tidy = 1;\n",
	})
	tools := test.TempDir()
	swiftBinary := filepath.Join(test.TempDir(), "cohere-swift")
	starts := filepath.Join(test.TempDir(), "starts")
	for path, body := range map[string]string{
		swiftBinary:                   strings.Replace(swiftReplayBinary, "listed() {", runRootScratch+"listed() {", 1),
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
	run := func() (string, string) {
		test.Helper()
		command := exec.Command(binary, "--no-fix", "--json")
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

	firstOutput, firstErrors := run()
	var strays []string
	walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if entry.IsDir() && entry.Name() == ".cache" && path != filepath.Join(root, ".cache") {
			strays = append(strays, path)
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	if len(strays) > 0 {
		test.Errorf("the run made a .cache folder outside the root's: %v\n%s%s", strays, firstOutput, firstErrors)
	}
	for _, project := range []string{"swift", "web"} {
		tables, globError := filepath.Glob(filepath.Join(cache_directory.For(root, project), "*.gob"))
		if globError != nil || len(tables) == 0 {
			test.Errorf("%s's run kept no table in %s (%v)\n%s%s", project, cache_directory.For(root, project),
				globError, firstOutput, firstErrors)
		}
	}
	if _, statError := os.Stat(
		filepath.Join(cache_directory.For(root, "swift"), "swift", "build.db"),
	); statError != nil {
		test.Errorf("the Swift child was not handed its folder for its scratch: %v", statError)
	}
	ignoreFile := filepath.Join(cache_directory.For(root, "."), ".gitignore")
	if contents, readError := os.ReadFile(ignoreFile); readError != nil ||
		string(contents) != cache_directory.IgnoreFileContents {
		test.Errorf("the run root's folder does not ignore itself: %q (%v)", contents, readError)
	}

	secondOutput, secondErrors := run()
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
			test.Errorf("the second run did not replay %s (summaries %v):\n%s%s\nthe first run:\n%s%s", label,
				replayed, secondOutput, secondErrors, firstOutput, firstErrors)
		}
	}
	if contents, readError := os.ReadFile(starts); readError != nil || strings.Count(string(contents), "\n") != 1 {
		test.Errorf("the Swift child started %q times over a run and its replay, want once (%v)", contents, readError)
	}
}
