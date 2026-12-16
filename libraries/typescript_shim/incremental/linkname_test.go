package incremental_test

import (
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// forkIncrementalSource is the fork's file declaring Program.emitBuildInfo, from this package's folder.
var forkIncrementalSource = filepath.Join("..", "..", "typescript_go", "tsc", "internal", "execute", "incremental",
	"program.go")

// typesOf prints each field's type in list, once per name it declares, so `a, b int` reads as two ints.
func typesOf(fileSet *token.FileSet, list *ast.FieldList) []string {
	if list == nil {
		return nil
	}
	var types []string
	for _, field := range list.List {
		var printed strings.Builder
		if printError := printer.Fprint(&printed, fileSet, field.Type); printError != nil {
			return nil
		}
		for range max(len(field.Names), 1) {
			types = append(types, printed.String())
		}
	}
	return types
}

// The linkname to Program.emitBuildInfo is written by hand, and a body-less declaration links whatever its
// signature says: a parameter added or reordered by a fork sync would still compile and link, and every call would
// pass its arguments into the wrong places. So the declaration is held to the fork's method, read from the source:
// the receiver then the method's parameters, and its results, type for type.
func TestTheEmitBuildInformationLinknameMatchesTheForksMethod(test *testing.T) {
	test.Parallel()
	fileSet := token.NewFileSet()
	fork, forkError := parser.ParseFile(fileSet, forkIncrementalSource, nil, parser.SkipObjectResolution)
	if forkError != nil {
		test.Fatalf("reading the fork's method: %v", forkError)
	}
	shim, shimError := parser.ParseFile(fileSet, "shim.go", nil, parser.SkipObjectResolution)
	if shimError != nil {
		test.Fatalf("reading the shim: %v", shimError)
	}

	var method *ast.FuncDecl
	var declaration *ast.FuncDecl
	for _, declared := range fork.Decls {
		if function, isFunction := declared.(*ast.FuncDecl); isFunction && function.Recv != nil &&
			function.Name.Name == "emitBuildInfo" {
			method = function
		}
	}
	for _, declared := range shim.Decls {
		if function, isFunction := declared.(*ast.FuncDecl); isFunction && function.Recv == nil &&
			function.Name.Name == "emitBuildInfo" {
			declaration = function
		}
	}
	if method == nil || declaration == nil {
		test.Fatalf("found the fork's method %v and the shim's declaration %v, want both", method != nil,
			declaration != nil)
	}

	// The fork's receiver is *Program in its own package, where the shim names it incremental.Program.
	wantParameters := append([]string{"*incremental.Program"}, typesOf(fileSet, method.Type.Params)...)
	gotParameters := typesOf(fileSet, declaration.Type.Params)
	if strings.Join(gotParameters, ", ") != strings.Join(wantParameters, ", ") {
		test.Errorf("the linkname takes (%s), and the fork's method, receiver first, takes (%s)",
			strings.Join(gotParameters, ", "), strings.Join(wantParameters, ", "))
	}
	wantResults, gotResults := typesOf(fileSet, method.Type.Results), typesOf(fileSet, declaration.Type.Results)
	if strings.Join(gotResults, ", ") != strings.Join(wantResults, ", ") {
		test.Errorf("the linkname returns (%s), and the fork's method returns (%s)", strings.Join(gotResults, ", "),
			strings.Join(wantResults, ", "))
	}
}
