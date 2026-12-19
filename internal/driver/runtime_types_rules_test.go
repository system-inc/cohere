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
