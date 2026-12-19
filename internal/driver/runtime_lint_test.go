package driver

import (
	"encoding/json"
	"os"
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

// wouldRewrite reports whether a check's output says the file named, by its base name, would be rewritten.
func wouldRewrite(output string, name string) bool {
	for line := range strings.SplitSeq(output, "\n") {
		if strings.Contains(line, "/"+name+":") && strings.Contains(line, "would rewrite") {
			return true
		}
	}
	return false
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
