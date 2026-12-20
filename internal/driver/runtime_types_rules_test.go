//go:build cohere_rules

package driver

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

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
