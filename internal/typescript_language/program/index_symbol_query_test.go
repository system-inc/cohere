package program

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// indexSymbolFixture deletes a property reached through an index signature, the shape of `delete
// process.env.NAME` over @types/node's `ProcessEnv extends Dict<string>`. tsc reports nothing here: the delete's
// operand resolves to no property symbol, so there is nothing to call non-optional.
const indexSymbolFixture = "interface Dict {\n" +
	"  [key: string]: string | undefined;\n" +
	"}\n" +
	"declare const env: Dict;\n" +
	"env.value = 'a';\n" +
	"export const deleted = delete env.value;\n"

const indexSymbolConfiguration = `{
    "compilerOptions": {
        "strict": true,
        "exactOptionalPropertyTypes": true,
        "target": "ES2022",
        "module": "esnext",
        "moduleResolution": "bundler",
        "noEmit": true
    },
    "include": ["./*.ts"]
}`

// indexSymbolDiagnostics builds the fixture, asks the file's checker for the symbol at the delete's operand when ask
// is set, as a type-aware lint rule does, and then returns the file's diagnostic codes.
func indexSymbolDiagnostics(test *testing.T, ask bool) []int32 {
	test.Helper()
	directory := writeMismatchFixture(test, map[string]string{
		"tsconfig.json":  indexSymbolConfiguration,
		"Environment.ts": indexSymbolFixture,
	})
	graph, buildError := Build(Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory})
	if buildError != nil {
		test.Fatalf("building: %v", buildError)
	}
	var subject *ast.SourceFile
	for _, sourceFile := range graph.ProjectFiles() {
		if filepath.Base(sourceFile.FileName().AsString()) == "Environment.ts" {
			subject = sourceFile
		}
	}
	if subject == nil {
		test.Fatal("the fixture's file is not in the program")
	}
	if ask {
		var operand *ast.Node
		var walk func(node *ast.Node) bool
		walk = func(node *ast.Node) bool {
			if node.Kind == ast.KindDeleteExpression {
				operand = node.Expression()
			}
			node.ForEachChild(walk)
			return false
		}
		subject.AsNode().ForEachChild(walk)
		if operand == nil || operand.Kind != ast.KindPropertyAccessExpression {
			test.Fatal("no delete of a property access in the fixture, so the question was never asked")
		}
		fileChecker, release := graph.CheckerForFile(context.Background(), subject)
		symbol := fileChecker.GetSymbolAtLocation(operand)
		release()
		if symbol == nil {
			test.Fatal("the checker answered no symbol for the operand, so this does not exercise the index symbol")
		}
	}
	var codes []int32
	for _, diagnostic := range graph.Diagnostics(context.Background(), subject) {
		codes = append(codes, diagnostic.Code())
	}
	return codes
}

// Asking the checker a question never changes what it reports. A type-aware rule's GetSymbolAtLocation on a property
// reached through an index signature once cached the signature's symbol in the very link the delete check reads, so
// a `delete` checked after the question read "the operand of a delete operator must be optional" (TS2790), and one
// checked before it did not: on Adamic's process_env fixtures the error came and went between runs, as the lint walk
// and the type check met in a different order (#mffpq91).
func TestAQuestionBeforeTheCheckLeavesItsDiagnosticsAsTheyWere(test *testing.T) {
	test.Parallel()
	before := indexSymbolDiagnostics(test, false)
	if len(before) != 0 {
		test.Fatalf("the fixture alone reports %v, want nothing, as tsc does", before)
	}
	if after := indexSymbolDiagnostics(test, true); len(after) != 0 {
		test.Fatalf("asked about the delete's operand first, the file reports %v, want nothing, as it did unasked",
			after)
	}
}
