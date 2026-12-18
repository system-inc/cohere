package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// A rule that reads other files judges a fact about the project, a file's importers, whether a module is reachable,
// from the program it is handed, so a runtime's program, which holds only what its roots load, never runs it: the
// project's own program does, over the files the runtimes lint.

const testMaterialRuleName = "nexus/consistency-require-test-material-in-tests-folder"

// networkRuleName is the rule the fetch fixture runs, with the NetworkService module its paths map.
const networkRuleName = "structure/network-no-direct-fetch"

const networkRuleSettings = `"` + networkRuleName + `":["error",` +
	`{"networkServiceModule":"@structure/source/services/network/NetworkService"}]`

// A helper imported by a test and by a product file outside every runtime's roots is the product's, whatever the
// runtime that holds only the test says: the Node runtime rooted at the tests loads Fixture.ts through Check.test.ts
// and sees one importer, a test, so it would call the helper test support. The project's own program sees both.
func TestAHelperAProductFileAlsoImportsIsNotTestMaterialUnderARuntime(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"source/lib/Fixture.ts":      "export const fixture = 1;\n",
		"source/tests/Check.test.ts": "import { fixture } from '../lib/Fixture';\nexport const check = fixture;\n",
		"source/app/Page.ts":         "import { fixture } from '../lib/Fixture';\nexport const page = fixture;\n",
	}
	const rules = `"rules":{"` + testMaterialRuleName + `":"error"}`
	const runtimes = `"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["source/tests/**"]}}`
	findingsAt := func(settings string) []printedTypeError {
		test.Helper()
		root := writeRuntimesProject(test, settings, files)
		output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "--no-cache")
		return ruleFindingsIn(test, root, output, testMaterialRuleName)
	}
	if found := findingsAt(`{` + rules + `,` + runtimes + `}`); len(found) != 0 {
		test.Errorf("under a runtime that holds only the test, the helper is reported: %+v", found)
	}
	if found := findingsAt(`{` + rules + `}`); len(found) != 0 {
		test.Errorf("with no runtimes the helper is reported, so the fixture is not a shared helper: %+v", found)
	}
}

// networkProject is a project whose tsconfig maps `@structure/*`, so the project's own program reaches
// NetworkService, and a Node runtime rooted at Entry.ts, which imports Adapter.ts, whose fetch the rule judges. Only
// Page.ts imports NetworkService and no root imports Page.ts, so the runtime's program, built from its roots, holds no
// NetworkService, and judged there the rule skips Adapter.ts as a file of a program that reaches none. nodeTsconfig is
// the runtime's own tsconfig, and adapter is Adapter.ts.
func networkProject(test *testing.T, nodeTsconfig string, adapter string, runtimes string) string {
	test.Helper()
	return writeRuntimesProject(test, `{"rules":{`+networkRuleSettings+`,"no-debugger":"error"}`+runtimes+`}`,
		map[string]string{
			"tsconfig.json": runtimesTsconfigOver(
				`"strict":true,"lib":["ES2022","DOM"],"types":[],"paths":{"@structure/*":["./structure/*"]}`,
				`["app","structure"]`,
			),
			"tsconfig.node.json": nodeTsconfig,
			"app/Entry.ts":       "import { load } from './Adapter';\n\nexport const entry = load;\n",
			"app/Adapter.ts":     adapter,
			"app/Page.ts": "import { NetworkService } from '@structure/source/services/network/NetworkService';\n\n" +
				"export const page = new NetworkService();\n",
			"structure/source/services/network/NetworkService.ts": "export class NetworkService {\n" +
				"    request(url: string): string {\n        return url;\n    }\n}\n",
		})
}

const fetchingAdapter = "export function load(url: string) {\n    return globalThis.fetch(url);\n}\n"

const nodeRuntimeAtEntry = `,"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["app/Entry.ts"]}}`

// The project's own program reaches NetworkService and the runtime's does not, since no root imports Page.ts, so a
// finding the project's program makes at Adapter.ts is not lost by handing the file to the runtime: the rule runs in
// the project's own program, and the finding names no runtime. The runtime's tsconfig extends the project's, with the
// same `paths`, or maps nothing at all.
func TestAFetchANetworkServiceRuntimeDoesNotHoldIsStillReported(test *testing.T) {
	test.Parallel()
	for name, nodeTsconfig := range map[string]string{
		"a runtime tsconfig extending the project's": `{"extends":"./tsconfig.json"}`,
		"a runtime tsconfig with no paths": runtimesTsconfigOver(
			`"strict":true,"lib":["ES2022","DOM"],"types":[]`, `["app","structure"]`),
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			findingsAt := func(runtimes string) []printedTypeError {
				test.Helper()
				root := networkProject(test, nodeTsconfig, fetchingAdapter, runtimes)
				output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "--no-cache")
				return ruleFindingsIn(test, root, output, networkRuleName)
			}
			if found := findingsAt(""); len(found) != 1 || found[0].Path != "app/Adapter.ts" {
				test.Fatalf("with no runtimes the findings are %+v, want one at app/Adapter.ts, so this proves nothing",
					found)
			}
			found := findingsAt(nodeRuntimeAtEntry)
			if len(found) != 1 || found[0].Path != "app/Adapter.ts" || len(found[0].Runtimes) != 0 {
				test.Errorf("with a runtime the findings are %+v, want one at app/Adapter.ts naming no runtime", found)
			}
		})
	}
}

// unusedDisablesIn is the `unused-disable` findings of a `--json` run, by file and message.
func unusedDisablesIn(test *testing.T, root string, output string) []printedTypeError {
	test.Helper()
	return ruleFindingsIn(test, root, output, "unused-disable")
}

// A directive that names only a rule that reads other files is judged by the project's own program alone: dead where
// it keeps nothing there, and reported once, naming no runtime, though a runtime lints the file; and the fixing run
// removes it, since no runtime can judge it. Where the project's program uses it, nothing is reported.
func TestADirectiveNamingOnlyARuleThatReadsOtherFilesIsJudgedByTheProjectsProgram(test *testing.T) {
	test.Parallel()
	const directive = "// eslint-disable-next-line " + networkRuleName + "\n"
	dead := "export const kept = 1;\n" + directive + "export const unused = 2;\n"
	root := networkProject(test, `{"extends":"./tsconfig.json"}`, dead+fetchingAdapter, nodeRuntimeAtEntry)
	output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "--no-cache")
	found := unusedDisablesIn(test, root, output)
	if len(found) != 1 || found[0].Path != "app/Adapter.ts" || len(found[0].Runtimes) != 0 {
		test.Fatalf("the unused-disable findings are %+v, want one at app/Adapter.ts naming no runtime\n%s",
			found, output)
	}
	runInProcess(test, root, nil, "--no-format", "--no-cache")
	contents, readError := os.ReadFile(filepath.Join(root, "app", "Adapter.ts"))
	if readError != nil {
		test.Fatal(readError)
	}
	if strings.Contains(string(contents), "eslint-disable") {
		test.Errorf("the fixing run left the dead directive in place:\n%s", contents)
	}

	live := "export function load(url: string) {\n    " + strings.TrimSpace(directive) + "\n" +
		"    return globalThis.fetch(url);\n}\n"
	root = networkProject(test, `{"extends":"./tsconfig.json"}`, live, nodeRuntimeAtEntry)
	output, _ = runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "--no-cache")
	if found := unusedDisablesIn(test, root, output); len(found) != 0 {
		test.Errorf("a directive the project's program uses is reported unused: %+v\n%s", found, output)
	}
	if found := ruleFindingsIn(test, root, output, networkRuleName); len(found) != 0 {
		test.Errorf("the directive did not silence the fetch finding: %+v", found)
	}
}

// A blanket directive may silence any rule, so it is dead only when no program used it: over a fetch the project's
// program finds, it is live, though the runtime, which doesn't run the rule that finds it, would call it dead; over
// nothing, it is reported once, naming no runtime. A fixing run holds its removal, since no runtime can say whether
// the rules it didn't run use it, and says so.
func TestABlanketDirectiveIsDeadOnlyWhereNoProgramUsedIt(test *testing.T) {
	test.Parallel()
	const blanket = "// eslint-disable-next-line\n"
	liveAdapter := "export function load(url: string) {\n    " + strings.TrimSpace(blanket) + "\n" +
		"    return globalThis.fetch(url);\n}\n"
	root := networkProject(test, `{"extends":"./tsconfig.json"}`, liveAdapter, nodeRuntimeAtEntry)
	output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "--no-cache")
	if found := unusedDisablesIn(test, root, output); len(found) != 0 {
		test.Errorf("a blanket directive over a finding of the project's program is reported unused: %+v\n%s",
			found, output)
	}

	// The line under the directive is a comment, which no rule judges.
	deadAdapter := blanket + "// Nothing is judged here.\n" + fetchingAdapter
	root = networkProject(test, `{"extends":"./tsconfig.json"}`, deadAdapter, nodeRuntimeAtEntry)
	output, _ = runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "--no-cache")
	found := unusedDisablesIn(test, root, output)
	if len(found) != 1 || found[0].Path != "app/Adapter.ts" || len(found[0].Runtimes) != 0 {
		test.Fatalf("the unused-disable findings are %+v, want one at app/Adapter.ts naming no runtime\n%s",
			found, output)
	}
	fixing, _ := runInProcess(test, root, nil, "--no-format", "--no-cache")
	contents, readError := os.ReadFile(filepath.Join(root, "app", "Adapter.ts"))
	if readError != nil {
		test.Fatal(readError)
	}
	if !strings.Contains(string(contents), "eslint-disable-next-line") || !strings.Contains(fixing, "alone judges") {
		test.Errorf("the fixing run did not hold the blanket's removal with its reason:\n%s\n%s", contents, fixing)
	}
}

// A directive naming a rule a runtime runs and one that reads other files is judged name by name: the runtime says
// its own name is dead, the project's program finds the other used, so one finding names the dead rule alone, and the
// fixing run holds the repair with the reason, since no runtime can judge the other name.
func TestADirectiveNamingBothKindsOfRuleIsJudgedNameByName(test *testing.T) {
	test.Parallel()
	mixed := "export function load(url: string) {\n    // eslint-disable-next-line no-debugger, " + networkRuleName +
		"\n    return globalThis.fetch(url);\n}\n"
	root := networkProject(test, `{"extends":"./tsconfig.json"}`, mixed, nodeRuntimeAtEntry)
	output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "--no-cache")
	found := unusedDisablesIn(test, root, output)
	if len(found) != 1 || found[0].Path != "app/Adapter.ts" || !strings.Contains(found[0].Message, "no-debugger") ||
		strings.Contains(found[0].Message, networkRuleName) {
		test.Fatalf("the unused-disable findings are %+v, want one naming no-debugger alone\n%s", found, output)
	}
	fixing, _ := runInProcess(test, root, nil, "--no-format", "--no-cache")
	contents, readError := os.ReadFile(filepath.Join(root, "app", "Adapter.ts"))
	if readError != nil {
		test.Fatal(readError)
	}
	if !strings.Contains(string(contents), "no-debugger") || !strings.Contains(fixing, "alone judges") {
		test.Errorf("the fixing run did not hold the repair with its reason:\n%s\n%s", contents, fixing)
	}
}

// baseShareReplayed matches the `--verbose` line of the project's own program's walk of the rules that read other
// files when it replayed some file from its findings section.
var baseShareReplayed = regexp.MustCompile(
	`(?m)^lint under the project's own program, [^\n]* files replayed from cache`)

// A warm run replays what it can and still finds what a cold one does: the walk of the rules that read other
// files over the files runtimes lint keeps a findings section of its own, apart from the base program's, whose one
// entry per file the fix phase's walk of every rule would otherwise share and replace. Each warm run edits another
// file, so the run cache misses and the sections answer.
func TestTheRulesThatReadOtherFilesAnswerTheSameOnAWarmRun(test *testing.T) {
	test.Parallel()
	root := networkProject(test, `{"extends":"./tsconfig.json"}`, fetchingAdapter, nodeRuntimeAtEntry)
	runCohereInProcess(test, root, "--no-fix", "--no-format")
	var seen [][]printedTypeError
	for warmRun := range 3 {
		writeTree(test, root, map[string]string{
			"app/Other.ts": "export const other = " + strings.Repeat("1", warmRun+1) + ";\n",
		})
		verbose, _ := runCohereInProcess(test, root, "--no-fix", "--no-format")
		if !baseShareReplayed.MatchString(verbose) {
			test.Errorf("warm run %d: the rules that read other files replayed nothing\n%s", warmRun+1, verbose)
		}
		output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json")
		seen = append(seen, ruleFindingsIn(test, root, output, networkRuleName))
	}
	for run, found := range seen {
		if len(found) != 1 || found[0].Path != "app/Adapter.ts" || fmt.Sprint(found) != fmt.Sprint(seen[0]) {
			test.Errorf("run %d found %+v, want the first run's one finding at app/Adapter.ts", run+1, found)
		}
	}
}

// A runtime keeps every directive verdict in a file the project's own program never walks for lack of a rule that
// reads other files to apply: with those rules off, the blanket, the dead name and the unknown name are each reported,
// and the file counts toward the footer's dead suppressions, as with no runtimes.
func TestARuntimeJudgesAFilesDirectivesWholeWhereNoRuleThatReadsOtherFilesApplies(test *testing.T) {
	test.Parallel()
	off := ""
	for _, registered := range registry.All() {
		if registered.ReadsOtherFiles() {
			off += `,"` + registered.Name + `":"off"`
		}
	}
	files := map[string]string{
		"source/tools/Blanket.ts": "// eslint-disable-next-line\nexport const blanket = 1;\n",
		"source/tools/Named.ts":   "// eslint-disable-next-line no-debugger\nexport const named = 1;\n",
		"source/tools/Unknown.ts": "// eslint-disable-next-line nexus/no-such-rule-anywhere\nexport const unknown = 1;\n",
	}
	run := func(runtimes string) (map[string]int, string, string) {
		test.Helper()
		root := writeRuntimesProject(test, `{"rules":{"no-debugger":"error"`+off+`}`+runtimes+`}`, files)
		output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "--no-cache")
		found := map[string]int{}
		for _, ruleName := range []string{"unused-disable", "nexus/no-such-rule-anywhere"} {
			for _, finding := range ruleFindingsIn(test, root, output, ruleName) {
				found[finding.Path]++
			}
		}
		footer, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache", "--verbose")
		return found, output, footerCount(footer)
	}
	want, _, wantFooter := run("")
	if len(want) != 3 || wantFooter != "2" {
		test.Fatalf("with no runtimes the directive findings are %v and the footer counts %q, want one in each of "+
			"the three files and 2", want, wantFooter)
	}
	const nodeRuntime = `,"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["source/tools/**"]}}`
	got, output, gotFooter := run(nodeRuntime)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		test.Errorf("under a runtime the directive findings are %v, want %v\n%s", got, want, output)
	}
	if gotFooter != wantFooter {
		test.Errorf("under a runtime the footer counts %q disable comments that silenced nothing, want %q", gotFooter,
			wantFooter)
	}
}

// deadFooter matches the footer's count of disable comments that silenced nothing.
var deadFooter = regexp.MustCompile(`(\d+) disable comments? silenced nothing`)

// footerCount is that count in a run's text output, empty when the footer says none.
func footerCount(output string) string {
	if match := deadFooter.FindStringSubmatch(output); match != nil {
		return match[1]
	}
	return ""
}

// The fixing run removes the blanket and the dead name from a file the project's own program never walks for the rules
// that read other files, as it does with no runtimes: the runtime judged the file whole, so nothing is held.
func TestAFixRemovesADirectiveFromAFileOnlyARuntimeJudges(test *testing.T) {
	test.Parallel()
	off := ""
	for _, registered := range registry.All() {
		if registered.ReadsOtherFiles() {
			off += `,"` + registered.Name + `":"off"`
		}
	}
	root := writeRuntimesProject(test, `{"rules":{"no-debugger":"error"`+off+`},`+
		`"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["source/tools/**"]}}}`,
		map[string]string{"source/tools/Blanket.ts": "// eslint-disable-next-line\nexport const blanket = 1;\n"})
	output, _ := runInProcess(test, root, nil, "--no-format", "--no-cache")
	contents, readError := os.ReadFile(filepath.Join(root, "source", "tools", "Blanket.ts"))
	if readError != nil {
		test.Fatal(readError)
	}
	if strings.Contains(string(contents), "eslint-disable") || strings.Contains(output, "alone judges") {
		test.Errorf("the blanket was held, not removed:\n%s\n%s", contents, output)
	}
}

// On a disk that folds case a runtime may spell a file as an import of it does, `value.ts` for Value.ts, and a glob of
// the settings matches one spelling. The runtime asks whether the project's own program walks the file by the spelling
// that program uses, so when an override turns every rule that reads other files off for Value.ts, the two agree that
// the runtime judges the blanket in it whole, and it is reported once.
func TestARuntimeAsksAboutAFileByTheProjectsSpellingOfIt(test *testing.T) {
	test.Parallel()
	off := ""
	for _, registered := range registry.All() {
		if registered.ReadsOtherFiles() {
			off += `"` + registered.Name + `":"off",`
		}
	}
	const casing = `,"forceConsistentCasingInFileNames":false`
	root := writeRuntimesProject(test, `{"rules":{"no-debugger":"error"},`+twoRuntimes+
		`,"overrides":[{"files":["source/shared/Value.ts"],"rules":{`+strings.TrimSuffix(off, ",")+`}}]}`,
		map[string]string{
			"tsconfig.json":          runtimesTsconfig(`"lib":["ES2022"],"types":["node"]` + casing),
			"tsconfig.web.json":      runtimesTsconfig(`"lib":["ES2021","DOM"],"types":[]` + casing),
			"source/shared/Value.ts": "// eslint-disable-next-line\nexport const value = 1;\n",
			"source/web/Page.ts":     "'use client';\nimport { value } from '../shared/value';\nexport const page = value;\n",
			"source/tools/Script.ts": "export const script = 1;\n",
		})
	if _, statError := os.Stat(filepath.Join(root, "source", "shared", "value.ts")); statError != nil {
		test.Skip("this disk tells value.ts from Value.ts, so the import names no file and there is one spelling")
	}
	output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "--no-cache")
	found := ruleFindingsIn(test, root, output, "unused-disable")
	if len(found) != 1 || !strings.EqualFold(found[0].Path, "source/shared/Value.ts") {
		test.Errorf("the unused-disable findings are %+v, want one at source/shared/Value.ts\n%s", found, output)
	}
}
