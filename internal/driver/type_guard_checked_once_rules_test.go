//go:build cohere_rules

package driver

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// fixesTakenFromBefore and fixesCheckedNow are how a run says whose word it has that the fixes leave no error.
const (
	fixesTakenFromBefore = "fix: an earlier run checked the types of"
	fixesCheckedNow      = "fix: checked the types of"
)

// A fix nobody has applied is type-checked by the run that first proposes it. A later run takes that one's word while
// nothing the answer rests on has changed, an edit elsewhere and a comment in a file it reads included (#ska25tj).
func TestFixesNobodyAppliedAreCheckedOnce(test *testing.T) {
	test.Parallel()
	root := writeGuardedProject(test, map[string]string{
		"First.ts":   "export const first = 'one';\n",
		"Counter.ts": "import { first } from './First';\n\nlet word = first;\nexport type WordType = typeof word;\n",
		"Taken.ts":   "import type { WordType } from './Counter';\n\nexport const taken: WordType = 'one';\n",
		"Plain.ts":   "export const plain = 1;\n",
	})
	if _, first := guardedRun(test, root); !strings.Contains(first, fixesCheckedNow) {
		test.Fatalf("the first run checks no fix, so this proves nothing:\n%s", first)
	}
	for _, edit := range []map[string]string{
		{"Plain.ts": "export const plain = 2;\n"},
		{"Plain.ts": "export const plain = 2;\n", "Added.ts": "export const added = 1;\n"},
		{"First.ts": "// Why it is one.\nexport const first = 'one';\n"},
	} {
		writeTree(test, root, edit)
		found, output := guardedRun(test, root)
		if !strings.Contains(output, fixesTakenFromBefore) || strings.Contains(output, fixesCheckedNow) {
			test.Errorf("after an edit to %v the fix is checked again:\n%s", slices.Collect(maps.Keys(edit)), output)
		}
		if cold, _ := guardedRun(test, root, "--no-cache"); found != cold || found == "" {
			test.Errorf("the run finds\n%s\nand a cold one\n%s", found, cold)
		}
	}
	// A run that writes asks for itself, whatever is on record.
	output, _ := runInProcess(test, root, nil, "--no-format", "--verbose")
	if !strings.Contains(output, fixesCheckedNow) {
		test.Errorf("a run that writes takes an earlier one's word for its fixes:\n%s", output)
	}
}

// An edit that has a fix leave an error it didn't before is noticed wherever it's made: the next run says the fix is
// held, as a cold one does, and once the edit is undone it says so no more.
func TestAFixAnEditMakesUnsafeIsHeldByTheNextRun(test *testing.T) {
	test.Parallel()
	const word = "let word = 'one';\nexport type WordType = typeof word;\n"
	const taken = "import type { WordType } from './Word';\n\nexport const taken: WordType = 'one';\n"
	const other = "import type { WordType } from './Word';\n\nexport const taken: WordType = 'two';\n"
	const fromFirst = "import { first } from './First';\n\nlet word = first;\nexport type WordType = typeof word;\n"
	for name, row := range map[string]struct {
		files map[string]string
		edit  map[string]string
	}{
		"in a file that imports the fixed one": {
			map[string]string{"Word.ts": word, "Taken.ts": taken}, map[string]string{"Taken.ts": other},
		},
		"in a new file that does": {
			map[string]string{"Word.ts": word}, map[string]string{"Taken.ts": other},
		},
		"in a file that imports it through another": {
			map[string]string{"Word.ts": word, "Through.ts": "export type { WordType } from './Word';\n",
				"Taken.ts": strings.ReplaceAll(taken, "./Word", "./Through")},
			map[string]string{"Taken.ts": strings.ReplaceAll(other, "./Word", "./Through")},
		},
		"in a file the fixed one imports": {
			map[string]string{"First.ts": "export const first = 'one';\n", "Word.ts": fromFirst, "Taken.ts": taken},
			map[string]string{"First.ts": "export const first = 'two';\n"},
		},
		"in the fixed file": {
			map[string]string{"Word.ts": word, "Taken.ts": taken},
			map[string]string{"Word.ts": strings.ReplaceAll(word, "'one'", "'two'")},
		},
		"in a file everyone sees": {
			map[string]string{
				"Global.ts": "export {};\ndeclare global {\n    type GlobalType = 'one';\n}\n",
				"Word.ts":   "let word = 'one';\nexport type WordType = typeof word;\n",
				"Taken.ts": "import type { WordType } from './Word';\n\ndeclare const given: GlobalType;\n" +
					"export const taken: WordType = given;\n",
			},
			map[string]string{
				"Global.ts": "export {};\ndeclare global {\n    type GlobalType = 'two';\n}\n",
			},
		},
		"in the compiler's options": {
			map[string]string{
				"tsconfig.json": guardedStrictness(false),
				"Handler.ts":    guardedHandler, "Caller.ts": guardedCallerFixed,
			},
			map[string]string{"tsconfig.json": guardedStrictness(true)},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := writeGuardedProject(test, row.files)
			before, first := guardedRun(test, root)
			if !strings.Contains(first, fixesCheckedNow) || strings.Contains(before, "not fixed: ") {
				test.Fatalf("the first run holds a fix or checks none, so this proves nothing:\n%s", first)
			}
			writeTree(test, root, row.edit)
			found, output := guardedRun(test, root)
			cold, coldOutput := guardedRun(test, root, "--no-cache")
			if !strings.Contains(cold, "not fixed: ") {
				test.Fatalf("the edit leaves the fix safe, so this proves nothing:\n%s", coldOutput)
			}
			if found != cold {
				test.Errorf("the run finds\n%s\nand a cold one\n%s\n%s", found, cold, output)
			}
			if again, _ := guardedRun(test, root); again != cold {
				test.Errorf("the run after it finds\n%s\nand a cold one\n%s", again, cold)
			}
			writeTree(test, root, row.files)
			if _, isNew := row.files["Taken.ts"]; !isNew && row.edit["Taken.ts"] != "" {
				return
			}
			if undone, _ := guardedRun(test, root); undone != before {
				test.Errorf("with the edit undone the run finds\n%s\nand before it\n%s", undone, before)
			}
		})
	}
}

// A program built over the fixes from another file than the run's own program read, saved for that build and saved back
// after, says nothing of the fixes beside the first: the next run holds the one that leaves unsafe.
func TestFixesCheckedBesideAnotherFileAreNotKept(test *testing.T) {
	test.Parallel()
	const installed = "node_modules/pkg/index.d.ts"
	for name, row := range map[string]struct {
		files map[string]string
		path  string
		safe  string
	}{
		"a tsconfig": {map[string]string{
			"tsconfig.json": guardedStrictness(true), "Handler.ts": guardedHandler, "Caller.ts": guardedCallerFixed,
		}, "tsconfig.json", guardedStrictness(false)},
		"a package's types": {map[string]string{
			installed: "export type AllowedType = 'two';\n",
			"Word.ts": "let word = 'one';\nexport type WordType = typeof word;\n",
			"Taken.ts": "import type { AllowedType } from 'pkg';\nimport type { WordType } from './Word';\n\n" +
				"export function taken(allowed: AllowedType): WordType {\n    return allowed;\n}\n",
		}, installed, "export type AllowedType = 'one';\n"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := writeGuardedProject(test, row.files)
			builds := 0
			during, _ := runInProcessAs(test, inProcessRun{afterBuild: func(string) {
				builds++
				text := row.safe
				if builds > 1 {
					text = row.files[row.path]
				}
				writeTree(test, root, map[string]string{row.path: text})
			}}, root, nil, "--no-fix", "--no-format", "--verbose")
			if builds != 2 || strings.Contains(during, "not fixed: ") {
				test.Fatalf("the run built %d programs, or held the fix, so this proves nothing:\n%s", builds, during)
			}
			found, _ := guardedRun(test, root)
			cold, _ := guardedRun(test, root, "--no-cache")
			if found != cold || !strings.Contains(cold, "not fixed: ") {
				test.Errorf("the next run finds\n%s\nand a cold one\n%s", found, cold)
			}
		})
	}
}

// Fixes that leave an error the project has without them are checked by every run. Whose the error is was decided by
// other programs than the fixed one, and what changes only those would change the answer: here how a line is broken,
// which decides whether a directive above it still covers the error, with the formatting alone and with the fix.
func TestFixesBesideAnErrorAreCheckedEveryRun(test *testing.T) {
	test.Parallel()
	settingsOf := func(width int) string {
		return settings_fixture.CohereTypeScript(fmt.Sprintf(`{"format":{"tabWidth":4,"singleQuote":true,`+
			`"printWidth":%d},"rules":{"@typescript-eslint/consistent-type-imports":"error"}}`, width))
	}
	root := writeGuardedProject(test, map[string]string{
		"Cohere.ts":  settingsOf(75),
		"Library.ts": "export default interface LibraryInterface {\n    one: string;\n}\n",
		"User.ts": "// @ts-ignore\n" +
			"import CertainlyQuiteLongInterface, { missingValueFunction } from './Library';\n\n" +
			"export const used: CertainlyQuiteLongInterface = missingValueFunction();\n",
	})
	run := func(arguments ...string) (string, string) {
		output, _ := runInProcess(test, root, nil, append([]string{"--no-fix", "--verbose"}, arguments...)...)
		return findingsAt(root, output), output
	}
	before, first := run()
	if !strings.Contains(first, fixesCheckedNow) || strings.Contains(before, "not fixed: ") {
		test.Fatalf("the first run holds the fix or checks none, so this proves nothing:\n%s", first)
	}
	writeTree(test, root, map[string]string{"Cohere.ts": settingsOf(160)})
	for _, arguments := range [][]string{nil, {"--no-format"}} {
		found, output := run(arguments...)
		cold, coldOutput := run(append([]string{"--no-cache"}, arguments...)...)
		if !strings.Contains(cold, "not fixed: ") {
			test.Fatalf("%v: the fix is safe there too, so this proves nothing:\n%s", arguments, coldOutput)
		}
		if found != cold || strings.Contains(output, fixesTakenFromBefore) {
			test.Errorf("%v: the run finds\n%s\nand a cold one\n%s", arguments, found, cold)
		}
	}
}

// A package saved while the programs beside the fixed one are built, and saved back after, has them take for the
// project's own an error the fixes bring: the program before the fixes, or those with some of them. The run it happens
// in is misled, and the next one isn't.
func TestAnAnswerOfAnotherProgramBeforeIsNotKept(test *testing.T) {
	test.Parallel()
	const installed = "node_modules/pkg/index.d.ts"
	const real = "export type AllowedType = 'two';\nexport type OtherType = 'two';\n"
	for name, row := range map[string]struct {
		// edit is made before the run that is misled, from and until the builds the package is saved for.
		edit        map[string]string
		from, until int
	}{
		// With a file that doesn't parse, the run's own check says nothing of types, so another program is built to.
		"the program before the fixes": {map[string]string{"Broken.ts": "export const broken = ;\n"}, 2, 2},
		"the programs with some fixes": {map[string]string{"Plain.ts": "export const plain = 2;\n"}, 3, 5},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := writeGuardedProject(test, map[string]string{
				"tsconfig.json": guardedStrictness(true),
				installed:       real,
				"Plain.ts":      "export const plain = 1;\n",
				"Word.ts":       "let word = 'one';\nexport type WordType = typeof word;\n",
				"Taken.ts": "import type { AllowedType, OtherType } from 'pkg';\n" +
					"import type { WordType } from './Word';\n\n" +
					"export function taken(allowed: AllowedType): WordType {\n    return allowed;\n}\n\n" +
					"export function other(given: 'two'): OtherType {\n    return given;\n}\n",
			})
			guardedRun(test, root)
			writeTree(test, root, row.edit)
			builds := 0
			during, _ := runInProcessAs(test, inProcessRun{afterBuild: func(string) {
				builds++
				text := real
				if builds >= row.from && builds <= row.until {
					text = "export type AllowedType = 'one';\nexport type OtherType = 'one';\n"
				}
				writeTree(test, root, map[string]string{installed: text})
			}}, root, nil, "--no-fix", "--no-format", "--verbose")
			if strings.Contains(during, "not fixed: ") {
				test.Fatalf("the run isn't misled, so this proves nothing:\n%s", during)
			}
			writeTree(test, root, map[string]string{installed: real, "Plain.ts": "export const plain = 3;\n"})
			found, _ := guardedRun(test, root)
			if cold, _ := guardedRun(test, root, "--no-cache"); found != cold {
				test.Errorf("the next run finds\n%s\nand a cold one\n%s", found, cold)
			}
		})
	}
}

// With one fix held and another sound, what is left leaves no error and is kept as what it is: the next run, which
// asks of both fixes, holds the one again.
func TestAHeldFixIsHeldAgainBesideASoundOne(test *testing.T) {
	test.Parallel()
	root := writeGuardedProject(test, map[string]string{"Owns.ts": guardedOwns, "Counter.ts": guardedCounter})
	cold, _ := guardedRun(test, root, "--no-cache")
	if strings.Count(cold, "not fixed: ") != 1 || !strings.Contains(cold, "prefer-const") {
		test.Fatalf("want one fix held beside a sound one, so this proves nothing:\n%s", cold)
	}
	for run := range 3 {
		if found, output := guardedRun(test, root); found != cold {
			test.Errorf("run %d finds\n%s\nand a cold one\n%s\n%s", run+1, found, cold, output)
		}
		// Settings alone, so the run isn't replayed whole and the fixes are asked of again.
		writeTree(test, root, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(fmt.Sprintf(
			`{"rules":{"prefer-const":"error","prefer-object-has-own":"error","max-lines":["error",%d]}}`, 900+run))})
		cold, _ = guardedRun(test, root, "--no-cache")
	}
}

// A check the checker gave up in keeps nothing, even where the project expects the error and so has none: which file
// hears of it can rest on what was checked first. What it says of the fixes is kept no more than the rest.
func TestAnAnswerOfACheckThatGaveUpIsNotKept(test *testing.T) {
	test.Parallel()
	for depth, isKept := range map[string]bool{"20": true, "5000": false} {
		expected := ""
		if !isKept {
			expected = "// @ts-expect-error: deeper than the checker goes\n"
		}
		root := writeGuardedProject(test, map[string]string{
			"tsconfig.json": guardedStrictness(true),
			"Cohere.ts":     settings_fixture.CohereTypeScript(`{"rules":{"no-regex-spaces":"error"}}`),
			"Deep.ts":       deepType,
			"First.ts":      "export const first = 1;\n",
			"Plain.ts":      "export const plain = 1;\n",
		})
		// A run that keeps its types, since with none kept there'd be nothing to keep an answer in.
		guardedRun(test, root)
		writeTree(test, root, map[string]string{
			"First.ts": "import type { Deep } from './Deep';\n\n" + expected + "export type First = Deep<" + depth +
				">;\nexport const spaces = /a  b/;\n",
		})
		if found, output := guardedRun(test, root); !strings.Contains(output, fixesCheckedNow) ||
			strings.Contains(found, "not fixed: ") || strings.Contains(found, "TS5114") {
			test.Fatalf("at a depth of %s the run holds the fix, checks none or finds the error:\n%s", depth, output)
		}
		writeTree(test, root, map[string]string{"Plain.ts": "export const plain = 2;\n"})
		if _, output := guardedRun(test, root); strings.Contains(output, fixesTakenFromBefore) != isKept {
			test.Errorf("at a depth of %s the next run takes that one's word: %t, want %t\n%s",
				depth, !isKept, isKept, output)
		}
	}
}
