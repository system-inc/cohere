package driver

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
