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
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// importPath is this package's, which a main imports to call Install.
const importPath = "github.com/system-inc/cohere/internal/settings/carried_sets"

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
	"github.com/system-inc/cohere/internal/format/native/tools/format_house",
	"github.com/system-inc/cohere/internal/release/tools/notices",
	"github.com/system-inc/cohere/internal/settings/schema/tools/generate",
}

// TestEveryProgramInstallsTheSetsFirst holds each installer's `func main` to a first statement that is the call
// `carried_sets.Install()`: a program that reads a set before it installs them is refused, and one that installs them
// after another statement can come to read settings in that statement as it grows (#fhsb5ay). The files are found
// through the recorded listing of the programs' builds, so an edit to any of them reruns this test.
func TestEveryProgramInstallsTheSetsFirst(test *testing.T) {
	test.Parallel()
	listed := build_inputs.Listing(test, ".", []string{"ImportPath", "Dir", "GoFiles"}, installers...)
	files := token.NewFileSet()
	found := map[string]bool{}
	for _, each := range listed {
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
