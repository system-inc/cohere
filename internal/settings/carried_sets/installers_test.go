package carried_sets

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/modules/go_listing"
)

// importPath is this package's, which a main imports to call Install.
const importPath = "github.com/system-inc/cohere/internal/settings/carried_sets"

// boundaryPath is the package whose Run is the cohere binary's main body, which command/cohere and stub_cohere hand
// the process to in one call, so Run is held to installing the sets first in their place.
const boundaryPath = "github.com/system-inc/cohere/internal/process_boundary"

// installers are every program whose main reads settings, so installs the sets first, read here from their syntax.
// The cohere binary's install, and the library's in cohere.Run, are also proved end to end in
// internal/testing/library_entry.
var installers = []string{
	"github.com/system-inc/cohere/command/cohere",
	"github.com/system-inc/cohere/command/cohere-differential",
	"github.com/system-inc/cohere/command/cohere-parity",
	"github.com/system-inc/cohere/internal/bench_results/tools/record",
	"github.com/system-inc/cohere/internal/bench_results/tools/run_output",
	"github.com/system-inc/cohere/internal/documentation_data/tools/generate",
	"github.com/system-inc/cohere/internal/format/native/tools/format_standard",
	"github.com/system-inc/cohere/internal/release/tools/notices",
	"github.com/system-inc/cohere/internal/settings/schema/tools/generate",
	"github.com/system-inc/cohere/internal/testing/stub_cohere",
}

// TestEveryProgramInstallsTheSetsFirst holds each installer's `func main` to a first statement that is the call
// `carried_sets.Install()`: a program that reads a set before it installs them is refused, and one that installs them
// after another statement can come to read settings in that statement as it grows (#fhsb5ay). A main that is only the
// call `process_boundary.Run()` hands the process to that Run, which is held to the same first statement in its
// place. The files are found through the recorded listing of the programs' builds and the boundary's, so an edit to
// any of them reruns this test.
func TestEveryProgramInstallsTheSetsFirst(test *testing.T) {
	test.Parallel()
	listed := build_inputs.Listing(test, ".", []string{"ImportPath", "Dir", "GoFiles"},
		append(slices.Clone(installers), boundaryPath)...)
	files := token.NewFileSet()
	found := map[string]bool{}
	boundaryChecked := false
	for _, each := range listed {
		if each.ImportPath == boundaryPath {
			boundaryChecked = true
			if problem := boundaryRunProblem(files, each); problem != "" {
				test.Errorf("%s: its Run %s, want carried_sets.Install() first, since command/cohere's main and "+
					"stub_cohere's are only the call to it", boundaryPath, problem)
			}
			continue
		}
		if !slices.Contains(installers, each.ImportPath) {
			continue
		}
		found[each.ImportPath] = true
		mains := 0
		for _, name := range each.GoFiles {
			parsed, parseError := parser.ParseFile(files, each.Path(name), nil, parser.SkipObjectResolution)
			if parseError != nil {
				test.Fatal(parseError)
			}
			for _, declaration := range parsed.Decls {
				function, isFunction := declaration.(*ast.FuncDecl)
				if !isFunction || function.Recv != nil || function.Name.Name != "main" {
					continue
				}
				mains++
				if handsToBoundary(parsed, function) {
					continue
				}
				if problem := firstStatementProblem(files, parsed, function); problem != "" {
					test.Errorf("%s: its main %s, want carried_sets.Install() first, so no settings are read "+
						"before the sets are installed", each.ImportPath, problem)
				}
			}
		}
		if mains != 1 {
			test.Errorf("%s has %d functions named main among its files %v, want 1", each.ImportPath, mains,
				each.GoFiles)
		}
	}
	if !boundaryChecked {
		test.Errorf("the listing of the installers' builds names no %s among its %d packages", boundaryPath,
			len(listed))
	}
	// The control: the listing names every installer, so a path spelled wrong is a failure and not a program unread.
	for _, installer := range installers {
		if !found[installer] {
			test.Errorf("the listing of the installers' builds names no %s among its %d packages", installer,
				len(listed))
		}
	}
}

// firstStatementProblem says what main's first statement is when it is not the call `carried_sets.Install()` through
// the name file imports this package by, and is empty when it is.
func firstStatementProblem(files *token.FileSet, file *ast.File, main *ast.FuncDecl) string {
	if main.Body == nil || len(main.Body.List) == 0 {
		return "has no statements"
	}
	localName := ""
	for _, imported := range file.Imports {
		if unquoted, unquoteError := strconv.Unquote(imported.Path.Value); unquoteError != nil ||
			unquoted != importPath {
			continue
		}
		localName = path.Base(importPath)
		if imported.Name != nil {
			localName = imported.Name.Name
		}
	}
	if localName == "" {
		return "is in a file that does not import " + importPath
	}
	statement := main.Body.List[0]
	if expression, isExpression := statement.(*ast.ExprStmt); isExpression {
		if call, isCall := expression.X.(*ast.CallExpr); isCall && len(call.Args) == 0 {
			if selector, isSelector := call.Fun.(*ast.SelectorExpr); isSelector && selector.Sel.Name == "Install" {
				if receiver, isIdentifier := selector.X.(*ast.Ident); isIdentifier && receiver.Name == localName {
					return ""
				}
			}
		}
	}
	var printed bytes.Buffer
	if printError := printer.Fprint(&printed, files, statement); printError != nil {
		return "starts with a statement that cannot be printed: " + printError.Error()
	}
	return "starts with `" + printed.String() + "` at " + files.Position(statement.Pos()).String()
}

// handsToBoundary is whether main's one statement is the call `process_boundary.Run()`, through the name file imports
// the boundary by: the process is the boundary's to read, and its Run is held to installing the sets first.
func handsToBoundary(file *ast.File, main *ast.FuncDecl) bool {
	if main.Body == nil || len(main.Body.List) != 1 {
		return false
	}
	localName := importedAs(file, boundaryPath)
	expression, isExpression := main.Body.List[0].(*ast.ExprStmt)
	if localName == "" || !isExpression {
		return false
	}
	call, isCall := expression.X.(*ast.CallExpr)
	if !isCall || len(call.Args) != 0 {
		return false
	}
	selector, isSelector := call.Fun.(*ast.SelectorExpr)
	if !isSelector || selector.Sel.Name != "Run" {
		return false
	}
	receiver, isIdentifier := selector.X.(*ast.Ident)
	return isIdentifier && receiver.Name == localName
}

// boundaryRunProblem says what the boundary's `func Run` starts with when it is not the call `carried_sets.Install()`,
// and that it holds none when no file of the package declares one, and is empty when Run installs the sets first.
func boundaryRunProblem(files *token.FileSet, boundary go_listing.Package) string {
	for _, name := range boundary.GoFiles {
		parsed, parseError := parser.ParseFile(files, boundary.Path(name), nil, parser.SkipObjectResolution)
		if parseError != nil {
			return "is in a file that does not parse: " + parseError.Error()
		}
		for _, declaration := range parsed.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if isFunction && function.Recv == nil && function.Name.Name == "Run" {
				return firstStatementProblem(files, parsed, function)
			}
		}
	}
	return "is declared nowhere among " + strings.Join(boundary.GoFiles, ", ")
}

// importedAs is the name file imports the package at wanted by, empty when it doesn't import it.
func importedAs(file *ast.File, wanted string) string {
	for _, imported := range file.Imports {
		if unquoted, unquoteError := strconv.Unquote(imported.Path.Value); unquoteError != nil || unquoted != wanted {
			continue
		}
		if imported.Name != nil {
			return imported.Name.Name
		}
		return path.Base(wanted)
	}
	return ""
}
