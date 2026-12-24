package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// nestedOffsLibrarySettings is Base's shape: two overrides of the library's own, each turning a rule off for one file
// with its reason.
const nestedOffsLibrarySettings = `{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error","no-var":"error"},` +
	`"overrides":[{"files":["source/Guard.ts"],"rules":{"no-debugger":"off"},"reason":"The guard's breakpoint."},` +
	`{"files":["source/Cast.ts"],"rules":{"no-var":"off"},"reason":"The cast's old binding."}]}`

// A root run's footer names what a submodule's own Cohere.ts turns off for its files, and `--json` carries it, the
// same on a replay (#r1wsj43): the library's two overrides are two rules off for two files. A submodule on cohere's
// defaults, other/, turns nothing off of its own, so it has no segment: its sets line already says what judges it.
func TestTheFooterNamesANestedRepositorysOwnOffs(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write(".gitmodules", "[submodule \"source/library\"]\n\tpath = source/library\n\turl = ../library\n"+
		"[submodule \"source/other\"]\n\tpath = source/other\n\turl = ../other\n")
	fixture.write("source/library/.git", "gitdir: ../../.git/modules/library\n")
	fixture.write("source/library/NexusCohere.jsonc", `{"format":{"ignore":[]}}`)
	fixture.write("source/library/Cohere.ts", settings_fixture.CohereTypeScript(nestedOffsLibrarySettings))
	fixture.write("source/library/source/Guard.ts", "export const guard = 1;\n")
	fixture.write("source/library/source/Cast.ts", "export const cast = 1;\n")
	fixture.write("source/library/source/Plain.ts", "export const plain = 1;\n")
	fixture.write("source/other/.git", "gitdir: ../../.git/modules/other\n")
	fixture.write("source/other/Other.ts", "export const other = 1;\n")
	fixture.commit()

	const segment = "source/library: 2 rules off for 2 files (its Cohere.ts)"
	const field = `"nestedOffs":[{"repository":"source/library","settingsFile":"source/library/Cohere.ts",` +
		`"rules":["no-debugger","no-var"],"files":2}]`
	cold, _ := fixture.run(false, "--no-fix")
	if !strings.Contains(cold, segment) || strings.Contains(cold, "• source/other:") {
		test.Errorf("the footer does not carry %q alone:\n%s", segment, cold)
	}
	fixture.establishHit("--no-fix")
	if replay, _ := fixture.run(true, "--no-fix"); !isRunCacheReplay(replay) || !strings.Contains(replay, segment) {
		test.Errorf("a replay does not carry %q:\n%s", segment, replay)
	}
	if json, _ := fixture.run(false, "--no-fix", "--json"); !strings.Contains(json, field) {
		test.Errorf("--json does not carry %s:\n%s", field, json)
	}
}

// The footer's words count rules and files apart, each singular where it is one.
func TestNestedOffsSegmentsCountRulesAndFilesApart(test *testing.T) {
	test.Parallel()
	segments := nestedOffsSegments([]nestedOffs{
		{Repository: "libraries/base", SettingsFile: "libraries/base/Cohere.ts", Rules: []string{"a", "b", "c"},
			Files: 1},
		{Repository: "libraries/nexus", SettingsFile: "libraries/nexus/Cohere.ts", Rules: []string{"a"}, Files: 4},
	})
	want := []string{"libraries/base: 3 rules off for 1 file (its Cohere.ts)",
		"libraries/nexus: 1 rule off for 4 files (its Cohere.ts)"}
	if strings.Join(segments, "\n") != strings.Join(want, "\n") {
		test.Errorf("got %q, want %q", segments, want)
	}
}

// `--verbose` says each of a submodule's own offs with its reason, named by the repository whose files it judges, as
// it says the root's (#r1wsj43): an override's line, and a rule the library turns off at top level with its reason.
func TestVerboseNamesANestedRepositorysOffsWithTheirReasons(test *testing.T) {
	test.Parallel()
	root := writeLibraryRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
		`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error","no-var":"off"},`+
			`"reasons":{"no-var":"The library's old bindings, until its port."},`+
			`"overrides":[{"files":["Guard.ts"],"rules":{"no-debugger":"off"},"reason":"The guard's breakpoint."}]}`,
		map[string]string{"Root.ts": "export const root = 1;\n", "library/Guard.ts": "export const guard = 1;\n"})
	output, _ := runCohereInProcess(test, root, "--no-fix", "--lint")
	for _, want := range []string{
		"  override in library: Guard.ts in library/Cohere.ts sets no-debugger off: The guard's breakpoint.\n",
		"  off in library: no-var by library/Cohere.ts: The library's old bindings, until its port.\n",
	} {
		if !strings.Contains(output, want) {
			test.Errorf("--verbose does not say %q:\n%s", want, output)
		}
	}
}

// A set's coverage reason under a nested repository names the repository whose files it judges (#r1wsj43): a
// cohere:system-inc/base reason was written for a server, and the library's files are the library's.
func TestASetsCoverageReasonUnderANestedRepositoryNamesIt(test *testing.T) {
	test.Parallel()
	root := writeLibraryRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{}}`,
		`{"extends":"cohere:system-inc/base"}`,
		map[string]string{"Root.ts": "export const root = 1;\n", "library/Thing.ts": "export const thing = 1;\n"})
	output, _ := runCohereInProcess(test, root, "--no-fix", "--lint", "--coverage")
	want := "off for library's files by cohere:system-inc/base because A server has no Next.js"
	if !strings.Contains(output, want) {
		test.Errorf("the coverage account does not say %q:\n%s", want, output)
	}
}

// A duplicate the submodule's own ignores leave out is not reported, on a run that loads its settings for the report
// alone, as on one that lints (#r1wsj43): library/own/ is the library's to leave out.
func TestADuplicateTheSubmodulesOwnIgnoresLeaveOutIsNotReported(test *testing.T) {
	test.Parallel()
	score := func(name string, total string) string {
		return "export function " + name + "(values: number[], weight: number): number {\n" +
			"    let " + total + " = 0;\n" +
			"    for (const value of values) {\n" +
			"        if (value > 10) {\n" +
			"            " + total + " += value * weight;\n" +
			"        } else {\n" +
			"            " + total + " -= value;\n" +
			"        }\n" +
			"    }\n" +
			"    const scaled = " + total + " * 3 + weight - 7;\n" +
			"    return scaled / (values.length + 1);\n" +
			"}\n"
	}
	root := writeLibraryRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{}}`,
		`{"extends":"./NexusCohere.jsonc","ignorePatterns":[{"pattern":"own/**",`+
			`"reason":"Left out by the library alone.","kind":"Input"}],"rules":{}}`,
		map[string]string{
			"Root.ts":                 "export const root = 1;\n",
			"library/own/ScoreOne.ts": score("scoreOne", "total"),
			"library/own/ScoreTwo.ts": score("scoreTwo", "sum"),
		})
	for _, arguments := range [][]string{
		{"--types", "--no-format", "--json", "--duplicates"},
		{"--no-fix", "--lint", "--no-format", "--json", "--duplicates"},
	} {
		output, _ := runCohereInProcess(test, root, arguments...)
		if lines := readDuplicatesLines(test, output); len(lines.groups) != 0 || len(lines.coverage) != 1 {
			test.Errorf("%v: %d groups and %d coverage lines, want none and one:\n%s", arguments, len(lines.groups),
				len(lines.coverage), output)
		}
	}
}
