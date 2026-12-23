package program_test

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// allowanceTypes is how many types each file of the allowance project names. The checker works each out in about two
// million steps of the five million it allows one statement, so two fit one question and three don't. With five, what a
// file's types still cost once two are known doesn't fit one either.
const allowanceTypes = 5

// allowanceProject is two files of costly types on one checker, which a check with no rules finds clean. No type names
// a literal, since working one out has the checker start its count again.
func allowanceProject(test *testing.T) *program.Graph {
	test.Helper()
	files := map[string]string{
		"tsconfig.json": minimalConfiguration,
		"grown.ts": "export type Grown<Size extends number, Of, Held extends unknown[] = []> = " +
			"Held['length'] extends Size ? Held : " +
			"Grown<Size, Of, [...{ [Index in keyof Held]: Held[Index] }, Of]>;\n" +
			"export type Size = 700;\n",
	}
	for _, name := range []string{"first", "second"} {
		var text strings.Builder
		text.WriteString("import type { Grown, Size } from './grown';\n")
		for index := range allowanceTypes {
			fmt.Fprintf(&text, "export interface Tag%d { readonly %s: string }\n", index, name)
			fmt.Fprintf(&text, "export type Costly%d = Grown<Size, Tag%d>;\n", index, index)
		}
		files[name+".ts"] = text.String()
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", CurrentDirectory: writeProject(test, files), Checkers: 1,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	return graph
}

// costlyTypes is a file's costly types' nodes, none for grown.ts.
func costlyTypes(sourceFile *ast.SourceFile) []*ast.Node {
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

// Each call into a rule asks with the checker's whole allowance, a listener's and a Run's, so no rule reads `any` for a
// type because of what a rule asked at the node, on the file or in the rule before (#yt7tswg).
func TestEachCallIntoARuleHasTheWholeAllowance(test *testing.T) {
	test.Parallel()
	asked := 0
	require := func(ruleContext rule.Context, index int) {
		asked++
		if isAny(ruleContext.TypeChecker, costlyTypes(ruleContext.SourceFile)[index]) {
			test.Errorf("a rule was answered `any` for %s", placeOf(ruleContext.SourceFile, index))
		}
	}
	rules := rule_testing.EntriesOf(test,
		rule.Rule[rule.NoOptions]{
			Name:             "test/asks-in-its-run",
			NeedsTypeChecker: true,
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				if len(costlyTypes(ruleContext.SourceFile)) > 0 {
					require(ruleContext, 0)
					require(ruleContext, 1)
				}
				return nil
			},
		},
		rule.Rule[rule.NoOptions]{
			Name:             "test/asks-at-each-type",
			NeedsTypeChecker: true,
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				next := 0
				return rule.Listeners{ast.KindTypeAliasDeclaration: func(node *ast.Node) {
					if strings.HasPrefix(node.Name().Text(), "Costly") {
						require(ruleContext, next)
						next++
					}
				}}
			},
		})
	graph := allowanceProject(test)
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatal(walkError)
	}
	requireNoCrash(test, result)
	if want := 2 * (2 + allowanceTypes); asked != want {
		test.Errorf("%d types were asked about, not %d", asked, want)
	}
}

// Each file of a read of the whole program has the whole allowance too, whichever rule asked for the read and whatever
// it had asked itself.
func TestEachFileOfASharedReadHasTheWholeAllowance(test *testing.T) {
	test.Parallel()
	graph := allowanceProject(test)
	read := 0
	reads := &rule.FileReads{
		Files: graph.ProjectFiles(),
		NewReader: func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile) {
			return func(sourceFile *ast.SourceFile) {
				for index, node := range costlyTypes(sourceFile)[:min(2, len(costlyTypes(sourceFile)))] {
					read++
					if isAny(typeChecker, node) {
						test.Errorf("a reader was answered `any` for %s", placeOf(sourceFile, index))
					}
				}
			}
		},
	}
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rule_testing.EntriesOf(test,
		rule.Rule[rule.NoOptions]{
			Name:             "test/reads-each-file",
			NeedsTypeChecker: true,
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				nodes := costlyTypes(ruleContext.SourceFile)
				if len(nodes) == 0 {
					return nil
				}
				ruleContext.ReadEachFile(reads)
				if isAny(ruleContext.TypeChecker, nodes[2]) {
					test.Errorf("a rule was answered `any` for %s after a read", placeOf(ruleContext.SourceFile, 2))
				}
				return nil
			},
		}))
	if walkError != nil {
		test.Fatal(walkError)
	}
	requireNoCrash(test, result)
	if read != 4 {
		test.Errorf("%d types were read, not 4", read)
	}
}

// A rule whose one call asks for more than the checker allows ends on that file, named with why: what it reported
// before stands, what it reports from there is dropped, and it hears no more of the file. The other file is judged.
func TestARuleWhoseTypesRunOutEndsOnThatFile(test *testing.T) {
	test.Parallel()
	graph := allowanceProject(test)
	heardAfter := false
	message := func(words string) rule.Message { return rule.Message{Id: words, Description: words} }
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rule_testing.EntriesOf(test,
		rule.Rule[rule.NoOptions]{
			Name:             "test/asks-for-everything",
			NeedsTypeChecker: true,
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				nodes := costlyTypes(ruleContext.SourceFile)
				isFirst := strings.HasSuffix(ruleContext.SourceFile.FileName().AsString(), "/first.ts")
				return rule.Listeners{
					ast.KindImportDeclaration: func(node *ast.Node) {
						if !isFirst {
							nodes = nodes[:1]
						}
						ruleContext.ReportNode(node, message("before"))
						for _, each := range nodes {
							isAny(ruleContext.TypeChecker, each)
						}
						ruleContext.ReportNode(node, message("after"))
					},
					ast.KindEndOfFile: func(*ast.Node) { heardAfter = heardAfter || isFirst },
				}
			},
		}))
	if walkError != nil {
		test.Fatal(walkError)
	}
	var reported []string
	for _, diagnostic := range result.Diagnostics {
		reported = append(reported, path.Base(diagnostic.SourceFile.FileName().AsString())+" "+diagnostic.Message.Id)
	}
	if got, want := strings.Join(reported, ", "), "first.ts before, second.ts after, second.ts before"; got != want {
		test.Errorf("the rule reported %s, want %s", got, want)
	}
	crashes := result.Coverage.RulesCrashed
	if len(crashes) != 1 || !strings.HasSuffix(crashes[0].FileName, "/first.ts") ||
		!errors.Is(crashes[0].Cause, rule.ErrorTypesRanOut) {
		test.Errorf("the walk ended rules at %v, want the one on first.ts, whose types ran out", crashes)
	}
	if heardAfter {
		test.Error("a rule whose types ran out heard more of the file")
	}
}

// A read whose one file asks for more than the checker allows ends each rule that waits on it, in the same words: what
// the reader was answered `any` for may be what the rule needed to know.
func TestASharedReadWhoseTypesRunOutEndsEachRuleThatWaits(test *testing.T) {
	test.Parallel()
	graph := allowanceProject(test)
	reads := &rule.FileReads{
		Files: graph.ProjectFiles(),
		NewReader: func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile) {
			return func(sourceFile *ast.SourceFile) {
				for _, node := range costlyTypes(sourceFile) {
					isAny(typeChecker, node)
				}
			}
		},
	}
	answered := 0
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rule_testing.EntriesOf(test,
		rule.Rule[rule.NoOptions]{
			Name:             "test/reads-each-file",
			NeedsTypeChecker: true,
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				ruleContext.ReadEachFile(reads)
				answered++
				return nil
			},
		}))
	if walkError != nil {
		test.Fatal(walkError)
	}
	files := len(graph.ProjectFiles())
	if ended := len(result.Coverage.RulesCrashed); ended != files || answered != 0 {
		test.Errorf("the rule ended on %d of %d files and was answered on %d", ended, files, answered)
	}
	for _, crash := range result.Coverage.RulesCrashed {
		if crash.Cause.Error() != rule.ErrorTypesRanOut.Error() {
			test.Errorf("the rule ended on %s for %v", path.Base(crash.FileName), crash.Cause)
		}
	}
}
