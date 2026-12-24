//go:build cohere_rules

package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A repository a project holds has a runtime, and its tsconfig extends one its framework has yet to write. Its files
// are judged by its settings as they are now, by the runtime's program and the project's own, and again when the run is
// replayed whole: a runtime that kept findings with no settings fingerprint would answer from before the edit
// (#fnxg0d6). The project keeps its cache too: an edit to one file leaves the others' findings replayed.
func TestARuntimeBesideATsconfigNobodyHasWrittenFollowsItsSettings(test *testing.T) {
	test.Parallel()
	limited := func(lines int) string {
		return settings_fixture.CohereTypeScript(fmt.Sprintf(`{"rules":{"max-lines":["error",{"max":%d}]},`+
			`"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["tools/**"]}}}`, lines))
	}
	root := writeRuntimesProject(test, `{}`, map[string]string{
		".gitmodules": "[submodule \"library\"]\n\tpath = project/source/library\n" +
			"\turl = ../library\n",
		"source/library/.git":               "gitdir: ../../.git/modules/library\n",
		"source/library/tsconfig.json":      `{"extends":"./.nuxt/tsconfig.json"}`,
		"source/library/tsconfig.node.json": runtimesTsconfigOver(`"strict":true,"types":[]`, `["tools"]`),
		"source/library/Cohere.ts":          limited(50),
		"source/library/tools/Long.ts":      "export const one = 1;\nexport const two = 2;\nexport const three = 3;\n",
		"source/library/Plain.ts":           "export const plain = 1;\n",
		"source/Own.ts":                     "export const own = 1;\n",
	})
	run := func(arguments ...string) string {
		test.Helper()
		output, _ := runInProcess(test, root, nil, append([]string{"--no-fix", "--json"}, arguments...)...)
		return output
	}
	run()
	writeTree(test, root, map[string]string{"source/Own.ts": "export const own = 2;\n"})
	if edited := run(); strings.Contains(edited, `"filesReplayed":0`) {
		test.Errorf("with a tsconfig nobody has written, an edit to one file replays nothing:\n%s", edited)
	}
	writeTree(test, root, map[string]string{"source/library/Cohere.ts": limited(1)})
	first, second, cold := run(), run(), run("--no-cache")
	want := fmt.Sprint(ruleFindingsIn(test, root, cold, "max-lines"))
	if !strings.Contains(want, "Long.ts") {
		test.Fatalf("a cold run doesn't find Long.ts too long, so this proves nothing:\n%s", cold)
	}
	for name, output := range map[string]string{"cached": first, "cached again": second} {
		if found := fmt.Sprint(ruleFindingsIn(test, root, output, "max-lines")); found != want {
			test.Errorf("%s, the run finds %s, and a cold one %s", name, found, want)
		}
	}
}

// A run as people make one, with no flag naming a tsconfig and nothing to write, leaves neither findings nor a whole
// answer of the options it began with when its tsconfig is saved while it goes. The option brings a finding or takes it
// away and breaks no type, so lint runs under both.
func TestARecordedRunsFindingsAreOfTheOptionsItRead(test *testing.T) {
	test.Parallel()
	configured := func(isUnchecked bool) string {
		return fmt.Sprintf(`{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",`+
			`"moduleResolution":"bundler","types":[],"noUncheckedIndexedAccess":%t},"include":["*.ts"]}`, isUnchecked)
	}
	const rule = "@typescript-eslint/no-unnecessary-boolean-literal-compare"
	for name, isUncheckedAfter := range map[string]bool{"a finding goes": true, "a finding comes": false} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, map[string]string{
				"package.json":  `{"name":"fixture","private":true}`,
				"tsconfig.json": configured(!isUncheckedAfter),
				".gitignore":    ".cache/\n",
				"Cohere.ts":     settings_fixture.CohereTypeScript(`{"rules":{"` + rule + `":"error"}}`),
				"Flags.ts": "const flags: Readonly<Record<string, boolean>> = { first: true };\n\n" +
					"export const isFirst = flags['first'] === true;\n",
				"Other.ts": "export const other = 1;\n",
			})
			run := func(arguments ...string) string {
				test.Helper()
				output, _ := runInProcess(test, root, nil, append([]string{"--no-fix", "--json"}, arguments...)...)
				return output
			}
			isSaved := false
			runInProcessAs(test, inProcessRun{afterBuild: func(string) {
				if !isSaved {
					isSaved = true
					writeTree(test, root, map[string]string{"tsconfig.json": configured(isUncheckedAfter)})
				}
			}}, root, nil, "--no-fix", "--json")
			first, second, cold := run(), run(), run("--no-cache")
			want := len(ruleFindingsIn(test, root, cold, rule))
			if !isSaved || want > 0 == isUncheckedAfter {
				test.Fatalf("saved is %t and a cold run finds %d, so this proves nothing:\n%s", isSaved, want, cold)
			}
			if !strings.Contains(second, `"replayed":true`) {
				test.Errorf("the second run isn't replayed whole, so its record isn't tested:\n%s", second)
			}
			for which, output := range map[string]string{"cached": first, "replayed whole": second} {
				if found := len(ruleFindingsIn(test, root, output, rule)); found != want {
					test.Errorf("%s, the run finds %d and a cold one %d", which, found, want)
				}
			}
		})
	}
}

// A run that formats its own tsconfig leaves the next to check every file again, and says so with why, in each view
// that says why a cache wasn't used.
func TestARunWhoseConfigurationMovedSaysWhatTheNextPays(test *testing.T) {
	test.Parallel()
	saved := savedConfigurations()["the tsconfig"]
	for _, view := range []string{"--json", "--verbose"} {
		root := test.TempDir()
		writeTree(test, root, saved.files)
		writeTree(test, root, map[string]string{saved.path: saved.clean})
		if output, _ := runInProcess(test, root, nil, view); !strings.Contains(output, movedConfiguration) {
			test.Errorf("%s doesn't say what the next run pays:\n%s", view, output)
		}
	}
}

// settingsMoved is a file the settings of a project, or of a library checked out in it, are read from or recognized by,
// and a project that is judged one way with it and another without, or with its text edited. No other input of a run
// says the file was written or edited: it is in no folder that holds a file the run reads, the runs here are without
// the format walk, whose listings would, and git ignores its folder, so no scan lists it either.
type settingsMoved struct {
	files map[string]string
	path  string
	// edited is the file's text under which the project is judged as if it weren't there.
	edited string
}

// librarySettingsReadAhead names the one of settingsThatMove a run reads beside the build (startNestedSettingsAhead).
const librarySettingsReadAhead = "a library's own settings, naming their sets"

// settingsThatMove is each such file, below the repository `project` is in.
func settingsThatMove() map[string]settingsMoved {
	oneLine := settings_fixture.CohereTypeScript(`{"rules":{"max-lines":["error",{"max":1}]}}`)
	manyLines := settings_fixture.CohereTypeScript(`{"rules":{"max-lines":["error",{"max":9}]}}`)
	// Settings that name their sets are read beside the build, where those that name none wait for the program.
	named := func(lines int) string {
		return settings_fixture.CohereTypeScript(
			fmt.Sprintf(`{"extends":["cohere:typescript"],"rules":{"max-lines":["error",{"max":%d}]}}`, lines))
	}
	const capability = "export function defineCapability(): void {}\n"
	const otherwise = "export function defineSomethingElse(): void {}\n"
	const mapsNexus = `{"compilerOptions":{"paths":{"@nexus/*":["../nexus/*"]}}}`
	const mapsNothing = `{"compilerOptions":{"paths":{"@nexus/*":["../other/*"]}}}`
	const library = "project/source/library/"
	const marker = library + "source/capabilities/Capability.ts"
	const nexus = library + "nexus/source/capabilities/Capability.ts"
	const generated = library + ".nuxt/tsconfig.json"
	return map[string]settingsMoved{
		"the project's own settings, at its repository's root": {
			map[string]string{"Cohere.ts": oneLine}, "Cohere.ts", manyLines,
		},
		"a library's own settings": {
			map[string]string{library + "Cohere.ts": oneLine}, library + "Cohere.ts", manyLines,
		},
		librarySettingsReadAhead: {
			map[string]string{
				// A run reads ahead what the .gitmodules at its own root declares.
				"project/.gitmodules": "[submodule \"library\"]\n\tpath = source/library\n\turl = ../library\n",
				library + "Cohere.ts": named(1),
			}, library + "Cohere.ts", named(9),
		},
		"a tsconfig a library's extends": {map[string]string{
			library + ".gitignore":    ".nuxt/\n",
			library + "tsconfig.json": `{"extends":"./.nuxt/tsconfig.json"}`, generated: mapsNexus, nexus: capability,
		}, generated, mapsNothing},
		"a tsconfig a library's extends with no .json": {map[string]string{
			library + ".gitignore":    ".nuxt/\n",
			library + "tsconfig.json": `{"extends":"./.nuxt/tsconfig"}`, generated: mapsNexus, nexus: capability,
		}, generated, mapsNothing},
		"the module a library is recognized by": {map[string]string{
			library + ".gitignore": "capabilities/\n", marker: capability,
		}, marker, otherwise},
	}
}

// write writes a repository holding moved's files, a project in it and a library checked out in that, and is the
// repository's root.
func (moved settingsMoved) write(test *testing.T) string {
	test.Helper()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		".git/HEAD":  "ref: refs/heads/main\n",
		".gitignore": ".cache/\n",
		".gitmodules": "[submodule \"library\"]\n" +
			"\tpath = project/source/library\n\turl = ../library\n",
		"project/package.json":        `{"name":"fixture","private":true}`,
		"project/source/library/.git": "gitdir: ../../../.git/modules/library\n",
		"project/tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",` +
			`"module":"esnext","moduleResolution":"bundler","types":[]},` +
			`"include":["source/*.ts","source/library/part/*.ts"]}`,
		"project/source/Own.ts": "export const own = 1;\nexport const more = 2;\n",
		"project/source/library/part/Held.ts": "export type Held = 'first-kind' | 'second-kind';\n" +
			"export const held = 1;\n",
	})
	writeTree(test, root, moved.files)
	return root
}

// deleteIn deletes moved's file below root.
func (moved settingsMoved) deleteIn(test *testing.T, root string) {
	test.Helper()
	if removeError := os.Remove(filepath.Join(root, filepath.FromSlash(moved.path))); removeError != nil {
		test.Fatal(removeError)
	}
}

// findingsPrinted is every finding a run over root's `project` that writes nothing prints, whatever its rule, and all
// it printed. during is what happens once it has read its settings.
func findingsPrinted(test *testing.T, root string, during func(), arguments ...string) (findings string, all string) {
	test.Helper()
	return findingsPrintedAs(test, inProcessRun{afterSettings: during}, root, arguments...)
}

// findingsPrintedAs is findingsPrinted of a run as run names.
func findingsPrintedAs(
	test *testing.T, run inProcessRun, root string, arguments ...string,
) (findings string, all string) {
	test.Helper()
	output, _ := runInProcessAs(test, run, filepath.Join(root, "project"), nil,
		append([]string{"--no-fix", "--no-format", "--json"}, arguments...)...)
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, `"kind":"finding"`) {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n"), output
}

// holdToCold holds the next two runs at root, the second of them replayed whole, to what a cold one finds, which has to
// differ from before, what the run ahead of them found.
func holdToCold(test *testing.T, root string, before string) {
	test.Helper()
	first, _ := findingsPrinted(test, root, nil)
	second, output := findingsPrinted(test, root, nil)
	cold, _ := findingsPrinted(test, root, nil, "--no-cache")
	if before == cold {
		test.Fatalf("the run finds the same with the file and without it, so this proves nothing:\n%s", cold)
	}
	if !strings.Contains(output, `"replayed":true`) {
		test.Errorf("the run after the next isn't replayed whole:\n%s", output)
	}
	for which, found := range map[string]string{"next run": first, "run after it": second} {
		if found != cold {
			test.Errorf("the %s finds\n%s\nand a cold one\n%s", which, found, cold)
		}
	}
}

// A file the settings come from, deleted once a run has read them, leaves none of its answers for the next run, which
// would find it absent, as a record made from the disk by then says, and replay what it brought (#fnxg0d6).
func TestSettingsDeletedWhileARunIsGoingLeaveNoOldAnswers(test *testing.T) {
	test.Parallel()
	for name, moved := range settingsThatMove() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := moved.write(test)
			before, _ := findingsPrinted(test, root, func() { moved.deleteIn(test, root) })
			holdToCold(test, root, before)
		})
	}
}

// A library's settings are read beside the build and taken once it is done. Deleted or edited in between, they leave
// none of their answers for the next run: what is on record is that they were there, as they were read.
func TestSettingsMovedAfterTheyAreReadAheadLeaveNoOldAnswers(test *testing.T) {
	test.Parallel()
	moved := settingsThatMove()[librarySettingsReadAhead]
	for name, move := range map[string]func(test *testing.T, root string){
		"deleted": moved.deleteIn,
		"edited": func(test *testing.T, root string) {
			test.Helper()
			writeTree(test, root, map[string]string{moved.path: moved.edited})
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := moved.write(test)
			before, _ := findingsPrintedAs(test, inProcessRun{afterSettingsAhead: func() { move(test, root) }}, root)
			holdToCold(test, root, before)
		})
	}
}

// A file the settings would come from, written after a run that looked for it and found nothing, is read by the next: a
// path looked for and not found is an input of the run however the file asking for it spells it (#fnxg0d6).
func TestSettingsWrittenAfterARunThatFoundNoneAreRead(test *testing.T) {
	test.Parallel()
	for name, moved := range settingsThatMove() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := moved.write(test)
			moved.deleteIn(test, root)
			findingsPrinted(test, root, nil)
			before, output := findingsPrinted(test, root, nil)
			if !strings.Contains(output, `"replayed":true`) {
				test.Fatalf("the run ahead isn't replayed whole, so nothing could answer the next from it:\n%s", output)
			}
			writeTree(test, root, map[string]string{moved.path: moved.files[moved.path]})
			holdToCold(test, root, before)
		})
	}
}

// A file the settings come from, edited in place after a run, is read again by the next. An edit moves no folder, so
// nothing but the file's own place among the run's inputs says so.
func TestSettingsEditedAfterARunAreReadAgain(test *testing.T) {
	test.Parallel()
	for name, moved := range settingsThatMove() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := moved.write(test)
			findingsPrinted(test, root, nil)
			before, output := findingsPrinted(test, root, nil)
			if !strings.Contains(output, `"replayed":true`) {
				test.Fatalf("the run ahead isn't replayed whole, so nothing could answer the next from it:\n%s", output)
			}
			writeTree(test, root, map[string]string{moved.path: moved.edited})
			holdToCold(test, root, before)
		})
	}
}
