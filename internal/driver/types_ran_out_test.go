package driver

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A run that stopped a rule when its types ran out makes no repair of a rule that reads types, in the file it stopped
// on or any other, since a rule judging one after may have been handed a type the checker made up. With the types
// worked out, the same run makes the repair.
//
// Not parallel: it runs the fix phase on testInvocation, which other tests swap the output and summary of
func TestARunThatStoppedARuleHoldsWhatRestsOnTypes(test *testing.T) {
	restorePackageStateAfter(test)
	const paused = "export function paused(): void {\n    debugger;\n}\n"
	for depth, isRepaired := range map[string]bool{"5000": false, "50": true} {
		graph, directory := buildNarrowFixtureGraph(test, map[string]string{
			"Deep.ts": "type Deep<Size extends number, Held extends unknown[] = []> =\n" +
				"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]>;\n" +
				"export type Depth = Deep<" + depth + ">;\n",
			"Paused.ts": paused,
		})
		rules := rule_testing.EntriesOf(test,
			rule.Rule[rule.NoOptions]{
				Name:             "test/asks-how-deep",
				NeedsTypeChecker: true,
				Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
					return rule.Listeners{ast.KindTypeAliasDeclaration: func(node *ast.Node) {
						if alias := node.AsTypeAliasDeclaration(); node.Name().Text() == "Depth" {
							checker.CheckerGetTypeFromTypeNode(ruleContext.TypeChecker, alias.Type)
						}
					}}
				},
			},
			rule.Rule[rule.NoOptions]{
				Name:             "test/no-pause",
				NeedsTypeChecker: true,
				Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
					return rule.Listeners{ast.KindDebuggerStatement: func(node *ast.Node) {
						ruleContext.ReportNodeWithFixes(node, rule.Message{Id: "pause", Description: "pause"},
							ruleContext.RemoveNode(node))
					}}
				},
			})
		outcome, fixError := applyProposedFixes(
			testInvocation,
			context.Background(),
			graph,
			graph.ProjectFiles(),
			rules,
			func() (edit.Transform, []string) { return nil, nil },
			wholeTreeScope(),
			graph.Anchor.Root(),
			writeRootOf(test, graph.Anchor.Root()),
			0,
			true,
			nil,
			func() (runtimeFixHold, error) { return runtimeFixHold{}, nil },
			nil,
			nil,
		)
		if fixError != nil {
			test.Fatal(fixError)
		}
		if didTypesRunOut(outcome.walk.Coverage) == isRepaired {
			test.Fatalf("at a depth of %s the walk ended rules at %v", depth, outcome.walk.Coverage.RulesCrashed)
		}
		contents, readError := os.ReadFile(filepath.Join(directory, "Paused.ts"))
		if readError != nil {
			test.Fatal(readError)
		}
		if strings.Contains(string(contents), "debugger") == isRepaired {
			test.Errorf("at a depth of %s the run repaired the file: %t, want %t", depth, !isRepaired, isRepaired)
		}
	}
}

// Where the type check gave up on a type the project expects it to, no rule is stopped and a later one is answered by
// what the checker made up. So a repair that rests on types is held, by the reason, and one of syntax alone is made.
//
// Not parallel: it runs the fix phase on testInvocation, which other tests swap the output and summary of
func TestARepairThatRestsOnMadeUpTypesIsHeld(test *testing.T) {
	restorePackageStateAfter(test)
	const second = "import type { Inner } from './Inner';\nexport function second(value: Inner): void {\n" +
		"    debugger;\n    later;\n}\ndeclare const later: number;\n"
	for depth, isHeld := range map[string]bool{"5000": true, "50": false} {
		expects := ""
		if isHeld {
			expects = "// @ts-expect-error: deeper than the checker goes\n"
		}
		directory := test.TempDir()
		writeTree(test, directory, map[string]string{
			"tsconfig.json": `{"compilerOptions":{"strict":true,"module":"esnext","target":"esnext",` +
				`"moduleResolution":"bundler"},"include":["*.ts"]}`,
			"Inner.ts": "type Deep<Size extends number, Held extends unknown[] = []> =\n" +
				"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]>;\n" + expects +
				"export type Inner = Deep<" + depth + ">;\n",
			"Second.ts": second,
		})
		// One checker, since on another Second.ts would be the first to ask for Inner, and have an error of its own.
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory, Checkers: 1,
		})
		if buildError != nil {
			test.Fatal(buildError)
		}
		graph.FusedCheck = program.NewFusedCheck()
		removes := func(name string, kind ast.Kind, needsTypeChecker bool) rule.Rule[rule.NoOptions] {
			return rule.Rule[rule.NoOptions]{
				Name:             name,
				NeedsTypeChecker: needsTypeChecker,
				Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
					return rule.Listeners{kind: func(node *ast.Node) {
						ruleContext.ReportNodeWithFixes(node, rule.Message{Id: "gone", Description: "gone"},
							ruleContext.RemoveNode(node))
					}}
				},
			}
		}
		outcome, fixError := applyProposedFixes(
			testInvocation,
			context.Background(),
			graph,
			graph.ProjectFiles(),
			rule_testing.EntriesOf(test,
				removes("test/no-pause", ast.KindDebuggerStatement, true),
				removes("test/no-statement", ast.KindExpressionStatement, false)),
			func() (edit.Transform, []string) { return nil, nil },
			wholeTreeScope(),
			graph.Anchor.Root(),
			writeRootOf(test, graph.Anchor.Root()),
			0,
			true,
			nil,
			func() (runtimeFixHold, error) { return runtimeFixHold{}, nil },
			nil,
			nil,
		)
		if fixError != nil {
			test.Fatal(fixError)
		}
		if len(outcome.walk.Coverage.RulesCrashed) != 0 {
			test.Fatalf("at a depth of %s the walk ended %v", depth, outcome.walk.Coverage.RulesCrashed)
		}
		contents, readError := os.ReadFile(filepath.Join(directory, "Second.ts"))
		if readError != nil {
			test.Fatal(readError)
		}
		if strings.Contains(string(contents), "debugger") != isHeld {
			test.Errorf("at a depth of %s the repair on types was held: %t", depth, !isHeld)
		}
		if strings.Contains(string(contents), "    later;") {
			test.Errorf("at a depth of %s the repair of syntax alone was held too", depth)
		}
		var reasons []string
		for _, repair := range outcome.held {
			reasons = append(reasons, repair.ruleName+": "+repair.held.Reason)
		}
		want := ""
		if isHeld {
			want = "test/no-pause: TypeScript's checker gave up on a type in Inner.ts, so the types this repair " +
				"rests on may be made up"
		}
		if got := strings.Join(reasons, "\n"); got != want {
			test.Errorf("at a depth of %s the repairs held were %q, want %q", depth, got, want)
		}
	}
}

// A rule that was stopped is named with what to do, once however often the run says it, sorted, and is among the
// summary's gaps: on a line of its own under --verbose, and with the rest in the human view, which counts those past
// the fifth. It is no crash, and one that crashed beside it still is.
func TestAStoppedRuleIsNamedAndIsNoCrash(test *testing.T) {
	test.Parallel()
	coverage := program.Coverage{RulesCrashed: []program.RuleCrash{
		{RuleName: "test/second", FileName: "b.ts", Cause: rule.ErrorTypesRanOut},
		{RuleName: "test/broken", FileName: "a.ts", Cause: os.ErrInvalid},
		{RuleName: "test/first", FileName: "a.ts", Cause: rule.ErrorTypesRanOut},
	}}
	invocation := &cohereInvocation{summary: runSummary{}}
	invocation.output.Mode = outputVerbose
	var said strings.Builder
	account := bufio.NewWriter(&said)
	nameStoppedRules(invocation, account, coverage)
	nameStoppedRules(invocation, account, coverage)
	if flushError := account.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	want := []stoppedRule{{Rule: "test/first", Path: "a.ts"}, {Rule: "test/second", Path: "b.ts"}}
	if got := invocation.summary.Gaps.RulesStopped; !slices.Equal(got, want) {
		test.Errorf("the summary names %v, want %v", got, want)
	}
	for _, words := range []string{"rule stopped: a.ts: test/first, since " + rule.ErrorTypesRanOut.Error(),
		"rule stopped: b.ts: test/second"} {
		if strings.Count(said.String(), words) != 1 {
			test.Errorf("the account doesn't say %q once:\n%s", words, said.String())
		}
	}
	if !strings.Contains(said.String(), "give a step of it a type of its own") {
		test.Errorf("the account doesn't say what to do:\n%s", said.String())
	}
	for _, name := range []string{"c", "d", "e", "f", "g"} {
		coverage.RulesCrashed = append(coverage.RulesCrashed,
			program.RuleCrash{RuleName: "test/more", FileName: name + ".ts", Cause: rule.ErrorTypesRanOut})
	}
	for mode, wants := range map[outputMode][]string{
		outputHuman: {"  7 rules stopped on a file, since ", "\n    a.ts: test/first\n    b.ts: test/second\n",
			"\n    and 2 more; cohere --verbose names them all\n", "give a step of it a type of its own"},
		outputJson: nil,
	} {
		other := &cohereInvocation{summary: runSummary{}}
		other.output.Mode = mode
		var shown strings.Builder
		out := bufio.NewWriter(&shown)
		nameStoppedRules(other, out, coverage)
		if flushError := out.Flush(); flushError != nil {
			test.Fatal(flushError)
		}
		for _, words := range wants {
			if strings.Count(shown.String(), words) != 1 {
				test.Errorf("a run doesn't say %q once:\n%s", words, shown.String())
			}
		}
		if wants == nil && shown.Len() != 0 || len(other.summary.Gaps.RulesStopped) != 7 {
			test.Errorf("under --json a run names %v and prints %q", other.summary.Gaps.RulesStopped, shown.String())
		}
	}
	if crashes := crashesFrom(coverage); len(crashes) != 1 || crashes[0].Rule != "test/broken" {
		test.Errorf("the run's crashes are %v, want test/broken alone", crashes)
	}
}

// A run that stopped a rule when its types ran out is not kept to be replayed whole, and one whose rule crashed for
// another reason still is: the first is that run's accident, the second the code's.
//
// Not parallel: it sets testInvocation's run cache
func TestARunWhoseTypesRanOutIsNotReplayed(test *testing.T) {
	restorePackageStateAfter(test)
	for cause, want := range map[error]string{rule.ErrorTypesRanOut: "a rule's types ran out", os.ErrInvalid: ""} {
		testInvocation.runCache = &runCacheSession{invocation: testInvocation}
		declineRunCacheOnTypesThatRanOut(testInvocation, program.Coverage{
			RulesCrashed: []program.RuleCrash{{RuleName: "test/rule", FileName: "a.ts", Cause: cause}},
		})
		if got := testInvocation.runCache.declined; got != want {
			test.Errorf("a rule that ended for %q declined the run cache for %q, want %q", cause, got, want)
		}
	}
}

// deepProject writes a project whose First.ts and Second.ts both use a type deeper than the checker goes, so First.ts,
// checked first, has the error and Second.ts none.
func deepProject(test *testing.T) string {
	test.Helper()
	root := writeOneTypeScriptProject(test)
	writeTree(test, root, map[string]string{
		"source/First.ts":  "import type { Depth } from './Depth';\nexport interface First { readonly held: Depth }\n",
		"source/Second.ts": "import type { Depth } from './Depth';\nexport interface Second { readonly held: Depth }\n",
		"source/Depth.d.ts": "type Deep<Size extends number, Held extends unknown[] = []> =\n" +
			"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]>;\nexport type Depth = Deep<5000>;\n",
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"skipLibCheck":true,"target":"es2022",` +
			`"module":"esnext","moduleResolution":"bundler"},"include":["source"]}`,
	})
	return root
}

// The type error two files share is said of the one checked first, where one checker checks both. With that one mended
// alone it is the other's, and a run says so with its cache as with none (#yt7tswg).
func TestATypeErrorTwoFilesShareIsNotLostWithTheFirst(test *testing.T) {
	test.Parallel()
	root := deepProject(test)
	arguments := []string{"--types", "--no-fix", "--no-format", "--single-threaded"}
	output, exitCode := runCohereInProcess(test, root, arguments...)
	if exitCode == 0 || !strings.Contains(output, "TS2589") || strings.Contains(output, "Second.ts") {
		test.Fatalf("the first run doesn't say the error of First.ts alone:\n%s", output)
	}
	want := "nothing of this run's files is kept: TypeScript's checker gave up on a type in source/First.ts"
	if !strings.Contains(output, want) {
		test.Errorf("the run doesn't say %q:\n%s", want, output)
	}
	writeTree(test, root, map[string]string{
		"source/First.ts": "export interface First { readonly held: string }\n",
	})
	cold, coldExit := runCohereInProcess(test, root, append(arguments, "--no-cache")...)
	if coldExit == 0 || !strings.Contains(cold, "Second.ts") {
		test.Fatalf("with First.ts mended and no cache, Second.ts has no error, so this shows nothing:\n%s", cold)
	}
	if output, exitCode = runCohereInProcess(test, root, arguments...); exitCode == 0 ||
		!strings.Contains(output, "TS2589") {
		test.Errorf("with First.ts mended the run lost Second.ts's error, exit %d:\n%s", exitCode, output)
	}
}

// A project that expects the error is green, is checked whole each time it changes, and says why.
func TestAProjectThatExpectsTheErrorSaysNothingIsKept(test *testing.T) {
	test.Parallel()
	root := deepProject(test)
	expected := func(name string) string {
		return "import type { Depth } from './Depth';\nexport interface " + name + " {\n" +
			"    // @ts-expect-error: deeper than the checker goes\n    readonly held: Depth;\n}\n"
	}
	writeTree(test, root, map[string]string{
		"source/First.ts": expected("First"), "source/Second.ts": "export const second = 2;\n",
	})
	want := "nothing of this run's files is kept: TypeScript's checker gave up on a type in source/First.ts, " +
		"and while it does, a run after any edit judges every file again"
	for _, text := range []string{"export const value = 1;\n", "export const value = 2;\n"} {
		writeTree(test, root, map[string]string{"source/Value.ts": text})
		output, exitCode := runCohereInProcess(test, root, "--types", "--no-fix", "--no-format")
		if exitCode != 0 || !strings.Contains(output, want) {
			test.Errorf("the run ended %d and doesn't say %q:\n%s", exitCode, want, output)
		}
	}
}
