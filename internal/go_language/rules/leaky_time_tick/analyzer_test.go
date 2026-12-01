package leaky_time_tick

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"honnef.co/go/tools/staticcheck/sa1015"

	"github.com/system-inc/cohere/internal/go_language/check/analysistest"
	"github.com/system-inc/cohere/internal/go_language/check/parity"
)

// staticcheck's own fixtures for SA1015, copied from staticcheck/sa1015/testdata/<version> into testdata/<version>,
// hold the port to every `//@ diag(...)` note the original expects, and to nothing more. Each version's folder holds
// a go.mod naming that version, the one staticcheck's testutil lays over the folder as it runs it, since the version
// decides the check: from Go 1.23 an unreferenced ticker is collected, so the one of Go 1.23 marks nothing, and the
// main package of Go 1.0 marks nothing by design. One upstream file is not as staticcheck ships it: gofmt removed a
// second blank line before `type T` in go1.0/CheckLeakyTimeTick, since the repository's gofmt guard walks testdata,
// and the line it removed is after every mark.
func TestPortMatchesUpstreamWants(test *testing.T) {
	test.Parallel()
	parity.RequireStaticcheckWants(test, Analyzer, analysistest.TestData(), "go1.0", "go1.23")
}

// Over staticcheck's fixtures and parity's, the original and the port find the same findings, and every case a
// fixture marks found by both is found by each. The parity module, at Go 1.22, older than the Go 1.23 from which the
// check finds nothing, holds the shapes the check depends on, commands, a program and test files, its stand-in for
// cobra a module it requires through a replace to its own folder. Three modules hold the versions the check reads: Go
// 1.20, whose tagged files have their tag's library, older or newer, Go 1.22, whose files tagged newer have their
// tag's, and Go 1.23.
func TestPortMatchesOriginalFindingForFinding(test *testing.T) {
	test.Parallel()
	fixtures := []string{"go1.0", "go1.23", "parity", "parity_go1.20", "parity_go1.22", "parity_go1.23"}
	parity.RequireIdentical(test, sa1015.Analyzer, Analyzer, analysistest.TestData(), fixtures...)
	requireFoundByBoth(test, analysistest.TestData(), fixtures...)
}

// The differences fixture holds the cases where the two could plausibly disagree. It records nothing, because the
// two read the same form and differ nowhere, so the two must agree there finding for finding. It is a module at Go
// 1.22, older than the Go 1.23 from which the check finds nothing, since a package in no module is checked at the go
// command's own version.
func TestPortDiffersFromOriginalOnlyWhereItIsRight(test *testing.T) {
	test.Parallel()
	parity.RequireIdentical(test, sa1015.Analyzer, Analyzer, analysistest.TestData(), "differences")
	requireFoundByBoth(test, analysistest.TestData(), "differences")
}

// foundByBoth opens the doc comment of a fixture's case that both sides are expected to find.
const foundByBoth = "Found by both"

// requireFoundByBoth fails, naming the case, for each declaration in the fixtures patterns name in testdata whose doc
// comment opens with foundByBoth and within whose lines either side finds nothing. Two sides that find nothing there
// agree, so RequireIdentical passes them, and the case proves nothing, as every case of a fixture read at Go 1.23 or
// newer would. A pattern names files as parity's loads do: a folder of testdata holding a go.mod is a module, its
// files named after the pattern, and a nested module left out as `./...` leaves it, and otherwise the pattern is a
// package of the tree under testdata's src, `/...` taking the packages below it too. A case is placed by its adjusted
// position, as a finding is, so one under a `//line` directive is in the file the directive names.
func requireFoundByBoth(test *testing.T, testdata string, patterns ...string) {
	test.Helper()
	originalFindings, portFindings := parity.Findings(test, sa1015.Analyzer, Analyzer, testdata, patterns...)
	cases := 0
	for _, pattern := range patterns {
		root := filepath.Join(testdata, "src")
		directory := filepath.Join(root, filepath.FromSlash(strings.TrimSuffix(pattern, "/...")))
		prefix := ""
		recursive := strings.HasSuffix(pattern, "/...")
		if _, statError := os.Stat(filepath.Join(testdata, filepath.FromSlash(pattern), "go.mod")); statError == nil {
			root = filepath.Join(testdata, filepath.FromSlash(pattern))
			directory = root
			prefix = pattern
			recursive = true
		}
		walkError := filepath.WalkDir(directory, func(name string, entry fs.DirEntry, walkError error) error {
			if walkError != nil {
				return walkError
			}
			if entry.IsDir() {
				if name == directory {
					return nil
				}
				if _, statError := os.Stat(filepath.Join(name, "go.mod")); statError == nil || !recursive {
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Ext(name) != ".go" {
				return nil
			}
			fileSet := token.NewFileSet()
			file, parseError := parser.ParseFile(fileSet, name, nil, parser.ParseComments|parser.SkipObjectResolution)
			if parseError != nil {
				return parseError
			}
			for _, declaration := range file.Decls {
				var documentation *ast.CommentGroup
				switch typed := declaration.(type) {
				case *ast.FuncDecl:
					documentation = typed.Doc
				case *ast.GenDecl:
					documentation = typed.Doc
				}
				if documentation == nil || !strings.HasPrefix(documentation.Text(), foundByBoth) {
					continue
				}
				cases++
				start := fileSet.Position(declaration.Pos())
				end := fileSet.Position(declaration.End())
				below, relativeError := filepath.Rel(root, start.Filename)
				if relativeError != nil {
					return relativeError
				}
				caseFile := path.Join(prefix, filepath.ToSlash(below))
				foundBy := func(findings []parity.Finding) int {
					count := 0
					for _, finding := range findings {
						if finding.File == caseFile && start.Line <= finding.Line && finding.Line <= end.Line {
							count++
						}
					}
					return count
				}
				original, port := foundBy(originalFindings), foundBy(portFindings)
				test.Logf("%s:%d, found by both: the original found %d, the port %d", caseFile, start.Line, original,
					port)
				if original == 0 || port == 0 {
					test.Errorf("%s:%d is marked found by both, and the original found %d there, the port %d, so it "+
						"proves nothing", caseFile, start.Line, original, port)
				}
			}
			return nil
		})
		if walkError != nil {
			test.Fatalf("reading the cases of %s: %v", pattern, walkError)
		}
	}
	if cases == 0 {
		test.Errorf("no case of %v is marked found by both, so the guard proves nothing", patterns)
	}
}
