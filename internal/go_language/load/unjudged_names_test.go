package load

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/settings"
)

// unjudgedNamesModule is a module of two packages, the root's and one in a directory of its own, each a Go file
// steward's whole tree key holds by name for load (command/steward's namesJudged, #83fbr26).
var unjudgedNamesModule = map[string]string{
	"go.mod":                 "module example.com/unjudged\n\ngo 1.27\n",
	"unjudged.go":            "// Package unjudged is read.\npackage unjudged\n\nimport _ \"example.com/unjudged/elsewhere\"\n",
	"elsewhere/elsewhere.go": "// Package elsewhere is read.\npackage elsewhere\n",
}

// unjudgedFolder is a folder of names load's namesJudged matches none of, its case folded: a document, notes, data, a
// picture's name and a document named in capitals, one level down and two, as PR #816's new root folder was.
var unjudgedFolder = map[string]string{
	"notes/README.md":        "# notes\n",
	"notes/plan.txt":         "plan\n",
	"notes/data.json":        "{}\n",
	"notes/deeper/table.csv": "a,b\n",
	"notes/deeper/image.png": "png\n",
	"notes/deeper/NOTES.MD":  "# NOTES\n",
}

// walkedAnswer is what load's tree tests make of a workspace, read at its root: the workspace and census
// project reads, the package listing, which requireGoListsAnswer holds the in-process lister to go list's, and the
// directories go's walk of ./... reaches, each of which requireBuildsReadAsGoBuild holds to read as go/build reads it.
type walkedAnswer struct {
	workspace   project.Workspace
	census      project.Census
	packages    []*listedPackage
	roots       map[string]bool
	testOnly    map[string]bool
	directories []string
	passed      []string
}

// answerAt is the walkedAnswer of the workspace at root, under the host's build alone.
func answerAt(test *testing.T, root string) walkedAnswer {
	test.Helper()
	workspace, workspaceError := project.ReadWorkspace(root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	census, censusError := project.TakeCensus(workspace, settings.IgnoreScope{})
	if censusError != nil {
		test.Fatal(censusError)
	}
	listed := requireGoListsAnswer(test, root, workspace.Environment(), workspace.Patterns())
	buildContext, goFlags := goEnvironmentOf(test, root, workspace.Environment()).Target()
	directories := packageDirectoriesOf(test, root, ".")
	passed := requireBuildsReadAsGoBuild(test, workspace, []project.Build{project.HostBuild(buildContext, goFlags)},
		directories, true)
	slices.Sort(passed)
	return walkedAnswer{workspace: workspace, census: census, packages: listed.packages, roots: listed.roots,
		testOnly: listed.testOnly, directories: directories, passed: passed}
}

// Load's walks pass every name its whole tree key leaves out by unread (command/steward's namesJudged, #83fbr26): a
// folder of names namesJudged matches none of, planted beside the module's packages, leaves the workspace, the census,
// the package listing and the directories outside it as they were, and each directory of the folder, which go's walk
// lists as it lists every directory, reads as go/build reads it, a directory of no package. So the key, which a folder
// like it moves no part of, replays an answer the folder could not have changed.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeListingFiles(test, root, unjudgedNamesModule)
	without := answerAt(test, root)
	writeListingFiles(test, root, unjudgedFolder)
	with := answerAt(test, root)
	if !reflect.DeepEqual(with.workspace, without.workspace) || !reflect.DeepEqual(with.census, without.census) {
		test.Errorf("the workspace and census moved with the folder: %+v and %+v, without it %+v and %+v",
			with.workspace, with.census, without.workspace, without.census)
	}
	if !reflect.DeepEqual(with.packages, without.packages) || !reflect.DeepEqual(with.roots, without.roots) ||
		!reflect.DeepEqual(with.testOnly, without.testOnly) {
		test.Errorf("the listing moved with the folder: roots %v, without it %v", sortedKeys(with.roots),
			sortedKeys(without.roots))
	}
	if len(without.roots) != 2 {
		test.Errorf("listed the roots %v, want the module's two packages", sortedKeys(without.roots))
	}
	folder := filepath.Join(root, "notes")
	inFolder := func(directory string) bool {
		return directory == folder || strings.HasPrefix(directory, folder+string(filepath.Separator))
	}
	if outside := slices.DeleteFunc(slices.Clone(with.passed), inFolder); !slices.Equal(outside, without.passed) {
		test.Errorf("the directories outside the folder read %v, without it %v", outside, without.passed)
	}
	planted := slices.DeleteFunc(slices.Clone(with.directories), func(directory string) bool {
		return !inFolder(directory)
	})
	if len(planted) != 2 {
		test.Errorf("go's walk reached %v of the folder, want it and the directory below it", planted)
	}
	for _, directory := range planted {
		if !slices.Contains(with.passed, directory) {
			test.Errorf("%s did not read as go/build reads it", directory)
		}
	}
	if !slices.Equal(without.passed, slices.Sorted(slices.Values(without.directories))) {
		test.Errorf("without the folder %v read as go/build reads them, want every one of %v", without.passed,
			without.directories)
	}
}
