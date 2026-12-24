//go:build cohere_rules

package driver

import (
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A `tests` folder holding a page of the program is a route Next serves, so its files are judged as product. Without a
// page it is a tests folder, where a component may live in a file of another name. A page the tsconfig doesn't name is
// in the program only while something imports it. So a fix that drops its last import changes the verdict on the files
// beside it, though their own bytes stay as they were, and the findings an earlier run saved of them no longer hold.
// The run that makes the fix says what it says with no cache.
//
// The rule asked is one kept under its file's bytes alone. Such a page is part of every file's type and shape
// fingerprints, so a rule that needs types runs again whether or not the findings' key is worked out again, and would
// show nothing here.
func TestAFixThatTakesAPageOutOfTheProgramLeavesNoVerdictThatRestedOnIt(test *testing.T) {
	test.Parallel()
	const otherName = "structure/consistency-require-matching-file-name"
	importing := map[string]string{
		"Entry.ts": "import { page } from './app/tests/page';\n\nexport const entry = 1;\n",
	}
	root := writeGuardedProject(test, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler","lib":["ES2021"],"types":[],"jsx":"preserve"},` +
			`"include":["*.ts","app/tests/Cards.tsx"],"exclude":["Cohere.ts"]}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{"` + otherName + `":"error",` +
			`"@typescript-eslint/no-unused-vars":["error",{"enableAutofixRemoval":{"imports":true}}]}}`),
		"Entry.ts": importing["Entry.ts"],
		"Elements.d.ts": "declare namespace JSX {\n    interface Element {\n        kind: string;\n    }\n" +
			"    interface IntrinsicElements {\n        div: object;\n    }\n}\n",
		"app/tests/page.ts":   "export function page(): number {\n    return 1;\n}\n",
		"app/tests/Cards.tsx": "export function Board(): JSX.Element {\n    return <div />;\n}\n",
	})
	// The first run formats the settings and the tsconfig, whose bytes findings are recorded under too, so nothing but
	// the import moves after it.
	runInProcess(test, root, nil)
	writeTree(test, root, importing)
	settled := treeForTest(test, root)

	served, _ := runInProcess(test, root, nil, "--no-fix", "--json")
	if !strings.Contains(ruleSettingsCacheFindings(served), otherName) {
		test.Fatalf("beside a page the component is no finding, so no verdict can go stale:\n%s", served)
	}
	if findingsOnRecord(test, root)["findings.gob"] == "" {
		test.Fatal("the cache holds no findings, so nothing is replayed")
	}

	cached, cachedExit := runInProcess(test, root, nil, "--json")
	cachedTree := treeForTest(test, root)
	writeTree(test, root, settled)
	cold, coldExit := runInProcess(test, root, nil, "--json", "--no-cache")

	changed := changedBetween(settled, cachedTree)
	if len(changed) != 1 || changed["Entry.ts"] == "" || strings.Contains(changed["Entry.ts"], "import") {
		test.Fatalf("the run changed %v, want Entry.ts alone, without its import", changed)
	}
	if strings.Contains(ruleSettingsCacheFindings(cold), otherName) {
		test.Fatalf("with the page gone the component is still a finding, so this proves nothing:\n%s", cold)
	}
	if !strings.Contains(cached, "a fix moved what findings are kept under: ") {
		test.Errorf("the run doesn't say why it kept nothing it had judged:\n%s", cached)
	}
	if ruleSettingsCacheFindings(cached) != ruleSettingsCacheFindings(cold) || cachedExit != coldExit {
		test.Errorf("the run exits %d and finds\n%s\nwith no cache it exits %d and finds\n%s", cachedExit,
			ruleSettingsCacheFindings(cached), coldExit, ruleSettingsCacheFindings(cold))
	}
}

// keptAfterFixes is how many files a verbose run says it kept as it had judged them before its fixes, none when it
// says nothing of them.
func keptAfterFixes(test *testing.T, output string) int {
	test.Helper()
	counted := regexp.MustCompile(`(\d+) of \d+ files kept as this run judged them before its fixes`)
	said := counted.FindStringSubmatch(output)
	if said == nil {
		return 0
	}
	count, countError := strconv.Atoi(said[1])
	if countError != nil {
		test.Fatal(countError)
	}
	return count
}

// A run with nothing saved that fixes a file doesn't judge again the files the fix can't change, and says and leaves
// what it does with no cache: the same words, a held fix's reason among them, the same exit and the same bytes. The
// check after it finds what one with no cache finds.
//
// It judges them all again where it can't tell that what the first round found still holds. `--fix` alone asks that
// round's rules before any type is checked and the next one's after, and a run that formats the tsconfig moves what
// findings are kept under. Counter.ts is kept even then: the second round, over the files the first one fixed, judges
// it as the last one would.
func TestAFirstRunKeepsWhatItJudgedBeforeItsFixes(test *testing.T) {
	test.Parallel()
	const others = 8
	for _, row := range []struct {
		name      string
		arguments []string
		// formatsSettings is whether the run finds a tsconfig the formatter rewrites.
		formatsSettings bool
		kept            int
	}{
		{name: "cohere", kept: others + 1},
		{name: "cohere --fix --types", arguments: []string{"--fix", "--types"}, kept: others + 1},
		{name: "cohere --fix", arguments: []string{"--fix"}, kept: 1},
		{name: "cohere over a tsconfig it formats", formatsSettings: true, kept: 1},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"Owns.ts": guardedOwns, "Counter.ts": guardedCounter, "Warn.ts": uncoveredReturn,
			}
			for index := range others {
				files["Other"+strconv.Itoa(index)+".ts"] = "export const other = " + strconv.Itoa(index) + ";\n"
			}
			project := func() string {
				root := heldRoundsProject(test, files)
				if !row.formatsSettings {
					runInProcess(test, root, nil, "--no-cache", "--format-only")
					writeTree(test, root, files)
				}
				return root
			}
			root := project()
			found := treeForTest(test, root)
			cold, coldExit := runInProcess(test, root, nil, slices.Concat(row.arguments, []string{"--no-cache"})...)
			coldTree := treeForTest(test, root)
			writeTree(test, root, found)
			if recorded := findingsOnRecord(test, root); len(recorded) != 0 {
				test.Fatalf("a run with no cache left %v", slices.Sorted(maps.Keys(recorded)))
			}

			first, firstExit := runInProcess(test, root, nil, row.arguments...)
			firstTree := treeForTest(test, root)
			if timeless(first) != timeless(cold) || firstExit != coldExit {
				test.Errorf("the run exits %d and says\n%s\nwith no cache it exits %d and says\n%s", firstExit, first,
					coldExit, cold)
			}
			if !strings.Contains(first, "· not fixed: ") {
				test.Error("no finding says why it wasn't fixed, so a held fix after a round is untested here")
			}
			if !maps.Equal(firstTree, coldTree) || maps.Equal(firstTree, found) {
				test.Errorf("the run left %v\nand with no cache %v", changedBetween(found, firstTree),
					changedBetween(found, coldTree))
			}

			next, _ := runInProcess(test, root, nil, "--no-fix", "--json")
			plain, _ := runInProcess(test, root, nil, "--no-fix", "--json", "--no-cache")
			if ruleSettingsCacheFindings(next) != ruleSettingsCacheFindings(plain) {
				test.Errorf("the check after it finds\n%s\nand with no cache\n%s", next, plain)
			}

			verbose, _ := runInProcess(test, project(), nil, slices.Concat(row.arguments, []string{"--verbose"})...)
			if kept := keptAfterFixes(test, verbose); kept != row.kept {
				test.Errorf("the run kept %d files as it had judged them, want %d:\n%s", kept, row.kept, verbose)
			}
			if saysMoved := strings.Contains(verbose, movedConfiguration); saysMoved != row.formatsSettings {
				test.Errorf("the run says its tsconfig moved: %t, want %t\n%s", saysMoved, row.formatsSettings, verbose)
			}
		})
	}
}

// A fix that changes a file's type changes what a rule that reads types says of the files importing it, though their
// own bytes stay as they were. A first run judges them before its fix, keeps them after it, and still leaves and says
// what a run with no cache does, as the check after it does. Making the binding `const` narrows its type from `string`
// to its one value. So the assertion in Goes.ts becomes a safe one, the one in Comes.ts stops being so, and the
// comparison in Due.ts comes to say nothing, which is a fix the same run writes.
func TestAFixThatChangesATypeHasItsImportersJudgedAgain(test *testing.T) {
	test.Parallel()
	const asserts = "@typescript-eslint/no-unsafe-type-assertion"
	const compares = "@typescript-eslint/no-unnecessary-boolean-literal-compare"
	const due = "import type { given } from './Mode';\n\n" +
		"type FlagType = string extends typeof given ? unknown : boolean;\n" +
		"export function due(flag: FlagType): boolean {\n    return flag === true;\n}\n"
	fixed := map[string]string{
		"Mode.ts": "const mode = 'on';\nexport const given = mode;\n",
		"Due.ts":  strings.Replace(due, " === true", "", 1),
	}
	files := map[string]string{
		"Mode.ts": "let mode = 'on';\nexport const given = mode;\n",
		"Goes.ts": "import { given } from './Mode';\n\nexport const goes = given as 'on';\n",
		"Comes.ts": "import type { given } from './Mode';\n\n" +
			"type WordType = string extends typeof given ? string : 'on';\n" +
			"export function comes(word: string): WordType {\n    return word as WordType;\n}\n",
		"Due.ts":   due,
		"Apart.ts": settledText,
	}
	// assertedIn is the files whose assertion a run says is unsafe, as its paths name them.
	assertedIn := func(output string) []string {
		var names []string
		for _, line := range strings.Split(ruleSettingsCacheFindings(output), "\n") {
			for name := range files {
				if strings.Contains(line, name+`"`) && strings.Contains(line, asserts) {
					names = append(names, name)
				}
			}
		}
		return names
	}
	for _, arguments := range [][]string{nil, {"--fix", "--types"}} {
		test.Run(strings.Join(slices.Concat([]string{"cohere"}, arguments), " "), func(test *testing.T) {
			test.Parallel()
			project := func() string {
				root := writeGuardedProject(test, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(
					`{"rules":{"prefer-const":"error","` + asserts + `":"error","` + compares + `":"error"}}`)})
				runInProcess(test, root, nil, "--no-cache", "--format-only")
				writeTree(test, root, files)
				return root
			}
			root := project()
			found := treeForTest(test, root)
			unfixed, _ := runInProcess(test, root, nil, "--no-fix", "--json", "--no-cache")
			cold, coldExit := runInProcess(test, root, nil, slices.Concat(arguments, []string{"--no-cache"})...)
			coldTree := treeForTest(test, root)
			plain, _ := runInProcess(test, root, nil, "--no-fix", "--json", "--no-cache")
			if before, after := assertedIn(unfixed), assertedIn(plain); !slices.Equal(before, []string{"Goes.ts"}) ||
				!slices.Equal(after, []string{"Comes.ts"}) {
				test.Fatalf("before the fix the rule finds %v and after it %v, so this proves nothing", before, after)
			}
			writeTree(test, root, found)

			first, firstExit := runInProcess(test, root, nil, arguments...)
			if timeless(first) != timeless(cold) || firstExit != coldExit {
				test.Errorf("the run exits %d and says\n%s\nwith no cache it exits %d and says\n%s", firstExit, first,
					coldExit, cold)
			}
			if firstTree := treeForTest(test, root); !maps.Equal(firstTree, coldTree) {
				test.Errorf("the run left %v\nand with no cache %v", changedBetween(found, firstTree),
					changedBetween(found, coldTree))
			}
			if changed := changedBetween(found, coldTree); !maps.Equal(changed, fixed) {
				test.Errorf("with no cache the run changed %v, want %v", changed, fixed)
			}
			next, _ := runInProcess(test, root, nil, "--no-fix", "--json")
			if ruleSettingsCacheFindings(next) != ruleSettingsCacheFindings(plain) {
				test.Errorf("the check after it finds\n%s\nand with no cache\n%s", ruleSettingsCacheFindings(next),
					ruleSettingsCacheFindings(plain))
			}

			verbose, _ := runInProcess(test, project(), nil, slices.Concat(arguments, []string{"--verbose"})...)
			if kept := keptAfterFixes(test, verbose); kept != len(files)-1 {
				test.Errorf("the run kept %d files as it had judged them, want all %d but the last it fixed:\n%s", kept,
					len(files), verbose)
			}
		})
	}
}

// A run that formats its own tsconfig leaves the next run what a cold one finds, its type errors and its findings, when
// the options in that tsconfig are new to the cache: they were saved on one line since the last run. Each way round,
// one kind of answer comes and the other goes.
//
// Where the run also fixes a file, its program is made again and reads the tsconfig it formatted, so what this run was
// keyed on isn't what the next one is.
func TestARunThatFormatsItsTsconfigLeavesWhatAColdRunFinds(test *testing.T) {
	test.Parallel()
	const compares = "@typescript-eslint/no-unnecessary-boolean-literal-compare"
	tsconfig := func(isStrict bool) string {
		return `{"compilerOptions":{"strict":` + strconv.FormatBool(isStrict) + `,"noEmit":true,"target":"es2022",` +
			`"module":"esnext","moduleResolution":"bundler","lib":["ES2022"],"types":[]},"include":["*.ts"],` +
			`"exclude":["Cohere.ts"]}`
	}
	for _, row := range []struct {
		name       string
		isStrict   bool
		fixesAFile bool
	}{
		{name: "type errors come", isStrict: true},
		{name: "type errors come, and a file is fixed", isStrict: true, fixesAFile: true},
		{name: "type errors go"},
		{name: "type errors go, and a file is fixed", fixesAFile: true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := writeGuardedProject(test, map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{"` + compares + `":"error",` +
					`"prefer-const":"error"}}`),
				"tsconfig.json": tsconfig(!row.isStrict),
				"Untyped.ts":    "export function untyped(value) {\n    return value;\n}\n",
				"Settled.ts":    settledText,
			})
			runInProcess(test, root, nil)
			runInProcess(test, root, nil, "--no-fix")

			saved := map[string]string{"tsconfig.json": tsconfig(row.isStrict)}
			if row.fixesAFile {
				saved["Settled.ts"] = "let settled = 1;\nexport const doubled = settled * 2;\n"
			}
			writeTree(test, root, saved)
			runInProcess(test, root, nil)
			left := treeForTest(test, root)
			for name, text := range saved {
				if left[name] == text {
					test.Fatalf("the run left %s as it was saved, so it wrote nothing there", name)
				}
			}

			next, nextExit := runInProcess(test, root, nil, "--no-fix", "--json")
			cold, coldExit := runInProcess(test, root, nil, "--no-fix", "--json", "--no-cache")
			if found := len(typeErrorsIn(test, root, cold)); found > 0 != row.isStrict {
				test.Fatalf("a cold run finds %d type errors, so the fixture proves nothing", found)
			}
			if strings.Contains(ruleSettingsCacheFindings(cold), compares) == row.isStrict {
				test.Fatalf("a cold run's findings don't turn on the options, so this proves nothing:\n%s", cold)
			}
			if ruleSettingsCacheFindings(next) != ruleSettingsCacheFindings(cold) || nextExit != coldExit {
				test.Errorf("the next run exits %d and finds\n%s\nwith no cache it exits %d and finds\n%s", nextExit,
					next, coldExit, cold)
			}
		})
	}
}

// Where TypeScript's checker gives up on a type before a fix, nothing the first walk judged serves the next, since the
// checker hands the answer it made up to every file that asks after the first. Silent.ts, whose own errors nobody
// hears, is asked about before any rule runs, so a rule judges Holder.d.ts by a made-up type and is told nothing. The
// fix makes the type in Silent.ts a shallow one. Then Holder.d.ts is the first to ask, and the rule is stopped there.
// The run says so as one with no cache does, and so does the check after it.
func TestAFixAfterTheCheckerGaveUpHandsOnNothing(test *testing.T) {
	test.Parallel()
	const asks = "adamic/no-value-class-key"
	root := writeOneTypeScriptProject(test)
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"skipLibCheck":true,"target":"es2022",` +
			`"module":"esnext","moduleResolution":"bundler","types":[]},"include":["source"]}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules":{"` + asks + `":"error","object-shorthand":["error","always"]}}`),
		"source/Deep.ts": deepType,
		// A method's parameter may be narrower than the one asked for, and that of a function in a property may not.
		"source/Runs.ts": "export const Runs = {\n    run: function (value: string | number): number {\n" +
			"        return String(value).length;\n    },\n};\n",
		"source/Silent.ts": "// @ts-nocheck\nimport type { Deep } from './Deep';\n" +
			"import type { Runs } from './Runs';\n\n" +
			"interface TextInterface {\n    run: (value: string) => number;\n}\nexport interface SilentInterface {\n" +
			"    readonly held: Deep<TextInterface extends typeof Runs ? 20 : 5000>;\n}\n",
		"source/Sees.ts": "import type { SilentInterface } from './Silent';\n\n" +
			"export type SeesType = SilentInterface;\n",
		// The compiler checks no declaration file here, so only a rule asks how deep this type is.
		"source/Holder.d.ts": "import type { Deep } from './Deep';\n\nexport interface HolderInterface {\n" +
			"    readonly held: Deep<5000>;\n}\n",
	})
	found := treeForTest(test, root)
	// run is what a run on one checker finds, and each rule it stopped on a file.
	run := func(arguments ...string) (findings string, stopped []string) {
		output, _ := runInProcess(test, root, []string{testCheckersVariable + "=1"},
			append([]string{"--json", "--no-format"}, arguments...)...)
		for _, each := range summaryOfRun(test, output).Gaps.RulesStopped {
			stopped = append(stopped, each.Rule+" on "+filepath.Base(each.Path))
		}
		return ruleSettingsCacheFindings(output), stopped
	}

	if _, stopped := run("--no-fix", "--no-cache"); len(stopped) != 0 {
		test.Fatalf("before the fix %v is stopped, so no rule judges by a made-up type unsaid", stopped)
	}
	cold, coldStopped := run("--no-cache")
	fixed := changedBetween(found, treeForTest(test, root))
	if want := []string{asks + " on Holder.d.ts"}; !slices.Equal(coldStopped, want) || len(fixed) != 1 ||
		fixed["source/Runs.ts"] == "" {
		test.Fatalf("with no cache the run fixes %v and stops %v, want Runs.ts and %v", fixed, coldStopped, want)
	}
	writeTree(test, root, found)
	if first, stopped := run(); first != cold || !slices.Equal(stopped, coldStopped) {
		test.Errorf("the run stops %v and finds\n%s\nwith no cache it stops %v and finds\n%s", stopped, first,
			coldStopped, cold)
	}
	plain, plainStopped := run("--no-fix", "--no-cache")
	if next, stopped := run("--no-fix"); next != plain || !slices.Equal(stopped, plainStopped) {
		test.Errorf("the check after it stops %v and finds\n%s\nwith no cache it stops %v and finds\n%s", stopped, next,
			plainStopped, plain)
	}
}
