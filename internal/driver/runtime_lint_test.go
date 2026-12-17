package driver

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// ruleFindingsIn is every finding of ruleName in a `--json` run's output, its file relative to root.
func ruleFindingsIn(test *testing.T, root string, output string, ruleName string) []printedTypeError {
	test.Helper()
	var found []printedTypeError
	for line := range strings.SplitSeq(output, "\n") {
		if !strings.HasPrefix(line, `{"kind":"finding"`) {
			continue
		}
		var finding printedTypeError
		if decodeError := json.Unmarshal([]byte(line), &finding); decodeError != nil {
			test.Fatalf("a finding line that does not decode (%v): %s", decodeError, line)
		}
		if finding.Rule != ruleName {
			continue
		}
		if relative, relativeError := filepath.Rel(root, finding.Path); relativeError == nil {
			finding.Path = filepath.ToSlash(relative)
		}
		found = append(found, finding)
	}
	return found
}

// debuggedFunction is a function holding one debugger statement, for no-debugger to find.
const debuggedFunction = "export function debugged(): number {\n    debugger;\n    return 1;\n}\n"

// Lint follows each runtime's globals (#zbed9xx): a WebBrowser file reading `document` is linted under WebBrowser's
// DOM, where `document.title` is a string, so no-unsafe-assignment finds nothing there, while the same tree with no
// runtimes lints it under the project's own lib, which has no DOM, and `document` is any. A run that only lints builds
// the runtimes for their walks, as a run that type-checks does.
func TestAWebBrowserFileIsLintedUnderItsRuntimesGlobals(test *testing.T) {
	test.Parallel()
	const settings = `"rules":{"@typescript-eslint/no-unsafe-assignment":"error"}`
	files := map[string]string{
		"source/web/Page.ts":     "'use client';\nexport const title = document.title;\n",
		"source/tools/Script.ts": "export const script = 1;\n",
	}
	unsafeAt := func(settings string) []printedTypeError {
		test.Helper()
		root := writeRuntimesProject(test, settings, files)
		output, _ := runInProcess(test, root, nil, "--no-fix", "--lint", "--json")
		var atPage []printedTypeError
		for _, finding := range ruleFindingsIn(test, root, output, "@typescript-eslint/no-unsafe-assignment") {
			if finding.Path == "source/web/Page.ts" {
				atPage = append(atPage, finding)
			}
		}
		return atPage
	}
	if found := unsafeAt(`{` + settings + `}`); len(found) == 0 {
		test.Fatalf("with no runtimes Page.ts has no no-unsafe-assignment finding, so this proves nothing")
	}
	if found := unsafeAt(`{` + settings + `,` + twoRuntimes + `}`); len(found) != 0 {
		test.Errorf("under WebBrowser Page.ts still has %+v, linted under the project's own globals", found)
	}
}

// A lint finding in a file two runtimes load at run time is one finding naming both, in name order, as `runtimes` in
// `--json` and at the end of its line in the human view.
func TestALintFindingTwoRuntimesMakeIsOneFindingNamingBoth(test *testing.T) {
	test.Parallel()
	root := writeRuntimesProject(test, `{"rules":{"no-debugger":"error"},`+twoRuntimes+`}`, map[string]string{
		"source/shared/Value.ts": debuggedFunction,
		"source/web/Page.ts": "'use client';\nimport { debugged } from '../shared/Value';\n" +
			"export const page = debugged();\n",
		"source/tools/Script.ts": "import { debugged } from '../shared/Value';\nexport const script = debugged();\n",
	})
	output, _ := runInProcess(test, root, nil, "--no-fix", "--json")
	found := ruleFindingsIn(test, root, output, "no-debugger")
	if len(found) != 1 || found[0].Path != "source/shared/Value.ts" ||
		!slices.Equal(found[0].Runtimes, []string{"Node", "WebBrowser"}) {
		test.Fatalf("the no-debugger findings are %+v, want one at Value.ts naming Node and WebBrowser\n%s", found,
			output)
	}
	human, _ := runInProcess(test, root, nil, "--no-fix")
	var lines []string
	for line := range strings.SplitSeq(human, "\n") {
		// The finding's line, not the fix phase's line naming the rule that would rewrite the file.
		if strings.Contains(line, "Value.ts:2:5 ") && strings.Contains(line, "no-debugger") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 || !strings.HasSuffix(lines[0], " (Node, WebBrowser)") {
		test.Errorf("the human view's no-debugger lines are %q, want one ending (Node, WebBrowser)\n%s", lines, human)
	}
}

// A file a runtime reaches by a type alone is no file it loads at run time, so the base program lints it, once, and
// its finding names no runtime: naming, comment and casing rules still reach a types file every runtime imports by
// type.
func TestATypeOnlyFileIsLintedOnceByTheBase(test *testing.T) {
	test.Parallel()
	root := writeRuntimesProject(test, `{"rules":{"no-debugger":"error"},`+twoRuntimes+`}`, map[string]string{
		"source/shared/Shape.ts": "export interface Shape {\n    size: number;\n}\n" + debuggedFunction,
		"source/web/Page.ts": "'use client';\nimport type { Shape } from '../shared/Shape';\n" +
			"export const page: Shape = { size: 1 };\n",
		"source/tools/Script.ts": "import type { Shape } from '../shared/Shape';\n" +
			"export const script: Shape = { size: 2 };\n",
	})
	output, _ := runInProcess(test, root, nil, "--no-fix", "--json")
	found := ruleFindingsIn(test, root, output, "no-debugger")
	if len(found) != 1 || found[0].Path != "source/shared/Shape.ts" || found[0].Runtimes != nil {
		test.Errorf("the no-debugger findings are %+v, want one at Shape.ts naming no runtime\n%s", found, output)
	}
}

// The summary's file counts are over files, whichever program linted them: a lint-only run, which walks the base
// program's files alone, counts the files in scope, checked and types-only exactly as the same project with no
// runtimes does, a file two runtimes lint counted once.
func TestRuntimesLeaveTheLintCountsAsTheyAre(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"source/shared/Value.ts": "export const value = 1;\n",
		"source/web/Page.ts":     "'use client';\nimport { value } from '../shared/Value';\nexport const page = value;\n",
		"source/tools/Script.ts": "import { value } from '../shared/Value';\nexport const script = value;\n",
		"source/orphan/Lone.ts":  "export const lone = 1;\n",
	}
	counts := func(settings string) string {
		test.Helper()
		root := writeRuntimesProject(test, settings, files)
		output, _ := runInProcess(test, root, nil, "--no-fix", "--lint", "--json")
		lines := strings.Split(strings.TrimSpace(output), "\n")
		var summary struct {
			FilesInScope int `json:"filesInScope"`
			Checked      int `json:"checked"`
			TypesOnly    int `json:"typesOnly"`
		}
		if decodeError := json.Unmarshal([]byte(lines[len(lines)-1]), &summary); decodeError != nil {
			test.Fatalf("the summary line does not decode (%v):\n%s", decodeError, output)
		}
		if summary.FilesInScope != 4 {
			test.Errorf("%s: %d files in scope, want the 4\n%s", settings, summary.FilesInScope, output)
		}
		raw, marshalError := json.Marshal(summary)
		if marshalError != nil {
			test.Fatal(marshalError)
		}
		return string(raw)
	}
	if with, without := counts(`{`+twoRuntimes+`}`), counts(`{}`); with != without {
		test.Errorf("the lint counts with runtimes are %s, without %s", with, without)
	}
}

// suppressionDirective is the directive Value.ts holds over a line no-unsafe-assignment judges by what `config` is.
const suppressionDirective = "// eslint-disable-next-line @typescript-eslint/no-unsafe-assignment\n"

// blanketDirective silences every rule on the next line, so it is dead wherever no rule reports there, which a fix
// pass's own rules can prove, as they can't for a directive naming a rule that fixes nothing.
const blanketDirective = "// eslint-disable-next-line\n"

// writeSuppressionProject is a project where `config` is `any` under WebBrowser, whose types package declares it so
// when webConfigurationAny holds, and a typed object under Node and under the project's own tsconfig. Value.ts,
// loaded at run time by a root of each runtime, reads it under directive, which only a program where `config` is
// `any` uses, and holds a computed key no-useless-computed-key fixes. runtimes is the runtimes block, after a comma,
// or empty for none.
func writeSuppressionProject(test *testing.T, runtimes string, webConfigurationAny bool, directive string) string {
	test.Helper()
	webConfiguration := "declare const config: any;\n"
	if !webConfigurationAny {
		webConfiguration = "declare const config: { name: string };\n"
	}
	settings := `{"rules":{"@typescript-eslint/no-unsafe-assignment":"error","no-useless-computed-key":"error"}` +
		runtimes + `}`
	return writeRuntimesProject(test, settings, map[string]string{
		"tsconfig.json":      runtimesTsconfig(`"lib":["ES2022"],"types":["node","node-config"]`),
		"tsconfig.web.json":  runtimesTsconfig(`"lib":["ES2021","DOM"],"types":["web-config"]`),
		"tsconfig.node.json": runtimesTsconfig(`"lib":["ES2022"],"types":["node","node-config"]`),
		"node_modules/@types/web-config/package.json":  `{"name":"@types/web-config","types":"index.d.ts"}`,
		"node_modules/@types/web-config/index.d.ts":    webConfiguration,
		"node_modules/@types/node-config/package.json": `{"name":"@types/node-config","types":"index.d.ts"}`,
		"node_modules/@types/node-config/index.d.ts":   "declare const config: { name: string };\n",
		// The computed key is no-useless-computed-key's to fix, a repair that reads no program and so is made in a
		// file a runtime lints, and a fixing run then passes over Value.ts again and asks of its directive anew.
		"source/shared/Value.ts": directive + "export const name: string = config.name;\n" +
			"export const shape = { ['size']: 1 };\n",
		"source/web/Page.ts": "'use client';\nimport { name } from '../shared/Value';\n" +
			"export const page = name;\n",
		"source/tools/Script.ts": "import { name } from '../shared/Value';\nexport const script = name;\n",
	})
}

// A suppression is unused only if it is unused in every program that linted its file (#zbed9xx): Value.ts's directive
// keeps WebBrowser's no-unsafe-assignment finding, where `config` is `any`, and keeps nothing under Node, so it is not
// reported. With `config` typed under WebBrowser too it is dead in both, and is one finding naming both.
func TestASuppressionOneRuntimeUsesIsNotReportedUnused(test *testing.T) {
	test.Parallel()
	unused := func(webConfigurationAny bool) []printedTypeError {
		test.Helper()
		root := writeSuppressionProject(test, `,`+twoRuntimes, webConfigurationAny, suppressionDirective)
		output, _ := runInProcess(test, root, nil, "--no-fix", "--json")
		return ruleFindingsIn(test, root, output, "unused-disable")
	}
	if found := unused(false); len(found) != 1 || found[0].Path != "source/shared/Value.ts" ||
		!slices.Equal(found[0].Runtimes, []string{"Node", "WebBrowser"}) {
		test.Fatalf("with config typed everywhere the unused-disable findings are %+v, want one at Value.ts naming "+
			"Node and WebBrowser, so this proves nothing", found)
	}
	if found := unused(true); len(found) != 0 {
		test.Errorf("a directive WebBrowser uses is reported unused: %+v", found)
	}
}

// The fix phase walks under the project's own program alone, before any runtime exists, so it holds the repair of a
// directive in a file a runtime lints: Value.ts's blanket directive is dead under the project's tsconfig, where
// `config` is typed, and WebBrowser uses it, so a fixing run leaves it in place, on its first pass and on the pass
// after the computed key's fix, a repair that reads no program and so is made. The runtimes lint the fixed bytes. The
// same tree with no runtimes removes the directive.
func TestTheFixPhaseKeepsADirectiveARuntimeMayUse(test *testing.T) {
	test.Parallel()
	directiveAfterFixing := func(runtimes string) bool {
		test.Helper()
		root := writeSuppressionProject(test, runtimes, true, blanketDirective)
		output, _ := runInProcess(test, root, nil, "--no-format")
		contents, readError := os.ReadFile(filepath.Join(root, "source", "shared", "Value.ts"))
		if readError != nil {
			test.Fatal(readError)
		}
		if strings.Contains(output, "panic") {
			test.Fatalf("the run panicked:\n%s", output)
		}
		// The computed key's fix landing means the file was linted again after it, and its directive asked of anew.
		if strings.Contains(string(contents), "['size']") {
			test.Fatalf("the computed key's fix did not land, so no later pass asked of the directive:\n%s\n%s",
				contents, output)
		}
		// The runtimes are built after the fix phase, so they lint the bytes it left, where the key is fixed.
		for line := range strings.SplitSeq(output, "\n") {
			if strings.Contains(line, "Value.ts:") && strings.Contains(line, "no-useless-computed-key") {
				test.Errorf("a program linted Value.ts's bytes from before the fix: %s", line)
			}
		}
		return strings.Contains(string(contents), "eslint-disable-next-line")
	}
	if directiveAfterFixing("") {
		test.Fatalf("with no runtimes the fix left the dead directive in place, so this proves nothing")
	}
	if !directiveAfterFixing(`,` + twoRuntimes) {
		test.Errorf("the fix removed a directive WebBrowser uses")
	}
}

// runtimeLintReplayed matches a runtime's `--verbose` lint line when its slot replayed some file, its name captured.
var runtimeLintReplayed = regexp.MustCompile(`(?m)^lint under (\S+): [^\n]* files replayed from cache`)

// Two runtimes whose programs hold one file never take each other's lint verdict on it from their findings slots:
// WebBrowser is strict and Node is not, under the same lib and types, so no-unnecessary-boolean-literal-compare, which
// can't tell a nullable boolean from a plain one without strictNullChecks, says so in each file Node lints, and its
// findings at Loose.ts, which both lint, name Node alone, cold and on three warm runs in a row, each warm run's slots
// replaying. The file's fingerprint is the same in both programs, so a findings section one runtime wrote and the other
// read would hand it the wrong verdict. Each warm run edits another file, so the run cache misses and the slots answer.
// The warm runs follow a settings edit, which moves the findings key and not the types key, so they replay only if the
// run after the edit kept its findings though its slots' types were unchanged.
func TestTwoRuntimesFindingsSlotsNeverServeEachOther(test *testing.T) {
	test.Parallel()
	const sharedImport = "import { on } from '../shared/Loose';\n"
	files := map[string]string{
		"tsconfig.web.json":  runtimesTsconfigOver(`"strict":true,"lib":["ES2022"],"types":[]`, `["source"]`),
		"tsconfig.node.json": runtimesTsconfigOver(`"strict":false,"lib":["ES2022"],"types":[]`, `["source"]`),
		"source/shared/Loose.ts": "export function on(flag: boolean | undefined): boolean {\n" +
			"    return flag === true;\n}\n",
		"source/web/Page.ts":    sharedImport + "export const page = on(true);\n",
		"source/node/Script.ts": sharedImport + "export const script = on(false);\n",
		"source/orphan/Bump.ts": "export const bump = 0;\n",
	}
	const runtimes = `"runtimes":{"WebBrowser":{"configuration":"tsconfig.web.json","roots":["source/web/**"]},` +
		`"Node":{"configuration":"tsconfig.node.json","roots":["source/node/**"]}}`
	root := writeRuntimesProject(
		test,
		`{"rules":{"@typescript-eslint/no-unnecessary-boolean-literal-compare":"error"},`+runtimes+`}`,
		files,
	)
	assertions := func(output string) []printedTypeError {
		test.Helper()
		var atLoose []printedTypeError
		for _, finding := range ruleFindingsIn(
			test,
			root,
			output,
			"@typescript-eslint/no-unnecessary-boolean-literal-compare",
		) {
			if finding.Path == "source/shared/Loose.ts" {
				atLoose = append(atLoose, finding)
			}
		}
		return atLoose
	}
	cold, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "--no-cache")
	want := assertions(cold)
	if len(want) == 0 || slices.ContainsFunc(want, func(finding printedTypeError) bool {
		return !slices.Equal(finding.Runtimes, []string{"Node"})
	}) {
		test.Fatalf("the cold run's findings at Loose.ts are %+v, want some, each naming Node alone, so this proves "+
			"nothing\n%s", want, cold)
	}
	runCohereInProcess(test, root, "--no-fix", "--no-format")
	// A settings edit moves every findings key and no types key, so the run after it walks every file again and must
	// keep what it found, though its slots' types and shapes are unchanged.
	writeTree(test, root, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(
		`{"rules":{"@typescript-eslint/no-unnecessary-boolean-literal-compare":"error","no-debugger":"error"},` +
			runtimes + `}`,
	)})
	runCohereInProcess(test, root, "--no-fix", "--no-format")
	for warmRun := range 3 {
		writeTree(test, root, map[string]string{"source/orphan/Bump.ts": fmt.Sprintf("export const bump = %d;\n",
			warmRun+1)})
		verbose, _ := runCohereInProcess(test, root, "--no-fix", "--no-format")
		if strings.HasPrefix(verbose, "cached: ") {
			test.Fatalf("warm run %d replayed the run whole, so its slots answered nothing\n%s", warmRun+1, verbose)
		}
		var replayed []string
		for _, match := range runtimeLintReplayed.FindAllStringSubmatch(verbose, -1) {
			replayed = append(replayed, match[1])
		}
		if !slices.Equal(replayed, []string{"Node", "WebBrowser"}) {
			test.Fatalf("warm run %d: the slots replayed for %v, want both runtimes, or this proves nothing\n%s",
				warmRun+1, replayed, verbose)
		}
		lines := typeErrorLine.FindAllString(verbose, -1)
		var assertionLines []string
		for line := range strings.SplitSeq(verbose, "\n") {
			if strings.Contains(line, "Loose.ts:") && strings.Contains(line, "no-unnecessary-boolean-literal-compare") {
				assertionLines = append(assertionLines, line)
			}
		}
		if len(lines) != 0 || len(assertionLines) != len(want) || slices.ContainsFunc(assertionLines,
			func(line string) bool { return !strings.HasSuffix(line, " (Node)") }) {
			test.Errorf("warm run %d: Loose.ts's findings are %q, want the cold run's %d, each naming Node alone\n%s",
				warmRun+1, assertionLines, len(want), verbose)
		}
	}
}

// A dynamic import a runtime's program can't resolve, `import(name)`, leaves what it loads unread, so the runtime was
// not read whole: `--json` names it among the summary's gaps, with the runtime, the file, where and its argument, and
// the human footer counts it. It is a gap, not a failure, so the run ends as it would without it.
func TestAnUnreadDynamicImportIsANamedGap(test *testing.T) {
	test.Parallel()
	root := writeRuntimesProject(test, `{`+twoRuntimes+`}`, map[string]string{
		"source/web/Page.ts": "'use client';\nexport async function load(name: string): Promise<unknown> {\n" +
			"    return import(name);\n}\n",
		"source/tools/Script.ts": "export const script = 1;\n",
	})
	output, _ := runInProcess(test, root, nil, "--no-fix", "--json")
	lines := strings.Split(strings.TrimSpace(output), "\n")
	var summary struct {
		Gaps struct {
			RuntimeUnreadImports []runtimeUnreadImport `json:"runtimeUnreadImports"`
		} `json:"gaps"`
	}
	if decodeError := json.Unmarshal([]byte(lines[len(lines)-1]), &summary); decodeError != nil {
		test.Fatalf("the summary line does not decode (%v):\n%s", decodeError, output)
	}
	want := []runtimeUnreadImport{{
		Runtime:   "WebBrowser",
		Path:      filepath.Join(root, "source", "web", "Page.ts"),
		Line:      3,
		Column:    12,
		Specifier: "name",
	}}
	if got := summary.Gaps.RuntimeUnreadImports; !slices.Equal(got, want) {
		test.Errorf("the unread imports are %+v, want %+v\n%s", got, want, output)
	}
	human, _ := runInProcess(test, root, nil, "--no-fix")
	humanLines := strings.Split(strings.TrimSpace(human), "\n")
	if footer := humanLines[len(humanLines)-1]; !strings.Contains(footer, "⚠ 1 dynamic import not read") {
		test.Errorf("the footer %q does not count the unread import\n%s", footer, human)
	}
}

// An export a runtime's program refers to is used, though the project's own program resolves the import elsewhere:
// `#shared` maps to Node.ts under the project's tsconfig and to Web.ts under WebBrowser's, so Page.ts's import uses
// Web.ts's value only under WebBrowser. With the runtimes the unused report leaves Web.ts out; with none it names it.
func TestTheUnusedReportCountsAnExportARuntimeImports(test *testing.T) {
	test.Parallel()
	paths := func(target string) string {
		return `"paths":{"#shared":["./source/shared/` + target + `"]}`
	}
	unusedReportNamesWeb := func(settings string) bool {
		test.Helper()
		root := writeRuntimesProject(test, settings, map[string]string{
			"tsconfig.json":          runtimesTsconfig(`"lib":["ES2022"],"types":["node"],` + paths("Node.ts")),
			"tsconfig.web.json":      runtimesTsconfig(`"lib":["ES2021","DOM"],"types":[],` + paths("Web.ts")),
			"tsconfig.node.json":     runtimesTsconfig(`"lib":["ES2022"],"types":["node"],` + paths("Node.ts")),
			"source/shared/Node.ts":  "export const value = 'node';\n",
			"source/shared/Web.ts":   "export const value = 'web';\n",
			"source/web/Page.ts":     "'use client';\nimport { value } from '#shared';\nexport const page = value;\n",
			"source/tools/Script.ts": "import { value } from '#shared';\nexport const script = value;\n",
		})
		output, _ := runInProcess(test, root, nil, "--no-fix", "--types", "--unused")
		if !strings.Contains(output, "unused: a report") {
			test.Fatalf("the run printed no unused report\n%s", output)
		}
		return strings.Contains(output, filepath.Join("source", "shared", "Web.ts")+" \u2014")
	}
	if !unusedReportNamesWeb(`{}`) {
		test.Fatalf("with no runtimes the unused report does not name Web.ts, so this proves nothing")
	}
	if unusedReportNamesWeb(`{` + twoRuntimes + `}`) {
		test.Errorf("the unused report names Web.ts, whose value WebBrowser imports")
	}
}

// writeSharedPathsProject is the review's pB fixture: `#shared` maps to Node.ts under the project's tsconfig and to
// Web.ts under WebBrowser's, each file holding suppressionDirective over `config.name`, which is typed under the
// project's own types and `any` under WebBrowser's. Page.ts, a WebBrowser root, imports `#shared`, so WebBrowser
// lints Web.ts and the project's own program lints Node.ts.
func writeSharedPathsProject(test *testing.T) string {
	test.Helper()
	paths := func(target string) string {
		return `"paths":{"#shared":["./source/shared/` + target + `"]}`
	}
	directed := suppressionDirective + "export const value: string = config.name;\n"
	return writeRuntimesProject(test, `{"rules":{"@typescript-eslint/no-unsafe-assignment":"error"},`+twoRuntimes+`}`,
		map[string]string{
			"tsconfig.json":      runtimesTsconfig(`"lib":["ES2022"],"types":["node-config"],` + paths("Node.ts")),
			"tsconfig.node.json": runtimesTsconfig(`"lib":["ES2022"],"types":["node-config"],` + paths("Node.ts")),
			"tsconfig.web.json":  runtimesTsconfig(`"lib":["ES2021","DOM"],"types":["web-config"],` + paths("Web.ts")),
			"node_modules/@types/web-config/package.json":  `{"name":"@types/web-config","types":"index.d.ts"}`,
			"node_modules/@types/web-config/index.d.ts":    "declare const config: any;\n",
			"node_modules/@types/node-config/package.json": `{"name":"@types/node-config","types":"index.d.ts"}`,
			"node_modules/@types/node-config/index.d.ts":   "declare const config: { name: string };\n",
			"source/shared/Node.ts":                        directed,
			"source/shared/Web.ts":                         directed,
			"source/web/Page.ts": "'use client';\nimport { value } from '#shared';\n" +
				"export const page = value;\n",
			"source/tools/Script.ts": "export const script = 1;\n",
		})
}

// wouldRewrite reports whether a check's output says the file named, by its base name, would be rewritten.
func wouldRewrite(output string, name string) bool {
	for line := range strings.SplitSeq(output, "\n") {
		if strings.Contains(line, "/"+name+":") && strings.Contains(line, "would rewrite") {
			return true
		}
	}
	return false
}

// The fix phase holds the repair of a directive in a file only a runtime's own resolution reaches (review M1): the
// project's program reaches Node.ts through `#shared`, and WebBrowser reaches Web.ts, whose directive the project's
// program finds dead and WebBrowser uses. A check names no change to Web.ts, and a fixing run keeps its directive and
// fails on nothing there. Node.ts is the project's own program's alone, so its dead directive is still removed.
func TestTheFixPhaseKeepsADirectiveOnlyARuntimesPathsReach(test *testing.T) {
	test.Parallel()
	root := writeSharedPathsProject(test)
	check, _ := runInProcess(test, root, nil, "--no-fix", "--no-format")
	if wouldRewrite(check, "Web.ts") {
		test.Errorf("the check would rewrite Web.ts, whose directive WebBrowser uses\n%s", check)
	}
	fixing, _ := runInProcess(test, root, nil, "--no-format")
	read := func(name string) string {
		test.Helper()
		contents, readError := os.ReadFile(filepath.Join(root, "source", "shared", name))
		if readError != nil {
			test.Fatal(readError)
		}
		return string(contents)
	}
	if !strings.HasPrefix(read("Web.ts"), suppressionDirective) {
		test.Errorf("the fix removed Web.ts's directive, which WebBrowser uses:\n%s\n%s", read("Web.ts"), fixing)
	}
	for line := range strings.SplitSeq(fixing, "\n") {
		if strings.Contains(line, "Web.ts:") && strings.Contains(line, "no-unsafe-assignment") {
			test.Errorf("the fixing run reports the finding Web.ts's directive suppressed: %s", line)
		}
	}
	if strings.Contains(read("Node.ts"), "eslint-disable") {
		test.Errorf("Node.ts's directive, dead in the one program that lints it, was kept:\n%s\n%s", read("Node.ts"),
			fixing)
	}
}

// The fix phase leaves a repair from a rule that reads the program in a file a runtime lints (review M2): under the
// project's tsconfig `config.flag` is a boolean, so no-unnecessary-boolean-literal-compare would drop `=== true`, and
// under WebBrowser's it may be undefined, where the comparison is needed and the rewrite fails to type-check. A check
// names no change, and a fixing run leaves Value.ts as it is and reports no type error. With no runtimes the repair is
// made, as before.
func TestTheFixPhaseLeavesARepairOnlyTheProjectsProgramWants(test *testing.T) {
	test.Parallel()
	const original = "export const on: boolean = config.flag === true;\n"
	write := func(runtimes string) string {
		test.Helper()
		return writeRuntimesProject(test,
			`{"rules":{"@typescript-eslint/no-unnecessary-boolean-literal-compare":"error"}`+runtimes+`}`,
			map[string]string{
				"tsconfig.json":      runtimesTsconfig(`"lib":["ES2022"],"types":["node-config"]`),
				"tsconfig.node.json": runtimesTsconfig(`"lib":["ES2022"],"types":["node-config"]`),
				"tsconfig.web.json":  runtimesTsconfig(`"lib":["ES2021","DOM"],"types":["web-config"]`),
				"node_modules/@types/node-config/package.json": `{"name":"@types/node-config","types":"index.d.ts"}`,
				"node_modules/@types/node-config/index.d.ts":   "declare const config: { flag: boolean };\n",
				"node_modules/@types/web-config/package.json":  `{"name":"@types/web-config","types":"index.d.ts"}`,
				"node_modules/@types/web-config/index.d.ts":    "declare const config: { flag: boolean | undefined };\n",
				"source/shared/Value.ts":                       original,
				"source/web/Page.ts": "'use client';\nimport { on } from '../shared/Value';\n" +
					"export const page = on;\n",
				"source/tools/Script.ts": "export const script = 1;\n",
			})
	}
	valueOf := func(root string) string {
		test.Helper()
		contents, readError := os.ReadFile(filepath.Join(root, "source", "shared", "Value.ts"))
		if readError != nil {
			test.Fatal(readError)
		}
		return string(contents)
	}
	without := write("")
	runInProcess(test, without, nil, "--no-format")
	if valueOf(without) == original {
		test.Fatalf("with no runtimes the repair was not made, so this proves nothing")
	}

	root := write(`,` + twoRuntimes)
	check, _ := runInProcess(test, root, nil, "--no-fix", "--no-format")
	if wouldRewrite(check, "Value.ts") {
		test.Errorf("the check would rewrite Value.ts, whose repair WebBrowser refuses\n%s", check)
	}
	fixing, _ := runInProcess(test, root, nil, "--no-format")
	if got := valueOf(root); got != original || strings.Contains(fixing, "TS2322") {
		test.Errorf("Value.ts is now %q, want it as it was, and no type error\n%s", got, fixing)
	}
}

// A rule that skips every file, every one of which a runtime lints, is said to whichever way the project's own program
// walked (review M3): under Node, which is not strict, no-useless-default-assignment skips each file for want of
// strictNullChecks. The base walk is reused from the fix phase without --timing and walks afresh, over no file, with
// it, and the summary counts the skip in both.
func TestARuleSkippingEveryFileARuntimeLintsIsCounted(test *testing.T) {
	test.Parallel()
	root := writeRuntimesProject(test,
		`{"rules":{"@typescript-eslint/no-useless-default-assignment":"error","prefer-const":"error"},`+
			`"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["source/tools/**"]}}}`,
		map[string]string{
			"tsconfig.json": runtimesTsconfig(`"lib":["ES2022"],"types":[]`),
			"tsconfig.node.json": runtimesTsconfigOver(`"strict":false,"lib":["ES2022"],"types":[]`,
				`["source"]`),
			"source/tools/Script.ts": "export function greet(name: string = 'world'): string {\n    return name;\n}\n",
			"source/tools/Other.ts":  "export const other = 1;\n",
		})
	skipping := func(arguments ...string) int {
		test.Helper()
		output, _ := runInProcess(test, root, nil, append([]string{"--no-fix", "--no-format", "--json"},
			arguments...)...)
		lines := strings.Split(strings.TrimSpace(output), "\n")
		var summary struct {
			Gaps struct {
				RulesSkippingEverything int `json:"rulesSkippingEverything"`
			} `json:"gaps"`
		}
		if decodeError := json.Unmarshal([]byte(lines[len(lines)-1]), &summary); decodeError != nil {
			test.Fatalf("the summary line does not decode (%v):\n%s", decodeError, output)
		}
		return summary.Gaps.RulesSkippingEverything
	}
	if reused := skipping(); reused != 1 {
		test.Fatalf("with the fix walk reused %d rules skip every file, want 1, so this proves nothing", reused)
	}
	if fresh := skipping("--timing"); fresh != 1 {
		test.Errorf("with the base walked afresh %d rules skip every file, want 1", fresh)
	}
}

// A file a runtime lints under another spelling of its name is still the runtime's alone (review S2): on a disk that
// folds case, Page.ts imports `../shared/value`, so WebBrowser's program names Value.ts `value.ts`, and the project's
// own program, which names it `Value.ts`, must not lint it again. One no-debugger finding, naming WebBrowser.
func TestAFileARuntimeSpellsAnotherWayIsLintedOnce(test *testing.T) {
	test.Parallel()
	const casing = `,"forceConsistentCasingInFileNames":false`
	root := writeRuntimesProject(test, `{"rules":{"no-debugger":"error"},`+twoRuntimes+`}`, map[string]string{
		"tsconfig.json":          runtimesTsconfig(`"lib":["ES2022"],"types":["node"]` + casing),
		"tsconfig.web.json":      runtimesTsconfig(`"lib":["ES2021","DOM"],"types":[]` + casing),
		"source/shared/Value.ts": debuggedFunction,
		"source/web/Page.ts": "'use client';\nimport { debugged } from '../shared/value';\n" +
			"export const page = debugged();\n",
		"source/tools/Script.ts": "export const script = 1;\n",
	})
	if _, statError := os.Stat(filepath.Join(root, "source", "shared", "value.ts")); statError != nil {
		test.Skip("this disk tells value.ts from Value.ts, so the import names no file and there is one spelling")
	}
	output, _ := runInProcess(test, root, nil, "--no-fix", "--json")
	found := ruleFindingsIn(test, root, output, "no-debugger")
	if len(found) != 1 || !slices.Equal(found[0].Runtimes, []string{"WebBrowser"}) {
		test.Errorf("the no-debugger findings are %+v, want one naming WebBrowser\n%s", found, output)
	}
}

// A fix phase's later pass holds the repair of a directive in a file a runtime lints too (review S3): its rules are
// those that run without a checker, and nexus/import-no-node-builtin is one, reading `paths`, which WebBrowser's
// tsconfig maps `@nexus/*` by and the project's doesn't. So the project's program finds Value.ts's directive dead, and
// WebBrowser, whose root imports nexus, needs it. The computed key's repair, which reads no program, makes the later
// pass; the directive stays and the run is clean. With no runtimes the directive is removed.
func TestAFixPhasesLaterPassKeepsADirectiveARuntimeMayUse(test *testing.T) {
	test.Parallel()
	const directive = "// eslint-disable-next-line nexus/import-no-node-builtin -- web reaches Node through nexus\n"
	write := func(runtimes string) string {
		test.Helper()
		return writeRuntimesProject(test,
			`{"rules":{"nexus/import-no-node-builtin":"error","no-useless-computed-key":"error"}`+runtimes+`}`,
			map[string]string{
				"tsconfig.json":      runtimesTsconfig(`"lib":["ES2022"],"types":["node","nexus-shim"]`),
				"tsconfig.node.json": runtimesTsconfig(`"lib":["ES2022"],"types":["node","nexus-shim"]`),
				"tsconfig.web.json": runtimesTsconfig(`"lib":["ES2021","DOM"],"types":["node"],` +
					`"paths":{"@nexus/*":["./nexus/*"]}`),
				"node_modules/@types/nexus-shim/package.json": `{"name":"@types/nexus-shim","types":"index.d.ts"}`,
				"node_modules/@types/nexus-shim/index.d.ts": "declare module \"@nexus/source/file-system/File\" {\n" +
					"    export class File {}\n}\n",
				"nexus/source/file-system/File.ts": "export class File {}\n",
				"source/shared/Value.ts": directive + "import { readFileSync } from 'node:fs';\n" +
					"export const read = readFileSync;\nexport const shape = { ['size']: 1 };\n",
				"source/web/Page.ts": "'use client';\nimport { File } from '@nexus/source/file-system/File';\n" +
					"import { read } from '../shared/Value';\nexport const page = [File, read];\n",
				"source/tools/Script.ts": "export const script = 1;\n",
			})
	}
	fix := func(root string) (string, string) {
		test.Helper()
		output, _ := runInProcess(test, root, nil, "--no-format")
		contents, readError := os.ReadFile(filepath.Join(root, "source", "shared", "Value.ts"))
		if readError != nil {
			test.Fatal(readError)
		}
		if strings.Contains(string(contents), "['size']") {
			test.Fatalf("the computed key's repair did not land, so no later pass asked of the directive:\n%s\n%s",
				contents, output)
		}
		return string(contents), output
	}
	if without, output := fix(write("")); strings.Contains(without, "eslint-disable") {
		test.Fatalf("with no runtimes the dead directive was kept, so this proves nothing:\n%s\n%s", without, output)
	}
	with, output := fix(write(`,` + twoRuntimes))
	if !strings.HasPrefix(with, directive) || strings.Contains(output, "nexus/import-no-node-builtin") &&
		strings.Contains(output, "(WebBrowser)") {
		test.Errorf("the later pass removed the directive WebBrowser uses:\n%s\n%s", with, output)
	}
}

// A directive every program finds dead, in a file the runtimes lint, is removed (review 1246 delta-2 D2, pC's s5b):
// both runtimes load Value.ts at run time, and under each `config` is typed, so the no-unsafe-assignment directive
// suppresses nothing anywhere. The fix phase asks both, each finds it dead alike, and the removal lands: the check
// names Value.ts, the fixing run removes the directive, and the run ends clean.
func TestADirectiveEveryRuntimeFindsDeadIsRemoved(test *testing.T) {
	test.Parallel()
	const directive = "// eslint-disable-next-line @typescript-eslint/no-unsafe-assignment -- web config\n"
	typed := "declare const config: { name: string };\n"
	root := writeRuntimesProject(test,
		`{"rules":{"@typescript-eslint/no-unsafe-assignment":"error","no-debugger":"error"},`+twoRuntimes+`}`,
		map[string]string{
			"tsconfig.json":      runtimesTsconfig(`"lib":["ES2022"],"types":["node-config"]`),
			"tsconfig.node.json": runtimesTsconfig(`"lib":["ES2022"],"types":["node-config"]`),
			"tsconfig.web.json":  runtimesTsconfig(`"lib":["ES2021","DOM"],"types":["web-config"]`),
			"node_modules/@types/node-config/package.json": `{"name":"@types/node-config","types":"index.d.ts"}`,
			"node_modules/@types/node-config/index.d.ts":   typed,
			"node_modules/@types/web-config/package.json":  `{"name":"@types/web-config","types":"index.d.ts"}`,
			"node_modules/@types/web-config/index.d.ts":    typed,
			"source/shared/Value.ts":                       directive + "export const name: string = config.name;\n",
			"source/web/Page.ts": "'use client';\nimport { name } from '../shared/Value';\n" +
				"export const page = name;\n",
			"source/tools/Script.ts": "import { name } from '../shared/Value';\nexport const script = name;\n",
		})
	check, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache")
	if !wouldRewrite(check, "Value.ts") {
		test.Errorf("the check does not name Value.ts, whose directive every program finds dead\n%s", check)
	}
	fixing, fixingCode := runInProcess(test, root, nil, "--no-format")
	contents, readError := os.ReadFile(filepath.Join(root, "source", "shared", "Value.ts"))
	if readError != nil {
		test.Fatal(readError)
	}
	if strings.Contains(string(contents), "eslint-disable") || fixingCode != 0 {
		test.Errorf("after fixing, exit %d and Value.ts is:\n%s\n%s", fixingCode, contents, fixing)
	}
}
