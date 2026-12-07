package guard

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/concurrency_tests"
	"github.com/system-inc/cohere/internal/testing/repository"
	"github.com/system-inc/cohere/internal/testing/typescript_fixtures"
)

// unjudgedNamesModule is a module the guards' walks each find something in, every file a name steward's whole tree
// key holds for guard (command/steward's namesJudged, #83fbr26): a shelved module, a rule package with a concurrency
// test, the rule interface's ForDisplay and a reference to it, and a TypeScript fixture.
var unjudgedNamesModule = map[string]string{
	"go.mod":               "module example.com/unjudged\n\ngo 1.27\n",
	"modules/kept/go.mod":  "module example.com/kept\n\ngo 1.27\n",
	"modules/kept/kept.go": "// Package kept is shelved.\npackage kept\n",
	"internal/typescript_language/rules/probe/probe.go": "// Package probe is a rule.\npackage probe\n",
	"internal/typescript_language/rules/probe/probe_concurrency_test.go": "package probe\n\nimport \"testing\"\n\n" +
		"func TestProbesSideBySide(test *testing.T) {}\n",
	"internal/typescript_language/rule/given.go": "// Package rule holds Given.\npackage rule\n\n" +
		"type Given struct{}\n\nfunc (given Given) ForDisplay() int { return 0 }\n\n" +
		"func shown(given Given) int { return given.ForDisplay() }\n",
	"internal/fixture/testdata/sample.ts": "export const sample = 1;\n",
}

// unjudgedFolder is a folder of names guard's namesJudged matches none of, its case folded: a document, notes, data, a
// picture's name and a document named in capitals, one level down and two, as PR #816's new root folder was.
var unjudgedFolder = map[string]string{
	"README.md":        "# notes\n",
	"plan.txt":         "plan\n",
	"data.json":        "{}\n",
	"deeper/table.csv": "a,b\n",
	"deeper/image.png": "png\n",
	"deeper/NOTES.MD":  "# NOTES\n",
}

// unjudgedFolderPlaces are where the folder is planted: at the module's root, and inside the rule package, a
// directory go/build lists.
var unjudgedFolderPlaces = []string{"notes", "internal/typescript_language/rules/probe/notes"}

// listedPackage is what go list says of one of the module's own packages, its directory from the module's root.
type listedPackage struct {
	importPath        string
	directory         string
	goFiles           []string
	testGoFiles       []string
	ignoredOtherFiles []string
}

// guardWalksAnswer is what the guards' walks that take a root make of a module laid there, each path from that root.
type guardWalksAnswer struct {
	shelf            moduleShelfReading
	typeScript       []string
	sealed           []string
	unsealed         []string
	concurrency      map[string]string
	testFiles        []string
	importers        []staticcheckIntermediateRepresentationImport
	read             int
	optionsProblems  []string
	sourceFiles      []string
	ruleFiles        []string
	listedPackages   []listedPackage
	listedFilesCount int
}

// guardWalksAt is the guardWalksAnswer of the module at root.
func guardWalksAt(test *testing.T, root string) guardWalksAnswer {
	test.Helper()
	fromRoot := func(paths []string) []string {
		relative := make([]string, 0, len(paths))
		for _, path := range paths {
			native, relativeError := filepath.Rel(root, path)
			if relativeError != nil {
				test.Fatal(relativeError)
			}
			relative = append(relative, filepath.ToSlash(native))
		}
		slices.Sort(relative)
		return relative
	}
	answer := guardWalksAnswer{
		shelf:           readModuleShelf(test, root),
		typeScript:      fromRoot(typescript_fixtures.Under(root, ".ts", ".tsx", ".mts", ".cts")),
		testFiles:       fromRoot(repository.OurTestFiles(test, root)),
		optionsProblems: optionsDisplayProblems(test, root),
	}
	var walkError error
	answer.sealed, answer.unsealed, walkError = unsealedTestMains(root)
	if walkError != nil {
		test.Fatal(walkError)
	}
	answer.concurrency, walkError = concurrency_tests.Directories(root)
	if walkError != nil {
		test.Fatal(walkError)
	}
	answer.importers, answer.read, walkError = staticcheckIntermediateRepresentationImporters(root)
	if walkError != nil {
		test.Fatal(walkError)
	}
	answer.sourceFiles, walkError = goSourceFilesIn(os.DirFS(root))
	if walkError != nil {
		test.Fatal(walkError)
	}
	answer.ruleFiles, walkError = goFilesAtDepth(os.DirFS(filepath.Join(root, "internal/typescript_language/rules")), 1)
	if walkError != nil {
		test.Fatal(walkError)
	}
	for _, listed := range build_inputs.Listing(test, root,
		[]string{"ImportPath", "Dir", "GoFiles", "TestGoFiles", "IgnoredOtherFiles"}, "-buildvcs=false", "./...") {
		if listed.Standard {
			continue
		}
		answer.listedPackages = append(answer.listedPackages, listedPackage{importPath: listed.ImportPath,
			directory: fromRoot([]string{listed.Directory})[0], goFiles: listed.GoFiles,
			testGoFiles: listed.TestGoFiles, ignoredOtherFiles: listed.IgnoredOtherFiles})
		answer.listedFilesCount += len(listed.GoFiles) + len(listed.TestGoFiles)
	}
	return answer
}

// layFiles writes files, each named by its slash-separated path, below root.
func layFiles(test *testing.T, root string, files map[string]string) {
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

// Guard's walks pass every name its whole tree key leaves out by unread (command/steward's namesJudged, #83fbr26): a
// folder of names namesJudged matches none of, planted at a module's root and inside one of its packages, leaves what
// each walk that takes a root makes of the module as it was: the shelf's reading, the TypeScript fixtures found, the
// test directories and their TestMains, the concurrency tests, the test files, the Go files read for their imports,
// for ForDisplay and by depth, and go list's packages. Each is laid in a module of its own, since build_inputs
// records a listing once per directory. So the key, which a folder like it moves no part of, replays an answer the
// folder could not have changed. The walks written inline in their tests, the gofmt, trim and Go cache guards', act
// on a name only as staticcheckIntermediateRepresentationImporters does, by its `.go` ending.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	without := test.TempDir()
	layFiles(test, without, unjudgedNamesModule)
	with := test.TempDir()
	layFiles(test, with, unjudgedNamesModule)
	for _, place := range unjudgedFolderPlaces {
		layFiles(test, filepath.Join(with, filepath.FromSlash(place)), unjudgedFolder)
	}
	withoutAnswer := guardWalksAt(test, without)
	withAnswer := guardWalksAt(test, with)
	if !reflect.DeepEqual(withAnswer, withoutAnswer) {
		test.Errorf("the walks moved with the folder:\n  with it    %+v\n  without it %+v", withAnswer, withoutAnswer)
	}
	if want := []string{"modules/kept"}; !slices.Equal(withoutAnswer.shelf.modules, want) {
		test.Errorf("the shelf read %v, want %v", withoutAnswer.shelf.modules, want)
	}
	if want := []string{"internal/fixture/testdata/sample.ts"}; !slices.Equal(withoutAnswer.typeScript, want) {
		test.Errorf("found the TypeScript files %v, want %v", withoutAnswer.typeScript, want)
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
	if len(withoutAnswer.listedPackages) != 2 || withoutAnswer.listedFilesCount != 3 {
		test.Errorf("go list read %+v, want the module's two packages and their three files",
			withoutAnswer.listedPackages)
	}
}
