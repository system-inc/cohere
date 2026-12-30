//go:build cohere_rules

package driver

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// growType is a type that nests as deep as the tuple it is given is long, which the checker works out to sixty deep
// only once it has worked out thirty, and growHolder a file that has it do so. The depth is a tuple's length and not a
// number counted down, which takes a loop at every level and cost 16 times as much (#fxdsexm).
const (
	growType = "export type TenType = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0];\n" +
		"export type ThirtyType = [...TenType, ...TenType, ...TenType];\n" +
		"export type NestType<Held extends 0[]> = Held extends [0, ...infer RestType extends 0[]] ?\n" +
		"    { next: NestType<RestType> }['next'] & { size: Held['length'] } : { end: 1 };\n"
	growHolder = "import type { NestType, ThirtyType } from './Grow';\n\n" +
		"export type HalfType = NestType<ThirtyType>;\n" +
		"export interface HolderInterface {\n    readonly plain: number;\n" +
		"    readonly held: { readonly size: number } & NestType<[...ThirtyType, ...ThirtyType]>;\n}\n"
)

// addGrowUsers adds to files, in folder beside growHolder's, twelve that have a rule work growHolder's type out. Each
// imports eight of its own, which the compiler gives to one checker with it, so the twelve are never all one checker's.
//
// Mutates: files the twelve and what they import are added
func addGrowUsers(files map[string]string, folder string) {
	for index := range 12 {
		var imports strings.Builder
		var uses strings.Builder
		for each := range 8 {
			name := fmt.Sprintf("own%d_%d", index, each)
			fmt.Fprintf(&imports, "import { %s } from './%s';\n", name, name)
			fmt.Fprintf(&uses, " + %s", name)
			files[folder+"/"+name+".ts"] = "export const " + name + " = 1;\n"
		}
		files[fmt.Sprintf("%s/Uses%02d.ts", folder, index)] = "import type { HolderInterface } from './Holder';\n" +
			imports.String() + "\nexport function uses(holder: HolderInterface): number {\n" +
			"    return structuredClone(holder).plain" + uses.String() + ";\n}\n"
	}
}

// growCheckers is the environment of a run whose rule is stopped on growHolder's type, every time: twelve checkers,
// each asked about files that aren't its own. Without that, one worker that starts early has worked the type out and
// may take all twelve files before another begins, and no rule is stopped.
func growCheckers() []string {
	return []string{testCheckersVariable + "=12", testForeignCheckersVariable + "=1"}
}

// ranOutSaid is what a `--verbose` run says of types that ran out: the files that hold them, and whether a rule was
// stopped for one, a rule a second look cleared among them.
func ranOutSaid(output string) (files []string, isStopped bool) {
	for line := range strings.Lines(output) {
		if said, isRanOut := strings.CutPrefix(line, "  types ran out: "); isRanOut {
			file, _, _ := strings.Cut(said, " ")
			files = append(files, file)
		}
	}
	return files, strings.Contains(output, "  rule stopped: ") || strings.Contains(output, "  judged in order: ")
}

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
		"types worked out": {"20", "", "", true, true},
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

// A save doesn't have the project checked in order for a rule that was stopped, as a run does, since the editor waits
// for it. It holds the fix that asked the checker and says so (#yrws4jw).
func TestASaveWaitsForNoCheckOfTheProjectInOrder(test *testing.T) {
	test.Parallel()
	saved := "import type { HolderInterface } from './Holder';\n\nexport function first(holder: HolderInterface): " +
		"string {\n    let kept = 'kept';\n    return `${kept} ${holder.held}`;\n}\n"
	root := writeOneTypeScriptProject(test)
	writeTree(test, root, map[string]string{
		"Cohere.ts": templateSettings(), "source/Grow.ts": growType, "source/Holder.ts": growHolder,
		"source/First.ts": saved,
	})
	answered, stderr, exitCode := runCohereWithStdin(test, inProcessRun{}, root, saved,
		"--fix", "--no-format", "--stdin-filepath", "source/First.ts")
	if exitCode != 0 || !strings.Contains(answered, "let kept") || !strings.Contains(stderr, "1 fix was not made: ") {
		test.Errorf("the save ended %d and answered:\n%s\n%s", exitCode, answered, stderr)
	}
}

// A rule that was stopped is named and fails the run, one that lints and one that only fixes, since a type this deep is
// past the checker on any machine. Every rule that reads types is stopped on the file, whether or not it asks about
// that one, since its check gave up before any of them ran. With the types worked out neither fails (#yrws4jw).
func TestAStoppedRuleIsNamedAndFailsTheRun(test *testing.T) {
	test.Parallel()
	for depth, isStopped := range map[string]bool{"5000": true, "20": false} {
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
			isCounted := strings.Contains(output, " rules stopped on a file")
			if (exitCode == 1) != isStopped || strings.Contains(output, "✗") != isStopped ||
				isNamed != isStopped || isCounted != isStopped ||
				strings.Contains(output, "crash left") {
				test.Errorf("at a depth of %s, %v ended %d, named the rule: %t, and counted it: %t\n%s",
					depth, arguments, exitCode, isNamed, isCounted, output)
			}
		}
	}
}

// A type its own file works out only since it worked out half of it first is too deep for a rule that asks for it from
// another file, on a checker that never saw the half. The project is one tsc passes, so the rule is asked again on a
// checker that checked the project in order, and no run stops it, however many checkers it has. The runs that asked
// twice say so (#yrws4jw).
func TestATypeOnlyItsOwnFileWorksOutStopsNoRule(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{ "rules": { "adamic/no-private-state-clone": "error" } }`),
		"source/Grow.ts": growType, "source/Holder.ts": growHolder,
	}
	addGrowUsers(files, "source")
	root := writeOneTypeScriptProject(test)
	writeTree(test, root, files)
	for checkers, isAskedAgain := range map[string]bool{"1": false, "12": true} {
		environment := []string{testCheckersVariable + "=" + checkers}
		if isAskedAgain {
			environment = growCheckers()
		}
		output, exitCode := runInProcess(test, root, environment, "--json", "--no-fix", "--no-format", "--no-cache")
		summary := summaryOfRun(test, output)
		if gaps := summary.Gaps; exitCode != 0 || summary.TypeErrors != 0 || gaps.RuleCrashes != 0 ||
			len(gaps.RulesStopped) != 0 || len(gaps.TypesRanOut) != 0 {
			test.Errorf("on %s checkers the run ended %d with %d type errors:\n%s", checkers, exitCode,
				summary.TypeErrors, output)
		}
		said, _ := runInProcess(test, root, environment, "--verbose", "--no-fix", "--no-format", "--no-cache")
		if strings.Contains(said, "  judged in order: ") != isAskedAgain {
			test.Errorf("on %s checkers the run asked again: %t, want %t:\n%s", checkers, !isAskedAgain, isAskedAgain,
				said)
		}
	}
	// The checker that judged gave up on nothing, so a fix that rests on types is made, not held for those that did.
	writeTree(test, root, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{ "rules": { "adamic/no-private-state-clone": "error", "prefer-const": "error" } }`),
		"source/Kept.ts": "export function kept(): string {\n    let text = 'kept';\n    return text;\n}\n",
	})
	output, exitCode := runInProcess(test, root, growCheckers(), "--fix", "--lint",
		"--types", "--verbose", "--no-format", "--no-cache")
	if exitCode != 0 || !strings.Contains(output, "  judged in order: ") ||
		!strings.Contains(readForTest(test, root+"/source/Kept.ts"), "const text") {
		test.Errorf("the run that fixes ended %d and made no fix, or asked nothing again:\n%s", exitCode, output)
	}
}

// A type TypeScript gives up on in a file the settings ignore is an error nobody hears of. A run on one checker has it
// in its own check, so no rule is the first to ask. A run on many stops one, asks it again in order, and says the same:
// no rule stopped, no failure, and the file named. A run that checks no types says so too (#yrws4jw).
func TestATypeInAFileTheRunIgnoresStopsNoRuleOnAnyNumberOfCheckers(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{ "ignorePatterns": ["source/Holder.ts"], "rules": { "adamic/no-private-state-clone": "error" } }`),
		"source/DeepType.ts": strings.ReplaceAll(deepType, "Deep", "DeepType"),
		"source/Holder.ts": "import type { DeepType } from './DeepType';\n\nexport interface HolderInterface {\n" +
			"    readonly plain: number;\n    readonly held: DeepType<5000>;\n}\n",
	}
	addGrowUsers(files, "source")
	root := writeOneTypeScriptProject(test)
	writeTree(test, root, files)
	for checkers, environment := range map[string][]string{
		"1": {testCheckersVariable + "=1"}, "12": growCheckers(),
	} {
		for _, phases := range [][]string{{"--types", "--lint"}, {"--lint"}} {
			output, exitCode := runInProcess(test, root, environment,
				append([]string{"--json", "--no-fix", "--no-format", "--no-cache"}, phases...)...)
			gaps := summaryOfRun(test, output).Gaps
			if exitCode != 0 || len(gaps.RulesStopped) != 0 ||
				!slices.Equal(gaps.TypesRanOut, []string{"source/Holder.ts"}) {
				test.Errorf("on %s checkers %v ended %d, stopped %v and says the types of %v ran out:\n%s", checkers,
					phases, exitCode, gaps.RulesStopped, gaps.TypesRanOut, output)
			}
		}
	}
}

// A run that only type-checks leaves a cache that says of a file the compiler skips that it has no errors, and no more.
// A run that lints after it stops no rule for a type in that file, as one with no cache stops none, and names the file
// all the same: whether it fixes or not, on one checker or many, and after an edit. Nor is a rule stopped and then
// cleared by a second look (#yrws4jw), which would cost the run three times over.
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
				output, _ := runInProcess(test, root, environment, "--verbose", mode)
				ranOut, isStopped := ranOutSaid(output)
				if isStopped || !slices.Equal(ranOut, []string{"source/Holder.ts"}) {
					test.Errorf("%s on %s checkers, %s: stopped a rule: %t, and says the types of %v ran out, want "+
						"none and Holder.ts alone:\n%s", mode, checkers, when, isStopped, ranOut, output)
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
// first is a matter of timing. A rule stopped and then cleared by a second look (#yrws4jw) counts as stopped.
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
					append([]string{"--verbose", "--no-fix", "--no-format", "--no-cache"}, row.arguments...)...)
				ranOut, isStopped := ranOutSaid(output)
				if strings.Contains(output, "error TS") || isStopped {
					test.Fatalf("the run found a type error or stopped a rule, want neither:\n%s", output)
				}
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
	for _, depth := range []string{"20", "5000"} {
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

// A rule a runtime's own program stopped is asked again in that program, on one checker that checked it in order, and
// the run says so and names no file whose types ran out (#yrws4jw).
func TestARuleStoppedInARuntimeIsAskedAgainThere(test *testing.T) {
	test.Parallel()
	page := "'use client';\n"
	for index := range 12 {
		page += fmt.Sprintf("export { uses as uses%d } from './Uses%02d';\n", index, index)
	}
	files := map[string]string{
		"tsconfig.json":          runtimesTsconfig(`"lib":["ES2022","DOM"],"types":[]`),
		"tsconfig.node.json":     runtimesTsconfig(`"lib":["ES2022"],"types":[]`),
		"tsconfig.web.json":      runtimesTsconfig(`"lib":["ES2022","DOM"],"types":[]`),
		"source/web/Grow.ts":     growType,
		"source/web/Holder.ts":   growHolder,
		"source/web/Page.ts":     page,
		"source/tools/Script.ts": "export const script = 1;\n",
	}
	addGrowUsers(files, "source/web")
	root := writeRuntimesProject(test, `{"rules":{"adamic/no-private-state-clone":"error"},`+twoRuntimes+`}`, files)
	environment := growCheckers()
	output, exitCode := runInProcess(test, root, environment, "--json", "--lint", "--types", "--no-fix", "--no-format",
		"--no-cache")
	gaps := summaryOfRun(test, output).Gaps
	if exitCode != 0 || len(gaps.RulesStopped) != 0 || len(gaps.TypesRanOut) != 0 {
		test.Errorf("the run ended %d, stopped %v and says the types of %v ran out:\n%s", exitCode, gaps.RulesStopped,
			gaps.TypesRanOut, output)
	}
	said, _ := runInProcess(test, root, environment, "--verbose", "--lint", "--types", "--no-fix", "--no-format",
		"--no-cache")
	if !strings.Contains(said, "  judged in order: ") {
		test.Errorf("the runtime asked nothing again, so this shows nothing:\n%s", said)
	}
}
