package go_language

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// No run of cohere-go reads the Go installation through a test process's reads of it (load.ToolchainReads): a run's
// source reads them from standardLibrarySource's toolchainReads alone, which every load and every key of the run is
// handed, and only a test sets it. So no file of the package but a test's makes reads of the installation or sets the
// field, and every run reads and hashes the installation's files itself, as it reads every other file. Read from the
// package's source, not its tests.
func TestOnlyATestGivesARunTheToolchainsReads(test *testing.T) {
	test.Parallel()
	files, globError := filepath.Glob("*.go")
	if globError != nil {
		test.Fatalf("listing the package's files: %v", globError)
	}
	fileSet := token.NewFileSet()
	reads := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, parseError := parser.ParseFile(fileSet, file, nil, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatalf("parsing %s: %v", file, parseError)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.CallExpr:
				if selector, isSelector := typed.Fun.(*ast.SelectorExpr); isSelector &&
					selector.Sel.Name == "NewToolchainReads" {
					test.Errorf("%s makes reads of the Go installation outside a test", fileSet.Position(typed.Pos()))
				}
			case *ast.AssignStmt:
				for _, assigned := range typed.Lhs {
					if selector, isSelector := assigned.(*ast.SelectorExpr); isSelector &&
						selector.Sel.Name == "toolchainReads" {
						test.Errorf("%s sets a run's toolchainReads outside a test", fileSet.Position(typed.Pos()))
					}
				}
			case *ast.KeyValueExpr:
				if key, isIdentifier := typed.Key.(*ast.Ident); isIdentifier && key.Name == "toolchainReads" {
					test.Errorf("%s sets a run's toolchainReads outside a test", fileSet.Position(typed.Pos()))
				}
			case *ast.SelectorExpr:
				if typed.Sel.Name == "toolchainReads" {
					reads++
				}
			}
			return true
		})
	}
	if reads == 0 {
		test.Error("found no read of a run's toolchainReads at all, so this test reads nothing")
	}
}
