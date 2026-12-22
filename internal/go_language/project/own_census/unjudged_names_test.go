package own_census

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/steward-go/source/gotest"
)

// otherOperatingSystem is a `GOOS` other than the host's, which census_other.go is built for alone.
var otherOperatingSystem = map[bool]string{true: "linux", false: "windows"}[runtime.GOOS == "windows"]

// unjudgedNamesRepository is a repository holding one module, each name one steward's whole tree key holds for this
// reader (whole_tree_readers' NamesJudged, #83fbr26): a Go file at its root, one built only on another platform than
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

// unjudgedFolder is a folder of names this reader's NamesJudged matches none of, its case folded: a document, notes,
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
// its NamesJudged (whole_tree_readers' NamesJudged, #83fbr26): a Go file, which the census counts, a go.mod and a
// `.git` in the inner package's directory, which make it a module of its own and a repository of its own, an ignore
// file there, which leaves its Go file out, and a go.work at the root, which makes the root a workspace's. Steward
// parses this list and holds each control to a pattern of the declaration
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
// unbuilt files BuildsFor reads from them. The census is what it says and not how it was taken (exportedCensus), and
// leftOut is what it says of a path when asked, "" for one it leaves in: each file it counts, and a C header of the
// same name beside it, which it counts nowhere (project.Census.LeftOut).
type censusAnswer struct {
	workspace project.Workspace
	census    project.Census
	leftOut   map[string]string
	builds    []project.Build
	unbuilt   []project.Unbuilt
}

// exportedCensus is census with every field it exports, one added later among them, and none it keeps to itself: what
// it keeps is each folder it walked, a folder whose names it judges nothing by included, which moves no answer.
func exportedCensus(census project.Census) project.Census {
	exported := project.Census{}
	from, to := reflect.ValueOf(census), reflect.ValueOf(&exported).Elem()
	for index := range from.NumField() {
		if from.Type().Field(index).IsExported() {
			to.Field(index).Set(from.Field(index))
		}
	}
	return exported
}

// censusAt is the censusAnswer of the root, under the host hostAt reads and ports of the host's platform and
// otherOperatingSystem on its architecture, or why it couldn't be read. It runs on goroutines gotest.PlantUnjudgedNames
// starts, so what it reads itself fails by its error, which reaches the test; hostAt fails by stopping its goroutine,
// which PlantUnjudgedNames refuses by the control's name, never reading it as moved.
func censusAt(test *testing.T, root string) (censusAnswer, error) {
	test.Helper()
	workspace, readError := project.ReadWorkspace(root)
	if readError != nil {
		return censusAnswer{}, readError
	}
	census, censusError := project.TakeCensus(workspace, settings_file.IgnoreScope{})
	if censusError != nil {
		return censusAnswer{}, censusError
	}
	host := hostAt(test)
	ports := []project.Port{
		{OperatingSystem: host.OperatingSystem, Architecture: host.Architecture, CgoSupported: true},
		{OperatingSystem: otherOperatingSystem, Architecture: host.Architecture},
	}
	builds, unbuilt, buildsError := project.BuildsFor(census, host, ports, nil, os.ReadFile)
	if buildsError != nil {
		return censusAnswer{}, buildsError
	}
	leftOut := map[string]string{}
	for _, file := range census.Files {
		for _, path := range []string{file, strings.TrimSuffix(file, ".go") + ".h"} {
			leftOut[path], _ = census.LeftOut(path)
		}
	}
	return censusAnswer{workspace: workspace, census: exportedCensus(census), leftOut: leftOut, builds: builds,
		unbuilt: unbuilt}, nil
}

// writeFiles writes each of files below root, by its slash path, making its directories, or says why it couldn't.
func writeFiles(root string, files map[string]string) error {
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			return makeError
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			return writeError
		}
	}
	return nil
}

// writeCensusFixture writes unjudgedNamesRepository below root, a repository's root, or says why it couldn't: its
// `.git` is the least git reads as a repository, a `HEAD` naming a branch and empty `objects` and `refs`, holding no
// index, which the census reads as a repository that tracks nothing and git's ls-files lists as one listing nothing,
// so a go.work planted at the root has ReadWorkspace's git answer there. Every lookup of a repository from the fixture
// stops at its root, so no walk of the census reads above the test's temporary directory.
func writeCensusFixture(root string) error {
	for _, directory := range []string{"objects", "refs"} {
		if makeError := os.MkdirAll(filepath.Join(root, ".git", directory), 0o755); makeError != nil {
			return makeError
		}
	}
	if writeError := writeFiles(root, map[string]string{".git/HEAD": "ref: refs/heads/main\n"}); writeError != nil {
		return writeError
	}
	return writeFiles(root, unjudgedNamesRepository)
}

// The census's walk passes every name its whole tree key leaves out by unread, and acts on a name of each pattern it
// keeps but one (whole_tree_readers' NamesJudged, #83fbr26). A folder of names NamesJudged matches none of, planted
// beside the repository's module, leaves the workspace, all the census exports, its files, those that are ours, those
// it excludes and its assembly, what it says of a path when asked, and the builds and unbuilt files read from them as
// they were. So the key, which a folder like it moves no part of, replays an answer the folder could not have changed.
// Each of judgedControls, planted beside the folder alone, moves that answer (gotest.PlantUnjudgedNames), each read in
// place before and after its planting, since the answer holds the fixture's root, so a walk that comes to pass one of
// those names by is red here, by its control's name.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	fixtures := test.TempDir()
	without, _, failures := gotest.PlantUnjudgedNames(gotest.PlantedNames[censusAnswer]{
		Lay: func() (string, error) {
			root, makeError := os.MkdirTemp(fixtures, "fixture")
			if makeError != nil {
				return "", makeError
			}
			return root, writeCensusFixture(root)
		},
		Read: func(root string) (censusAnswer, error) { return censusAt(test, root) },
		Difference: func(with censusAnswer, without censusAnswer) string {
			if reflect.DeepEqual(with, without) {
				return ""
			}
			return fmt.Sprintf("ours %v, excluded %v, left out %v, builds %v, without it %v, %v, %v and %v",
				with.census.Ours, with.census.Excluded, with.leftOut, with.builds, without.census.Ours,
				without.census.Excluded, without.leftOut, without.builds)
		},
		Unjudged: unjudgedFolder,
		Controls: judgedControls,
		InPlace:  true,
		Plant: func(root string, control string) error {
			return writeFiles(root, map[string]string{control: controlContents[control]})
		},
	})
	for _, failure := range failures {
		test.Error(failure)
	}
	if len(without.census.Ours) != 3 || len(without.census.Excluded) != 1 || len(without.builds) != 2 {
		test.Errorf("without the folder ours are %v, excluded %v and the builds %v, want three files ours, the "+
			"ignored one excluded, and the host's build and %s's", without.census.Ours, without.census.Excluded,
			without.builds, otherOperatingSystem)
	}
}
