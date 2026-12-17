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

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// runtimesTsconfig is a strict tsconfig of the runtimes fixture, including source/, with options added to what every
// one of them sets (runtimesTsconfigOver).
func runtimesTsconfig(options string) string {
	return runtimesTsconfigOver(`"strict":true,`+options, `["source"]`)
}

// runtimesTsconfigOver is a tsconfig of the runtimes fixture including include, a JSON list, with options added to
// what every one of them sets: verbatimModuleSyntax among it, which a program built from roots needs.
func runtimesTsconfigOver(options string, include string) string {
	return `{"compilerOptions":{"noEmit":true,"target":"es2022","module":"esnext",` +
		`"moduleResolution":"bundler","verbatimModuleSyntax":true,` + options + `},"include":` + include + `}`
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

// A fix the project's own program accepts and a runtime's does not is never made in a file that runtime lints (review
// 1246 M2): prefer-object-has-own would write Object.hasOwn, which the project's ES2022 lib declares and WebBrowser's
// ES2021 one does not, so Page.ts keeps its call and no type error follows. The fix phase holds the repair of every
// rule that reads the program in the files a runtime lints, since the project's program alone judged it.
func TestABaseFixThatWouldBreakUnderARuntimeIsHeld(test *testing.T) {
	test.Parallel()
	const call = "export const owned = Object.prototype.hasOwnProperty.call({ a: 1 }, 'a');\n"
	root := writeRuntimesProject(test, `{"rules":{"prefer-object-has-own":"error"},`+twoRuntimes+`}`,
		map[string]string{
			"source/web/Page.ts":     "'use client';\n" + call,
			"source/tools/Script.ts": "export const script = 1;\n",
		})
	output, _ := runInProcess(test, root, nil, "--no-format", "--json")
	page, readError := os.ReadFile(filepath.Join(root, "source/web/Page.ts"))
	if readError != nil {
		test.Fatal(readError)
	}
	if !strings.Contains(string(page), call) {
		test.Errorf("the fix rewrote Page.ts, which WebBrowser lints:\n%s\n%s", page, output)
	}
	if found := typeErrorsIn(test, root, output); len(found) != 0 {
		test.Errorf("the type errors are %+v, want none\n%s", found, output)
	}
}

// A program-reading repair is held in a file a runtime type-checks and does not lint too (#zbed9xx): Page.ts imports
// Shape.ts for a type alone, so WebBrowser's program holds Shape.ts and its lint never walks it. prefer-object-has-own
// would write Object.hasOwn there, which WebBrowser's ES2021 lib does not declare, so Shape.ts keeps its call, the
// project's own program still reports the finding, and no type error follows. A repair that reads no program,
// no-useless-computed-key's, still lands.
func TestABaseFixThatWouldBreakAFileARuntimeOnlyTypeChecksIsHeld(test *testing.T) {
	test.Parallel()
	const call = "export const owned = Object.prototype.hasOwnProperty.call({ a: 1 }, 'a');\n"
	root := writeRuntimesProject(test,
		`{"rules":{"prefer-object-has-own":"error","no-useless-computed-key":"error"},`+twoRuntimes+`}`,
		map[string]string{
			// The same type packages as WebBrowser's, so the hold reads WebBrowser's files from the project's own
			// program, along every import from its roots.
			"tsconfig.json":      runtimesTsconfig(`"lib":["ES2022"],"types":[]`),
			"tsconfig.node.json": runtimesTsconfig(`"lib":["ES2022"],"types":[]`),
			"source/shared/Shape.ts": "export interface Shape {\n    size: number;\n}\n" + call +
				"export const keyed = { ['size']: 1 };\n",
			"source/web/Page.ts": "'use client';\nimport type { Shape } from '../shared/Shape';\n" +
				"export const page: Shape = { size: 1 };\n",
			"source/tools/Script.ts": "export const script = 1;\n",
		})
	output, _ := runInProcess(test, root, nil, "--no-format", "--json")
	shape, readError := os.ReadFile(filepath.Join(root, "source/shared/Shape.ts"))
	if readError != nil {
		test.Fatal(readError)
	}
	if strings.Contains(string(shape), "['size']") {
		test.Fatalf("the computed key's repair, which reads no program, did not land:\n%s\n%s", shape, output)
	}
	if !strings.Contains(string(shape), call) {
		test.Errorf("the fix rewrote Shape.ts, which WebBrowser type-checks:\n%s\n%s", shape, output)
	}
	if found := typeErrorsIn(test, root, output); len(found) != 0 {
		test.Errorf("the type errors are %+v, want none\n%s", found, output)
	}
	found := ruleFindingsIn(test, root, output, "prefer-object-has-own")
	if len(found) != 1 || found[0].Path != "source/shared/Shape.ts" || len(found[0].Runtimes) != 0 {
		test.Errorf("the prefer-object-has-own findings are %+v, want one at Shape.ts from the project's program\n%s",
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

// A file a runtime's program holds but its tsconfig leaves unchecked is the project's own program's to report, so its
// type error is said, naming no runtime, as it is with no runtimes at all. A runtime takes from the project only the
// files it type-checks: none the compiler's own test skips (Program.SkipTypeChecking), as noCheck skips every file and
// skipLibCheck a declaration file, and no JavaScript file it reads without checkJs or `// @ts-check`, which gets only
// the few errors plain JavaScript does.
func TestAFileARuntimeHoldsButDoesNotCheckIsReportedByTheBase(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name, nodeOptions, baseOptions string
		files                          map[string]string
		path, rule                     string
		checksNone                     bool
	}{
		{
			name:        "skipLibCheck with a project declaration file",
			nodeOptions: `,"skipLibCheck":true`,
			files: map[string]string{
				"source/tools/Environment.d.ts": "export declare const environment: Missing;\n",
				"source/tools/Script.ts": "import { environment } from './Environment';\n" +
					"export const script = environment;\n",
			},
			path: "source/tools/Environment.d.ts",
			rule: "TS2304",
		},
		{
			name:        "allowJs without checkJs",
			nodeOptions: `,"allowJs":true`,
			baseOptions: `,"allowJs":true,"checkJs":true`,
			files: map[string]string{
				"source/tools/Library.js": "const count = 1;\ncount.foo();\nexport {};\n",
			},
			path:       "source/tools/Library.js",
			rule:       "TS2339",
			checksNone: true,
		},
		{
			name:        "noCheck",
			nodeOptions: `,"noCheck":true`,
			files:       map[string]string{"source/tools/Script.ts": "export const script: string = 1;\n"},
			path:        "source/tools/Script.ts",
			rule:        "TS2322",
			checksNone:  true,
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"tsconfig.json":      runtimesTsconfig(`"lib":["ES2022"],"types":["node"]` + row.baseOptions),
				"tsconfig.node.json": runtimesTsconfig(`"lib":["ES2022"],"types":["node"]` + row.nodeOptions),
			}
			for name, contents := range row.files {
				files[name] = contents
			}
			root := writeRuntimesProject(test,
				`{"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["source/tools/**"]}}}`, files)
			found, output := runTypeCheckOnly(test, root)
			if len(found) != 1 || found[0].Path != row.path || found[0].Rule != row.rule || found[0].Runtimes != nil {
				test.Errorf("the type errors are %+v, want one %s at %s naming no runtime\n%s", found, row.rule,
					row.path, output)
			}
			// Node roots files, and when it checks none of them it is said, as one that roots none is.
			const note = "note: the runtime Node type-checks none of the files it holds, so it was not checked here\n"
			if said, gaps := strings.Count(output, note) == 1, runtimesNotCheckedIn(test, output); said !=
				row.checksNone || slices.Equal(gaps, []string{"Node"}) != row.checksNone {
				test.Errorf("Node said unchecked %t with gaps %q, want %t\n%s", said, gaps, row.checksNone, output)
			}
		})
	}
}

// A project below the settings file, which no settings file of its own governs, takes that file's runtimes, and one
// that roots none of its files is noted and passed over there, never refused: only the project at the settings file's
// own directory is the one its runtimes are written for. The project's own type error is reported, and `--json` names
// each runtime that went unchecked among the summary's gaps.
func TestARootsRuntimeIsNotRefusedInAProjectBelowItThatItRootsNothingIn(test *testing.T) {
	test.Parallel()
	root := writeRuntimesProject(test, `{`+twoRuntimes+`}`, map[string]string{
		"source/web/Keep.ts":           "'use client';\nexport const keepWeb = 1;\n",
		"source/tools/Keep.ts":         "export const keepNode = 1;\n",
		"packages/app/tsconfig.json":   runtimesTsconfig(`"lib":["ES2022"],"types":[]`),
		"packages/app/source/App.ts":   "export const app: number = 'app';\n",
		"packages/app/source/Other.ts": "export const other = 1;\n",
	})
	output, code := runInProcess(test, filepath.Join(root, "packages", "app"), nil, "--no-fix", "--types", "--json")
	found := typeErrorsIn(test, root, output)
	if code != 1 || len(found) != 1 || found[0].Path != "packages/app/source/App.ts" || found[0].Rule != "TS2322" ||
		strings.Contains(strings.ToLower(output), "validating the lint config") {
		test.Fatalf("exit %d with type errors %+v, want exit 1 with App.ts's TS2322 and no refusal\n%s", code, found,
			output)
	}
	for _, name := range []string{"Node", "WebBrowser"} {
		note := "note: the runtime " + name + " roots none of this run's files, so it was not checked here\n"
		if strings.Count(output, note) != 1 {
			test.Errorf("the run does not say once that %s was not checked\n%s", name, output)
		}
	}
	if gaps := runtimesNotCheckedIn(test, output); !slices.Equal(gaps, []string{"Node", "WebBrowser"}) {
		test.Errorf("the summary's gaps name %q as not checked, want Node and WebBrowser\n%s", gaps, output)
	}
}

// What decides that a runtime that roots none of a run's files roots one elsewhere is an input of the run cache: the
// folders listed, and the files read for a directive. A glob's only root deleted, or a directive taken from the only
// file that held it, misses the replay, and the runtime that now roots nothing anywhere is refused. Neither file is in
// the program, and the runs leave the format walk out, so the decision's own inputs are all that see them.
func TestWhatDecidesARuntimeRootsSomethingElsewhereIsARunInput(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name, roots, contents, edited string
		remove                        bool
	}{
		{"a glob's only root deleted", `["scripts/**"]`, "export const build = 1;\n", "", true},
		{
			"a directive taken from the only file that held it", `[{"directive":"use client"}]`,
			"'use client';\nexport const build = 1;\n", "export const build = 1;\n", false,
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := writeRuntimesProject(test,
				`{"runtimes":{"WebBrowser":{"configuration":"tsconfig.web.json","roots":`+row.roots+`}}}`,
				map[string]string{
					"source/Lone.ts":   "export const lone = 1;\n",
					"scripts/Build.ts": row.contents,
				})
			const note = "note: the runtime WebBrowser roots none of this run's files, so it was not checked here"
			if output, _ := runCohereInProcess(test, root, "--no-fix", "--no-format"); !strings.Contains(output, note) {
				test.Fatalf("the first run does not note WebBrowser, so this proves nothing\n%s", output)
			}
			if output, _ := runCohereInProcess(test, root, "--no-fix", "--no-format"); !strings.HasPrefix(output,
				"cached: ") {
				test.Fatalf("an unchanged tree did not replay, so the run below proves nothing:\n%s", output)
			}
			script := filepath.Join(root, "scripts", "Build.ts")
			if row.remove {
				if removeError := os.Remove(script); removeError != nil {
					test.Fatal(removeError)
				}
			} else {
				writeTree(test, root, map[string]string{"scripts/Build.ts": row.edited})
			}
			output, code := runCohereInProcess(test, root, "--no-fix", "--no-format")
			if strings.HasPrefix(output, "cached: ") || code != 1 ||
				!strings.Contains(output, `"runtimes.WebBrowser.roots" roots none of`) {
				test.Errorf("exit %d, want 1 with WebBrowser refused, not replayed\n%s", code, output)
			}
		})
	}
}

// A runtime the root's settings write for a project discovered below them, the only place it can be written, roots
// none of the root project's files, and the root's run is not refused for it: the runtime roots a file its settings
// govern, in packages/app, so the root project notes it and names it among its gaps, and packages/app checks View.ts
// under WebBrowser's DOM. A runtime whose roots match no file its settings govern at all, a typo, is still refused,
// though no project sits at the settings file's own directory to refuse it there.
func TestARuntimeWrittenForAProjectBelowDoesNotStopTheRootsRun(test *testing.T) {
	test.Parallel()
	children := buildCohere(test)
	write := func(glob string, rootProject bool) string {
		test.Helper()
		files := map[string]string{
			"packages/app/tsconfig.json":      runtimesTsconfig(`"lib":["ES2022"],"types":[]`),
			"packages/app/source/web/View.ts": "export const title = document.title;\n",
			"packages/app/source/Other.ts":    "export const other = 1;\n",
			"source/Root.ts":                  "export const root = 1;\n",
		}
		root := writeRuntimesProject(test, `{"runtimes":{"WebBrowser":{"configuration":"tsconfig.web.json",`+
			`"roots":["`+glob+`"]}}}`, files)
		if !rootProject {
			if removeError := os.Remove(filepath.Join(root, "tsconfig.json")); removeError != nil {
				test.Fatal(removeError)
			}
		}
		return root
	}

	root := write("packages/app/source/web/**", true)
	output, code := runInProcessAs(test, inProcessRun{children: children}, root, nil, "--no-fix", "--types", "--json")
	if code != 0 || strings.Contains(strings.ToLower(output), "validating the lint config") ||
		strings.Count(output, "note: the runtime WebBrowser roots none of this run's files") != 1 {
		test.Errorf("exit %d, want 0 with one note for the root project and no refusal\n%s", code, output)
	}
	if !strings.Contains(output, `"runtimesNotChecked":["WebBrowser"]`) {
		test.Errorf("no project's summary names WebBrowser among its gaps\n%s", output)
	}

	typo := write("pakages/app/source/web/**", false)
	output, code = runInProcessAs(test, inProcessRun{children: children}, typo, nil, "--no-fix", "--types")
	if code != 1 || !strings.Contains(output, `"runtimes.WebBrowser.roots" roots none of`) {
		test.Errorf("a typo'd glob: exit %d, want 1 with the refusal naming runtimes.WebBrowser.roots\n%s", code,
			output)
	}
}

// A runtime the run did not check marks the human footer, counted, so a run that is otherwise green never reads as
// checked under every runtime: one whose tsconfig type-checks none of its files (noCheck), and the root's two in a
// project discovered below them, which roots none of their files.
func TestARuntimeNotCheckedMarksTheFooter(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name, settings, directory, marker string
		files                             map[string]string
	}{
		{
			name:     "a runtime that type-checks none of its files",
			settings: `{"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["source/tools/**"]}}}`,
			marker:   "⚠ 1 runtime not checked",
			files: map[string]string{
				"tsconfig.node.json":     runtimesTsconfig(`"lib":["ES2022"],"types":["node"],"noCheck":true`),
				"source/tools/Script.ts": "export const script = 1;\n",
			},
		},
		{
			name:      "the root's runtimes in a project below them",
			settings:  `{` + twoRuntimes + `}`,
			directory: filepath.Join("packages", "app"),
			marker:    "⚠ 2 runtimes not checked",
			files: map[string]string{
				"source/web/Keep.ts":         "'use client';\nexport const keepWeb = 1;\n",
				"source/tools/Keep.ts":       "export const keepNode = 1;\n",
				"packages/app/tsconfig.json": runtimesTsconfig(`"lib":["ES2022"],"types":[]`),
				"packages/app/source/App.ts": "export const app = 1;\n",
			},
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := writeRuntimesProject(test, row.settings, row.files)
			output, _ := runInProcess(test, filepath.Join(root, row.directory), nil, "--no-fix", "--types")
			lines := strings.Split(strings.TrimSpace(output), "\n")
			if footer := lines[len(lines)-1]; strings.Count(footer, row.marker) != 1 {
				test.Errorf("the footer %q does not carry %q once\n%s", footer, row.marker, output)
			}
		})
	}
}

// runtimesNotCheckedIn is the runtimes a `--json` run's summary names among its gaps as not checked.
func runtimesNotCheckedIn(test *testing.T, output string) []string {
	test.Helper()
	lines := strings.Split(strings.TrimSpace(output), "\n")
	var summary struct {
		Gaps struct {
			RuntimesNotChecked []string `json:"runtimesNotChecked"`
		} `json:"gaps"`
	}
	if decodeError := json.Unmarshal([]byte(lines[len(lines)-1]), &summary); decodeError != nil {
		test.Fatalf("the summary line does not decode (%v):\n%s", decodeError, output)
	}
	return summary.Gaps.RuntimesNotChecked
}

// A submodule's own Cohere.ts names the runtimes its files run in, and each configuration's runtimes root only the
// files it governs (#r1wsj43): the root's Node, whose glob `**/tools/**` matches the library's tools too, roots the
// root's Script.ts alone, so Tool.ts's type error names the library's Node alone, and the library's WebBrowser, rooted
// by a directive the root's Page.ts opens with too, roots the library's View.ts alone. Both repositories name a Node,
// so a nested repository's runtime is named by its path, in the finding, on the `--verbose` line, `Node in Library`,
// and in its cache directory. The library's Edge roots a folder this run's program holds no file of, scripts/, so it
// is noted and left unchecked, never refused: it roots a file the library's settings govern, and this is not the
// library's own run. Shared.ts, the library's, is loaded by both
// Nodes, and its finding names both by label, `Library: Node` before the root's `Node`.
func TestASubmodulesRuntimesRootItsOwnFilesAndTheRootsRootNoneOfThem(test *testing.T) {
	test.Parallel()
	const importsNodeFs = "import { readFileSync } from 'node:fs';\n"
	const importsShared = "import { shared } from '%s';\nexport const %s = shared;\n"
	root := writeSettingsRepository(test,
		`{"extends":"./NexusCohere.jsonc","runtimes":`+
			`{"Node":{"configuration":"tsconfig.node.json","roots":["**/tools/**"]}}}`,
		map[string]string{
			".gitmodules":               "[submodule \"Library\"]\n\tpath = Library\n\turl = ../Library\n",
			"Library/.git":              "gitdir: ../.git/modules/Library\n",
			"Library/NexusCohere.jsonc": `{"format":{"ignore":[]}}`,
			"Library/Cohere.ts": settings_fixture.CohereTypeScript(`{"extends":"./NexusCohere.jsonc","runtimes":{` +
				`"Node":{"configuration":"tsconfig.node.json","roots":["source/tools/**"]},` +
				`"WebBrowser":{"configuration":"tsconfig.web.json","roots":[{"directive":"use client"}]},` +
				`"Edge":{"configuration":"tsconfig.node.json","roots":["scripts/**"]}}}`),
			"tsconfig.json": runtimesTsconfigOver(`"strict":true,"lib":["ES2022"],"types":["node"]`,
				`["source","Library/source"]`),
			"tsconfig.node.json":                    runtimesTsconfig(`"lib":["ES2022"],"types":["node"]`),
			"Library/tsconfig.node.json":            runtimesTsconfig(`"lib":["ES2022"],"types":["node"]`),
			"Library/tsconfig.web.json":             runtimesTsconfig(`"lib":["ES2021","DOM"],"types":[]`),
			"node_modules/@types/node/package.json": `{"name":"@types/node","types":"index.d.ts"}`,
			"node_modules/@types/node/index.d.ts": "declare module \"node:fs\" {\n" +
				"    export function readFileSync(path: string): string;\n}\n",
			"package.json": `{"name":"fixture","private":true,"type":"module"}`,
			".gitignore":   ".cache/\nnode_modules/\n",
			"source/tools/Script.ts": fmt.Sprintf(importsShared, "../../Library/source/shared/Shared", "script") +
				"export const own: number = 'own';\n",
			"source/web/Page.ts": "'use client';\n" + importsNodeFs +
				"export const page = readFileSync('page');\n",
			"Library/source/shared/Shared.ts": "export const shared: number = 'shared';\n",
			"Library/scripts/Build.ts":        "export const build = 1;\n",
			"Library/source/tools/Tool.ts": fmt.Sprintf(importsShared, "../shared/Shared", "tool") +
				"export const own: number = 'own';\n",
			"Library/source/web/View.ts": "'use client';\n" + importsNodeFs +
				"export const view = readFileSync('view');\n",
		})
	found, output := runTypeCheckOnly(test, root)
	want := []printedTypeError{
		{Path: "Library/source/shared/Shared.ts", Rule: "TS2322", Runtimes: []string{"Library: Node", "Node"}},
		{Path: "Library/source/tools/Tool.ts", Rule: "TS2322", Runtimes: []string{"Library: Node"}},
		{Path: "Library/source/web/View.ts", Rule: "TS2591", Runtimes: []string{"Library: WebBrowser"}},
		{Path: "source/tools/Script.ts", Rule: "TS2322", Runtimes: []string{"Node"}},
	}
	if !slices.EqualFunc(found, want, func(left, right printedTypeError) bool {
		return left.Path == right.Path && left.Rule == right.Rule && slices.Equal(left.Runtimes, right.Runtimes)
	}) {
		test.Fatalf("the type errors are %+v, want %+v\n%s", found, want, output)
	}
	const edgeNote = "note: the runtime Edge in Library roots none of this run's files, so it was not checked here\n"
	if strings.Count(output, edgeNote) != 1 {
		test.Errorf("the --json run does not say once that Edge in Library was not checked\n%s", output)
	}
	if gaps := runtimesNotCheckedIn(test, output); !slices.Equal(gaps, []string{"Library: Edge"}) {
		test.Errorf("the summary's gaps name %q as not checked, want Library: Edge\n%s", gaps, output)
	}

	verbose, _ := runInProcess(test, root, nil, "--no-fix", "--types", "--verbose")
	for _, line := range []string{
		"types under Node: ",
		"types under Node in Library: ",
		"types under WebBrowser in Library: ",
	} {
		if !strings.Contains(verbose, "\n"+line) {
			test.Errorf("the verbose run has no line starting %q\n%s", line, verbose)
		}
	}
	if strings.Contains(verbose, "types under Edge") {
		test.Errorf("the verbose run has a line for Edge in Library, which roots nothing here\n%s", verbose)
	}
	for _, slot := range []string{"Node", "Node@Library", "WebBrowser@Library"} {
		information, statError := os.Stat(filepath.Join(root, ".cache", "cohere", "runtimes", slot))
		if statError != nil || !information.IsDir() {
			test.Errorf("the runtime's cache directory %s is not there (%v)", slot, statError)
		}
	}
}

// A runtime's types key tells its section from that of any other program a directory might hold beside it: another
// runtime's name, other roots, a nested repository's runtime of the same name, and the project's own program under the
// same tsconfig, whose key has none of the three. Only a shared directory needs them (runtimeTypesCacheKey), which no
// run makes on purpose, so the key is held to them here rather than through a run.
func TestARuntimesTypesKeyTellsItsSectionFromAnyOtherProgramsUnderOneTsconfig(test *testing.T) {
	test.Parallel()
	root := writeRuntimesProject(test, `{}`, map[string]string{"source/tools/Script.ts": "export const script = 1;\n"})
	location := projectLocation{Root: root, ConfigurationFileName: filepath.Join(root, "tsconfig.node.json")}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: location.ConfigurationFileName,
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	invocation := &cohereInvocation{executable: executable}
	node := projectRuntime{runtime: settings.Runtime{
		Name:          "Node",
		Configuration: location.ConfigurationFileName,
		Roots:         []settings.RuntimeRoot{{Glob: "source/tools/**"}},
	}}
	key := func(runtime projectRuntime) [32]byte {
		test.Helper()
		runtimeKey, keyError := runtimeTypesCacheKey(invocation, graph, location, runtime)
		if keyError != nil {
			test.Fatal(keyError)
		}
		return runtimeKey
	}
	projectKey, projectKeyError := typesCacheKey(invocation, graph, root, location.ConfigurationFileName)
	if projectKeyError != nil {
		test.Fatal(projectKeyError)
	}
	renamed, rerooted, nested := node, node, node
	renamed.runtime.Name = "Edge"
	rerooted.runtime.Roots = []settings.RuntimeRoot{{Directive: "use server"}}
	nested.repository = "Library"
	for name, other := range map[string][32]byte{
		"another runtime's name":                   key(renamed),
		"other roots":                              key(rerooted),
		"a nested repository's runtime Node":       key(nested),
		"the project's own program, same tsconfig": projectKey,
	} {
		if other == key(node) {
			test.Errorf("Node's types key is the one for %s", name)
		}
	}
}

// typeErrorLine is one type error as a `--verbose` run prints it, in tsc's shape.
var typeErrorLine = regexp.MustCompile(`(?m)^\S+:\d+:\d+ - error TS\d+: .*$`)

// runtimeReplayed matches a runtime's `--verbose` line when its slot replayed some file, its name captured.
var runtimeReplayed = regexp.MustCompile(`(?m)^types under ([^:]+): [^\n]*; \d+ of \d+ files' semantic diagnostics ` +
	`replayed from cache$`)

// replayedRuntimes is every runtime whose slot replayed some file in a `--verbose` run's output.
func replayedRuntimes(output string) []string {
	var names []string
	for _, match := range runtimeReplayed.FindAllStringSubmatch(output, -1) {
		names = append(names, match[1])
	}
	return names
}

// A runtime whose slot can't be made says so and is checked whole: a file stands where Node's directory goes, so the
// run notes it, naming the runtime and why, and still reports Node's type error.
func TestARuntimeWhoseSlotCannotBeMadeSaysSo(test *testing.T) {
	test.Parallel()
	root := writeRuntimesProject(test,
		`{"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["source/tools/**"]}}}`,
		map[string]string{
			"source/tools/Script.ts":      "export const script: number = 'script';\n",
			".cache/cohere/runtimes/Node": "a file where the runtime's directory goes\n",
		})
	output, _ := runInProcess(test, root, nil, "--no-fix", "--types", "--verbose")
	const note = "note: the runtime Node keeps no types cache this run, so it is checked whole: its directory could " +
		"not be made: "
	if !strings.Contains(output, note) || !strings.Contains(output, "is a file, not a directory") {
		test.Errorf("the run does not say why Node keeps no types cache\n%s", output)
	}
	if lines := typeErrorLine.FindAllString(output, -1); len(lines) != 1 || !strings.HasSuffix(lines[0], " (Node)") {
		test.Errorf("the type errors are %q, want Script.ts's naming Node\n%s", lines, output)
	}
}

// A file a directive moves from one runtime to another, and then out of every runtime, is reported by the program
// that holds it now, warm as cold, and no runtime's slot replays it for the program it left. The type error at
// Moving.ts names Node, then WebBrowser, then nothing, each warm run's lines a `--no-cache` run's. A held set kept from
// a slot's last run would leave the file to WebBrowser once it left, and the project's program would say nothing of
// it.
func TestADirectiveMovingAFileBetweenRuntimesMovesItsTypeErrorWarmAsCold(test *testing.T) {
	test.Parallel()
	const typeError = "export const moving: number = 'moving';\n"
	root := writeRuntimesProject(test, `{"runtimes":{`+
		`"WebBrowser":{"configuration":"tsconfig.web.json","roots":[{"directive":"use client"}]},`+
		`"Node":{"configuration":"tsconfig.node.json","roots":[{"directive":"use server"}]}}}`,
		map[string]string{
			"source/web/Keep.ts":   "'use client';\nexport const keepWeb = 1;\n",
			"source/web/Other.ts":  "'use client';\nexport const otherWeb = 1;\n",
			"source/node/Keep.ts":  "'use server';\nexport const keepNode = 1;\n",
			"source/node/Other.ts": "'use server';\nexport const otherNode = 1;\n",
			"source/Moving.ts":     "'use server';\n" + typeError,
		})
	run := func(arguments ...string) string {
		test.Helper()
		output, _ := runInProcess(test, root, nil,
			append([]string{"--no-fix", "--types", "--verbose"}, arguments...)...)
		return output
	}
	run()
	for _, step := range []struct {
		name, prologue, suffix string
	}{
		{"under Node", "'use server';\n", " (Node)"},
		{"moved to WebBrowser", "'use client';\n", " (WebBrowser)"},
		{"moved out of every runtime", "", " to type 'number'."},
	} {
		writeTree(test, root, map[string]string{"source/Moving.ts": step.prologue + typeError})
		warm, cold := run(), run("--no-cache")
		warmLines, coldLines := typeErrorLine.FindAllString(warm, -1), typeErrorLine.FindAllString(cold, -1)
		if !slices.Equal(warmLines, coldLines) || len(warmLines) != 1 ||
			!strings.Contains(warmLines[0], "Moving.ts") || !strings.HasSuffix(warmLines[0], step.suffix) {
			test.Fatalf("%s: warm %q, cold %q, want one at Moving.ts ending %q\n--- warm\n%s\n--- cold\n%s",
				step.name, warmLines, coldLines, step.suffix, warm, cold)
		}
		if replayed := replayedRuntimes(warm); len(replayed) != 2 {
			test.Fatalf("%s: the warm run's slots replayed for %v, want both runtimes, or this proves nothing about "+
				"replaying\n%s", step.name, replayed, warm)
		}
	}
}

// Two runtimes whose programs hold one file never take each other's verdict on it: WebBrowser is strict and Node is
// not, under the same lib and types, so Loose.ts's implicit any is WebBrowser's type error alone, cold and on three
// warm runs in a row, while each runtime's slot replays. The file's fingerprint is the same in both programs, so a
// slot that served the other runtime would hand Node WebBrowser's error: each program holds the three other shared
// files too, so most of a slot read across runtimes would replay, rather than fall back to a full check. A run under
// `--no-cache` makes no slot.
func TestTwoRuntimesSlotsNeverServeEachOther(test *testing.T) {
	test.Parallel()
	const sharedImports = "import { one } from '../shared/One';\nimport { two } from '../shared/Two';\n" +
		"import { three } from '../shared/Three';\nexport const sum = one + two + three;\n"
	root := writeRuntimesProject(test, `{"runtimes":{`+
		`"WebBrowser":{"configuration":"tsconfig.web.json","roots":["source/web/**"]},`+
		`"Node":{"configuration":"tsconfig.node.json","roots":["source/node/**"]}}}`,
		map[string]string{
			"tsconfig.web.json":      runtimesTsconfigOver(`"strict":true,"lib":["ES2022"],"types":[]`, `["source"]`),
			"tsconfig.node.json":     runtimesTsconfigOver(`"strict":false,"lib":["ES2022"],"types":[]`, `["source"]`),
			"source/shared/Loose.ts": "export function loose(value) {\n    return value;\n}\n",
			"source/shared/One.ts":   "export const one = 1;\n",
			"source/shared/Two.ts":   "export const two = 2;\n",
			"source/shared/Three.ts": "export const three = 3;\n",
			"source/web/Page.ts": "import { loose } from '../shared/Loose';\n" + sharedImports +
				"export const page = loose(1);\n",
			"source/node/Script.ts": "import { loose } from '../shared/Loose';\n" + sharedImports +
				"export const script = loose(1);\n",
		})
	run := func(arguments ...string) string {
		test.Helper()
		output, _ := runInProcess(test, root, nil,
			append([]string{"--no-fix", "--types", "--verbose"}, arguments...)...)
		return output
	}
	cold := run("--no-cache")
	if _, statError := os.Stat(filepath.Join(root, ".cache", "cohere", "runtimes")); statError == nil {
		test.Errorf("a run under --no-cache made the runtimes' cache directory")
	}
	coldLines := typeErrorLine.FindAllString(cold, -1)
	if len(coldLines) != 1 || !strings.Contains(coldLines[0], "Loose.ts") ||
		!strings.Contains(coldLines[0], "TS7006") || !strings.HasSuffix(coldLines[0], " (WebBrowser)") {
		test.Fatalf("the cold run's type errors are %q, want one TS7006 at Loose.ts naming WebBrowser\n%s", coldLines,
			cold)
	}
	run()
	for warmRun := range 3 {
		warm := run()
		if warmLines := typeErrorLine.FindAllString(warm, -1); !slices.Equal(warmLines, coldLines) {
			test.Fatalf("warm run %d: the type errors are %q, the cold run's %q\n%s", warmRun+1, warmLines, coldLines,
				warm)
		}
		if replayed := replayedRuntimes(warm); len(replayed) != 2 {
			test.Fatalf("warm run %d: the slots replayed for %v, want both runtimes, or this proves nothing\n%s",
				warmRun+1, replayed, warm)
		}
	}
}

// A file that gains a directive misses the run cache's replay, and the run after names the runtime it now roots in:
// the file is read by the project's own program, so its bytes are the run's inputs whichever runtime roots it. The
// runs leave the format walk out, whose inputs would cover the file whatever the program recorded.
func TestAFileThatGainsADirectiveMissesTheReplay(test *testing.T) {
	test.Parallel()
	const page = "import { readFileSync } from 'node:fs';\nexport const page = readFileSync('page');\n"
	root := writeRuntimesProject(test, `{`+twoRuntimes+`}`, map[string]string{
		"source/web/Keep.ts":     "'use client';\nexport const keep = 1;\n",
		"source/web/Page.ts":     page,
		"source/tools/Script.ts": "export const script = 1;\n",
	})
	runCohereInProcess(test, root, "--no-fix", "--no-format")
	if output, _ := runCohereInProcess(test, root, "--no-fix", "--no-format"); !strings.HasPrefix(output, "cached: ") {
		test.Fatalf("an unchanged tree did not replay, so the run below proves nothing:\n%s", output)
	}
	writeTree(test, root, map[string]string{"source/web/Page.ts": "'use client';\n" + page})
	output, _ := runCohereInProcess(test, root, "--no-fix", "--no-format")
	lines := typeErrorLine.FindAllString(output, -1)
	if strings.HasPrefix(output, "cached: ") || len(lines) != 1 || !strings.Contains(lines[0], "Page.ts") ||
		!strings.HasSuffix(lines[0], " (WebBrowser)") {
		test.Errorf("after Page.ts gained `use client` the type errors are %q, want one at Page.ts naming "+
			"WebBrowser\n%s", lines, output)
	}
}

// A runtime's tsconfig, in no chain of the project's own, is an input of the run: an option it gains misses the run
// cache's replay, and misses the runtime's own slot too, whose key holds that tsconfig's bytes, so the error it adds is
// reported. Node turns on noImplicitAny, which moves no file's fingerprint. The runs leave the format walk out, which
// reads the tsconfig too, so only the runtime's build records it.
func TestARunWhoseRuntimeTsconfigChangesMissesTheReplay(test *testing.T) {
	test.Parallel()
	root := writeRuntimesProject(test,
		`{"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["source/tools/**"]}}}`,
		map[string]string{
			"tsconfig.node.json": runtimesTsconfigOver(`"strict":false,"lib":["ES2022"],"types":["node"]`,
				`["source"]`),
			"source/tools/Script.ts": "export function loose(value) {\n    return value;\n}\n",
			"source/tools/Other.ts":  "export const other = 1;\n",
			"source/Lone.ts":         "export const lone = 1;\n",
		})
	runCohereInProcess(test, root, "--no-fix", "--no-format")
	if output, _ := runCohereInProcess(test, root, "--no-fix", "--no-format"); !strings.HasPrefix(output, "cached: ") {
		test.Fatalf("an unchanged tree did not replay, so the run below proves nothing:\n%s", output)
	}
	writeTree(test, root, map[string]string{
		"tsconfig.node.json": runtimesTsconfigOver(`"strict":false,"noImplicitAny":true,"lib":["ES2022"],`+
			`"types":["node"]`, `["source"]`),
	})
	output, _ := runCohereInProcess(test, root, "--no-fix", "--no-format")
	lines := typeErrorLine.FindAllString(output, -1)
	if strings.HasPrefix(output, "cached: ") || len(lines) != 1 || !strings.Contains(lines[0], "TS7006") ||
		!strings.HasSuffix(lines[0], " (Node)") {
		test.Errorf("after Node's tsconfig turned on noImplicitAny the type errors are %q, want one TS7006 naming "+
			"Node\n%s", lines, output)
	}
}

// The runtimes block is in the project's settings, so editing it misses the run cache's replay, while the project's
// own program's types section, keyed on the binary and its tsconfig chain alone, still replays: the project's program
// records every file whichever runtime holds it, and only what it reports is narrowed after.
func TestEditingTheRuntimesBlockMissesTheReplayAndKeepsTheBaseTypes(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"source/web/Page.ts":     "'use client';\nexport const page = 1;\n",
		"source/tools/Script.ts": "export const script = 1;\n",
		"source/orphan/Lone.ts":  "export const lone = 1;\n",
		"source/orphan/Other.ts": "export const other = 1;\n",
	}
	root := writeRuntimesProject(test, `{`+twoRuntimes+`}`, files)
	runCohereInProcess(test, root, "--no-fix", "--no-format")
	if output, _ := runCohereInProcess(test, root, "--no-fix", "--no-format"); !strings.HasPrefix(output, "cached: ") {
		test.Fatalf("an unchanged tree did not replay, so the run below proves nothing:\n%s", output)
	}
	writeTree(test, root, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"runtimes":{` +
			`"WebBrowser":{"configuration":"tsconfig.web.json","roots":[{"directive":"use client"}]},` +
			`"Node":{"configuration":"tsconfig.node.json","roots":["source/tools/**","source/orphan/**"]}}}`),
	})
	output, _ := runCohereInProcess(test, root, "--no-fix", "--no-format")
	if strings.HasPrefix(output, "cached: ") {
		test.Fatalf("the run after the runtimes block changed replayed the run before it:\n%s", output)
	}
	if !regexp.MustCompile(`(?m)^types: [^\n]*; 4 of 4 files' semantic diagnostics replayed from cache$`).
		MatchString(output) {
		test.Errorf("the project's own program's types section did not replay every file\n%s", output)
	}
}

// heldBeyondTheBaseReach asserts that root's check names no rewrite of the file at path, relative to root, and that a
// fixing run leaves its original text and reports no type error: the hold reached a file the project's own program
// reaches some other way than the runtime's, or not at all.
func heldBeyondTheBaseReach(test *testing.T, root string, path string, original string) {
	test.Helper()
	check, _ := runInProcess(test, root, nil, "--no-fix", "--no-format")
	if wouldRewrite(check, filepath.Base(path)) {
		test.Errorf("the check would rewrite %s, whose repair WebBrowser refuses\n%s", path, check)
	}
	fixing, _ := runInProcess(test, root, nil, "--no-format", "--json")
	contents, readError := os.ReadFile(filepath.Join(root, path))
	if readError != nil {
		test.Fatal(readError)
	}
	if string(contents) != original {
		test.Errorf("the fix rewrote %s, which WebBrowser type-checks, to:\n%s\n%s", path, contents, fixing)
	}
	if found := typeErrorsIn(test, root, fixing); len(found) != 0 {
		test.Errorf("the type errors are %+v, want none\n%s", found, fixing)
	}
}

// ownedShape is a file prefer-object-has-own repairs to Object.hasOwn, which an ES2021 lib does not declare.
const ownedShape = "export interface Shape {\n    size: number;\n}\n" +
	"export function owns(value: object, key: string): boolean {\n" +
	"    return Object.prototype.hasOwnProperty.call(value, key);\n}\n"

// checkJs turns allowJs on where allowJs is unset, so a runtime that sets checkJs alone resolves a JavaScript file the
// project's own program does not (review 1246 delta N1, pG1): Page.ts imports bridge.js, which re-exports Shared.ts,
// and only WebBrowser loads bridge.js. WebBrowser differs from the project in its lib and checkJs alone, loading the
// same type packages, so only the resolution it reads through allowJs tells the two apart; Shared.ts's
// Object.hasOwn repair, which WebBrowser's ES2021 lib refuses, is held.
func TestARepairIsHeldInAFileOnlyARuntimesCheckJsReaches(test *testing.T) {
	test.Parallel()
	root := writeRuntimesProject(test, `{"rules":{"prefer-object-has-own":"error"},`+twoRuntimes+`}`,
		map[string]string{
			"tsconfig.json":           runtimesTsconfig(`"lib":["ES2022"],"types":[]`),
			"tsconfig.node.json":      runtimesTsconfig(`"lib":["ES2022"],"types":[]`),
			"tsconfig.web.json":       runtimesTsconfig(`"lib":["ES2021","DOM"],"types":[],"checkJs":true`),
			"source/shared/Shared.ts": ownedShape,
			"source/web/bridge.js":    "export { owns } from '../shared/Shared';\n",
			"source/web/Page.ts": "'use client';\n// @ts-ignore the base reads no JavaScript\n" +
				"import { owns } from './bridge.js';\nexport const page = owns;\n",
			"source/tools/Script.ts": "export const script = 1;\n",
		})
	heldBeyondTheBaseReach(test, root, "source/shared/Shared.ts", ownedShape)
}

// webEnvironment is a type package whose declaration imports Shape.ts's type, as a workspace's own types package may.
const webEnvironment = "import type { Shape } from '../../source/shared/Shape';\n" +
	"declare global {\n    var pageShape: Shape;\n}\n"

// A runtime's own type directives can bring a project file into its program that no root imports (review 1246 delta
// N2, pG3): WebBrowser's typeRoots hold web-env, whose declaration imports Shape.ts's type, so WebBrowser type-checks
// Shape.ts, and the Object.hasOwn repair is held. A root's `/// <reference path>` does the same (pG2), and so does a
// `types` package that is a workspace link from node_modules back into the repository, whether WebBrowser alone names
// it (delta-2 D1, pG4) or the project's own tsconfig names it too, so the two load the same type packages.
func TestARepairIsHeldInAFileOnlyARuntimesTypeDirectivesReach(test *testing.T) {
	test.Parallel()
	for _, variant := range []struct {
		name  string
		files map[string]string
		// linked is whether node_modules/@types/web-env is a link to types/web-env.
		linked bool
	}{
		{"TypeRoots", map[string]string{
			"tsconfig.web.json": runtimesTsconfig(
				`"lib":["ES2021","DOM"],"typeRoots":["./types"],"types":["web-env"]`,
			),
			"types/web-env/index.d.ts": webEnvironment,
			"source/web/Page.ts":       "'use client';\nexport const page = 1;\n",
		}, false},
		{"ReferencePath", map[string]string{
			"source/web/Page.ts": "/// <reference path=\"../shared/Shape.ts\" />\n'use client';\nexport const page = 1;\n",
		}, false},
		{"LinkedTypesPackage", map[string]string{
			"tsconfig.web.json":          runtimesTsconfig(`"lib":["ES2021","DOM"],"types":["web-env"]`),
			"types/web-env/package.json": `{"name":"@types/web-env","types":"index.d.ts"}`,
			"types/web-env/index.d.ts":   webEnvironment,
			"source/web/Page.ts":         "'use client';\nexport const page = 1;\n",
		}, true},
		{"SameLinkedTypesPackage", map[string]string{
			"tsconfig.json":              runtimesTsconfig(`"lib":["ES2022"],"types":["web-env"]`),
			"tsconfig.node.json":         runtimesTsconfig(`"lib":["ES2022"],"types":["web-env"]`),
			"tsconfig.web.json":          runtimesTsconfig(`"lib":["ES2021","DOM"],"types":["web-env"]`),
			"types/web-env/package.json": `{"name":"@types/web-env","types":"index.d.ts"}`,
			"types/web-env/index.d.ts":   webEnvironment,
			"source/web/Page.ts":         "'use client';\nexport const page = 1;\n",
		}, true},
	} {
		test.Run(variant.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"tsconfig.json":          runtimesTsconfig(`"lib":["ES2022"],"types":[]`),
				"tsconfig.node.json":     runtimesTsconfig(`"lib":["ES2022"],"types":[]`),
				"source/shared/Shape.ts": ownedShape,
				"source/tools/Script.ts": "export const script = 1;\n",
			}
			for name, contents := range variant.files {
				files[name] = contents
			}
			// By its real path, since the compiler names a type root's declaration, and the files it imports, by
			// theirs, and a temporary directory on macOS is reached through a link (/tmp is /private/tmp): under the
			// link WebBrowser's Shape.ts is not the project's, and WebBrowser reports nothing there.
			root, realPathError := filepath.EvalSymlinks(
				writeRuntimesProject(test, `{"rules":{"prefer-object-has-own":"error"},`+twoRuntimes+`}`, files))
			if realPathError != nil {
				test.Fatal(realPathError)
			}
			if variant.linked {
				linkError := os.Symlink(filepath.Join("..", "..", "types", "web-env"),
					filepath.Join(root, "node_modules", "@types", "web-env"))
				if linkError != nil {
					test.Fatal(linkError)
				}
			}
			heldBeyondTheBaseReach(test, root, "source/shared/Shape.ts", ownedShape)
		})
	}
}
