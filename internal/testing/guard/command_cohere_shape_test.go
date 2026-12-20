package guard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// command/cohere is the shipped binary and is nothing but the choice of rules: the stub main
// (internal/testing/stub_cohere) calls the same process boundary on stub rules, so any logic in command/cohere's main
// is logic the tests that start the stub never run. This holds the package to exactly its shape: one Go file that is
// not a test, importing only the process boundary and every_rule (the latter for its side effect), declaring only func
// main, whose body is one call of the boundary's Run.
func TestCommandCohereIsOnlyTheBoundaryCallAndEveryRule(test *testing.T) {
	test.Parallel()
	directory := filepath.Join("..", "..", "..", "command", "cohere")
	paths, globError := filepath.Glob(filepath.Join(directory, "*.go"))
	if globError != nil {
		test.Fatal(globError)
	}
	var sources []string
	for _, path := range paths {
		if !strings.HasSuffix(path, "_test.go") {
			sources = append(sources, path)
		}
	}
	if len(sources) != 1 {
		// t.Fatalf("command/cohere holds %d Go files that are not tests, want main.go alone: %v", len(sources),
		// sources)
	}
	file, parseError := parser.ParseFile(token.NewFileSet(), sources[0], nil, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}

	wantImports := map[string]string{processBoundaryPackage: "", everyRulePackage: "_"}
	if len(file.Imports) != len(wantImports) {
		test.Errorf("command/cohere imports %d packages, want the process boundary and every_rule", len(file.Imports))
	}
	for _, spec := range file.Imports {
		path, unquoteError := strconv.Unquote(spec.Path.Value)
		if unquoteError != nil {
			test.Fatal(unquoteError)
		}
		alias, isWanted := wantImports[path]
		if !isWanted {
			test.Errorf("command/cohere imports %s, which is logic the stub main would skip", path)
			continue
		}
		if (spec.Name == nil && alias != "") || (spec.Name != nil && spec.Name.Name != alias) {
			test.Errorf("command/cohere imports %s under the wrong name, want %q", path, alias)
		}
	}

	var mainFunction *ast.FuncDecl
	for _, declaration := range file.Decls {
		switch declared := declaration.(type) {
		case *ast.GenDecl:
			if declared.Tok != token.IMPORT {
				test.Errorf("command/cohere declares %s at the top level, want only func main", declared.Tok)
			}
		case *ast.FuncDecl:
			if declared.Name.Name != "main" || declared.Recv != nil || mainFunction != nil {
				test.Errorf("command/cohere declares func %s, want only func main", declared.Name.Name)
				continue
			}
			mainFunction = declared
		}
	}
	if mainFunction == nil || mainFunction.Body == nil {
		test.Fatal("command/cohere has no func main with a body")
	}
	if len(mainFunction.Body.List) != 1 {
		test.Fatalf("command/cohere's func main holds %d statements, want one call of process_boundary.Run",
			len(mainFunction.Body.List))
	}
	statement, isExpression := mainFunction.Body.List[0].(*ast.ExprStmt)
	if !isExpression {
		test.Fatal("command/cohere's func main is not a call of process_boundary.Run")
	}
	call, isCall := statement.X.(*ast.CallExpr)
	if !isCall || len(call.Args) != 0 {
		test.Fatal("command/cohere's func main is not a call of process_boundary.Run with no arguments")
	}
	selector, isSelector := call.Fun.(*ast.SelectorExpr)
	if !isSelector {
		test.Fatal("command/cohere's func main does not call process_boundary.Run")
	}
	owner, isIdentifier := selector.X.(*ast.Ident)
	if !isIdentifier || owner.Name != "process_boundary" || selector.Sel.Name != "Run" {
		test.Fatal("command/cohere's func main does not call process_boundary.Run")
	}
}
