package program_test

import (
	"fmt"
	"path"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// allowanceTypes is how many costly types each file of the allowance project has. The checker works each out in about
// two million steps of the five million it allows one statement, so two fit one question and three don't. With five,
// what a file's types still cost once two are known doesn't fit one either.
const allowanceTypes = 5

// costlySuffix ends the name of the declaration file that holds a file's costly types.
const costlySuffix = "-costly.d.ts"

// allowanceProject is two files on one checker, each with costly types in a declaration file beside it, which a check
// with no rules finds clean. The types stand there because a file is checked before a rule asks about it, a statement
// at a time, and a rule asked after that is never stopped. Nothing checks a declaration file first. No type names a
// literal, since working one out has the checker start its count again. A rule is judged once there, for the reason
// the types stand apart: a judgment in order checks every file.
func allowanceProject(test *testing.T) *program.Graph {
	test.Helper()
	files := map[string]string{
		"tsconfig.json": strings.Replace(minimalConfiguration, `"noEmit": true`,
			`"noEmit": true, "skipLibCheck": true`, 1),
		"deep.d.ts": "type Deep<Size extends number, Held extends unknown[] = []> =\n" +
			"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]>;\n" +
			"type Limit = 5000;\nexport type TooDeep = Deep<Limit>;\n",
		// Upstream's own case of two types too costly to compare, relationComplexityError.ts.
		"compared.d.ts": "type Digits = '0' | '1' | '2' | '3' | '4' | '5' | '6' | '7';\n" +
			"type Codes = `${Digits}${Digits}${Digits}${Digits}` | undefined;\n" +
			"export type Source = Codes & ({ a: string } | { b: number });\nexport type Target = Codes | null;\n",
		"grown.ts": "export type Grown<Size extends number, Of, Held extends unknown[] = []> = " +
			"Held['length'] extends Size ? Held : " +
			"Grown<Size, Of, [...{ [Index in keyof Held]: Held[Index] }, Of]>;\n" +
			"export type Size = 700;\n",
	}
	for _, name := range []string{"first", "second"} {
		var costly strings.Builder
		var text strings.Builder
		costly.WriteString("import type { Grown, Size } from './grown';\n")
		text.WriteString("import type {} from './grown';\n")
		for index := range allowanceTypes {
			fmt.Fprintf(&costly, "export interface Tag%d { readonly %s: string }\n", index, name)
			fmt.Fprintf(&costly, "export type Costly%d = Grown<Size, Tag%d>;\n", index, index)
			fmt.Fprintf(&text, "export type Beside%d = string;\n", index)
		}
		text.WriteString("export const plain = 1 + 1;\n")
		files[name+costlySuffix], files[name+".ts"] = costly.String(), text.String()
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", CurrentDirectory: writeProject(test, files), Checkers: 1,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	graph.JudgesOnce = true
	return graph
}

// allowanceFile is the project's file of a name, deep.d.ts among them.
func allowanceFile(test *testing.T, graph *program.Graph, name string) *ast.SourceFile {
	test.Helper()
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		if path.Base(sourceFile.FileName().AsString()) == name {
			return sourceFile
		}
	}
	test.Fatalf("the project holds no %s", name)
	return nil
}

// askForAnExpression asks the type of the file's one expression, which has the checker start its count again, so a
// question that ran out before it is no longer told by the count.
func askForAnExpression(typeChecker *checker.Checker, sourceFile *ast.SourceFile) {
	for _, statement := range sourceFile.Statements.Nodes {
		if ast.IsVariableStatement(statement) {
			declarations := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations
			typeChecker.GetTypeAtLocation(declarations.Nodes[0].Initializer())
		}
	}
}

// costlyTypes is the nodes of a file's costly types, none for a file that has none beside it.
func costlyTypes(graph *program.Graph, sourceFile *ast.SourceFile) []*ast.Node {
	beside := strings.TrimSuffix(sourceFile.FileName().AsString(), ".ts") + costlySuffix
	var nodes []*ast.Node
	for _, candidate := range graph.Program.GetSourceFiles() {
		if candidate.FileName().AsString() == beside {
			nodes = costlyTypesIn(candidate)
		}
	}
	return nodes
}

// costlyTypesIn is the nodes of the costly types a declaration file holds.
func costlyTypesIn(sourceFile *ast.SourceFile) []*ast.Node {
	var nodes []*ast.Node
	for _, statement := range sourceFile.Statements.Nodes {
		if ast.IsTypeAliasDeclaration(statement) && strings.HasPrefix(statement.Name().Text(), "Costly") {
			nodes = append(nodes, statement.AsTypeAliasDeclaration().Type)
		}
	}
	return nodes
}

// isAny is whether the checker answers `any` for the type a node names.
func isAny(typeChecker *checker.Checker, node *ast.Node) bool {
	return checker.CheckerGetTypeFromTypeNode(typeChecker, node).Flags()&checker.TypeFlagsAny != 0
}

// placeOf names a costly type for a test's words.
func placeOf(sourceFile *ast.SourceFile, index int) string {
	return fmt.Sprintf("%s's Costly%d", path.Base(sourceFile.FileName().AsString()), index)
}

// requireNoCrash fails for each rule the walk ended on a file.
func requireNoCrash(test *testing.T, result program.Result) {
	test.Helper()
	for _, crash := range result.Coverage.RulesCrashed {
		test.Errorf("%s ended on %s: %v", crash.RuleName, path.Base(crash.FileName), crash.Cause)
	}
}
