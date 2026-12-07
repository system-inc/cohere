package load

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/written_repository"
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

// judgedControls are names load's walks act on, slash paths below the fixture's root, one for each pattern of its
// namesJudged (command/steward's namesJudged, #83fbr26) the fixture can show acted on: a Go file, a file of each kind
// go/build lists by name (buildSourceSuffixes), a go.mod, which makes its directory a module of its own, the root's
// go.work, which makes the fixture a workspace, a vendor directory at the module's root, which the lister doubts, and
// the modules.txt go reads in it, planted where the directory already is, the root's Cohere.jsonc, whose go block adds
// a build, and an ignore file, which leaves a package out of the census. Steward parses this list and holds each
// control to a pattern of the declaration (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), so a pattern dropped
// from it is red there.
//
// Two patterns have no control: go reads a go.sum or a go.work.sum only to check a module it fetches, which a sealed
// fixture, requiring none, never has it do. Each is keyed for what go reads of cohere's tree.
var judgedControls = []string{
	"notes/control.go",
	"notes/control.c",
	"notes/control.cc",
	"notes/control.cxx",
	"notes/control.cpp",
	"notes/control.m",
	"notes/control.h",
	"notes/control.hh",
	"notes/control.hpp",
	"notes/control.hxx",
	"notes/control.f",
	"notes/control.F",
	"notes/control.for",
	"notes/control.f90",
	"notes/control.s",
	"notes/control.S",
	"notes/control.sx",
	"notes/control.swig",
	"notes/control.swigcxx",
	"notes/control.syso",
	"notes/go.mod",
	"go.work",
	"vendor",
	"vendor/modules.txt",
	"Cohere.jsonc",
	".gitignore",
}

// controlContents are the bytes a control is planted with, where an empty file would not show its name acted on; a
// control not here is an empty file, and one of controlDirectories an empty directory.
var controlContents = map[string]string{
	"notes/control.go": "// Package notes is read.\npackage notes\n",
	"notes/go.mod":     "module example.com/notes\n\ngo 1.27\n",
	"go.work":          "go 1.27\n\nuse .\n",
	"Cohere.jsonc":     "{\"go\": {\"targets\": [\"linux/amd64\"]}}\n",
	".gitignore":       "elsewhere/\n",
	// A module the go.mod doesn't require, which go refuses as inconsistent vendoring.
	"vendor/modules.txt": "# example.com/dependency v1.0.0\n## explicit\nexample.com/dependency\n",
}

// controlDirectories are the controls the walks act on as a directory, each planted empty.
var controlDirectories = []string{"vendor"}

// walkedAnswer is what load's tree tests make of a workspace, read at its root: the workspace and census project
// reads, the builds the root's Cohere.jsonc adds, the directories go's walk of ./... reaches, each one's read by
// go/build, the lister's doubt, and the package listing, go list's, to which requireGoListsAnswer holds the in-process
// lister's when it doesn't doubt, and then the directories requireBuildsReadAsGoBuild holds to read as go/build reads
// them.
type walkedAnswer struct {
	workspace   project.Workspace
	census      project.Census
	targets     []project.Port
	directories []string
	built       map[string]importedDirectory
	doubt       string
	listError   string
	packages    []*listedPackage
	roots       map[string]bool
	testOnly    map[string]bool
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
	answer := walkedAnswer{workspace: workspace, census: census, built: map[string]importedDirectory{}}
	// The tree tests read cohere's Cohere.jsonc, which a fixture holds only once a control plants it.
	if _, statError := os.Stat(filepath.Join(root, "Cohere.jsonc")); statError == nil {
		ports, portsError := project.ReadPorts(root, workspace.Environment())
		if portsError != nil {
			test.Fatal(portsError)
		}
		answer.targets = settingsTargets(test, root, ports)
	}
	goEnvironment := goEnvironmentOf(test, root, workspace.Environment())
	buildContext, goFlags := goEnvironment.Target()
	answer.directories = packageDirectoriesOf(test, root, ".")
	for _, directory := range answer.directories {
		built, importError := buildContext.ImportDir(directory, 0)
		answer.built[directory] = importedDirectory{Built: built,
			Error: fmt.Sprintf("%T %v", importError, importError)}
	}
	_, answer.doubt = listInProcess(goEnvironment, workspace.Patterns(), nil, nil, nil, nil)
	if answer.doubt != "" {
		// The lister declines, so it has no answer to hold to go list's, whose own answer stands for the listing.
		listed, listError := listWithGoList(goEnvironment.guard, root, goEnvironment.fullEnvironment,
			workspace.Patterns(), nil)
		if listError != nil {
			answer.listError = listError.Error()
			return answer
		}
		answer.packages, answer.roots, answer.testOnly = listed.packages, listed.roots, listed.testOnly
		return answer
	}
	listed := requireGoListsAnswer(test, root, workspace.Environment(), workspace.Patterns())
	answer.packages, answer.roots, answer.testOnly = listed.packages, listed.roots, listed.testOnly
	answer.passed = requireBuildsReadAsGoBuild(test, workspace, []project.Build{project.HostBuild(buildContext,
		goFlags)}, answer.directories, true)
	slices.Sort(answer.passed)
	return answer
}

// within is answer with its directories, their reads and those that passed narrowed to the ones of kept: a directory a
// planting adds, which go's walk lists by any name, is left out, and one it takes away from kept is still missed.
func (answer walkedAnswer) within(kept []string) walkedAnswer {
	narrowed := answer
	isKept := func(directory string) bool { return slices.Contains(kept, directory) }
	narrowed.directories = slices.DeleteFunc(slices.Clone(answer.directories), func(directory string) bool {
		return !isKept(directory)
	})
	narrowed.passed = slices.DeleteFunc(slices.Clone(answer.passed), func(directory string) bool {
		return !isKept(directory)
	})
	narrowed.built = map[string]importedDirectory{}
	for directory, read := range answer.built {
		if isKept(directory) {
			narrowed.built[directory] = read
		}
	}
	return narrowed
}

// readsNoFile reports whether read is go/build's of a directory holding no file it lists, of any kind: no package,
// and every list of the Package empty.
func readsNoFile(read importedDirectory) bool {
	if read.Built == nil || !strings.HasPrefix(read.Error, "*build.NoGoError") {
		return false
	}
	fields := reflect.ValueOf(*read.Built)
	for index := range fields.NumField() {
		field := fields.Field(index)
		if (field.Kind() == reflect.Slice || field.Kind() == reflect.Map) && field.Len() > 0 {
			return false
		}
	}
	return true
}

// writeUnjudgedFixture writes the module and the unjudged folder into root, a repository of its own, as cohere's tree
// is, so its ignore files are read.
func writeUnjudgedFixture(test *testing.T, root string) {
	test.Helper()
	writeListingFiles(test, root, unjudgedNamesModule)
	if writeError := written_repository.Write(root); writeError != nil {
		test.Fatal(writeError)
	}
	writeListingFiles(test, root, unjudgedFolder)
}

// Load's walks pass every name its whole tree key leaves out by unread, and act on a name of each pattern it keeps
// (command/steward's namesJudged, #83fbr26). A folder of names namesJudged matches none of, planted beside the
// module's packages, leaves the workspace, the census, the builds, the package listing and every directory outside it
// and its read as they were, and each directory of the folder, which go's walk lists as it lists every directory,
// reads as go/build reads it, a directory of no file. So the key, which a folder like it moves no part of, replays an
// answer the folder could not have changed. Each of judgedControls, planted beside the folder alone, moves that answer,
// so a walk that comes to pass one of those names by is red here, its control's subtest named by it.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeListingFiles(test, root, unjudgedNamesModule)
	if writeError := written_repository.Write(root); writeError != nil {
		test.Fatal(writeError)
	}
	without := answerAt(test, root)
	writeListingFiles(test, root, unjudgedFolder)
	with := answerAt(test, root)
	if !reflect.DeepEqual(with.within(without.directories), without) {
		test.Errorf("the answer moved with the folder: roots %v, directories %v, without it %v and %v",
			sortedKeys(with.roots), with.directories, sortedKeys(without.roots), without.directories)
	}
	if len(without.roots) != 2 || without.doubt != "" {
		test.Errorf("listed the roots %v with the doubt %q, want the module's two packages and none",
			sortedKeys(without.roots), without.doubt)
	}
	folder := filepath.Join(root, "notes")
	planted := slices.DeleteFunc(slices.Clone(with.directories), func(directory string) bool {
		return directory != folder && !strings.HasPrefix(directory, folder+string(filepath.Separator))
	})
	if len(planted) != 2 {
		test.Errorf("go's walk reached %v of the folder, want it and the directory below it", planted)
	}
	for _, directory := range planted {
		if !slices.Contains(with.passed, directory) || !readsNoFile(with.built[directory]) {
			test.Errorf("%s did not read as go/build reads a directory of no file: %+v", directory,
				with.built[directory])
		}
	}
	if !slices.Equal(without.passed, slices.Sorted(slices.Values(without.directories))) {
		test.Errorf("without the folder %v read as go/build reads them, want every one of %v", without.passed,
			without.directories)
	}

	for _, control := range judgedControls {
		test.Run(control, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeUnjudgedFixture(test, root)
			planted := filepath.Join(root, filepath.FromSlash(control))
			// The control's own directory is there before it, so only its name can move the answer.
			if makeError := os.MkdirAll(filepath.Dir(planted), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			alone := answerAt(test, root)
			if slices.Contains(controlDirectories, control) {
				if makeError := os.Mkdir(planted, 0o755); makeError != nil {
					test.Fatal(makeError)
				}
			} else {
				writeListingFiles(test, root, map[string]string{control: controlContents[control]})
			}
			if reflect.DeepEqual(answerAt(test, root).within(alone.directories), alone) {
				test.Errorf("%s left the answer as it was, so load's walks pass %s by", control, path.Base(control))
			}
		})
	}
}
