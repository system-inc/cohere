package driver

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/git_index_testing"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A run replays over an index git rewrote without changing what it decides, and runs again over one that newly
// tracks a file the ignore rules exclude (#m1daxxk). Since #08cv2mp a tracked file is never ignored, so the index is
// an input of the format walk; keyed on its bytes, a `git status` that refreshed one entry's stat data kept every
// later run from replaying.
//
// scratch.ts sits outside the program and is excluded by `.gitignore`, so the format walk passes it by; written
// unformatted, the walk reports it once `git add -f` tracks it. README.txt is tracked and read by no check, so
// touching it moves only the index, which `git status` rewrites. The index is the claim, so each is recorded as git
// would leave it, written without git (git_index_testing): the commit's, the one `git status` rewrites with
// README.txt's new stat time, and the one `git add -f` adds scratch.ts to. The runs are in process.
func TestARunReplaysThroughAGitStatusAndNotThroughAGitAddForce(test *testing.T) {
	test.Parallel()
	root, resolveSymlinksError := filepath.EvalSymlinks(test.TempDir())
	if resolveSymlinksError != nil {
		test.Fatal(resolveSymlinksError)
	}
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler"},"include":["source"]}`,
		"Cohere.ts":       settings_fixture.CohereTypeScript(`{"rules":{"no-debugger":"error"}}` + "\n"),
		".gitignore":      ".cache/\nnode_modules/\nscratch.ts\n",
		"source/index.ts": "export const value = 1;\n",
		"scratch.ts":      "export   const   scratch=1\n",
		"README.txt":      "Read me.\n",
	})
	committed := time.Now().Add(-time.Hour)
	tracked := []git_index_testing.Entry{}
	committedPaths := []string{".gitignore", "tsconfig.json", "Cohere.ts", "source/index.ts", "README.txt"}
	for _, path := range committedPaths {
		tracked = append(tracked, git_index_testing.Entry{Path: path, Modified: committed})
	}
	record := func(entries ...git_index_testing.Entry) {
		test.Helper()
		if writeError := git_index_testing.WriteEntries(filepath.Join(root, ".git"), entries...); writeError != nil {
			test.Fatalf("writing the index: %v", writeError)
		}
	}
	record(tracked...)
	index := filepath.Join(root, ".git", "index")
	run := func() string {
		test.Helper()
		output, _ := runCohereInProcess(test, root, "--no-fix")
		return output
	}

	run()
	if replayed := run(); !strings.HasPrefix(replayed, "cached: ") {
		test.Fatalf("an unchanged tree did not replay, so nothing below proves anything:\n%s", replayed)
	}

	before, readError := os.ReadFile(index)
	if readError != nil {
		test.Fatal(readError)
	}
	later := time.Now().Add(2 * time.Second)
	if changeTimesError := os.Chtimes(filepath.Join(root, "README.txt"), later, later); changeTimesError != nil {
		test.Fatal(changeTimesError)
	}
	// `git status` restats README.txt and rewrites its entry's stat data, and nothing else.
	refreshed := slices.Clone(tracked)
	refreshed[len(refreshed)-1].Modified = later
	record(refreshed...)
	after, readError := os.ReadFile(index)
	if readError != nil {
		test.Fatal(readError)
	}
	if bytes.Equal(before, after) {
		test.Fatal("`git status` left the index as it was, so this case proves nothing")
	}
	if replayed := run(); !strings.HasPrefix(replayed, "cached: ") {
		test.Errorf("a `git status` that rewrote the index and decided nothing new kept the run from replaying:\n%s",
			replayed)
	}

	// `git add -f scratch.ts` tracks the file the ignore rules exclude.
	record(append(refreshed, git_index_testing.Entry{Path: "scratch.ts", Modified: later})...)
	warm := run()
	if strings.HasPrefix(warm, "cached: ") {
		test.Fatalf("a run replayed over an index that newly tracks scratch.ts, which the walk now formats:\n%s", warm)
	}
	cold, _ := runCohereInProcess(test, root, "--no-fix", "--no-cache")
	for name, output := range map[string]string{"warm": warm, "cold": cold} {
		if !strings.Contains(output, "scratch.ts") {
			test.Errorf("the %s run after `git add -f` does not report scratch.ts, now tracked and unformatted:\n%s",
				name, output)
		}
	}
}
