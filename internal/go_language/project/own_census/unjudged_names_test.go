package own_census

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/settings"
)

// otherOperatingSystem is a `GOOS` other than the host's, which census_other.go is built for alone.
var otherOperatingSystem = map[bool]string{true: "linux", false: "windows"}[runtime.GOOS == "windows"]

// unjudgedNamesRepository is a repository holding one module, each name one steward's whole tree key holds for this
// reader (command/steward's namesJudged, #83fbr26): a Go file at its root, one built only on another platform than
// the host's, a package below it, and one Go file there its ignore file leaves out. Its `.git` is planted apart
// (writeCensusFixture).
var unjudgedNamesRepository = map[string]string{
	"go.mod":           "module example.com/census\n\ngo 1.27\n",
	".gitignore":       "inner/ignored.go\n",
	"census.go":        "// Package census is counted.\npackage census\n",
	"census_other.go":  "//go:build " + otherOperatingSystem + "\n\npackage census\n",
	"inner/inner.go":   "// Package inner is counted.\npackage inner\n",
	"inner/ignored.go": "package inner\n",
}

// unjudgedFolder is a folder of names this reader's namesJudged matches none of, its case folded: a document, notes,
// data, a picture's name and a document named in capitals, one level down and two.
var unjudgedFolder = map[string]string{
	"notes/README.md":        "# notes\n",
	"notes/plan.txt":         "plan\n",
	"notes/data.json":        "{}\n",
	"notes/deeper/table.csv": "a,b\n",
	"notes/deeper/image.png": "png\n",
	"notes/deeper/NOTES.MD":  "# NOTES\n",
}

// judgedControls are names this reader's walks act on, slash paths below the fixture's root, one for each pattern of
// its namesJudged but `**/go.work.sum` (command/steward's namesJudged, #83fbr26): a Go file, which the census counts, a
// go.mod and a `.git` in the inner package's directory, which make it a module of its own and a repository of its own,
// an ignore file there, which leaves its Go file out, and a go.work at the root, which makes the root a workspace's.
// A go.work.sum has none: its declaration follows judges, which hold it by content, and neither the census nor
// ReadWorkspace reads one. Steward parses this list and holds each control to a pattern of the declaration
// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), so a pattern dropped from it is red there.
var judgedControls = []string{
	"notes/control.go",
	"inner/go.mod",
	"inner/.git",
	"inner/.gitignore",
	"go.work",
}

// controlContents are the bytes each of judgedControls is planted with.
var controlContents = map[string]string{
	"notes/control.go": "// Package control is counted.\npackage control\n",
	"inner/go.mod":     "module example.com/census/inner\n\ngo 1.27\n",
	"inner/.git":       "gitdir: ../.git/modules/inner\n",
	"inner/.gitignore": "inner.go\n",
	"go.work":          "go 1.27\n\nuse .\n",
}

// censusAnswer is what the census test makes of a root: the workspace and census project reads, and the builds and
// unbuilt files BuildsFor reads from them.
type censusAnswer struct {
	workspace project.Workspace
	census    project.Census
	builds    []project.Build
	unbuilt   []project.Unbuilt
}

// censusAt is the censusAnswer of the root, under the host hostAt reads and ports of the host's platform and
// otherOperatingSystem on its architecture.
func censusAt(test *testing.T, root string) censusAnswer {
	test.Helper()
	workspace, readError := project.ReadWorkspace(root)
	if readError != nil {
		test.Fatal(readError)
	}
	census, censusError := project.TakeCensus(workspace, settings.IgnoreScope{})
	if censusError != nil {
		test.Fatal(censusError)
	}
	host := hostAt(test)
	ports := []project.Port{
		{OperatingSystem: host.OperatingSystem, Architecture: host.Architecture, CgoSupported: true},
		{OperatingSystem: otherOperatingSystem, Architecture: host.Architecture},
	}
	builds, unbuilt, buildsError := project.BuildsFor(census, host, ports, nil, os.ReadFile)
	if buildsError != nil {
		test.Fatal(buildsError)
	}
	return censusAnswer{workspace: workspace, census: census, builds: builds, unbuilt: unbuilt}
}

// writeFiles writes each of files below root, by its slash path, making its directories.
func writeFiles(test *testing.T, root string, files map[string]string) {
	test.Helper()
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// writeCensusFixture writes unjudgedNamesRepository below root, a repository's root: its `.git` is the least git
// reads as a repository, a `HEAD` naming a branch and empty `objects` and `refs`, holding no index, which the census
// reads as a repository that tracks nothing and git's ls-files lists as one listing nothing, so a go.work planted at
// the root has ReadWorkspace's git answer there. Every lookup of a repository from the fixture stops at its root, so
// no walk of the census reads above the test's temporary directory.
func writeCensusFixture(test *testing.T, root string) {
	test.Helper()
	for _, directory := range []string{"objects", "refs"} {
		if makeError := os.MkdirAll(filepath.Join(root, ".git", directory), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	writeFiles(test, root, map[string]string{".git/HEAD": "ref: refs/heads/main\n"})
	writeFiles(test, root, unjudgedNamesRepository)
}

// The census's walk passes every name its whole tree key leaves out by unread, and acts on a name of each pattern it
// keeps but one (command/steward's namesJudged, #83fbr26). A folder of names namesJudged matches none of, planted
// beside the repository's module, leaves the workspace, the census's files, those that are ours and those it excludes,
// and the builds and unbuilt files read from them as they were. So the key, which a folder like it moves no part of,
// replays an answer the folder could not have changed. Each of judgedControls, planted beside the folder alone, moves
// that answer, so a walk that comes to pass one of those names by is red here, its control's subtest named by it.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeCensusFixture(test, root)
	without := censusAt(test, root)
	writeFiles(test, root, unjudgedFolder)
	with := censusAt(test, root)
	if !reflect.DeepEqual(with, without) {
		test.Errorf("the census moved with the folder: ours %v, excluded %v, builds %v, without it %v, %v and %v",
			with.census.Ours, with.census.Excluded, with.builds, without.census.Ours, without.census.Excluded,
			without.builds)
	}
	if len(without.census.Ours) != 3 || len(without.census.Excluded) != 1 || len(without.builds) != 2 {
		test.Errorf("without the folder ours are %v, excluded %v and the builds %v, want three files ours, the "+
			"ignored one excluded, and the host's build and %s's", without.census.Ours, without.census.Excluded,
			without.builds, otherOperatingSystem)
	}

	for _, control := range judgedControls {
		test.Run(control, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeCensusFixture(test, root)
			writeFiles(test, root, unjudgedFolder)
			alone := censusAt(test, root)
			writeFiles(test, root, map[string]string{control: controlContents[control]})
			if reflect.DeepEqual(censusAt(test, root), alone) {
				test.Errorf("%s left the census's answer as it was, so its walks pass its name by", control)
			}
		})
	}
}
