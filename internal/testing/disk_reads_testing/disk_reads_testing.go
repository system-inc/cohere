// Package disk_reads_testing holds readers to asking the disk through disk_reads.Reads alone.
package disk_reads_testing

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strconv"
	"testing"
)

// directReads are the standard library's functions that ask the disk about a path, by the package that has them.
var directReads = map[string][]string{
	"os": {
		"DirFS", "Lstat", "Open", "OpenFile", "OpenInRoot", "OpenRoot", "ReadDir", "ReadFile", "Readlink", "Stat",
	},
	"path/filepath": {"EvalSymlinks", "Glob", "Walk", "WalkDir"},
	"io/ioutil":     {"ReadDir", "ReadFile"},
	"go/parser":     {"ParseDir"},
	"go/build":      {"Import", "ImportDir"},
}

// RequireReported fails for each place one of files, Go files in the test's own directory, asks the disk in a way that
// names nothing: through a function of directReads, or by handing parser.ParseFile a path and no source.
func RequireReported(test *testing.T, files ...string) {
	test.Helper()
	for _, file := range files {
		fileSet := token.NewFileSet()
		syntax, parseError := parser.ParseFile(fileSet, file, nil, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		for _, found := range DirectReads(syntax) {
			test.Errorf("%s asks the disk through %s, so a recorded run would replay after what it read moved: ask "+
				"through the run's disk_reads.Reads", fileSet.Position(found.Position), found.Name)
		}
	}
}

// DirectRead is one place a file asks the disk without naming what it asked: its position, and the function.
type DirectRead struct {
	Position token.Pos
	Name     string
}

// DirectReads are the places syntax asks the disk directly, in order.
func DirectReads(syntax *ast.File) []DirectRead {
	packages := map[string]string{}
	for _, imported := range syntax.Imports {
		importPath, unquoteError := strconv.Unquote(imported.Path.Value)
		if unquoteError != nil {
			continue
		}
		// Every package of directReads is named as its path's last element.
		name := path.Base(importPath)
		if imported.Name != nil {
			name = imported.Name.Name
		}
		packages[name] = importPath
	}
	var found []DirectRead
	ast.Inspect(syntax, func(node ast.Node) bool {
		if call, isCall := node.(*ast.CallExpr); isCall && parsesFromDisk(call, packages) {
			found = append(found, DirectRead{Position: call.Pos(), Name: "parser.ParseFile with no source"})
		}
		selector, isSelector := node.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		if qualifier, isName := selector.X.(*ast.Ident); isName &&
			slices.Contains(directReads[packages[qualifier.Name]], selector.Sel.Name) {
			found = append(found,
				DirectRead{Position: selector.Pos(), Name: qualifier.Name + "." + selector.Sel.Name})
		}
		return true
	})
	return found
}

// parsesFromDisk reports whether call is parser.ParseFile with a nil source, which reads the file itself.
func parsesFromDisk(call *ast.CallExpr, packages map[string]string) bool {
	selector, isSelector := call.Fun.(*ast.SelectorExpr)
	if !isSelector || selector.Sel.Name != "ParseFile" || len(call.Args) < 3 {
		return false
	}
	qualifier, isName := selector.X.(*ast.Ident)
	source, isIdentifier := call.Args[2].(*ast.Ident)
	return isName && packages[qualifier.Name] == "go/parser" && isIdentifier && source.Name == "nil"
}
