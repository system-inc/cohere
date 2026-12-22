package check

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/disk_reads"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/disk_reads_testing"
	"github.com/system-inc/cohere/internal/testing/git_index_testing"
	"github.com/system-inc/cohere/internal/testing/temporary_links"
)

// reportedReadsChildVariable hands TestReportedReadsChild the directory holding its root, and is unset in any other
// run.
const reportedReadsChildVariable = "COHERE_REPORTED_READS_CHILD"

// The look for a generated file's generator asks the disk through the run's reads, so a run that may be replayed names
// every path it was decided by (#954wsqn).
func TestTheGeneratorLookAsksTheDiskThroughItsReads(test *testing.T) {
	test.Parallel()
	disk_reads_testing.RequireReported(test, "own_generators.go")
}

// Every path that reading a workspace, taking its census and looking for a generated file's generator ask the disk
// about is one they name, whichever package does the asking: the process that runs them logs each file it opens and
// each path it looks for, as go test's cache has it do, and that log is held to what their reads named. A reader's own
// file is held by its syntax (disk_reads_testing.RequireReported), which cannot see a helper elsewhere that reads for
// it.
//
// The tree gives each reader what it reads: a go.work over a clone with ignore files, a tracked file they exclude and a
// worktree's `.git` file, a module through a link, a nested module holding the generator, and a repository of its own
// below one.
//
// A look at a directory above a named path is not one to name, since the named path is found through it: resolving
// links asks about each. Beside those, only a repository's config is left out, which gitignore says why.
func TestEveryPathTheReadersAskIsNamed(test *testing.T) {
	test.Parallel()
	if runtime.GOOS == "windows" {
		test.Skip("a link needs a privilege on Windows")
	}
	parent, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	for name, contents := range map[string]string{
		"root/go.work":                       "go 1.27\n\nuse (\n\t./clone\n\t./linked\n\t./tree\n)\n",
		"root/clone/.git/HEAD":               "ref: refs/heads/main\n",
		"root/clone/.git/config":             "[core]\n",
		"root/clone/.git/info/exclude":       "excluded.go\n",
		"root/clone/.gitignore":              "ignored.go\n",
		"root/clone/go.mod":                  "module example.com/clone\n",
		"root/clone/clone.go":                "package clone\n",
		"root/clone/ignored.go":              "package clone\n",
		"root/clone/inner/.gitignore":        "*.txt\n",
		"root/clone/inner/inner.go":          "package inner\n",
		"root/clone/own/.git/HEAD":           "ref: refs/heads/main\n",
		"root/clone/own/own.go":              "package own\n",
		"root/clone/tools/go.mod":            "module example.com/tools\n",
		"root/clone/tools/make/main.go":      "package make\n",
		"root/clone/tools/make/second.go":    "package make\n",
		"main/.git/worktrees/tree/commondir": "../..\n",
		"main/.git/config":                   "[core]\n",
		"main/.git/info/exclude":             "nothing\n",
		"root/tree/.git":                     "gitdir: ../../main/.git/worktrees/tree\n",
		"root/tree/go.mod":                   "module example.com/tree\n",
		"root/tree/tree.go":                  "package tree\n",
		"elsewhere/go.mod":                   "module example.com/linked\n",
		"elsewhere/group/a/a.go":             "package a\n",
	} {
		path := filepath.Join(parent, name)
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	for gitDirectory, tracked := range map[string][]string{
		"root/clone/.git":          {"clone.go", "ignored.go"},
		"main/.git/worktrees/tree": {"tree.go"},
	} {
		if writeError := git_index_testing.Write(filepath.Join(parent, gitDirectory), tracked...); writeError != nil {
			test.Fatal(writeError)
		}
	}
	temporary_links.Make(test, filepath.Join(parent, "elsewhere"), filepath.Join(parent, "root/linked"))

	log, answer := filepath.Join(test.TempDir(), "testlog"), filepath.Join(test.TempDir(), "named.json")
	child := exec.Command(os.Args[0], "-test.run=^TestReportedReadsChild$", "-test.testlogfile="+log)
	// `GO111MODULE=off` has test_log.Trim keep the log whole: it drops what go's cache never reads back, every path
	// outside this module, which is all this test reads. The child runs no go command to be told by it.
	child.Env = append(os.Environ(), "GO111MODULE=off",
		reportedReadsChildVariable+"="+parent+string(os.PathListSeparator)+answer)
	if output, childError := child.CombinedOutput(); childError != nil {
		test.Fatalf("the child that runs the readers failed: %v\n%s", childError, output)
	}
	logged, logError := os.ReadFile(log)
	if logError != nil {
		test.Fatal(logError)
	}
	encoded, answerError := os.ReadFile(answer)
	if answerError != nil {
		test.Fatal(answerError)
	}
	var named disk_reads.Named
	if decodeError := json.Unmarshal(encoded, &named); decodeError != nil {
		test.Fatal(decodeError)
	}
	every := slices.Concat(named.Files, named.Directories, named.Probed, named.Absent)
	unnamed := map[string]bool{
		filepath.Join(parent, "root/clone/.git/config"):    true,
		filepath.Join(parent, "main/.git/config"):          true,
		filepath.Join(parent, "root/clone/.git/commondir"): true,
	}
	asked := 0
	for line := range strings.Lines(string(logged)) {
		question, path, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		if (question != "open" && question != "stat") || !strings.HasPrefix(path, parent+string(filepath.Separator)) {
			continue
		}
		asked++
		path = filepath.Clean(path)
		if slices.Contains(every, path) || unnamed[path] {
			continue
		}
		if question == "stat" && slices.ContainsFunc(every, func(each string) bool {
			return strings.HasPrefix(each, path+string(filepath.Separator))
		}) {
			continue
		}
		test.Errorf("the readers asked the disk (%s) about %s and named it nowhere, so a replay outlives a change "+
			"to it", question, path)
	}
	// The log held the readers' questions at all: one for each file, at the least.
	if asked < 20 {
		test.Fatalf("the child's log holds %d questions about the tree, so it watched nothing:\n%s", asked, logged)
	}
	for _, want := range []string{"root/clone/.gitignore", "root/clone/.git/info/exclude", "root/clone/.git/index",
		"root/clone/tools/make/main.go", "root/tree/.git", "main/.git/info/exclude"} {
		if !slices.Contains(named.Files, filepath.Join(parent, want)) {
			test.Errorf("the files named do not hold %s: %q", want, named.Files)
		}
	}
	for _, want := range []string{"elsewhere/group", "root/clone/inner", "root/clone/tools/make"} {
		if !slices.Contains(named.Directories, filepath.Join(parent, want)) {
			test.Errorf("the listings named do not hold %s: %q", want, named.Directories)
		}
	}
}

// TestReportedReadsChild is TestEveryPathTheReadersAskIsNamed's child, and does nothing in any other run.
// Not parallel: it is the whole of the child's run, which logs everything the process asks the disk.
func TestReportedReadsChild(test *testing.T) {
	parent, answer, isChild := strings.Cut(os.Getenv(reportedReadsChildVariable), string(os.PathListSeparator))
	if !isChild {
		return
	}
	reads := disk_reads.New()
	root := filepath.Join(parent, "root")
	workspace, workspaceError := project.ReadWorkspaceThrough(reads, root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	if _, censusError := project.TakeCensus(workspace, settings_file.IgnoreScope{}); censusError != nil {
		test.Fatal(censusError)
	}
	own := newOwnGenerators(root, reads)
	for _, words := range []string{"by make.", "by clone/tools/make.", "by missing/make."} {
		generated := storedFile{Name: filepath.Join(root, "clone/inner/inner.go"), Generated: true, Generator: words}
		if own.writes(generated) {
			test.Errorf("%q is judged a generator of the run's own, and its package is not main", words)
		}
	}
	encoded, encodeError := json.Marshal(reads.Named())
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	if writeError := os.WriteFile(answer, encoded, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}
