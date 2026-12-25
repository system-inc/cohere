//go:build cohere_rules

package driver

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

const (
	// uncoveredReturn is two rules that need types, one behind the other: its last statement is a plain return only
	// once the first has taken the undefined out, and only then does no-useless-return have a finding.
	uncoveredReturn = "const said: string[] = [];\nexport function warn(isLoud: boolean): void {\n" +
		"    if(isLoud) {\n        said.push('loud');\n        return;\n    }\n    said.push('quiet');\n" +
		"    return undefined;\n}\n"
	uncoveredReturnFixed = "const said: string[] = [];\nexport function warn(isLoud: boolean): void {\n" +
		"    if(isLoud) {\n        said.push('loud');\n        return;\n    }\n    said.push('quiet');\n}\n"
	// uncoveredDirective is a directive for a rule that needs types, over a line another rule's fix makes clean. A pass
	// with no types leaves such a directive alone, so it is found dead only on the next round.
	uncoveredDirective = "export function labelled(count: number): string {\n" +
		"    // cohere-disable-next-line no-implicit-coercion -- the older style here\n" +
		"    return '' + count;\n}\n"
	uncoveredDirectiveFixed = "export function labelled(count: number): string {\n    return `${count}`;\n}\n"
	// settledText has nothing to fix.
	settledText = "export const settled = 1;\n"
)

// roundsProject writes a project of files under rules whose fixes uncover one another.
func roundsProject(test *testing.T, files map[string]string) string {
	test.Helper()
	root := test.TempDir()
	project := map[string]string{
		".gitignore":   ".cache/\nnode_modules/\n",
		"package.json": `{"name":"fixture","private":true,"type":"module"}`,
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler","lib":["ES2022"],"types":[]},"include":["*.ts"],` +
			`"exclude":["Cohere.ts"]}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{` +
			`"nexus/consistency-require-matching-return-type":"error","no-useless-return":"error",` +
			`"prefer-template":"error","no-implicit-coercion":"error","unused-disable":"error"}}`),
	}
	for name, text := range files {
		project[name] = text
	}
	writeTree(test, root, project)
	return root
}

// One run lands what its own fixes uncover, however it is asked, and the check after it finds nothing to do (#etfvdq9).
func TestOneRunLandsWhatItsFixesUncover(test *testing.T) {
	test.Parallel()
	for _, arguments := range [][]string{nil, {"--fix"}, {"--no-cache"}, {"--fix", "--no-cache"}, {"--verbose"}} {
		test.Run(strings.Join(append([]string{"cohere"}, arguments...), " "), func(test *testing.T) {
			test.Parallel()
			root := roundsProject(test, map[string]string{
				"Warn.ts": uncoveredReturn, "Labelled.ts": uncoveredDirective, "Settled.ts": settledText,
			})
			output, exitCode := runCohereInProcess(test, root, arguments...)
			for name, want := range map[string]string{
				"Warn.ts": uncoveredReturnFixed, "Labelled.ts": uncoveredDirectiveFixed, "Settled.ts": settledText,
			} {
				written, readError := os.ReadFile(filepath.Join(root, name))
				if readError != nil {
					test.Fatal(readError)
				}
				if string(written) != want {
					test.Errorf("%s holds:\n%s\nwant:\n%s", name, written, want)
				}
			}
			if exitCode != 0 {
				test.Errorf("exit %d, want 0:\n%s", exitCode, output)
			}
			if again, againCode := runCohereInProcess(test, root, "--no-fix"); againCode != 0 {
				test.Errorf("the next check exits %d, want 0:\n%s", againCode, again)
			}
		})
	}
}

// Dead directives stacked on one another all go with their lines, whether a pass with no types can judge the rule they
// name or only the next round can, and the run that took them out says it refused nothing.
func TestStackedDeadDirectivesGoAndNothingIsSaidToBeRefused(test *testing.T) {
	test.Parallel()
	const settled = "export const settled = 1;\n"
	for _, arguments := range []string{"--fix", "--verbose"} {
		test.Run(arguments, func(test *testing.T) {
			test.Parallel()
			root := roundsProject(test, map[string]string{
				"Plain.ts": strings.Repeat("// cohere-disable-next-line prefer-template -- stale\n", 3) + settled,
				"Typed.ts": strings.Repeat("// cohere-disable-next-line no-implicit-coercion -- stale\n", 3) + settled,
			})
			output, exitCode := runInProcess(test, root, nil, arguments)
			for _, name := range []string{"Plain.ts", "Typed.ts"} {
				if written := readForTest(test, filepath.Join(root, name)); written != settled {
					test.Errorf("%s holds %q, want %q", name, written, settled)
				}
			}
			if exitCode != 0 {
				test.Errorf("exit %d, want 0", exitCode)
			}
			for _, unwanted := range []string{"overlaps", "not applied:", "not fixed"} {
				if strings.Contains(output, unwanted) {
					test.Errorf("the output says %q", unwanted)
				}
			}
			if refused := strings.Count(output, " refused") - strings.Count(output, ", 0 refused"); refused != 0 {
				test.Errorf("%d lines say a fix was refused", refused)
			}
			// The plain view names what it fixed in each file, and the account of the run counts it.
			says, times := "unused-disable ×3", 2
			if arguments == "--verbose" {
				says, times = ", 0 refused", 1
			}
			if strings.Count(output, says) != times {
				test.Errorf("the output says %q %d times, want %d", says, strings.Count(output, says), times)
			}
			if test.Failed() {
				test.Log(output)
			}
		})
	}
}

// heldRoundsProject is writeGuardedProject's, with the two rules of uncoveredReturn on beside the one that is held.
func heldRoundsProject(test *testing.T, files map[string]string) string {
	test.Helper()
	root := writeGuardedProject(test, files)
	settings := settings_fixture.CohereTypeScript(`{"rules":{"prefer-const":"error",` +
		`"prefer-object-has-own":"error","no-useless-return":"error",` +
		`"nexus/consistency-require-matching-return-type":"error"}}`)
	if writeError := os.WriteFile(filepath.Join(root, "Cohere.ts"), []byte(settings), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	return root
}

// A round after the first judges its fixes against the check the round before made, rather than build that program
// again, and lets go of it as the first round lets go of the walked one: each round that writes lets go of one.
func TestEachRoundLetsGoOfTheProgramBefore(test *testing.T) {
	test.Parallel()
	// The round that holds a fix builds the program as it was once, to try fixes over. A run that type-checks nothing
	// builds it once more in that round, for the errors it had.
	for arguments, unfixed := range map[string]int{"--verbose": 1, "--fix": 2, "--no-cache": 1} {
		test.Run(arguments, func(test *testing.T) {
			test.Parallel()
			root := heldRoundsProject(test, map[string]string{"Owns.ts": guardedOwns, "Warn.ts": uncoveredReturn})
			output, _ := runCohereInProcessWithEnvironment(test, root, []string{testLetGoVariable + "=1"}, arguments)
			walked := strings.Count(output, "let go: the walked program is gone")
			// Two rounds land a fix, and the last leaves its program to the phases after it.
			if walked != 2 {
				test.Errorf("the rounds let go of %d walked programs, want 2", walked)
			}
			if strings.Contains(output, "still held") {
				test.Error("a program the run is done with is still held")
			}
			if built := strings.Count(output, "let go: the unfixed program"); built != unfixed {
				test.Errorf("the program as it was before a round's fixes was built %d times, want %d", built, unfixed)
			}
			if test.Failed() {
				test.Log(output)
			}
		})
	}
}

// A fix held for a type error is not worked out again in the same run, whether or not another lands after it, and it is
// said once, however the run is asked.
func TestALaterRoundLeavesAHeldFixHeld(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		files map[string]string
		// judged is how many rounds had a fix to judge.
		judged int
	}{
		"nothing lands after it": {
			files: map[string]string{"Owns.ts": guardedOwns, "Counter.ts": guardedCounter}, judged: 1,
		},
		"another fix lands after it": {
			files: map[string]string{"Owns.ts": guardedOwns, "Warn.ts": uncoveredReturn}, judged: 2,
		},
	} {
		for _, arguments := range [][]string{{"--verbose"}, {"--verbose", "--fix"}, {"--verbose", "--no-cache"}} {
			test.Run(name+" "+strings.Join(arguments, " "), func(test *testing.T) {
				test.Parallel()
				root := heldRoundsProject(test, row.files)
				output, exitCode := runCohereInProcess(test, root, arguments...)
				if exitCode != 1 {
					test.Errorf("exit %d, want 1 for the held fix", exitCode)
				}
				if judged := strings.Count(output, "fix: checked the types of"); judged != row.judged {
					test.Errorf("%d rounds judged a fix, want %d", judged, row.judged)
				}
				if said := strings.Count(output, "not fixed: the rewrite leaves TS2550"); said != 1 {
					test.Errorf("the held fix is said %d times, want once", said)
				}
				if test.Failed() {
					test.Log(output)
				}
			})
		}
	}
}

// A file the formatter failed on in the first round is said at the end, whatever the rounds after it do. They format
// only what they fix, so none asks about that file again, and one that kept only its own answers would lose it.
func TestAFormatterFailureOutlivesTheRoundsAfterIt(test *testing.T) {
	test.Parallel()
	binary := buildPlantedPanicCohere(test)
	for _, arguments := range [][]string{{"--json"}, {"--json", "--fix", "--format"}} {
		test.Run(strings.Join(arguments, " "), func(test *testing.T) {
			test.Parallel()
			root := plantedFormatProject(test, map[string]string{
				"broken.planted": plantedPanicText,
				"Source.ts":      uncoveredReturn,
				"Cohere.ts": settings_fixture.CohereTypeScript(
					`{"rules":{"nexus/consistency-require-matching-return-type":"error","no-useless-return":"error"}}`),
			})
			output, code := runPlanted(test, binary, root, arguments...)
			if code != 1 {
				test.Errorf("the run exited %d, want 1", code)
			}
			requireOneCrashInJson(test, output, formatterRuleName, filepath.Join(root, "broken.planted"))
			if got := readForTest(test, filepath.Join(root, "Source.ts")); got != uncoveredReturnFixed {
				test.Errorf("Source.ts holds:\n%s\nwant every round's fixes in it", got)
			}
			if test.Failed() {
				test.Log(output)
			}
		})
	}
}

// The two shapes that took a run for each step take one: memos that each read the one before (#hy3sfzk), and
// several reads that each need the same import, of which one lands a round (#m0eqe0b).
func TestAChainOfFixesTakesOneRun(test *testing.T) {
	test.Parallel()
	const options = `"strict":true,"noEmit":true,"target":"es2022","module":"esnext","moduleResolution":"bundler",` +
		`"moduleDetection":"force","lib":["ES2022","DOM"],"types":[]`
	for name, row := range map[string]struct {
		files map[string]string
		rule  string
		// subject is the file the chain is in, gone what no text of it holds after one run, and there what it holds.
		subject string
		gone    string
		there   []string
	}{
		"memos that each read the one before": {
			files: map[string]string{
				"tsconfig.json": `{"compilerOptions":{` + options + `,"jsx":"preserve"},` +
					`"include":["source","next.config.ts"]}`,
				"next.config.ts": "export default { reactCompiler: true };\n",
				"source/types/React.d.ts": "declare module 'react' {\n" +
					"    export function useMemo<T>(compute: () => T, dependencies: readonly unknown[]): T;\n}\n" +
					"declare namespace JSX {\n    interface Element {}\n" +
					"    interface IntrinsicElements {\n        [name: string]: Record<string, unknown>;\n    }\n}\n",
				"source/Receipt.tsx": "import { useMemo } from 'react';\n\n" +
					"export function Receipt(properties: { price: number; quantity: number }) {\n" +
					"    const subtotal = useMemo(() => properties.price * properties.quantity, " +
					"[properties.price, properties.quantity]);\n" +
					"    const taxed = useMemo(() => subtotal * 2, [subtotal]);\n" +
					"    const total = useMemo(() => taxed + 1, [taxed]);\n    return <p>{total}</p>;\n}\n",
			},
			rule: "structure/react-hook-no-redundant-memoization", subject: "source/Receipt.tsx", gone: "useMemo",
			there: []string{"const subtotal = properties.price * properties.quantity;", "const taxed = subtotal * 2;",
				"const total = taxed + 1;"},
		},
		"reads that each need the same import": {
			files: map[string]string{
				"tsconfig.json": `{"compilerOptions":{` + options +
					`,"paths":{"@nexus/*":["./libraries/nexus/*"]}},"include":["source","libraries"]}`,
				"libraries/nexus/source/time/Clock.ts": "export const Clock = {\n" +
					"    nowInMilliseconds: (): number => 1,\n    nowAsDate: (): Date => new Date(1),\n};\n",
				"source/Stamps.ts": "export function first(): number {\n    return Date.now();\n}\n\n" +
					"export function second(): number {\n    return Date.now() + 1;\n}\n\n" +
					"export function third(): Date {\n    return new Date();\n}\n",
			},
			rule: "nexus/correctness-require-clock", subject: "source/Stamps.ts", gone: "Date.now()",
			there: []string{"import { Clock } from '@nexus/source/time/Clock';", "return Clock.nowInMilliseconds();",
				"return Clock.nowInMilliseconds() + 1;", "return Clock.nowAsDate();"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			row.files[".gitignore"] = ".cache/\nnode_modules/\n"
			row.files["package.json"] = `{"name":"fixture","private":true,"type":"module"}`
			row.files["Cohere.ts"] = settings_fixture.CohereTypeScript(`{"rules":{"` + row.rule + `":"error"}}`)
			writeTree(test, root, row.files)

			output, _ := runCohereInProcess(test, root, "--fix", "--verbose")

			written, readError := os.ReadFile(filepath.Join(root, row.subject))
			if readError != nil {
				test.Fatal(readError)
			}
			for _, want := range row.there {
				if !strings.Contains(string(written), want) {
					test.Errorf("one run didn't write %q", want)
				}
			}
			if strings.Contains(string(written), row.gone) {
				test.Errorf("one run left %q", row.gone)
			}
			again, _ := runCohereInProcess(test, root, "--no-fix", "--verbose")
			if !strings.Contains(again, "fix: 0 of") {
				test.Errorf("the next check would still change files:\n%s", again)
			}
			if test.Failed() {
				test.Logf("%s holds:\n%s\nthe run said:\n%s", row.subject, written, output)
			}
		})
	}
}

// A file the program holds under two names is one file on every round, so a second fix lands under both and the check
// after it is clean (#etfvdq9).
func TestALaterRoundWritesAFileWithTwoNamesOnce(test *testing.T) {
	test.Parallel()
	for _, arguments := range [][]string{{"--verbose"}, {"--fix", "--verbose"}} {
		root := roundsProject(test, map[string]string{"real/Warn.ts": uncoveredReturn, "Settled.ts": settledText})
		settings := `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler","lib":["ES2022"],"types":[]},"include":["**/*.ts"],"exclude":["Cohere.ts"]}`
		writeTree(test, root, map[string]string{"tsconfig.json": settings})
		linkError := os.Symlink(filepath.Join("real", "Warn.ts"), filepath.Join(root, "Linked.ts"))
		if linkError != nil {
			test.Fatal(linkError)
		}
		output, exitCode := runCohereInProcess(test, root, arguments...)
		written, readError := os.ReadFile(filepath.Join(root, "real", "Warn.ts"))
		if readError != nil {
			test.Fatal(readError)
		}
		if string(written) != uncoveredReturnFixed {
			test.Errorf("%v: the file holds:\n%s\nwant:\n%s", arguments, written, uncoveredReturnFixed)
		}
		if exitCode != 0 || strings.Contains(output, "changed during the run") {
			test.Errorf("%v: exit %d, want 0 and no file said to have changed:\n%s", arguments, exitCode, output)
		}
	}
}

// A file that doesn't parse leaves every later round's errors before its fixes unknown, so they are asked of a program
// no rule has asked anything, and never of the one the round walked.
func TestALaterRoundBesideAFileThatDoesNotParse(test *testing.T) {
	test.Parallel()
	for _, arguments := range [][]string{{"--fix"}, {"--fix", "--no-format"}, {"--no-format"}} {
		root := roundsProject(test, map[string]string{
			"Warn.ts": uncoveredReturn, "Broken.ts": "export const broken = ;\n",
		})
		output, _ := runCohereInProcess(test, root, arguments...)
		written, readError := os.ReadFile(filepath.Join(root, "Warn.ts"))
		if readError != nil {
			test.Fatal(readError)
		}
		// Compared without spacing, since two of the runs leave the formatting out.
		isFixed := slices.Equal(strings.Fields(string(written)), strings.Fields(uncoveredReturnFixed))
		if !isFixed || strings.Contains(output, "panic") {
			test.Errorf("%v: the file holds:\n%s\nwant:\n%s\nthe run said:\n%s", arguments, written,
				uncoveredReturnFixed, output)
		}
	}
}

// A file the first round couldn't format is still named once a later round has landed a fix somewhere else.
func TestAFailureOutlivesTheRoundsAfterIt(test *testing.T) {
	test.Parallel()
	root := roundsProject(test, map[string]string{"Warn.ts": uncoveredReturn, "locked/Style.css": "a{color:red}\n"})
	locked := filepath.Join(root, "locked")
	if lockError := os.Chmod(locked, 0o555); lockError != nil {
		test.Fatal(lockError)
	}
	test.Cleanup(func() {
		if unlockError := os.Chmod(locked, 0o755); unlockError != nil {
			test.Error(unlockError)
		}
	})
	if probe, createError := os.Create(filepath.Join(locked, "probe")); createError == nil {
		closeError := probe.Close()
		test.Skipf("this user writes in a folder nobody may write in, so no write fails here (%v)", closeError)
	}
	output, _ := runCohereInProcess(test, root, "--fix")
	if !strings.Contains(output, "Style.css") {
		test.Errorf("the run never names the file it couldn't write:\n%s", output)
	}
}
