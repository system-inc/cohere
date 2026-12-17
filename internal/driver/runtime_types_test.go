package driver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// runtimesTsconfig is a tsconfig of the runtimes fixture with options added to what every one of them sets:
// verbatimModuleSyntax among it, which a program built from roots needs.
func runtimesTsconfig(options string) string {
	return `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
		`"moduleResolution":"bundler","verbatimModuleSyntax":true,` + options + `},"include":["source"]}`
}

// twoRuntimes is a runtimes block of two: WebBrowser, rooted in every file that opens with `use client` and checked
// with the DOM's globals and an ES2021 lib and no Node types, and Node, rooted in source/tools and checked with
// Node's types, as the project's own tsconfig is.
const twoRuntimes = `"runtimes":{` +
	`"WebBrowser":{"configuration":"tsconfig.web.json","roots":[{"directive":"use client"}]},` +
	`"Node":{"configuration":"tsconfig.node.json","roots":["source/tools/**"]}}`

// writeRuntimesProject writes a project whose settings are settings, a JSON object's source, and whose files are
// files over the fixture's tsconfigs and its stub of Node's types, which declares `node:fs` alone.
func writeRuntimesProject(test *testing.T, settings string, files map[string]string) string {
	test.Helper()
	root := test.TempDir()
	tree := map[string]string{
		"tsconfig.json":                         runtimesTsconfig(`"lib":["ES2022"],"types":["node"]`),
		"tsconfig.web.json":                     runtimesTsconfig(`"lib":["ES2021","DOM"],"types":[]`),
		"tsconfig.node.json":                    runtimesTsconfig(`"lib":["ES2022"],"types":["node"]`),
		"node_modules/@types/node/package.json": `{"name":"@types/node","types":"index.d.ts"}`,
		"node_modules/@types/node/index.d.ts": "declare module \"node:fs\" {\n" +
			"    export function readFileSync(path: string): string;\n}\n",
		"package.json": `{"name":"fixture","private":true,"type":"module"}`,
		".gitignore":   ".cache/\nnode_modules/\n",
		"Cohere.ts":    settings_fixture.CohereTypeScript(settings),
	}
	for name, contents := range files {
		tree[name] = contents
	}
	writeTree(test, root, tree)
	return root
}

// printedTypeError is a type error as `--json` prints it, with the file relative to the project.
type printedTypeError struct {
	Path     string   `json:"path"`
	Rule     string   `json:"rule"`
	Message  string   `json:"message"`
	Runtimes []string `json:"runtimes"`
}

// typeErrorsIn is every type error in a `--json` run's output, its file relative to root.
func typeErrorsIn(test *testing.T, root string, output string) []printedTypeError {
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
		if !strings.HasPrefix(finding.Rule, "TS") {
			continue
		}
		if relative, relativeError := filepath.Rel(root, finding.Path); relativeError == nil {
			finding.Path = filepath.ToSlash(relative)
		}
		found = append(found, finding)
	}
	return found
}

// runTypeCheckOnly runs only the type check over the project at root, writing nothing, and returns its `--json` type
// errors and its output.
func runTypeCheckOnly(test *testing.T, root string) ([]printedTypeError, string) {
	test.Helper()
	output, _ := runInProcess(test, root, nil, "--no-fix", "--types", "--json")
	return typeErrorsIn(test, root, output), output
}

// A WebBrowser root that imports `node:fs` is a type error naming WebBrowser, whose program has no Node types, while
// the Node runtime's root importing the same module is clean, and so is the project with no runtimes, whose own
// tsconfig has them (#zbed9xx). The compiler's word for a `node:` module it has no types for is TS2591, its TS2307
// with the advice to install them.
func TestAWebBrowserRootImportingNodeFsIsATypeErrorUnderWebBrowser(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"source/web/Page.ts": "'use client';\nimport { readFileSync } from 'node:fs';\n" +
			"export const page = readFileSync('page');\n",
		"source/tools/Script.ts": "import { readFileSync } from 'node:fs';\nexport const script = readFileSync('script');\n",
	}
	root := writeRuntimesProject(test, `{`+twoRuntimes+`}`, files)
	found, output := runTypeCheckOnly(test, root)
	if len(found) != 1 || found[0].Rule != "TS2591" || found[0].Path != "source/web/Page.ts" ||
		!slices.Equal(found[0].Runtimes, []string{"WebBrowser"}) {
		test.Fatalf("the type errors are %+v, want one TS2591 at source/web/Page.ts naming WebBrowser\n%s",
			found, output)
	}

	unruled := writeRuntimesProject(test, `{}`, files)
	if found, output := runTypeCheckOnly(test, unruled); len(found) != 0 {
		test.Errorf("the project with no runtimes has type errors %+v\n%s", found, output)
	}
}

// One type error in a file two runtimes load at run time is one finding naming both, in name order, as `runtimes` in
// `--json` and at the end of its line in the human view.
func TestATypeErrorTwoRuntimesFindIsOneFindingNamingBoth(test *testing.T) {
	test.Parallel()
	root := writeRuntimesProject(test, `{`+twoRuntimes+`}`, map[string]string{
		"source/shared/Value.ts": "export const value: number = 'one';\n",
		"source/web/Page.ts":     "'use client';\nimport { value } from '../shared/Value';\nexport const page = value;\n",
		"source/tools/Script.ts": "import { value } from '../shared/Value';\nexport const script = value;\n",
	})
	found, output := runTypeCheckOnly(test, root)
	if len(found) != 1 || found[0].Rule != "TS2322" || found[0].Path != "source/shared/Value.ts" ||
		!slices.Equal(found[0].Runtimes, []string{"Node", "WebBrowser"}) {
		test.Fatalf("the type errors are %+v, want one TS2322 at source/shared/Value.ts naming Node and WebBrowser\n%s",
			found, output)
	}

	human, _ := runInProcess(test, root, nil, "--no-fix", "--types")
	var lines []string
	for line := range strings.SplitSeq(human, "\n") {
		if strings.Contains(line, "TS2322") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 || !strings.HasSuffix(lines[0], " (Node, WebBrowser)") {
		test.Errorf("the human view's TS2322 lines are %q, want one ending (Node, WebBrowser)\n%s", lines, human)
	}
}

// A file a runtime reaches by a type alone is one its program holds, so that runtime reports its declaration error,
// and the project's own program, which leaves every file a runtime holds to it, does not. A file no runtime holds is
// the project's own program's, and its type error names no runtime.
func TestEachTypeErrorIsReportedByTheProgramsThatHoldItsFile(test *testing.T) {
	test.Parallel()
	root := writeRuntimesProject(test, `{`+twoRuntimes+`}`, map[string]string{
		"source/shared/Shape.ts": "export interface Shape {\n    size: Missing;\n}\n",
		"source/web/Page.ts": "'use client';\nimport type { Shape } from '../shared/Shape';\n" +
			"export const page: Shape | undefined = undefined;\n",
		"source/tools/Script.ts": "export const script = 1;\n",
		"source/orphan/Lone.ts":  "export const lone: number = 'lone';\n",
	})
	found, output := runTypeCheckOnly(test, root)
	byPath := map[string]printedTypeError{}
	for _, finding := range found {
		byPath[finding.Path] = finding
	}
	if shape, isFound := byPath["source/shared/Shape.ts"]; !isFound || shape.Rule != "TS2304" ||
		!slices.Equal(shape.Runtimes, []string{"WebBrowser"}) {
		test.Errorf("Shape.ts's type error is %+v, want TS2304 naming WebBrowser\n%s", shape, output)
	}
	if lone, isFound := byPath["source/orphan/Lone.ts"]; !isFound || lone.Rule != "TS2322" || lone.Runtimes != nil {
		test.Errorf("Lone.ts's type error is %+v, want TS2322 naming no runtime\n%s", lone, output)
	}
	if len(found) != 2 {
		test.Errorf("the type errors are %+v, want the two\n%s", found, output)
	}
}

// A fix the project's own program accepts and a runtime's does not is that runtime's type error: the runtimes are
// built after the fix phase, from the bytes the fixes left. prefer-object-has-own writes Object.hasOwn, which the
// project's ES2022 lib declares and WebBrowser's ES2021 one does not.
func TestABaseFixThatBreaksUnderARuntimeIsThatRuntimesTypeError(test *testing.T) {
	test.Parallel()
	root := writeRuntimesProject(test, `{"rules":{"prefer-object-has-own":"error"},`+twoRuntimes+`}`,
		map[string]string{
			"source/web/Page.ts": "'use client';\n" +
				"export const owned = Object.prototype.hasOwnProperty.call({ a: 1 }, 'a');\n",
			"source/tools/Script.ts": "export const script = 1;\n",
		})
	output, _ := runInProcess(test, root, nil, "--no-format", "--json")
	page, readError := os.ReadFile(filepath.Join(root, "source/web/Page.ts"))
	if readError != nil {
		test.Fatal(readError)
	}
	if !strings.Contains(string(page), "Object.hasOwn(") {
		test.Fatalf("the fix did not land, so this proves nothing; Page.ts is:\n%s\n%s", page, output)
	}
	found := typeErrorsIn(test, root, output)
	if len(found) != 1 || found[0].Rule != "TS2550" || found[0].Path != "source/web/Page.ts" ||
		!slices.Equal(found[0].Runtimes, []string{"WebBrowser"}) {
		test.Errorf("the type errors are %+v, want one TS2550 at source/web/Page.ts naming WebBrowser\n%s",
			found, output)
	}
}

// A runtime whose roots match no file is refused by name, and so is one whose roots match only files a plain ignore
// matched, since nothing checks those. A run naming one file is not refused for a runtime no root of which is in its
// scope: roots are read over the whole program.
func TestARuntimeWithNoRootIsRefused(test *testing.T) {
	test.Parallel()
	refused := func(name string, settings string) {
		test.Helper()
		root := writeRuntimesProject(test, settings, map[string]string{
			"source/ignored/Thing.ts": "export const thing = 1;\n",
			"source/tools/Script.ts":  "export const script = 1;\n",
		})
		output, code := runInProcess(test, root, nil, "--no-fix", "--types")
		if code != 1 || !strings.Contains(output, `"runtimes.WebBrowser.roots"`) ||
			!strings.Contains(output, "checks nothing") {
			test.Errorf("%s: exit %d, want 1 with the refusal naming runtimes.WebBrowser.roots\n%s", name, code, output)
		}
	}
	refused("no file", `{"runtimes":{"WebBrowser":{"configuration":"tsconfig.web.json",`+
		`"roots":["source/nowhere/**"]}}}`)
	refused("only ignored files", `{"ignorePatterns":["source/ignored/**"],"runtimes":{"WebBrowser":`+
		`{"configuration":"tsconfig.web.json","roots":["source/ignored/**"]}}}`)

	root := writeRuntimesProject(test, `{`+twoRuntimes+`}`, map[string]string{
		"source/web/Page.ts":     "'use client';\nexport const page = 1;\n",
		"source/tools/Script.ts": "export const script = 1;\n",
		"source/orphan/Lone.ts":  "export const lone = 1;\n",
	})
	if output, code := runInProcess(test, root, nil, "--no-fix", "--types", "source/orphan/Lone.ts"); code != 0 {
		test.Errorf("a run naming a file no root is: exit %d, want 0\n%s", code, output)
	}
}

// The summary's file counts are over files, not programs: a project with runtimes, one of its files held by both,
// counts what the same project with none counts.
func TestRuntimesLeaveTheFileCountsAsTheyAre(test *testing.T) {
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
		_, output := runTypeCheckOnly(test, root)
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
		test.Errorf("the counts with runtimes are %s, without %s", with, without)
	}
}
