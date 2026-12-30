package program_test

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// expectingGraph is a project tsc passes, on two checkers: count files that each expect the error of a type of their
// own that nests depth deep, as many plain ones, and a declaration file nothing checks with a type past the limit.
func expectingGraph(test *testing.T, count int, depth int) *program.Graph {
	test.Helper()
	files := map[string]string{
		"tsconfig.json": strings.Replace(minimalConfiguration, `"noEmit": true`,
			`"noEmit": true, "skipLibCheck": true`, 1),
		"base.ts": "export type Deep<Size extends number, Held extends unknown[] = []> =\n" +
			"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]> & { deep: Size };\n",
		"unchecked.d.ts": "import type { Deep } from './base';\nexport type Unchecked = Deep<9000>;\n",
	}
	expects := "    // @ts-expect-error: deeper than the checker goes\n"
	if depth < 1000 {
		expects = ""
	}
	for index := range count {
		files[fmt.Sprintf("deep%02d.ts", index)] = fmt.Sprintf("import type { Deep } from './base';\n"+
			"export interface Holder%d {\n%s    readonly held: Deep<%d>;\n}\n", index, expects, depth+index)
		files[fmt.Sprintf("plain%02d.ts", index)] = fmt.Sprintf("export const plain%d = %d;\n", index, index)
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", Checkers: 2, CurrentDirectory: writeProject(test, files),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	return graph
}

// askForHeld asks the type a file of expectingGraph's holds, nothing of a plain one.
func askForHeld(typeChecker *checker.Checker, sourceFile *ast.SourceFile) {
	if strings.HasPrefix(path.Base(sourceFile.FileName().AsString()), "deep") {
		held := sourceFile.Statements.Nodes[1].AsInterfaceDeclaration().Members.Nodes[0]
		checker.CheckerGetTypeFromTypeNode(typeChecker, held.Type())
	}
}

// walkOnce walks files with one rule that reads types, and says how many files it was stopped on.
func walkOnce(
	test *testing.T,
	graph *program.Graph,
	files []*ast.SourceFile,
	ask func(ruleContext rule.Context),
) (program.Result, int) {
	test.Helper()
	result, walkError := graph.Walk(context.Background(), files, rule_testing.EntriesOf(test,
		rule.Rule[rule.NoOptions]{
			Name:             "test/asks",
			NeedsTypeChecker: true,
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				ask(ruleContext)
				return nil
			},
		}))
	if walkError != nil {
		test.Fatal(walkError)
	}
	return result, len(result.Coverage.RulesCrashed)
}

// No rule is stopped for a type the project expects the error of on a file another worker took, whose checker never
// checked it, whether the walk checks or not. Each walk is held to have files taken, or this would show nothing.
func TestAFileTakenFromItsCheckerStopsNoRule(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		depth     int
		isChecked bool
	}{
		"types given up on, in a walk that checks":    {5000, true},
		"types given up on, in a walk that doesn't":   {5000, false},
		"types all worked out, in a walk that checks": {8, true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			taken := 0
			for range 3 {
				graph := expectingGraph(test, 12, row.depth)
				if row.isChecked {
					graph.FusedCheck = program.NewFusedCheck()
				}
				// No file is done before both workers walk, each with its own files checked, and the first lasts until
				// the other worker has walked files and then none for a while. So that one is free, with this group's
				// files left to take.
				slow := graph.ProjectFiles()[0]
				walked, walking := atomic.Int64{}, atomic.Int64{}
				var checkers sync.Map
				await := func(isOver func() bool) {
					for deadline := time.Now().Add(20 * time.Second); !isOver() && time.Now().Before(deadline); {
						time.Sleep(5 * time.Millisecond)
					}
				}
				awaitTheOther := func() {
					before, since := int64(0), time.Now()
					await(func() bool {
						if now := walked.Load(); now != before {
							before, since = now, time.Now()
						}
						return before > 0 && time.Since(since) > 150*time.Millisecond
					})
				}
				result, stopped := walkOnce(test, graph, graph.ProjectFiles(), func(ruleContext rule.Context) {
					if _, isKnown := checkers.LoadOrStore(ruleContext.TypeChecker, true); !isKnown {
						walking.Add(1)
					}
					await(func() bool { return walking.Load() == 2 })
					if ruleContext.SourceFile == slow {
						awaitTheOther()
					}
					askForHeld(ruleContext.TypeChecker, ruleContext.SourceFile)
					walked.Add(1)
				})
				if stopped != 0 {
					test.Fatalf("the rule was stopped on %d files: %v", stopped, result.Coverage.RulesCrashed)
				}
				taken += result.FilesOnForeignCheckers
			}
			if taken == 0 {
				test.Error("no file was walked on a checker that didn't check it")
			}
		})
	}
}

// A walk of one plain file, whose rule reads every file, reads those of a checker nobody walks on without being stopped
// for a type they expect the error of. A type no file of the project is checked for still stops it, in such a walk and
// in one of the whole project, since that error is the rule's alone.
func TestOnlyATypeTheProjectDoesNotAnswerForStopsARead(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		isWhole       bool
		asksUnchecked bool
	}{
		"one plain file": {false, false},
		"one plain file, and a type nobody checks": {false, true},
		"the whole project":                        {true, false},
		"the whole project, a type nobody checks":  {true, true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			for range 5 {
				graph := expectingGraph(test, 4, 5000)
				graph.FusedCheck = program.NewFusedCheck()
				unchecked := allowanceFile(test, graph, "unchecked.d.ts").Statements.Nodes[1]
				reads := &rule.FileReads{
					Files: graph.ProjectFiles(),
					NewReader: func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile) {
						return func(sourceFile *ast.SourceFile) {
							askForHeld(typeChecker, sourceFile)
							if row.asksUnchecked && path.Base(sourceFile.FileName().AsString()) == "plain01.ts" {
								checker.CheckerGetTypeFromTypeNode(typeChecker, unchecked.AsTypeAliasDeclaration().Type)
							}
						}
					},
				}
				files := graph.ProjectFiles()
				if !row.isWhole {
					files = []*ast.SourceFile{allowanceFile(test, graph, "plain00.ts")}
				}
				result, stopped := walkOnce(test, graph, files, func(ruleContext rule.Context) {
					ruleContext.ReadEachFile(reads)
				})
				want := 0
				if row.asksUnchecked {
					want = len(files)
				}
				if stopped != want {
					test.Fatalf("the rule was stopped on %d files, want %d: %v", stopped, want,
						result.Coverage.RulesCrashed)
				}
				if errors := graph.FusedCheck.DiagnosticParts(context.Background(), graph).All(); len(errors) != 0 {
					test.Fatalf("the project is not clean by itself: %v", renderedFully(errors))
				}
			}
		})
	}
}

// checkersWalking holds a rule on each file until as many checkers as it wants are walking, so a row about what another
// checker was told isn't passed by one worker taking every file before the others begin.
type checkersWalking struct {
	wants int64
	seen  sync.Map
	count atomic.Int64
}

// await returns once enough checkers walk, or after a while, for a walk that will never have them.
func (walking *checkersWalking) await(typeChecker *checker.Checker) {
	if _, isKnown := walking.seen.LoadOrStore(typeChecker, true); !isKnown {
		walking.count.Add(1)
	}
	for deadline := time.Now().Add(20 * time.Second); walking.count.Load() < walking.wants &&
		time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
}

// expectingBuild is a project's graph over files on so many checkers, its check to be made in the walk.
func expectingBuild(test *testing.T, files map[string]string, checkers int) *program.Graph {
	test.Helper()
	written := maps.Clone(files)
	written["tsconfig.json"] = minimalConfiguration
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", Checkers: checkers, CurrentDirectory: writeProject(test, written),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	graph.FusedCheck = program.NewFusedCheck()
	return graph
}

// deepType is a type that nests as deep as it is told, twenty or so at the most, past which the checker gives up on it
// at once, as TS5114. The intersection is what makes that cheap: without it the type ends in a tail call, which the
// checker follows a thousand times before it says TS2589, at 35 times the cost (#fxdsexm).
const deepType = "export type Deep<Size extends number, Held extends unknown[] = []> =\n" +
	"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]> & { deep: Size };\n"

// A file that imports a type is judged by a checker that may never have checked the file it comes from. No rule there
// is stopped for a property that file expects the error of, on one checker or on many.
func TestAnImporterOfAnExpectedErrorStopsNoRule(test *testing.T) {
	test.Parallel()
	for _, checkers := range []int{1, 2, 4} {
		test.Run(fmt.Sprintf("%d checkers", checkers), func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"base.ts": deepType,
				"holder.ts": "import type { Deep } from './base';\nexport interface Holder {\n" +
					"    // @ts-expect-error: deeper than the checker goes\n    readonly held: Deep<5000>;\n}\n",
			}
			for index := range 12 {
				files[fmt.Sprintf("uses%02d.ts", index)] = "import type { Holder } from './holder';\n" +
					"export function uses(holder: Holder): string {\n    return typeof holder;\n}\n"
			}
			graph := expectingBuild(test, files, checkers)
			asked := atomic.Int64{}
			walking := checkersWalking{wants: int64(min(2, checkers))}
			result, stopped := walkOnce(test, graph, graph.ProjectFiles(), func(ruleContext rule.Context) {
				walking.await(ruleContext.TypeChecker)
				if !strings.HasPrefix(path.Base(ruleContext.SourceFile.FileName().AsString()), "uses") {
					return
				}
				parameter := ruleContext.SourceFile.Statements.Nodes[1].AsFunctionDeclaration().Parameters.Nodes[0]
				holder := ruleContext.TypeChecker.GetTypeAtLocation(parameter.Name())
				for _, property := range ruleContext.TypeChecker.GetPropertiesOfType(holder) {
					ruleContext.TypeChecker.GetTypeOfSymbol(property)
					asked.Add(1)
				}
			})
			if stopped != 0 || asked.Load() != 12 {
				test.Errorf("%d of 12 files asked, and the rule was stopped on %d: %v", asked.Load(), stopped,
					result.Coverage.RulesCrashed)
			}
		})
	}
}

// A checker is told of the errors other files expect only once it has checked its own, so a file that uses such a type
// and expects nothing still has its error, as in a check with no rules.
func TestAnExpectedErrorHidesNoOther(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"base.ts": deepType,
		"holder.ts": "import type { Deep } from './base';\n// @ts-expect-error: deeper than the checker goes\n" +
			"export type Held = Deep<5000>;\n",
	}
	for index := range 8 {
		files[fmt.Sprintf("uses%02d.ts", index)] = "import type { Held } from './holder';\n" +
			"export interface Uses {\n    readonly held: Held;\n}\n"
	}
	want := renderedFully(expectingBuild(test, files, 4).AllDiagnostics(context.Background()))
	graph := expectingBuild(test, files, 4)
	walkOnce(test, graph, graph.ProjectFiles(), func(rule.Context) {
		// The rule asks nothing, so what differs is the walk's own doing.
	})
	got := renderedFully(graph.FusedCheck.DiagnosticParts(context.Background(), graph).All())
	if len(want) == 0 || !slices.Equal(got, want) {
		test.Errorf("the walk's check says\n%v\nand one with no rules\n%v", got, want)
	}
}

// No rule is stopped about a file the project asks to hear no type error of: one that says `@ts-nocheck`, JavaScript it
// doesn't have checked, any file under `noCheck`. Each is named, though the errors of two differ in nothing but their
// place, and a rule that asks for a type as deep in an ordinary file after them is stopped there.
func TestAFileTheProjectHearsNothingOfStopsNoRuleAndIsNamed(test *testing.T) {
	test.Parallel()
	typed := func(depth int) string {
		return fmt.Sprintf("import type { Deep } from './base';\nexport interface Holder {\n"+
			"    readonly held: Deep<%d>;\n}\n", depth)
	}
	for name, row := range map[string]struct {
		files   map[string]string
		options string
		stopped string
	}{
		"nothing said": {map[string]string{"deep00.ts": typed(5000)}, "", "deep00.ts"},
		"@ts-nocheck":  {map[string]string{"deep00.ts": "// @ts-nocheck\n" + typed(5000)}, "", ""},
		"noCheck": {map[string]string{"deep00.ts": typed(5000), "deep01.ts": typed(5001)},
			`, "noCheck": true`, ""},
		"two unchecked": {map[string]string{"deep00.ts": "// @ts-nocheck\n" + typed(5000),
			"deep01.ts": "// @ts-nocheck\n" + typed(5001), "deep02.ts": typed(5002)}, "", "deep02.ts"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := maps.Clone(row.files)
			files["base.ts"] = deepType
			files["tsconfig.json"] = strings.Replace(minimalConfiguration, `"noEmit": true`,
				`"noEmit": true`+row.options, 1)
			graph, buildError := program.Build(program.Options{
				ConfigurationFileName: "tsconfig.json", Checkers: 1, CurrentDirectory: writeProject(test, files),
			})
			if buildError != nil {
				test.Fatal(buildError)
			}
			// With no check, the rule is the first to ask in each.
			result, _ := walkOnce(test, graph, graph.ProjectFiles(), func(ruleContext rule.Context) {
				askForHeld(ruleContext.TypeChecker, ruleContext.SourceFile)
			})
			var stopped []string
			for _, crash := range result.Coverage.RulesCrashed {
				stopped = append(stopped, path.Base(crash.FileName))
			}
			if got := strings.Join(stopped, ", "); got != row.stopped {
				test.Errorf("the rule was stopped on %q, want %q", got, row.stopped)
			}
			var named []string
			for _, fileName := range graph.GaveUpIn(context.Background()) {
				named = append(named, path.Base(fileName))
			}
			if want := slices.Sorted(maps.Keys(row.files)); !slices.Equal(named, want) {
				test.Errorf("the walk names %v, want %v", named, want)
			}
		})
	}
}

// javaScriptProject is a project whose holder.js has a type too deep, which nothing in it says, and whose twelve other
// files import it.
func javaScriptProject(test *testing.T, checkers int) *program.Graph {
	test.Helper()
	files := map[string]string{
		"base.ts": deepType,
		"holder.js": "/** @typedef {{ held: import('./base').Deep<5000> }} Holder */\n" +
			"/** @type {Holder} */\nexport const holder = JSON.parse('{}');\n",
		"tsconfig.json": strings.Replace(strings.Replace(minimalConfiguration, `"noEmit": true`,
			`"noEmit": true, "allowJs": true`, 1), `"*.ts"`, `"*.ts", "*.js"`, 1),
	}
	for index := range 12 {
		files[fmt.Sprintf("uses%02d.ts", index)] = "import type { Holder } from './holder.js';\n" +
			"export function uses(holder: Holder): string {\n    return typeof holder;\n}\n"
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", Checkers: checkers, CurrentDirectory: writeProject(test, files),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	return graph
}

// constantsOf is each constant a file declares at its top level.
func constantsOf(sourceFile *ast.SourceFile) []*ast.Node {
	var constants []*ast.Node
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind == ast.KindVariableStatement {
			list := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList()
			constants = append(constants, list.Declarations.Nodes...)
		}
	}
	return constants
}

// askForProperties asks the type of each property of what a name holds, and says how many it asked.
func askForProperties(typeChecker *checker.Checker, name *ast.Node) int64 {
	properties := typeChecker.GetPropertiesOfType(typeChecker.GetTypeAtLocation(name))
	for _, property := range properties {
		typeChecker.GetTypeOfSymbol(property)
	}
	return int64(len(properties))
}

// A rule that is the first to ask about JavaScript the project doesn't have checked isn't stopped there, and the file
// is named.
func TestPlainJavaScriptStopsNoRuleAndIsNamed(test *testing.T) {
	test.Parallel()
	graph := javaScriptProject(test, 1)
	holder := allowanceFile(test, graph, "holder.js")
	_, stopped := walkOnce(test, graph, []*ast.SourceFile{holder}, func(ruleContext rule.Context) {
		askForProperties(ruleContext.TypeChecker, constantsOf(holder)[0].Name())
	})
	named := graph.GaveUpIn(context.Background())
	if stopped != 0 || len(named) != 1 || path.Base(named[0]) != "holder.js" {
		test.Errorf("the rule was stopped on %d files and the walk names %v, want none and holder.js", stopped, named)
	}
}

// A file that imports a type from one whose type errors the project asks not to hear is judged by the same made-up type
// tsc passes it by. No rule is stopped there, on one checker or many, in a walk that checks or not, and the walk names
// the file the type is in. The same type in a declaration nobody asks about but a rule still stops it.
func TestAnImporterOfAnUnheardFileStopsNoRule(test *testing.T) {
	test.Parallel()
	const held = "import type { Deep } from './base';\nexport interface Holder {\n    readonly held: Deep<5000>;\n}\n"
	for name, row := range map[string]struct {
		holder, text, options string
		checkers              int
		isChecked, isStopped  bool
	}{
		"@ts-nocheck, one checker":   {"holder.ts", "// @ts-nocheck\n" + held, "", 1, true, false},
		"@ts-nocheck, many checkers": {"holder.ts", "// @ts-nocheck\n" + held, "", 4, true, false},
		"@ts-nocheck, no check":      {"holder.ts", "// @ts-nocheck\n" + held, "", 4, false, false},
		"unchecked JavaScript": {"holder.js", "/** @typedef {{ held: import('./base').Deep<5000> }} Holder */\n" +
			"export const plain = 1;\n", `, "allowJs": true, "checkJs": false`, 4, true, false},
		"a declaration": {"holder.d.ts", held, `, "skipLibCheck": true`, 4, true, true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"base.ts": deepType, row.holder: row.text,
				"tsconfig.json": strings.Replace(strings.Replace(minimalConfiguration, `"noEmit": true`,
					`"noEmit": true`+row.options, 1), `"*.ts"`, `"*.ts", "*.js"`, 1),
			}
			for index := range 12 {
				files[fmt.Sprintf("uses%02d.ts", index)] = "import type { Holder } from './holder';\n" +
					"export function uses(holder: Holder): string {\n    return typeof holder;\n}\n"
			}
			graph, buildError := program.Build(program.Options{
				ConfigurationFileName: "tsconfig.json", Checkers: row.checkers,
				CurrentDirectory: writeProject(test, files),
			})
			if buildError != nil {
				test.Fatal(buildError)
			}
			if row.isChecked {
				graph.FusedCheck = program.NewFusedCheck()
			}
			var asked atomic.Int64
			walking := checkersWalking{wants: int64(min(2, row.checkers))}
			result, stopped := walkOnce(test, graph, graph.ProjectFiles(), func(ruleContext rule.Context) {
				walking.await(ruleContext.TypeChecker)
				if strings.HasPrefix(path.Base(ruleContext.SourceFile.FileName().AsString()), "uses") {
					parameter := ruleContext.SourceFile.Statements.Nodes[1].AsFunctionDeclaration().Parameters.Nodes[0]
					asked.Add(askForProperties(ruleContext.TypeChecker, parameter.Name()))
				}
			})
			// Where the rule was stopped, every file is asked about again on the checker that judges in order.
			wants := map[bool]int64{false: 12, true: 24}[row.isStopped]
			if (stopped > 0) != row.isStopped || asked.Load() != wants {
				test.Errorf("%d files asked, and the rule was stopped on %d: %v", asked.Load(), stopped,
					result.Coverage.RulesCrashed)
			}
			named := graph.GaveUpIn(context.Background())
			if !row.isStopped && (len(named) != 1 || path.Base(named[0]) != row.holder) {
				test.Errorf("the walk names %v, want %s", named, row.holder)
			}
			if row.isChecked {
				errors := graph.FusedCheck.DiagnosticParts(context.Background(), graph).All()
				if len(errors) != 0 {
					test.Errorf("the project is not clean: %v", renderedFully(errors))
				}
			}
		})
	}
}

// JavaScript the project doesn't ask to have checked is checked all the same and most of its errors dropped, so its
// checker gives up with no word and no comment to say so. A file that imports it stops no rule on another checker.
func TestAnImporterOfPlainJavaScriptStopsNoRule(test *testing.T) {
	test.Parallel()
	for _, checkers := range []int{1, 4} {
		graph := javaScriptProject(test, checkers)
		graph.FusedCheck = program.NewFusedCheck()
		var asked atomic.Int64
		walking := checkersWalking{wants: int64(min(2, checkers))}
		result, stopped := walkOnce(test, graph, graph.ProjectFiles(), func(ruleContext rule.Context) {
			walking.await(ruleContext.TypeChecker)
			if !strings.HasPrefix(path.Base(ruleContext.SourceFile.FileName().AsString()), "uses") {
				return
			}
			parameter := ruleContext.SourceFile.Statements.Nodes[1].AsFunctionDeclaration().Parameters.Nodes[0]
			asked.Add(askForProperties(ruleContext.TypeChecker, parameter.Name()))
		})
		errors := graph.FusedCheck.DiagnosticParts(context.Background(), graph).All()
		if stopped != 0 || asked.Load() != 12 || len(errors) != 0 || !graph.GaveUp(context.Background()) {
			test.Errorf("on %d checkers %d of 12 files asked, the rule was stopped on %d: %v, and the project has %v",
				checkers, asked.Load(), stopped, result.Coverage.RulesCrashed, renderedFully(errors))
		}
	}
}

// A body too large to follow, whose error the project expects, costs no other file its types: a rule that asks about it
// again leaves the checker following every reference after, and stops nothing.
func TestABodyTooLargeToFollowIsNoOtherFiles(test *testing.T) {
	test.Parallel()
	// One reference is followed back through every branch, more of them than the checker goes. A branch compares
	// functions, which it follows no reference to. Did each refer to the value, it would follow all those before it.
	large := "declare function first(): void;\ndeclare function second(): void;\n" +
		"export function large(value: string | undefined): unknown {\n    // @ts-expect-error: too large to follow\n" +
		"    const start = 1;\n" + strings.Repeat("    if (first === second) {}\n", 2100) + "    return value;\n}\n"
	graph := expectingBuild(test, map[string]string{
		"alarge.ts": large,
		"later.ts":  "export function later(value: string | undefined): unknown {\n    return value;\n}\n",
	}, 1)
	answered := ""
	ask := func(typeChecker *checker.Checker, sourceFile *ast.SourceFile) string {
		body := sourceFile.Statements.Nodes[len(sourceFile.Statements.Nodes)-1].Body().Statements()
		return typeChecker.TypeToString(typeChecker.GetTypeAtLocation(body[len(body)-1].Expression()))
	}
	result, stopped := walkOnce(test, graph, graph.ProjectFiles(), func(ruleContext rule.Context) {
		answered += ask(ruleContext.TypeChecker, ruleContext.SourceFile) + "; "
	})
	if stopped != 0 || answered != "any; string | undefined; " {
		test.Errorf("the rule was answered %q and stopped on %v, want the first body alone unknown", answered,
			result.Coverage.RulesCrashed)
	}
	// What asks once the rules are done, as the report of unused exports does, asks a checker that follows too.
	graph = expectingBuild(test, map[string]string{"alarge.ts": large}, 1)
	walkOnce(test, graph, graph.ProjectFiles(), func(ruleContext rule.Context) {
		ask(ruleContext.TypeChecker, ruleContext.SourceFile)
	})
	typeChecker, release := graph.CheckerForFile(context.Background(), graph.ProjectFiles()[0])
	defer release()
	if *checker.FlowAnalysisDisabledOfChecker(typeChecker) {
		test.Error("the last rule left the checker following no reference")
	}
}
