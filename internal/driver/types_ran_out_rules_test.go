//go:build cohere_rules

package driver

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// deepType is a type that nests as deep as it is told, which the checker gives up on past a thousand.
const deepType = "export type Deep<Size extends number, Held extends unknown[] = []> =\n" +
	"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]>;\n"

// templateSettings turns on a rule that repairs syntax alone, one whose repair asks the checker, and one that asks for
// the type of what a template holds.
func templateSettings() string {
	return settings_fixture.CohereTypeScript(`{ "rules": { "no-regex-spaces": "error", "prefer-const": "error", ` +
		`"@typescript-eslint/restrict-template-expressions": "error" } }`)
}

// An editor's save in which TypeScript's checker gave up on a type makes the fix of syntax alone and holds the one that
// asked the checker, since that rule may have judged by a type the checker made up, and says so. It's the same whether
// a rule was stopped for it or the project expects the error. With the types worked out it makes both.
func TestASaveWhoseTypesRanOutHoldsWhatAskedTheChecker(test *testing.T) {
	test.Parallel()
	const expected = "// @ts-expect-error: deeper than the checker goes\n"
	for name, row := range map[string]struct {
		depth, before, says       string
		isSyntaxFixed, isAskFixed bool
	}{
		"types that ran out": {"5000", "", "1 fix was not made: TypeScript's checker gave up on a type in " +
			"source/First.ts, so the types this repair rests on may be made up", true, false},
		"an expected error": {"5000", expected, "1 fix was not made: TypeScript's checker gave up on a type in " +
			"source/First.ts, so the types this repair rests on may be made up", true, false},
		"types worked out": {"50", "", "", true, true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			saved := "import type { Deep } from './Deep';\n\n" + row.before + "export function first(held: Deep<" +
				row.depth + ">): string {\n    let kept = /a  b/;\n    return `${kept.source} ${held}`;\n}\n"
			root := writeOneTypeScriptProject(test)
			writeTree(test, root, map[string]string{
				"Cohere.ts": templateSettings(), "source/Deep.ts": deepType, "source/First.ts": saved,
			})
			answered, stderr, exitCode := runCohereWithStdin(test, inProcessRun{}, root, saved,
				"--fix", "--no-format", "--stdin-filepath", "source/First.ts")
			if exitCode != 0 || answered == "" {
				test.Fatalf("the save ended %d with %q:\n%s", exitCode, answered, stderr)
			}
			isSyntaxFixed, isAskFixed := !strings.Contains(answered, "a  b"), !strings.Contains(answered, "let kept")
			if isSyntaxFixed != row.isSyntaxFixed || isAskFixed != row.isAskFixed {
				test.Errorf("the save fixed the syntax: %t, want %t, and what asked the checker: %t, want %t:\n%s",
					isSyntaxFixed, row.isSyntaxFixed, isAskFixed, row.isAskFixed, stderr)
			}
			if !strings.Contains(stderr, row.says) || row.says == "" && strings.Contains(stderr, "made") {
				test.Errorf("the save doesn't say %q:\n%s", row.says, stderr)
			}
		})
	}
}

// A rule that was stopped is named, by a run that lints and by one that only fixes, and neither fails for it: the exit
// is what it would be with the types worked out (#yrws4jw).
func TestAStoppedRuleIsNamedAndFailsNoRun(test *testing.T) {
	test.Parallel()
	for depth, isStopped := range map[string]bool{"5000": true, "50": false} {
		for _, arguments := range [][]string{{"--fix", "--no-format"}, {"--lint", "--no-fix", "--no-format"}} {
			root := writeOneTypeScriptProject(test)
			writeTree(test, root, map[string]string{
				"source/DeepType.ts": strings.ReplaceAll(deepType, "Deep", "DeepType"),
				"source/First.ts": "import type { DeepType } from './DeepType';\n\n" +
					"export function first(held: DeepType<" + depth + ">): number {\n" +
					"    return new Map([[held, 1]]).size;\n}\n",
			})
			output, exitCode := runCohereInProcess(test, root, arguments...)
			isNamed := strings.Contains(output, "source/First.ts: adamic/no-value-class-key, since ")
			isCounted := strings.Contains(output, "⚠ 1 rule stopped on a file")
			if exitCode != 0 || isNamed != isStopped || isCounted != isStopped ||
				strings.Contains(output, "crash left") {
				test.Errorf("at a depth of %s, %v ended %d, named the rule: %t, and counted it: %t\n%s",
					depth, arguments, exitCode, isNamed, isCounted, output)
			}
		}
	}
}

// A type its own file works out only since it worked out half of it first is too deep for a rule that asks for it from
// another file, on a checker that never saw the half. The project is one tsc passes, so the run passes too, however
// many checkers it has, and says it if the rule was stopped (#yrws4jw).
func TestATypeOnlyItsOwnFileWorksOutFailsNoRun(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{ "rules": { "adamic/no-private-state-clone": "error" } }`),
		"source/Grow.ts": "type LessType<Size extends number, Held extends 0[] = []> =\n" +
			"    [...Held, 0]['length'] extends Size ? Held['length'] : LessType<Size, [...Held, 0]>;\n" +
			"export type NestType<Size extends number> = Size extends 1 ? { end: 1 } :\n" +
			"    { next: NestType<LessType<Size>> }['next'] & { size: Size };\n",
		"source/Holder.ts": "import type { NestType } from './Grow';\n\nexport type HalfType = NestType<30>;\n" +
			"export interface HolderInterface {\n    readonly plain: number;\n" +
			"    readonly held: { readonly size: number } & NestType<60>;\n}\n",
	}
	for index := range 12 {
		files[fmt.Sprintf("source/Uses%02d.ts", index)] = "import type { HolderInterface } from './Holder';\n\n" +
			"export function uses(holder: HolderInterface): number {\n    return structuredClone(holder).plain;\n}\n"
	}
	for index := range 60 {
		files[fmt.Sprintf("source/Plain%02d.ts", index)] = fmt.Sprintf("export const plain%d = %d;\n", index, index)
	}
	root := writeOneTypeScriptProject(test)
	writeTree(test, root, files)
	for checkers, isStopped := range map[string]bool{"1": false, "12": true} {
		output, exitCode := runInProcess(test, root, []string{testCheckersVariable + "=" + checkers},
			"--json", "--no-fix", "--no-format", "--no-cache")
		summary := summaryOfRun(test, output)
		stopped := summary.Gaps.RulesStopped
		if exitCode != 0 || summary.TypeErrors != 0 || summary.Gaps.RuleCrashes != 0 {
			test.Errorf("on %s checkers the run ended %d with %d type errors:\n%s", checkers, exitCode,
				summary.TypeErrors, output)
		}
		if (len(stopped) > 0) != isStopped || isStopped && len(summary.Gaps.TypesRanOut) == 0 {
			test.Errorf("on %s checkers the run stopped %v and says the types of %v ran out", checkers, stopped,
				summary.Gaps.TypesRanOut)
		}
	}
}

// A run that only type-checks leaves a cache that says of a file the compiler skips that it has no errors, and no more.
// A run that lints after it stops no rule for a type in that file, as one with no cache stops none, and names the file
// all the same: whether it fixes or not, on one checker or many, and after an edit.
func TestARunOfTypesAloneStopsNoRuleOfTheNext(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{ "rules": { "adamic/no-private-state-clone": "error" } }`),
		"source/Deep.ts": deepType,
		"source/Holder.ts": "// @ts-nocheck\nimport type { Deep } from './Deep';\n\n" +
			"export interface HolderInterface {\n    readonly plain: number;\n    readonly held: Deep<5000>;\n}\n",
	}
	for index := range 8 {
		files[fmt.Sprintf("source/Uses%d.ts", index)] = "import type { HolderInterface } from './Holder';\n\n" +
			"export function uses(holder: HolderInterface): number {\n" +
			"    return structuredClone(holder).plain;\n}\n"
	}
	for _, checkers := range []string{"1", "12"} {
		for _, mode := range []string{"--no-format", "--no-fix"} {
			root := writeOneTypeScriptProject(test)
			writeTree(test, root, files)
			environment := []string{testCheckersVariable + "=" + checkers}
			runInProcess(test, root, environment, "--types", "--no-fix", "--no-format")
			for _, when := range []string{"right after", "after an edit"} {
				output, _ := runInProcess(test, root, environment, "--json", mode)
				gaps := summaryOfRun(test, output).Gaps
				if len(gaps.RulesStopped) != 0 || len(gaps.TypesRanOut) != 1 {
					test.Errorf("%s on %s checkers, %s: stopped %v, and says the types of %v ran out, want Holder.ts "+
						"alone", mode, checkers, when, gaps.RulesStopped, gaps.TypesRanOut)
				}
				writeTree(test, root, map[string]string{"source/New.ts": "export const added = 1;\n"})
			}
		}
	}
}

// A checker that panics on a file whose errors nobody hears ends no process and passes no run. Each mode names the file
// and exits 1, holds what a rule that asks the checker would repair, and leaves the next run nothing: that one, whose
// checker doesn't panic, is a project with nothing wrong.
func TestACheckersCrashIsNamedAndFailsTheRun(test *testing.T) {
	test.Parallel()
	for _, arguments := range [][]string{{}, {"--no-fix"}, {"--fix"}, {"--lint"}} {
		test.Run(strings.Join(arguments, " "), func(test *testing.T) {
			test.Parallel()
			root := writeOneTypeScriptProject(test)
			writeTree(test, root, map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(`{ "rules": { "prefer-const": "error",
					"@typescript-eslint/ban-ts-comment": "off" } }`),
				"source/Silent.ts": "// @ts-nocheck\nexport interface SilentInterface {\n" +
					"    readonly plain: number;\n}\n",
				"source/Uses.ts": "import type { SilentInterface } from './Silent';\n\n" +
					"export function uses(held: SilentInterface): number {\n    let plain = held.plain;\n" +
					"    return plain;\n}\n",
			})
			output, exitCode := runInProcess(test, root, []string{testCheckerCrashVariable + "=Silent.ts"},
				append([]string{"--verbose", "--no-format"}, arguments...)...)
			named := strings.Count(output,
				"TypeScript's checker crashed on this file (a checker crash a test asked for)")
			if exitCode != 1 || named == 0 || !strings.Contains(output, "source/Silent.ts") {
				test.Errorf("the run exited %d and named the crash %d times:\n%s", exitCode, named, output)
			}
			if !strings.Contains(readForTest(test, root+"/source/Uses.ts"), "let plain") {
				test.Error("a repair that rests on types was made beside a crash of the checker")
			}
			next, _ := runInProcess(test, root, nil, "--json", "--no-fix", "--no-format")
			summary := summaryOfRun(test, next)
			if summary.Gaps.CrashedFiles != 0 || summary.Cache.TypesReplayed != 0 || summary.Cache.FilesReplayed != 0 {
				test.Errorf("the next run says %d files crashed, and replayed %d files' types and %d files' findings",
					summary.Gaps.CrashedFiles, summary.Cache.TypesReplayed, summary.Cache.FilesReplayed)
			}
		})
	}
}

// expectingProject writes a project tsc passes: each of its files that use a type too deep for the checker expects the
// error, and as many plain files hold a spread the copy rule reads the whole program for.
func expectingProject(test *testing.T, count int) string {
	test.Helper()
	files := map[string]string{"Cohere.ts": templateSettings(), "source/Deep.ts": deepType}
	for index := range count {
		files[fmt.Sprintf("source/First%d.ts", index)] = fmt.Sprintf("import type { Deep } from './Deep';\n\n"+
			"// @ts-expect-error: deeper than the checker goes\nexport function first(held: Deep<%d>): object {\n"+
			"    const copy = { ...held };\n    return Object.assign({}, held, copy, { text: `${held}` });\n}\n",
			2000+index)
		files[fmt.Sprintf("source/Plain%d.ts", index)] = fmt.Sprintf(
			"export function plain%d(held: Date): object {\n    return { ...held };\n}\n", index)
	}
	root := writeOneTypeScriptProject(test)
	writeTree(test, root, files)
	return root
}

// No rule is stopped for a type the project's own check gives up on and the project expects it to, whichever checker a
// file is judged on: with one, with many, where a free worker would take another's file, with one plain file named,
// where a read of the whole program reaches files nobody checked, and with no type check at all. Each run that judged
// one of those files says its types ran out, so the green isn't read as whole. Run many times over, since who asks
// first is a matter of timing.
func TestNoRuleIsStoppedForAnErrorTheProjectExpects(test *testing.T) {
	test.Parallel()
	const count = 6
	root := expectingProject(test, count)
	for name, row := range map[string]struct {
		arguments []string
		times     int
		says      int
	}{
		"one checker":    {[]string{"--single-threaded"}, 1, count},
		"many checkers":  {nil, 4, count},
		"a file named":   {[]string{"source/Plain1.ts"}, 4, -1},
		"another named":  {[]string{"source/Plain2.ts"}, 4, -1},
		"no type check":  {[]string{"--lint"}, 2, count},
		"one named, too": {[]string{"--lint", "source/Plain3.ts"}, 2, -1},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			for range row.times {
				output, _ := runInProcess(test, root, nil,
					append([]string{"--json", "--no-fix", "--no-format", "--no-cache"}, row.arguments...)...)
				summary := summaryOfRun(test, output)
				if summary.TypeErrors != 0 || len(summary.Gaps.RulesStopped) != 0 {
					test.Fatalf("the run found %d type errors and stopped %d rules, want none of either: %v",
						summary.TypeErrors, len(summary.Gaps.RulesStopped), summary.Gaps.RulesStopped)
				}
				ranOut := summary.Gaps.TypesRanOut
				if row.says >= 0 && len(ranOut) != row.says || !slices.IsSorted(ranOut) {
					test.Errorf("the run says the types of %v ran out, want %d files, sorted", ranOut, row.says)
				}
			}
		})
	}
}

// The run names each file whose types ran out, once, under --verbose, and counts them on its footer. The same run
// replayed whole says it too, and with the types worked out nothing is said.
func TestARunSaysWhichTypesRanOut(test *testing.T) {
	test.Parallel()
	root := expectingProject(test, 1)
	for _, step := range []string{"the first run", "the same run again"} {
		output, _ := runCohereInProcess(test, root, "--no-fix", "--no-format")
		if strings.Count(output, "types ran out: source/First0.ts holds") != 1 ||
			!strings.Contains(output, "⚠ types ran out in 1 file") {
			test.Errorf("%s doesn't say whose types ran out, once and on its footer:\n%s", step, output)
		}
	}
	writeTree(test, root, map[string]string{"source/First0.ts": "export const first = 1;\n"})
	output, _ := runCohereInProcess(test, root, "--no-fix", "--no-format")
	if strings.Contains(output, "types ran out") {
		test.Errorf("a run whose types were worked out says some ran out:\n%s", output)
	}
}

// A body too large to follow, whose error the project expects, makes no finding in the files after it, on one checker
// or on many, though a rule asks about the body again and the checker then follows no reference until told to.
func TestABodyTooLargeToFollowMakesNoFindingElsewhere(test *testing.T) {
	test.Parallel()
	var large strings.Builder
	large.WriteString("export function large(): number {\n    // @ts-expect-error: too large to follow\n" +
		"    const data = [];\n")
	for index := range 2100 {
		fmt.Fprintf(&large, "    data.push(%d);\n", index)
	}
	large.WriteString("    return data.length;\n}\n")
	files := map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{ "rules": { ` +
			`"@typescript-eslint/no-unsafe-member-access": "error", "@typescript-eslint/no-unsafe-call": "error" } }`),
		"source/ALarge.ts": large.String(),
	}
	for index := range 8 {
		files[fmt.Sprintf("source/Later%d.ts", index)] = "export function later(value: string): string {\n" +
			"    return value.trim();\n}\n"
	}
	root := writeOneTypeScriptProject(test)
	writeTree(test, root, files)
	for _, arguments := range [][]string{{"--single-threaded"}, nil, nil} {
		output, _ := runInProcess(test, root, nil,
			append([]string{"--json", "--no-fix", "--no-format", "--no-cache"}, arguments...)...)
		if summary := summaryOfRun(test, output); summary.TypeErrors != 0 ||
			strings.Contains(output, `"rule":"@typescript-eslint/no-unsafe`) && strings.Contains(output, "Later") {
			test.Errorf("under %v the plain files have findings:\n%s", arguments, output)
		}
	}
}

// A repair held for made-up types says so whatever else is repaired in its file: the finding has the reason, and the
// summary counts it.
func TestARepairHeldBesideOneThatIsMadeSaysWhy(test *testing.T) {
	test.Parallel()
	for _, pattern := range []string{"/a b/", "/a  b/"} {
		root := writeOneTypeScriptProject(test)
		writeTree(test, root, map[string]string{
			"Cohere.ts": templateSettings(), "source/Deep.ts": deepType,
			"source/Later.ts": "import type { Deep } from './Deep';\n\n" +
				"// @ts-expect-error: deeper than the checker goes\n" +
				"export function first(held: Deep<5000>): string {\n" +
				"    let kept = " + pattern + ";\n    return `${kept.source} ${held}`;\n}\n",
		})
		output, _ := runInProcess(test, root, nil,
			"--json", "--no-fix", "--no-format", "--no-cache", "--single-threaded")
		if held := summaryOfRun(test, output).RepairsHeld; held != 1 ||
			!strings.Contains(output, "so the types this repair rests on may be made up") {
			test.Errorf("beside %s the run counts %d repairs held:\n%s", pattern, held, output)
		}
	}
}

// A runtime asked about a repair answers for nothing where its own checker gave up. A comment that is unused in the
// project's own program and needed under the runtime stays, when the runtime finds no use for it only since it was
// answered `any`.
func TestARuntimeThatGaveUpLetsNoRepairLand(test *testing.T) {
	test.Parallel()
	const directive = "    // eslint-disable-next-line @typescript-eslint/restrict-template-expressions -- the web needs it\n"
	for _, depth := range []string{"50", "5000"} {
		root := writeRuntimesProject(test,
			`{"rules":{"@typescript-eslint/restrict-template-expressions":"error"},`+twoRuntimes+`}`,
			map[string]string{
				"tsconfig.json":      runtimesTsconfig(`"lib":["ES2022"],"types":["node-config"]`),
				"tsconfig.node.json": runtimesTsconfig(`"lib":["ES2022"],"types":["node-config"]`),
				"tsconfig.web.json": runtimesTsconfig(
					`"lib":["ES2021","DOM"],"types":["web-config"],"skipLibCheck":true`),
				"node_modules/@types/node-config/package.json": `{"name":"@types/node-config","types":"index.d.ts"}`,
				"node_modules/@types/node-config/index.d.ts":   "declare type Shape = string;\n",
				"node_modules/@types/web-config/package.json":  `{"name":"@types/web-config","types":"index.d.ts"}`,
				"node_modules/@types/web-config/index.d.ts": strings.Replace(deepType, "export", "declare", 1) +
					"declare type Shape = Deep<" + depth + ">;\n",
				"source/shared/Shown.ts": "// @ts-ignore\nexport function shown(held: Shape): string {\n" + directive +
					"    return `${held}`;\n}\n",
				"source/web/Page.ts": "'use client';\nimport { shown } from '../shared/Shown';\n" +
					"export const page = shown;\n",
				"source/tools/Script.ts": "export const script = 1;\n",
			})
		output, _ := runInProcess(test, root, nil, "--fix", "--lint", "--types", "--no-format", "--no-cache")
		if !strings.Contains(readForTest(test, root+"/source/shared/Shown.ts"), "eslint-disable") {
			test.Errorf("at a depth of %s the comment the web needs is gone:\n%s", depth, output)
		}
	}
}
