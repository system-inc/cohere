//go:build cohere_rules

package driver

import (
	"fmt"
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
		".gitmodules":                       "[submodule \"library\"]\n\tpath = source/library\n\turl = ../library\n",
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
