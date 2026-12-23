package adamic

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// memberFiles is a module, a script and a component whose keys nothing exports.
var memberFiles = map[string]string{
	"Kit.ts": "export function made(): number {\n\treturn 1;\n}\nfunction hidden(): number {\n\treturn made();\n}\n" +
		"export const held = hidden;\nexport { hidden as shown };\nexport interface Shape {\n\tsize: number;\n}\n" +
		"export class Made {\n\tfield = 1;\n}\nexport namespace Outer {\n\texport namespace Inner {\n" +
		"\t\texport const deep = made;\n\t}\n}\nnamespace Own {\n\texport const near = made;\n}\n" +
		"export const kept = Own.near;\n",
	"Script.ts": "function spread(): number {\n\treturn 1;\n}\n",
	"Card.tsx": "interface Properties {\n\ttitle: string;\n\tcount: number;\n}\n" +
		"export function Card({ title, count: size }: Properties): JSX.Element {\n" +
		"\tlet label = '';\n\t({ title: label } = { title });\n" +
		"\tconst sizes: Record<string, number> = { title: size };\n\treturn <div a={label} b={sizes['title']} />;\n}\n",
}

// memberProgram runs visit over the program of memberFiles, with Script.ts left a global script.
func memberProgram(test *testing.T, visit func(program rule.Program, card *ast.SourceFile)) {
	test.Helper()
	configuration := strings.Replace(jsxConfiguration(test), `"noEmit": true,`,
		`"noEmit": true, "moduleDetection": "legacy",`, 1)
	graph := indexGraph(test, withFiles(reactDeclarations, memberFiles),
		indexBuild{checkers: 1, configuration: configuration})
	walkProbe(test, graph, func(ruleContext rule.Context) {
		for _, sourceFile := range graph.ProjectFiles() {
			if strings.HasSuffix(sourceFile.FileName().AsString(), "/Card.tsx") {
				visit(ruleContext.Program, sourceFile)
			}
		}
	})
}

// TestMemberNamesAreWhatAnyModuleExports: each function, const or alias a module or a namespace exports is held by the
// name it is exported under, and a script's own names are too. A module's own function, a type, a class and a member of
// either is not.
func TestMemberNamesAreWhatAnyModuleExports(test *testing.T) {
	test.Parallel()
	memberProgram(test, func(program rule.Program, _ *ast.SourceFile) {
		names := memberNamesOf(program)
		for _, name := range []string{"default", "made", "held", "shown", "deep", "near", "spread", "Card"} {
			if !names[name] {
				test.Errorf("%s is not among %q", name, slices.Sorted(maps.Keys(names)))
			}
		}
		for _, name := range []string{"hidden", "Shape", "size", "Made", "field", "title", "count", "Properties"} {
			if names[name] {
				test.Errorf("%s is among the names, and nothing exports a function or a const of that name", name)
			}
		}
	})
}

// TestAKeyNothingExportsAsksForNoType: a component's pattern, destructuring assignment and written key whose names
// nothing exports are read with no checker at all, so a question asked of one panics.
func TestAKeyNothingExportsAsksForNoType(test *testing.T) {
	test.Parallel()
	memberProgram(test, func(program rule.Program, card *ast.SourceFile) {
		members, met := memberNamesOf(program), map[ast.Kind]int{}
		read := func(node *ast.Node) {
			defer func() {
				if recover() != nil {
					test.Errorf("a %v whose key nothing exports asked the checker", node.Kind)
				}
			}()
			declarationsRead(nil, members, node)
		}
		var visit func(node *ast.Node) bool
		visit = func(node *ast.Node) bool {
			met[node.Kind]++
			read(node)
			node.ForEachChild(visit)
			return false
		}
		card.AsNode().ForEachChild(visit)
		for _, kind := range []ast.Kind{
			ast.KindBindingElement, ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment,
			ast.KindElementAccessExpression,
		} {
			if met[kind] == 0 {
				test.Errorf("the component holds no %v, so this proves nothing of one", kind)
			}
		}
	})
}
