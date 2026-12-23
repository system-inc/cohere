package generated_markers_repository

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"honnef.co/go/tools/analysis/facts/generated"

	"github.com/system-inc/cohere/internal/go_language/generated_markers"
	"github.com/system-inc/cohere/internal/testing/dot_directories"
	"github.com/system-inc/cohere/internal/testing/verdict_store"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// staticcheckGeneratedRun is generated.Analyzer's Run as this test binary initializes it, which is staticcheck's own:
// only check replaces it, and this package never imports check. A test binary that linked check would find check's
// Run here when check initializes first, and compare the scanner with itself, which staticcheckJudgments refuses.
var staticcheckGeneratedRun = generated.Analyzer.Run

// staticcheckPackage is the package staticcheck's own Run is declared in, which begins the name the runtime gives it.
const staticcheckPackage = "honnef.co/go/tools/analysis/facts/generated."

// scanner is a reading of a pass's generated markers, as generated_markers.ReadGeneratedMarkers is, so a test can hand
// the judge a scanner with a disagreement planted in it.
type scanner func(pass *analysis.Pass) map[string]generated.Generator

// staticcheckJudgments runs staticcheck's own generated.Analyzer Run over the files at paths, each parsed to its
// package clause, and ours over the same, answering which paths parsed and both results. It copies
// generated_markers_test.go's own, on purpose: exporting it from generated_markers would put test code in a
// production package for one caller.
func staticcheckJudgments(test *testing.T, paths []string, ours scanner) (map[string]bool,
	map[string]generated.Generator, map[string]generated.Generator) {
	test.Helper()
	// A function compares only to nil, so the Run is known by the name the runtime gives the code it points at.
	if name := runtime.FuncForPC(reflect.ValueOf(staticcheckGeneratedRun).Pointer()).Name(); !strings.HasPrefix(name,
		staticcheckPackage) {
		test.Fatalf("generated.Analyzer's Run is %s, not staticcheck's: something in this test binary links check, "+
			"which replaces it, so the scanner would be compared with itself", name)
	}
	fileSet := token.NewFileSet()
	parsed := map[string]bool{}
	files := make([]*ast.File, 0, len(paths))
	for _, path := range paths {
		file, parseError := parser.ParseFile(fileSet, path, nil, parser.PackageClauseOnly)
		if parseError != nil {
			// A file whose package clause does not parse is in no pass, so neither Run ever judges it.
			continue
		}
		parsed[path] = true
		files = append(files, file)
	}
	pass := &analysis.Pass{Fset: fileSet, Files: files, ReadFile: os.ReadFile}
	staticcheckResult, staticcheckError := staticcheckGeneratedRun(pass)
	if staticcheckError != nil {
		test.Fatalf("staticcheck's Run: %v", staticcheckError)
	}
	staticcheckGenerators, staticcheckTyped := staticcheckResult.(map[string]generated.Generator)
	if !staticcheckTyped {
		test.Fatalf("staticcheck's result is %T, want map[string]generated.Generator", staticcheckResult)
	}
	return parsed, staticcheckGenerators, ours(pass)
}

// markerVerdicts are what judging a batch gave: the slash paths that passed, those of them in no pass, since their
// package clause does not parse and neither scanner reads them, and a line for each file the two scanners judge apart.
type markerVerdicts struct {
	passed   []string
	unread   []string
	problems []string
}

// judgeMarkers judges each file of batch, its path below root, by staticcheck's Run and ours: a file passes when both
// judge it alike. Each file is judged by its own bytes alone, which both scanners read from its path, so a verdict
// holds whatever batch judged it.
func judgeMarkers(test *testing.T, root string, batch []verdict_store.Covered, ours scanner) markerVerdicts {
	test.Helper()
	paths := make([]string, 0, len(batch))
	for _, file := range batch {
		paths = append(paths, filepath.Join(root, filepath.FromSlash(file.Path)))
	}
	parsed, staticcheckGenerators, ourGenerators := staticcheckJudgments(test, paths, ours)
	apart := map[string]string{}
	for path, generator := range staticcheckGenerators {
		if theirs, marked := ourGenerators[path]; !marked || theirs != generator {
			apart[path] = fmt.Sprintf("staticcheck judges generator %v, ours %v (marked %t)", generator, theirs,
				marked)
		}
	}
	for path, generator := range ourGenerators {
		if _, marked := staticcheckGenerators[path]; !marked {
			apart[path] = fmt.Sprintf("ours judges generator %v, staticcheck judges no marker", generator)
		}
	}
	judged := markerVerdicts{}
	for index, file := range batch {
		if problem, isApart := apart[paths[index]]; isApart {
			judged.problems = append(judged.problems, file.Path+": "+problem)
			continue
		}
		judged.passed = append(judged.passed, file.Path)
		if !parsed[paths[index]] {
			judged.unread = append(judged.unread, file.Path)
		}
	}
	slices.Sort(judged.problems)
	return judged
}

// markersReader names this reader's verdicts in the verdict store (#mzcpwa1).
const markersReader = "generated_markers_repository"

// markersContext is what every verdict of this reader turns on beyond the file it covers, which is nothing: both
// scanners read only the file's own bytes, by its path. What judges is the test binary, which the store keys every
// verdict on, so the context names the comparison alone.
var markersContext = []string{"staticcheck's generated.Analyzer against generated_markers.ReadGeneratedMarkers, " +
	"each file parsed to its package clause"}

// markerPrefix and markerSuffix open and close the line staticcheck reads as a generated marker.
const (
	markerPrefix = "// Code generated "
	markerSuffix = " DO NOT EDIT."
)

// walkedTree is what the walk of a tree learns of every Go file it covers: each one's Covered for the verdict store,
// and how many hold a line staticcheck would read as a generated marker, counted from every file on every run, so the
// walk is known to reach generated files whether the store judged or replayed them.
type walkedTree struct {
	root    string
	covered []verdict_store.Covered
	marked  int
}

// walkTree walks root for every Go file outside dotted directories, node_modules and the compiler submodule at
// typescript_submodule.Path, testdata included.
func walkTree(test *testing.T, root string) walkedTree {
	test.Helper()
	walked := walkedTree{root: root}
	compiler := filepath.Join(root, filepath.FromSlash(typescript_submodule.Path))
	walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() {
			// The compiler is a submodule of upstream's tree, and node_modules npm's.
			if path != root && (strings.HasPrefix(entry.Name(), ".") || path == compiler ||
				entry.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(entry.Name()) != ".go" {
			return nil
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		relative, relativeError := filepath.Rel(root, path)
		if relativeError != nil {
			return relativeError
		}
		walked.covered = append(walked.covered, verdict_store.CoveredFrom(filepath.ToSlash(relative), contents))
		if holdsMarker(contents) {
			walked.marked++
		}
		return nil
	})
	if walkError != nil {
		test.Fatalf("walking %s: %v", root, walkError)
	}
	return walked
}

// The walk enters no directory whose name starts with a dot, at the root or below, which this reader's whole tree key
// leaves out on its word (whole_tree_readers' SkipsDotDirectories, #wk51swm): a Go file planted in each is never
// covered, and each is sealed, so a walk that lists one fails, while the file beside them is covered.
func TestItsWalkEntersNoDotDirectory(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	kept := dot_directories.Plant(test, root, "planted.go", "package planted\n")
	walked := walkTree(test, root)
	if len(walked.covered) != 1 || walked.covered[0].Path != kept {
		test.Errorf("the walk covered %v, want %s alone", walked.covered, kept)
	}
}

// holdsMarker reports whether contents hold a line that opens with markerPrefix and closes with markerSuffix, a
// carriage return before its newline allowed, as staticcheck reads a marker.
func holdsMarker(contents []byte) bool {
	for line := range strings.SplitSeq(string(contents), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, markerPrefix) && strings.HasSuffix(line, markerSuffix) {
			return true
		}
	}
	return false
}

// Every Go file of the repository, testdata's included, is judged by generated_markers.ReadGeneratedMarkers as
// staticcheck judges it.
//
// It judges per file through the verdict store (#mzcpwa1): each Go file is covered by the digest of its bytes, all
// either scanner reads of it, so only a file whose bytes moved is handed to the judge, and the rest replay. Whether
// the walk reached a generated file is read from every file's bytes on every run, so it holds over replayed files as
// over judged ones.
func TestReadGeneratedMarkersJudgesTheRepositoryAsStaticcheck(test *testing.T) {
	test.Parallel()
	// This package sits three directories below the module root.
	root, rootError := filepath.Abs(filepath.Join("..", "..", ".."))
	if rootError != nil {
		test.Fatalf("resolving the module root: %v", rootError)
	}
	walked := walkTree(test, root)
	if walked.marked == 0 {
		test.Fatalf("none of %d files holds a generated marker, so the walk tested nothing", len(walked.covered))
	}
	verdict_store.Judge(test, markersReader, markersContext, walked.covered,
		func(test *testing.T, fresh []verdict_store.Covered) verdict_store.Verdicts {
			judged := judgeMarkers(test, walked.root, fresh, generated_markers.ReadGeneratedMarkers)
			for _, problem := range judged.problems {
				test.Error(problem)
			}
			return verdict_store.Verdicts{Passed: judged.passed, Unread: judged.unread}
		})
}
