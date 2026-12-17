package driver

import (
	"slices"
	"strings"
	"testing"
)

// ambientDeclarations are two declaration files the fixture's tsconfig includes and nothing imports: one declaring
// every `*.svg` import a module, the other adding a field to the DOM's Window with `declare global`.
var ambientDeclarations = map[string]string{
	"source/types/Assets.d.ts": "declare module '*.svg' {\n    const url: string;\n    export default url;\n}\n",
	"source/types/Window.d.ts": "export {};\ndeclare global {\n    interface Window {\n" +
		"        analytics: string;\n    }\n}\n",
}

// ambientConsumers are a WebBrowser root that reads both ambient declarations, and a Node root, so each runtime has a
// file to start from.
var ambientConsumers = map[string]string{
	"source/web/Logo.ts": "'use client';\nimport logo from './logo.svg';\n" +
		"export const source: string = logo + window.analytics;\n",
	"source/tools/Script.ts": "export const script = 1;\n",
}

// ambientProject writes the runtimes fixture with ambientConsumers, and ambientDeclarations when declared.
func ambientProject(test *testing.T, declared bool) string {
	test.Helper()
	files := map[string]string{}
	for name, contents := range ambientConsumers {
		files[name] = contents
	}
	if declared {
		for name, contents := range ambientDeclarations {
			files[name] = contents
		}
	}
	return writeRuntimesProject(test, `{`+twoRuntimes+`}`, files)
}

// A declaration file the project's tsconfig includes and nothing imports serves a runtime's program as it serves the
// project's own (#n3was7n): a WebBrowser root importing `./logo.svg` resolves it to the `*.svg` module, and reads the
// field a `declare global` adds to Window. With the declarations gone, the same root is two type errors naming
// WebBrowser, which shows the runtime is what checks it.
func TestAnAmbientDeclarationTheProjectIncludesServesARuntimesImports(test *testing.T) {
	test.Parallel()
	if found, output := runTypeCheckOnly(test, ambientProject(test, true)); len(found) != 0 {
		test.Errorf("with the declarations the type errors are %+v, want none\n%s", found, output)
	}

	found, output := runTypeCheckOnly(test, ambientProject(test, false))
	var rules []string
	for _, finding := range found {
		if finding.Path != "source/web/Logo.ts" || !slices.Equal(finding.Runtimes, []string{"WebBrowser"}) {
			test.Errorf("without the declarations a type error is %+v, want each at source/web/Logo.ts naming "+
				"WebBrowser\n%s", finding, output)
		}
		rules = append(rules, finding.Rule)
	}
	slices.Sort(rules)
	if !slices.Equal(rules, []string{"TS2307", "TS2339"}) {
		test.Errorf("without the declarations the type errors are %v, want TS2307 for the svg and TS2339 for "+
			"window.analytics\n%s", rules, output)
	}
}

// A declaration file joins every runtime's program, as tsc's include would put it in each, so an error in one is
// checked by each runtime that holds it and is one finding naming both.
func TestATypeErrorInAnAmbientDeclarationNamesEveryRuntime(test *testing.T) {
	test.Parallel()
	files := map[string]string{"source/types/Broken.d.ts": "declare const broken: Missing;\n"}
	for name, contents := range ambientConsumers {
		files[name] = contents
	}
	for name, contents := range ambientDeclarations {
		files[name] = contents
	}
	root := writeRuntimesProject(test, `{`+twoRuntimes+`}`, files)
	found, output := runTypeCheckOnly(test, root)
	if len(found) != 1 || found[0].Path != "source/types/Broken.d.ts" || found[0].Rule != "TS2304" ||
		!slices.Equal(found[0].Runtimes, []string{"Node", "WebBrowser"}) {
		test.Errorf("the type errors are %+v, want one TS2304 at source/types/Broken.d.ts naming Node and "+
			"WebBrowser\n%s", found, output)
	}
}

// A declaration file the project gains misses the run cache's replay and the runtime's own slot, so a warm run reads
// the import it answers as resolved, never the missing module a run before it recorded; and the run after replays
// clean.
func TestADeclarationFileTheProjectGainsServesTheNextRunsRuntimes(test *testing.T) {
	test.Parallel()
	root := ambientProject(test, false)
	if output, _ := runCohereInProcess(test, root, "--no-fix", "--no-format"); !strings.Contains(output, "TS2307") {
		test.Fatalf("the run before the declarations reports no TS2307, so the runs below prove nothing:\n%s", output)
	}
	writeTree(test, root, ambientDeclarations)
	output, _ := runCohereInProcess(test, root, "--no-fix", "--no-format")
	if strings.HasPrefix(output, "cached: ") || len(typeErrorLine.FindAllString(output, -1)) != 0 {
		test.Errorf("after the declarations were added the run replayed or reports type errors, want a clean "+
			"check:\n%s", output)
	}
	output, _ = runCohereInProcess(test, root, "--no-fix", "--no-format")
	if !strings.HasPrefix(output, "cached: ") || len(typeErrorLine.FindAllString(output, -1)) != 0 {
		test.Errorf("an unchanged tree after the declarations did not replay clean:\n%s", output)
	}
}
