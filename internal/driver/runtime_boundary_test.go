package driver

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Next compiles an app route handler in its server layer, where an import of a module opening with `'use client'` is a
// reference and its body never runs. A server runtime that holds no DOM does not answer for such a file, which the
// project's own program, whose lib has the DOM, reports and lints (#zbed9xx).

const clientComponent = "'use client';\n\nexport type Props = { readonly label: string };\n\n" +
	"export function widget(): string {\n    debugger;\n    return window.location.href;\n}\n"

// boundaryOptions are the compiler options both of the fixture's tsconfigs set.
const boundaryOptions = `"strict":true,"jsx":"preserve",`

const workerRuntime = `"runtimes":{"Worker":{"configuration":"tsconfig.node.json","roots":%s}}`

// boundaryProject is a Next project whose runtime, Worker, has no DOM lib, rooted at routeRoots, where a route handler
// imports a data module that imports the 'use client' Widget, which reads `window`. files override or add to it.
func boundaryProject(test *testing.T, roots string, files map[string]string) string {
	test.Helper()
	include := `["app","data","components","next.config.ts","middleware.ts"]`
	tree := map[string]string{
		"tsconfig.json":         runtimesTsconfigOver(boundaryOptions+`"lib":["ES2022","DOM"],"types":[]`, include),
		"tsconfig.node.json":    runtimesTsconfigOver(boundaryOptions+`"lib":["ES2022"],"types":[]`, include),
		"next.config.ts":        "export default {};\n",
		"app/api/x/route.ts":    "import { feed } from '../../../data/Feed';\n\nexport const GET = feed;\n",
		"app/page.tsx":          "import { widget } from '../components/Widget';\n\nexport default widget;\n",
		"data/Feed.ts":          "import { widget } from '../components/Widget';\n\nexport const feed = widget;\n",
		"components/Widget.tsx": clientComponent,
		"middleware.ts":         "export const middleware = 1;\n",
	}
	for name, contents := range files {
		tree[name] = contents
	}
	runtimes := strings.Replace(workerRuntime, "%s", roots, 1)
	return writeRuntimesProject(test, `{"rules":{"no-debugger":"error"},`+runtimes+`}`, tree)
}

// widgetTypeErrors is the type errors at components/Widget.tsx of a types-only run.
func widgetTypeErrors(test *testing.T, root string) []printedTypeError {
	test.Helper()
	found, output := runTypeCheckOnly(test, root)
	var atWidget []printedTypeError
	for _, finding := range found {
		if finding.Path == "components/Widget.tsx" {
			atWidget = append(atWidget, finding)
		}
	}
	if len(found) != len(atWidget) {
		test.Fatalf("type errors outside Widget.tsx: %+v\n%s", found, output)
	}
	return atWidget
}

// A route handler reaches Widget only through a data module, so Worker does not answer for it: no type error naming
// Worker, and the project's own program, which has the DOM, finds none and lints it, its `debugger` named by no
// runtime.
func TestARouteHandlersClientFileIsTheProjectsProgramsToJudge(test *testing.T) {
	test.Parallel()
	root := boundaryProject(test, `["app/**/route.ts"]`, nil)
	if found := widgetTypeErrors(test, root); len(found) != 0 {
		test.Errorf("the type errors at Widget.tsx are %+v, want none", found)
	}
	output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--lint", "--json")
	found := ruleFindingsIn(test, root, output, "no-debugger")
	if len(found) != 1 || found[0].Path != "components/Widget.tsx" || len(found[0].Runtimes) != 0 {
		test.Errorf("the no-debugger findings are %+v, want one at Widget.tsx naming no runtime\n%s", found, output)
	}
}

// A page root of the same runtime renders Widget through SSR, which runs it, so its type errors are the runtime's.
func TestAClientFileAPageRootReachesIsStillTheRuntimesToCheck(test *testing.T) {
	test.Parallel()
	root := boundaryProject(test, `["app/**/route.ts","app/page.tsx"]`, nil)
	found := widgetTypeErrors(test, root)
	if len(found) == 0 || slices.ContainsFunc(found, func(finding printedTypeError) bool {
		return !slices.Equal(finding.Runtimes, []string{"Worker"})
	}) {
		test.Errorf("the type errors at Widget.tsx are %+v, want some naming Worker", found)
	}
}

// Without a next.config the project is not Next, nothing says a route handler is one, and the runtime answers for all.
func TestAClientFileOutsideANextProjectIsStillTheRuntimesToCheck(test *testing.T) {
	test.Parallel()
	root := boundaryProject(test, `["app/**/route.ts"]`, nil)
	writeTree(test, root, map[string]string{"tsconfig.json": runtimesTsconfigOver(
		boundaryOptions+`"lib":["ES2022","DOM"],"types":[]`, `["app","data","components","middleware.ts"]`)})
	removeFile(test, root, "next.config.ts")
	found := widgetTypeErrors(test, root)
	if len(found) == 0 || !slices.Equal(found[0].Runtimes, []string{"Worker"}) {
		test.Errorf("the type errors at Widget.tsx are %+v, want some naming Worker", found)
	}
}

// A file the route handler reaches and another root, `middleware.ts`, reaches too is reached both ways, so it stays the
// runtime's.
func TestAClientFileReachedBothWaysIsStillTheRuntimesToCheck(test *testing.T) {
	test.Parallel()
	root := boundaryProject(test, `["app/**/route.ts","middleware.ts"]`, map[string]string{
		"middleware.ts": "import { widget } from './components/Widget';\n\nexport const middleware = widget;\n",
	})
	if found := widgetTypeErrors(test, root); len(found) == 0 {
		test.Errorf("a file reached by a route handler and by middleware has no type error under Worker")
	}
}

// A 'use client' file a route handler reaches by a type alone, `import type`, loads nothing there either.
func TestAClientFileARouteHandlerReachesByATypeAloneIsTheProjectsProgramsToJudge(test *testing.T) {
	test.Parallel()
	root := boundaryProject(test, `["app/**/route.ts"]`, map[string]string{
		"app/api/x/route.ts": "import type { Props } from '../../../components/Widget';\n\n" +
			"export const GET = (props: Props): string => props.label;\n",
	})
	if found := widgetTypeErrors(test, root); len(found) != 0 {
		test.Errorf("the type errors at Widget.tsx are %+v, want none", found)
	}
}

// A file gaining or losing `'use client'`, or the project gaining or losing its next.config, moves Widget's type errors
// between Worker, who reports them, and the project's program, who finds none, and a warm run says what a cold one
// does.
func TestTheClientBoundaryFollowsWhatChangesBetweenWarmRuns(test *testing.T) {
	test.Parallel()
	root := boundaryProject(test, `["app/**/route.ts"]`, nil)
	run := func(arguments ...string) string {
		test.Helper()
		flags := append([]string{"--no-fix", "--types", "--verbose"}, arguments...)
		output, _ := runInProcess(test, root, nil, flags...)
		return output
	}
	run()
	for _, step := range []struct {
		name      string
		files     map[string]string
		remove    string
		wantError bool
	}{
		{"as written", nil, "", false},
		{"without its directive", map[string]string{"components/Widget.tsx": strings.TrimPrefix(clientComponent,
			"'use client';\n\n")}, "", true},
		{"with its directive again", map[string]string{"components/Widget.tsx": clientComponent}, "", false},
		{"without a next.config", nil, "next.config.ts", true},
		{"with a next.config again", map[string]string{"next.config.ts": "export default {};\n"}, "", false},
	} {
		if step.remove != "" {
			removeFile(test, root, step.remove)
		}
		writeTree(test, root, step.files)
		warm, cold := run(), run("--no-cache")
		warmLines, coldLines := typeErrorLine.FindAllString(warm, -1), typeErrorLine.FindAllString(cold, -1)
		if !slices.Equal(warmLines, coldLines) || (len(coldLines) > 0) != step.wantError {
			test.Fatalf("%s: warm %q, cold %q, want errors: %v\n--- warm\n%s", step.name, warmLines, coldLines,
				step.wantError, warm)
		}
	}
}

// removeFile deletes the file at name below root.
func removeFile(test *testing.T, root string, name string) {
	test.Helper()
	if removeError := os.Remove(filepath.Join(root, name)); removeError != nil {
		test.Fatal(removeError)
	}
}
