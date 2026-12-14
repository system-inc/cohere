package guard

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/concurrency_tests"
	"github.com/system-inc/cohere/internal/testing/repository"
	"github.com/system-inc/cohere/modules/go_listing"
	"github.com/system-inc/steward-go/source/gotest"
)

// unjudgedNamesModule is a module the guards' walks each find something in, every file a name steward's whole tree
// key holds for guard (whole_tree_readers' NamesJudged, #83fbr26): a shelved module, a rule package with a concurrency
// test, the rule interface's ForDisplay and a reference to it, and a settings file, Cohere.ts. Its go.mod requires the
// shelved module, replaced by its directory, so go can list it without a vendor directory and refuses it with one out
// of step.
var unjudgedNamesModule = map[string]string{
	"go.mod": "module example.com/unjudged\n\ngo 1.27\n\nrequire example.com/kept v0.0.0\n\n" +
		"replace example.com/kept => ./modules/kept\n",
	"modules/kept/go.mod":                               "module example.com/kept\n\ngo 1.27\n",
	"modules/kept/kept.go":                              "// Package kept is shelved.\npackage kept\n",
	"internal/typescript_language/rules/probe/probe.go": "// Package probe is a rule.\npackage probe\n",
	"internal/typescript_language/rules/probe/probe_concurrency_test.go": "package probe\n\nimport \"testing\"\n\n" +
		"func TestProbesSideBySide(test *testing.T) {}\n",
	"internal/typescript_language/rule/given.go": "// Package rule holds Given.\npackage rule\n\n" +
		"type Given struct{}\n\nfunc (given Given) ForDisplay() int { return 0 }\n\n" +
		"func shown(given Given) int { return given.ForDisplay() }\n",
	"internal/fixture/testdata/Cohere.ts": "export default {};\n",
}

// unjudgedFolder is a folder of names guard's NamesJudged matches none of, its case folded: a document, notes, data, a
// picture's name and a document named in capitals, one level down and two, as PR #816's new root folder was, and a
// TypeScript file of each kind but a settings file, which the settings files' walk passes by.
var unjudgedFolder = map[string]string{
	"README.md":          "# notes\n",
	"plan.txt":           "plan\n",
	"data.json":          "{}\n",
	"deeper/table.csv":   "a,b\n",
	"deeper/image.png":   "png\n",
	"deeper/NOTES.MD":    "# NOTES\n",
	"source.ts":          "export const source = 1;\n",
	"deeper/view.tsx":    "export const view = 1;\n",
	"deeper/module.mts":  "export const module = 1;\n",
	"deeper/common.cts":  "export const common = 1;\n",
	"deeper/Settings.ts": "export default {};\n",
}

// unjudgedFolderPlaces are where the folder is planted: at the module's root, and inside the rule package, a
// directory go/build lists.
var unjudgedFolderPlaces = []string{"notes", "internal/typescript_language/rules/probe/notes"}

// judgedControls are names guard's walks act on, slash paths below the fixture's root, one for each pattern of its
// NamesJudged (whole_tree_readers' NamesJudged, #83fbr26) the fixture can show acted on: a Go file; a file of each kind
// go/build lists by name (whole_tree_readers.BuildSourceSuffixes), in the rule package, whose listing names it; a
// go.mod, which makes its folder a stray module; the root's go.sum and go.work, which build_inputs opens beside the
// module and the workspace it lists through, and the root's go.work.sum, which it opens beside that go.work, planted
// in a workspace's fixture (workspaceControls); a vendor directory, out of step with the go.mod's requirement, and a
// modules.txt in it, each of which has go refuse the listing; a folder on the modules shelf, which the shelf guard
// finds without a go.mod; the TypeScript shims, which the shelf guard stats by name; and a settings file, Cohere.ts,
// which the settings files' walk finds (settingsFilesUnder). Steward parses this list and holds each control to a
// pattern of the declaration (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), so a pattern dropped from it is red
// there.
var judgedControls = []string{
	"notes/control.go",
	"internal/typescript_language/rules/probe/control.c",
	"internal/typescript_language/rules/probe/control.cc",
	"internal/typescript_language/rules/probe/control.cxx",
	"internal/typescript_language/rules/probe/control.cpp",
	"internal/typescript_language/rules/probe/control.m",
	"internal/typescript_language/rules/probe/control.h",
	"internal/typescript_language/rules/probe/control.hh",
	"internal/typescript_language/rules/probe/control.hpp",
	"internal/typescript_language/rules/probe/control.hxx",
	"internal/typescript_language/rules/probe/control.f",
	"internal/typescript_language/rules/probe/control.F",
	"internal/typescript_language/rules/probe/control.for",
	"internal/typescript_language/rules/probe/control.f90",
	"internal/typescript_language/rules/probe/control.s",
	"internal/typescript_language/rules/probe/control.S",
	"internal/typescript_language/rules/probe/control.sx",
	"internal/typescript_language/rules/probe/control.swig",
	"internal/typescript_language/rules/probe/control.swigcxx",
	"internal/typescript_language/rules/probe/control.syso",
	"notes/go.mod",
	"go.sum",
	"go.work",
	"go.work.sum",
	"vendor",
	"vendor/modules.txt",
	"modules/control",
	"libraries/typescript_shim",
	"notes/Cohere.ts",
}

// controlContents are the bytes a control is planted with, where an empty file would not show its name acted on; a
// control not here is an empty file, and one of controlDirectories an empty directory.
var controlContents = map[string]string{
	"notes/control.go": "// Package notes is read.\npackage notes\n",
	"notes/go.mod":     "module example.com/notes\n\ngo 1.27\n",
	"go.work":          "go 1.27\n\nuse .\n",
	// A module the go.mod doesn't require, which go refuses as inconsistent vendoring.
	"vendor/modules.txt": "# example.com/dependency v1.0.0\n## explicit\nexample.com/dependency\n",
}

// controlDirectories are the controls the walks act on as a directory, each planted empty.
var controlDirectories = []string{"vendor", "modules/control", "libraries/typescript_shim"}

// workspaceControls are the controls of judgedControls the walks act on only in a workspace, each planted in
// unjudgedNamesWorkspace's fixture rather than the module's: a go.work.sum, which build_inputs opens only beside the
// go.work it lists through, so one planted where go finds no go.work is passed by.
var workspaceControls = []string{"go.work.sum"}

// unjudgedNamesWorkspace is unjudgedNamesModule with a go.work at its root that uses it, the fixture
// workspaceControls are planted in.
var unjudgedNamesWorkspace = func() map[string]string {
	workspace := maps.Clone(unjudgedNamesModule)
	workspace["go.work"] = controlContents["go.work"]
	return workspace
}()

// listedPackage is what go list says of one of the module's own packages, its directory from the module's root.
type listedPackage struct {
	importPath string
	directory  string
	// files are the names in every list build_inputs records, and in its tests'.
	files []string
	// failure is the package's own error, as go list's -e reports it.
	failure string
}

// guardWalksAnswer is what the guards' walks that take a root make of a module written there, each path from that root.
type guardWalksAnswer struct {
	shelf            moduleShelfReading
	settingsFiles    []string
	sealed           []string
	unsealed         []string
	concurrency      map[string]string
	testFiles        []string
	importers        []staticcheckIntermediateRepresentationImport
	read             int
	optionsProblems  []string
	sourceFiles      []string
	ruleFiles        []string
	exceptionsGone   []string
	goListing        string
	listRefused      bool
	listedPackages   []listedPackage
	listedFilesCount int
	opened           int
}

// guardWalksAt is the guardWalksAnswer of the module at root, or why it couldn't be read. It runs on goroutines
// gotest.PlantUnjudgedNames starts, so what it reads itself fails by its error, which reaches the test; the shelf's
// reading, the test files', the ForDisplay census and build_inputs' fail by stopping their goroutine, which
// PlantUnjudgedNames refuses by the control's name, never reading it as moved.
func guardWalksAt(test *testing.T, root string) (guardWalksAnswer, error) {
	test.Helper()
	fromRoot := func(paths []string) ([]string, error) {
		relative := make([]string, 0, len(paths))
		for _, path := range paths {
			native, relativeError := filepath.Rel(root, path)
			if relativeError != nil {
				return nil, relativeError
			}
			relative = append(relative, filepath.ToSlash(native))
		}
		slices.Sort(relative)
		return relative, nil
	}
	answer := guardWalksAnswer{
		shelf:           readModuleShelf(test, root),
		optionsProblems: optionsDisplayProblems(test, root),
	}
	var walkError error
	answer.settingsFiles, walkError = fromRoot(settingsFilesUnder(root))
	if walkError != nil {
		return guardWalksAnswer{}, walkError
	}
	answer.testFiles, walkError = fromRoot(repository.OurTestFiles(test, root))
	if walkError != nil {
		return guardWalksAnswer{}, walkError
	}
	answer.sealed, answer.unsealed, walkError = unsealedTestMains(root)
	if walkError != nil {
		return guardWalksAnswer{}, walkError
	}
	answer.concurrency, walkError = concurrency_tests.Directories(root)
	if walkError != nil {
		return guardWalksAnswer{}, walkError
	}
	answer.importers, answer.read, walkError = staticcheckIntermediateRepresentationImporters(root)
	if walkError != nil {
		return guardWalksAnswer{}, walkError
	}
	answer.sourceFiles, walkError = goSourceFilesIn(os.DirFS(root))
	if walkError != nil {
		return guardWalksAnswer{}, walkError
	}
	answer.ruleFiles, walkError = goFilesAtDepth(os.DirFS(filepath.Join(root, "internal/typescript_language/rules")), 1)
	if walkError != nil {
		return guardWalksAnswer{}, walkError
	}
	answer.exceptionsGone = slices.Sorted(maps.Keys(goneExceptions(root)))
	answer.goListing, answer.listRefused, answer.opened = goListed(test, root)
	if answer.listRefused {
		// build_inputs fails the test on a listing go refuses, as it refuses a vendor directory out of step.
		return answer, nil
	}
	lists := append(go_listing.BuildFileLists(), go_listing.IgnoredGoFiles, go_listing.IgnoredOtherFiles,
		go_listing.TestGoFiles)
	for _, listed := range build_inputs.Listing(test, root, []string{"ImportPath", "Dir", "TestGoFiles", "Error"},
		"-e", "-buildvcs=false", "./...") {
		if listed.Standard {
			continue
		}
		directory, relativeError := fromRoot([]string{listed.Directory})
		if relativeError != nil {
			return guardWalksAnswer{}, relativeError
		}
		each := listedPackage{importPath: listed.ImportPath, directory: directory[0], files: listed.SourceFiles(lists)}
		if listed.Error != nil {
			each.failure = listed.Error.Message
		}
		answer.listedPackages = append(answer.listedPackages, each)
		answer.listedFilesCount += len(listed.GoFiles) + len(listed.TestGoFiles)
	}
	return answer, nil
}

// goListedFields are the fields goListed has go print of each package: its import path, every list of its files and
// its error, and never its directory, whose path go spells as the real one a link leads to.
var goListedFields = []string{"ImportPath", "GoFiles", "CgoFiles", "CFiles", "CXXFiles", "MFiles", "HFiles", "FFiles",
	"SFiles", "SwigFiles", "SwigCXXFiles", "SysoFiles", "IgnoredGoFiles", "IgnoredOtherFiles", "TestGoFiles", "Error"}

// goListed is go's listing of the module at root with cgo on, goListedFields of each package, or what it says when it
// refuses to list the module at all, as it refuses a vendor directory out of step with the go.mod, root's path taken
// out, whether it refused, and when it didn't, how many files and directories build_inputs.Record opens and stats for
// the listing build_inputs makes. go runs in root by its -C flag, so this process reads nothing above root to place
// it: a Dir from build_inputs.OutsideModule would stat a go.mod in every folder up to the file system's root. A listing
// go refuses reads nothing a Record could, and one it gives is recorded here.
func goListed(test *testing.T, root string) (string, bool, int) {
	test.Helper()
	command := exec.Command("go", "-C", root, "list", "-e", "-buildvcs=false",
		"-json="+strings.Join(goListedFields, ","), "./...")
	// go lists a package's C, C++, Objective-C and `swig` files only with cgo on, which it turns off when no C compiler
	// is on `PATH`, as in the integrate job's run of this package, whose `PATH` is go's own `bin`. Listing needs no
	// compiler, so cgo is on here whatever the run's.
	command.Env = append(os.Environ(), "CGO_ENABLED=1")
	output, listError := command.CombinedOutput()
	// A refusal is only ever compared to an answer that holds none, so how a path in it is spelled, root or the real
	// path a link leads to, moves no comparison.
	listing := strings.ReplaceAll(string(output), root, "<root>")
	if listError != nil {
		return listing, true, 0
	}
	return listing, false, build_inputs.Record(test, root, "-e", "-buildvcs=false", "./...")
}

// layFiles writes files, each named by its slash-separated path, below root, or says why it couldn't.
func layFiles(root string, files map[string]string) error {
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

// layControl plants control, one of judgedControls, below root: a directory of controlDirectories, else a file holding
// its controlContents.
func layControl(root string, control string) error {
	if slices.Contains(controlDirectories, control) {
		return os.MkdirAll(filepath.Join(root, filepath.FromSlash(control)), 0o755)
	}
	return layFiles(root, map[string]string{control: controlContents[control]})
}

// unjudgedFolders is unjudgedFolder at each of unjudgedFolderPlaces, each file by its slash path below the fixture's
// root.
func unjudgedFolders() map[string]string {
	folders := map[string]string{}
	for _, place := range unjudgedFolderPlaces {
		for name, contents := range unjudgedFolder {
			folders[place+"/"+name] = contents
		}
	}
	return folders
}

// Guard's walks pass every name its whole tree key leaves out by unread (whole_tree_readers' NamesJudged, #83fbr26): a
// folder of names NamesJudged matches none of, planted at a module's root and inside one of its packages, leaves what
// each walk that takes a root makes of the module as it was: the shelf's reading, the settings files found, the
// test directories and their TestMains, the concurrency tests, the test files, the Go files read for their imports,
// for ForDisplay and by depth, and go list's packages. Each answer is read in a module of its own, since build_inputs
// records a listing once per directory. So the key, which a folder like it moves no part of, replays an answer the
// folder could not have changed. The walks written inline in their tests, the gofmt, trim and Go cache guards', act
// on a name only as staticcheckIntermediateRepresentationImporters does, by its `.go` ending. Each of judgedControls,
// planted beside the folder alone, moves that answer (gotest.PlantUnjudgedNames), so a walk that comes to pass one of
// those names by is red here, by its control's name: each of workspaceControls in a workspace's fixture, which the
// folder is held to leave as it was too, and every other in the module's.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	fixtures := test.TempDir()
	planted := func(files map[string]string, controls []string) gotest.PlantedNames[guardWalksAnswer] {
		return gotest.PlantedNames[guardWalksAnswer]{
			Lay: func() (string, error) {
				root, makeError := os.MkdirTemp(fixtures, "fixture")
				if makeError != nil {
					return "", makeError
				}
				return root, layFiles(root, files)
			},
			Read:     func(root string) (guardWalksAnswer, error) { return guardWalksAt(test, root) },
			Unjudged: unjudgedFolders(),
			Controls: controls,
			Plant:    layControl,
		}
	}
	withoutAnswer, _, failures := gotest.PlantUnjudgedNames(planted(unjudgedNamesModule,
		slices.DeleteFunc(slices.Clone(judgedControls), func(control string) bool {
			return slices.Contains(workspaceControls, control)
		})))
	workspaceAnswer, _, workspaceFailures := gotest.PlantUnjudgedNames(planted(unjudgedNamesWorkspace,
		workspaceControls))
	for _, failure := range slices.Concat(failures, workspaceFailures) {
		test.Error(failure)
	}
	// A listing go refuses opens nothing, so a workspace control could only show its name passed by.
	if workspaceAnswer.listRefused {
		test.Errorf("go refused to list the workspace's fixture: %s", workspaceAnswer.goListing)
	}
	if want := []string{"modules/kept"}; !slices.Equal(withoutAnswer.shelf.modules, want) {
		test.Errorf("the shelf read %v, want %v", withoutAnswer.shelf.modules, want)
	}
	if want := []string{"internal/fixture/testdata/Cohere.ts"}; !slices.Equal(withoutAnswer.settingsFiles, want) {
		test.Errorf("found the settings files %v, want %v", withoutAnswer.settingsFiles, want)
	}
	if len(withoutAnswer.concurrency) != 1 || len(withoutAnswer.testFiles) != 1 || len(withoutAnswer.unsealed) != 1 {
		test.Errorf("found the concurrency tests %v, the test files %v and the unsealed test mains %v, want the "+
			"probe's one each", withoutAnswer.concurrency, withoutAnswer.testFiles, withoutAnswer.unsealed)
	}
	if withoutAnswer.read != 3 || len(withoutAnswer.sourceFiles) != 3 || len(withoutAnswer.ruleFiles) != 2 {
		test.Errorf("read %d Go files for their imports, %v as sources and %v as rule files, want 3, 3 and 2",
			withoutAnswer.read, withoutAnswer.sourceFiles, withoutAnswer.ruleFiles)
	}
	if len(withoutAnswer.optionsProblems) != 0 {
		test.Errorf("the ForDisplay census found %v, want nothing", withoutAnswer.optionsProblems)
	}
	if len(withoutAnswer.listedPackages) != 2 || withoutAnswer.listedFilesCount != 3 || withoutAnswer.listRefused {
		test.Errorf("go list read %+v, saying %s, want the module's two packages and their three files",
			withoutAnswer.listedPackages, withoutAnswer.goListing)
	}
	if want := []string{"libraries/typescript_go", "libraries/typescript_shim"}; !slices.Equal(
		withoutAnswer.exceptionsGone, want) {
		test.Errorf("the shelf's exceptions gone are %v, want %v", withoutAnswer.exceptionsGone, want)
	}
}
