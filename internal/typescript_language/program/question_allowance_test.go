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
// a literal, since working one out has the checker start its count again. A rule is judged once there, since a check of
// the files works the costly types out a statement at a time, and a rule asked after it is never stopped.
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
		var text strings.Builder
		text.WriteString("import type { Grown, Size } from './grown';\n")
		for index := range allowanceTypes {
			fmt.Fprintf(&text, "export interface Tag%d { readonly %s: string }\n", index, name)
			fmt.Fprintf(&text, "export type Costly%d = Grown<Size, Tag%d>;\n", index, index)
		}
		text.WriteString("export const plain = 1 + 1;\n")
		files[name+".ts"] = text.String()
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
						askForAnExpression(ruleContext.TypeChecker, ruleContext.SourceFile)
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
				askForAnExpression(typeChecker, sourceFile)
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

// A rule ends on a file however the checker gave up on what it asked, wherever it asked, and whatever it asked next:
// a Run that asks as a listener does, and a type nested too deep, which costs few types. Each question is followed by
// one that has the checker start its count again.
func TestARuleEndsHoweverTheCheckerGaveUp(test *testing.T) {
	test.Parallel()
	everyCostlyType := func(ruleContext rule.Context, _ *program.Graph) {
		for _, node := range costlyTypes(ruleContext.SourceFile) {
			isAny(ruleContext.TypeChecker, node)
		}
	}
	oneDeepType := func(ruleContext rule.Context, graph *program.Graph) {
		statements := allowanceFile(test, graph, "deep.d.ts").Statements.Nodes
		isAny(ruleContext.TypeChecker, statements[len(statements)-1].AsTypeAliasDeclaration().Type)
	}
	oneComparison := func(ruleContext rule.Context, graph *program.Graph) {
		statements := allowanceFile(test, graph, "compared.d.ts").Statements.Nodes
		typeOf := func(statement *ast.Node) *checker.Type {
			return checker.CheckerGetTypeFromTypeNode(ruleContext.TypeChecker, statement.AsTypeAliasDeclaration().Type)
		}
		ruleContext.TypeChecker.IsTypeAssignableTo(
			typeOf(statements[len(statements)-2]),
			typeOf(statements[len(statements)-1]),
		)
	}
	for name, row := range map[string]struct {
		ask   func(ruleContext rule.Context, graph *program.Graph)
		inRun bool
	}{
		"too many types, in its Run":                     {everyCostlyType, true},
		"too many types, in a listener":                  {everyCostlyType, false},
		"a type too deep, in its Run":                    {oneDeepType, true},
		"a type too deep, in a listener":                 {oneDeepType, false},
		"two types too costly to compare, in its Run":    {oneComparison, true},
		"two types too costly to compare, in a listener": {oneComparison, false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			graph := allowanceProject(test)
			first := allowanceFile(test, graph, "first.ts")
			result, walkError := graph.Walk(context.Background(), []*ast.SourceFile{first},
				rule_testing.EntriesOf(test, rule.Rule[rule.NoOptions]{
					Name:             "test/asks-too-much",
					NeedsTypeChecker: true,
					Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
						ask := func(*ast.Node) {
							row.ask(ruleContext, graph)
							askForAnExpression(ruleContext.TypeChecker, ruleContext.SourceFile)
						}
						if row.inRun {
							ask(nil)
							return nil
						}
						return rule.Listeners{ast.KindImportDeclaration: ask}
					},
				}))
			if walkError != nil {
				test.Fatal(walkError)
			}
			crashes := result.Coverage.RulesCrashed
			if len(crashes) != 1 || !errors.Is(crashes[0].Cause, rule.ErrorTypesRanOut) {
				test.Errorf("the walk ended rules at %v, want the one, its types having run out", crashes)
			}
		})
	}
}

// A rule ends when it asks for the type of a reference in a body too large to follow, which the checker answers with
// `any`. No check comes before this walk, so the rule is the first to ask.
func TestARuleEndsInABodyTooLargeToFollow(test *testing.T) {
	test.Parallel()
	const branches = 2500
	text := "export function long(flags: readonly boolean[], value: string | number): string | number {\n" +
		strings.Repeat("    if(flags[0]) {\n        value = 1;\n    }\n", branches) + "    return value;\n}\n"
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", Checkers: 1,
		CurrentDirectory: writeProject(test, map[string]string{"tsconfig.json": minimalConfiguration, "long.ts": text}),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	wasAny := false
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rule_testing.EntriesOf(test,
		rule.Rule[rule.NoOptions]{
			Name:             "test/asks-what-is-returned",
			NeedsTypeChecker: true,
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				return rule.Listeners{ast.KindReturnStatement: func(node *ast.Node) {
					returned := ruleContext.TypeChecker.GetTypeAtLocation(node.Expression())
					wasAny = returned.Flags()&checker.TypeFlagsAny != 0
				}}
			},
		}))
	if walkError != nil {
		test.Fatal(walkError)
	}
	crashes := result.Coverage.RulesCrashed
	if !wasAny || len(crashes) != 1 || !errors.Is(crashes[0].Cause, rule.ErrorTypesRanOut) {
		test.Errorf("the rule was answered `any`: %t, and the walk ended rules at %v, want the one", wasAny, crashes)
	}
}

// A second rule that runs out on the file the first did ends too, though the checker keeps one of the two errors they
// raise, which are alike in all and in one place.
func TestASecondRuleWhoseTypesRunOutEndsToo(test *testing.T) {
	test.Parallel()
	graph := allowanceProject(test)
	asksFor := func(name string, file string) rule.Rule[rule.NoOptions] {
		return rule.Rule[rule.NoOptions]{
			Name:             name,
			NeedsTypeChecker: true,
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				for _, node := range costlyTypes(allowanceFile(test, graph, file)) {
					isAny(ruleContext.TypeChecker, node)
				}
				askForAnExpression(ruleContext.TypeChecker, ruleContext.SourceFile)
				return nil
			},
		}
	}
	result, walkError := graph.Walk(context.Background(),
		[]*ast.SourceFile{allowanceFile(test, graph, "first.ts")}, rule_testing.EntriesOf(test,
			asksFor("test/asks-first", "first.ts"), asksFor("test/asks-second", "second.ts")))
	if walkError != nil {
		test.Fatal(walkError)
	}
	if ended := len(result.Coverage.RulesCrashed); ended != 2 {
		test.Errorf("%d rules ended, not both: %v", ended, result.Coverage.RulesCrashed)
	}
}

// A rule whose types run out right after a shared read's did ends too. Both errors are put at the end of the file being
// judged and read alike, so the checker keeps the first and is silent at the second.
func TestARuleWhoseTypesRunOutAfterAReadsDidEndsToo(test *testing.T) {
	test.Parallel()
	graph := allowanceProject(test)
	first, second := allowanceFile(test, graph, "first.ts"), allowanceFile(test, graph, "second.ts")
	spend := func(typeChecker *checker.Checker, sourceFile *ast.SourceFile) {
		for _, node := range costlyTypes(sourceFile) {
			isAny(typeChecker, node)
		}
		askForAnExpression(typeChecker, sourceFile)
	}
	reads := &rule.FileReads{
		Files: []*ast.SourceFile{first},
		NewReader: func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile) {
			return func(sourceFile *ast.SourceFile) { spend(typeChecker, sourceFile) }
		},
	}
	asking := func(name string, ask func(ruleContext rule.Context)) rule.Rule[rule.NoOptions] {
		return rule.Rule[rule.NoOptions]{
			Name:             name,
			NeedsTypeChecker: true,
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				ask(ruleContext)
				return nil
			},
		}
	}
	result, walkError := graph.Walk(context.Background(), []*ast.SourceFile{first}, rule_testing.EntriesOf(test,
		asking("test/a-reads", func(ruleContext rule.Context) { ruleContext.ReadEachFile(reads) }),
		asking("test/b-asks", func(ruleContext rule.Context) { spend(ruleContext.TypeChecker, second) })))
	if walkError != nil {
		test.Fatal(walkError)
	}
	if ended := len(result.Coverage.RulesCrashed); ended != 2 {
		test.Errorf("%d rules ended, not both: %v", ended, result.Coverage.RulesCrashed)
	}
}

// A call that works out more types than one allowance holds, no question of it more than its own, is no call that ran
// out: the checker starts its count again between them, as it does between two expressions.
func TestManyDearQuestionsInOneCallAreNotOneThatRanOut(test *testing.T) {
	test.Parallel()
	graph := allowanceProject(test)
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rule_testing.EntriesOf(test,
		rule.Rule[rule.NoOptions]{
			Name:             "test/asks-in-turn",
			NeedsTypeChecker: true,
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				for index, node := range costlyTypes(ruleContext.SourceFile) {
					if isAny(ruleContext.TypeChecker, node) {
						test.Errorf("a rule was answered `any` for %s", placeOf(ruleContext.SourceFile, index))
					}
					askForAnExpression(ruleContext.TypeChecker, ruleContext.SourceFile)
				}
				return nil
			},
		}))
	if walkError != nil {
		test.Fatal(walkError)
	}
	requireNoCrash(test, result)
}

// A type the project itself has too deep, and says so with an expected error, is no rule's doing: the check raised it
// before any rule asked, and a rule whose question raises some other error is not ended for it.
func TestAnErrorTheCheckRaisedEndsNoRule(test *testing.T) {
	test.Parallel()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", Checkers: 1,
		CurrentDirectory: writeProject(test, map[string]string{
			"tsconfig.json": minimalConfiguration,
			"deep.ts": "type Deep<Size extends number, Held extends unknown[] = []> =\n" +
				"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]>;\n" +
				"// @ts-expect-error: deeper than the checker goes\nexport type Over = Deep<5000>;\n",
			"field.ts": "export function Field<T>(props: { name: T }): T {\n    return props.name;\n}\n" +
				"export const bound = { Field: Field<'a'> };\n",
		}),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	graph.FusedCheck = program.NewFusedCheck()
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(),
		rule_testing.EntriesOf(test, instantiationQuestionRule()))
	if walkError != nil {
		test.Fatal(walkError)
	}
	requireNoCrash(test, result)
	if parts := graph.FusedCheck.DiagnosticParts(context.Background(), graph); len(parts.All()) != 0 {
		test.Errorf("the project is not clean by itself: %v", renderedFully(parts.All()))
	}
}

// A read asked for before the walk, by a worker that holds no checker, gives each file the whole allowance and ends in
// the same words when one file spends it, as a read asked for while a file is walked does.
func TestAReadAskedForBeforeTheWalkHasTheAllowanceToo(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		each int
		ends bool
	}{
		"each file asks for what fits": {2, false},
		"a file asks for more":         {allowanceTypes, true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			graph := allowanceProject(test)
			// The file with no costly type of its own has two of first.ts's asked for it, so three files each ask for
			// two and together for more than one allowance holds.
			grown, first := allowanceFile(test, graph, "grown.ts"), allowanceFile(test, graph, "first.ts")
			reads := &rule.FileReads{
				Files: graph.ProjectFiles(),
				NewReader: func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile) {
					return func(sourceFile *ast.SourceFile) {
						nodes := costlyTypes(sourceFile)
						if sourceFile == grown {
							nodes = costlyTypes(first)[2:]
						}
						for index, node := range nodes[:min(row.each, len(nodes))] {
							if isAny(typeChecker, node) && !row.ends {
								test.Errorf("a reader was answered `any` for %s", placeOf(sourceFile, index))
							}
						}
						if row.ends {
							askForAnExpression(typeChecker, sourceFile)
						}
					}
				},
			}
			subject := rule_testing.EntryOf(test, rule.Rule[rule.NoOptions]{
				Name:             "test/asks-before-the-walk",
				NeedsTypeChecker: true,
				Run:              func(rule.Context, rule.Given[rule.NoOptions]) rule.Listeners { return nil },
			})
			files := graph.ProjectFiles()
			crashes := graph.AskBeforeEachWalk(files, subject,
				func(ruleContext rule.Context) { ruleContext.ReadEachFile(reads) }, noFile)
			if row.ends && len(crashes) != len(files) || !row.ends && len(crashes) != 0 {
				test.Errorf("%d of %d asks ended: %v", len(crashes), len(files), crashes)
			}
			for _, crash := range crashes {
				if crash.Cause.Error() != rule.ErrorTypesRanOut.Error() {
					test.Errorf("an ask ended for %v", crash.Cause)
				}
			}
		})
	}
}
