package rule

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"testing"
)

func pragmaParse(test *testing.T, name, text string) *ast.SourceFile {
	test.Helper()
	file := parser.ParseSourceFile(
		ast.SourceFileParseOptions{FileName: tspath.RootedFilePath(name), PathKey: tspath.PathKey(name)},
		text,
		core.ScriptKindTS,
	)
	// Standalone parser fixtures need the same parent links the bound program supplies.
	var parents func(*ast.Node)
	parents = func(node *ast.Node) {
		node.ForEachChild(func(child *ast.Node) bool { child.Parent = node; parents(child); return false })
	}
	parents(file.AsNode())
	return file
}

func TestPragmaBindingRejectsWrongFileIdentifier(test *testing.T) {
	test.Parallel()
	home := pragmaParse(test, "/home.ts", "const local = 1;")
	foreign := pragmaParse(test, "/foreign.ts", "const createElement = React.createElement;")
	variableStatement := foreign.Statements.Nodes[0].AsVariableStatement()
	identifier := variableStatement.DeclarationList.AsVariableDeclarationList().Declarations.Nodes[0].Name()
	defer func() {
		if recover() == nil {
			test.Error("wrong-file identifier accepted before checker lookup")
		}
	}()
	IsReactPragmaBinding(home, nil, NewFileCache(), identifier)
}

// A declaration takes its binding from React by what it is written as, wherever it sits: at a module's top level, in a
// block, or in a function's body, which another file's shape holds as it holds the rest (program.SignatureEntry).
func TestADeclarationInitializedFromReactIsItsPragmaWhereverItSits(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		text      string
		fromReact bool
	}{
		"module":              {"const createElement = React.createElement;", true},
		"required":            {"const createElement = require(\"react\").createElement;", true},
		"required elsewhere":  {"const createElement = require(\"preact\").createElement;", false},
		"imported":            {"import { createElement } from \"react\";", true},
		"imported elsewhere":  {"import { createElement } from \"preact\";", false},
		"destructured":        {"const { createElement } = React;", true},
		"block var":           {"if (true) { var createElement = React.createElement; }", true},
		"namespace":           {"namespace Shared { export const createElement = React.createElement; }", true},
		"function":            {"function f(): void { const createElement = React.createElement; }", true},
		"arrow":               {"const f = () => { const createElement = React.createElement; };", true},
		"static block":        {"class C { static { const createElement = React.createElement; } }", true},
		"parameter":           {"function f({ createElement } = React) {}", false},
		"arrow that reads it": {"const createElement = () => React.createElement;", false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			var target *ast.Node
			var walk func(node *ast.Node) bool
			walk = func(node *ast.Node) bool {
				switch node.Kind {
				case ast.KindVariableDeclaration, ast.KindBindingElement, ast.KindImportSpecifier:
					if node.Name().Kind == ast.KindIdentifier && node.Name().Text() == "createElement" {
						target = node
					}
				}
				return node.ForEachChild(walk)
			}
			walk(pragmaParse(test, "/library.ts", row.text).AsNode())
			if target == nil {
				test.Fatal("the fixture declares no createElement")
			}
			if fromReact := declaresReactPragma(target); fromReact != row.fromReact {
				test.Errorf("taken as React's: %v, want %v", fromReact, row.fromReact)
			}
		})
	}
}
