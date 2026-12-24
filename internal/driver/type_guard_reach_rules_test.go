//go:build cohere_rules

package driver

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// guardedRoute is a way a fix in Fixed.ts reaches a file outside the project that only a whole check would ask.
type guardedRoute struct {
	files map[string]string
	// unfixed is what the fix changes in Fixed.ts, and fixed what it makes of it.
	unfixed string
	fixed   string
}

func guardedRoutes() map[string]guardedRoute {
	const byMethod = "take(value: string): void;"
	const byProperty = "take: (value: string) => void;"
	const narrow = "{ take: function(value: 'one') {\n    void value;\n} };\n"
	const use = "import { narrow } from 'pkg';\n\nexport const used = narrow;\n"
	configured := func(options string) string {
		return strings.Replace(guardedStrictness(true), `"strict":true`, `"strict":true,`+options, 1)
	}
	manifest := func(types string) string {
		return `{"name":"pkg","version":"1.0.0","types":"` + types + `"}`
	}
	return map[string]guardedRoute{
		"an installed .ts that uses a global": {map[string]string{
			"tsconfig.json":                 configured(`"skipLibCheck":true`),
			"Fixed.ts":                      "interface GlobalTaker {\n    " + byMethod + "\n}\n",
			"node_modules/pkg/package.json": manifest("index.ts"),
			"node_modules/pkg/index.ts":     "export const narrow: GlobalTaker = " + narrow,
			"Use.ts":                        use,
		}, byMethod, byProperty},
		"an installed .ts that imports the project by a path": {map[string]string{
			"tsconfig.json":                 configured(`"skipLibCheck":true,"paths":{"app/*":["./*"]}`),
			"Fixed.ts":                      "export interface TakerInterface {\n    " + byMethod + "\n}\n",
			"node_modules/pkg/package.json": manifest("index.ts"),
			"node_modules/pkg/index.ts": "import type { TakerInterface } from 'app/Fixed';\n\n" +
				"export const narrow: TakerInterface = " + narrow,
			"Use.ts": use,
		}, byMethod, byProperty},
		"an installed .d.ts, with libraries checked": {map[string]string{
			"tsconfig.json":                 configured(`"skipLibCheck":false`),
			"Fixed.ts":                      "interface GlobalTaker {\n    " + byMethod + "\n}\n",
			"node_modules/pkg/package.json": manifest("index.d.ts"),
			"node_modules/pkg/index.d.ts": "export interface Narrow extends GlobalTaker {\n" +
				"    take(value: 'one'): void;\n}\n",
			"Use.ts": "import type { Narrow } from 'pkg';\n\nexport type UseType = Narrow;\n",
		}, byMethod, byProperty},
		"a file outside the project that adds to the fixed one": {map[string]string{
			"tsconfig.json": configured(`"skipLibCheck":true`),
			"Fixed.ts":      "let word = 'one';\nexport interface HolderInterface {\n    held: typeof word;\n}\n",
			"outside/Augment.ts": "export const augment = 1;\ndeclare module '../Fixed' {\n" +
				"    interface HolderInterface {\n        held: string;\n    }\n}\n",
			"Use.ts": "import './Fixed';\nimport { augment } from './outside/Augment';\n\n" +
				"export const used = augment;\n",
		}, "let word", "const word"},
	}
}

// guardedRun is what a run that writes nothing prints of the project's findings, in order, and all it prints.
func guardedRun(test *testing.T, root string, arguments ...string) (string, string) {
	test.Helper()
	output, _ := runInProcess(test, root, nil,
		append([]string{"--no-fix", "--no-format", "--verbose"}, arguments...)...)
	return findingsAt(root, output), output
}

// findingsAt is the lines of output about a file under root, in order.
func findingsAt(root string, output string) string {
	var findings []string
	for line := range strings.SplitSeq(output, "\n") {
		if strings.HasPrefix(line, root) {
			findings = append(findings, line)
		}
	}
	slices.Sort(findings)
	return strings.Join(findings, "\n")
}

// guardedStrictness is the guarded project's tsconfig with parameters compared strictly or not, which decides whether
// guardedHandler's fix leaves an error in guardedCaller.
func guardedStrictness(isStrict bool) string {
	return fmt.Sprintf(`{"compilerOptions":{"strict":true,"strictFunctionTypes":%t,"noEmit":true,`+
		`"target":"es2022","module":"esnext","moduleResolution":"bundler","lib":["ES2021"],"types":[]},`+
		`"include":["*.ts"],"exclude":["Cohere.ts"]}`, isStrict)
}

// A fix that breaks a file outside the project is held by a run with a cache as by one without, whichever way the file
// sees the fixed one, and the runs after go on holding it. No phase reports such a file, so a fix written over it would
// leave an error nothing ever says. The cache is filled in a project that holds what the fix makes, so the check of
// the fixed program replays every file the tsconfig names.
func TestTheGuardAsksEveryFileAFixCanBreak(test *testing.T) {
	test.Parallel()
	for name, route := range guardedRoutes() {
		for _, isFixedBefore := range []bool{true, false} {
			test.Run(fmt.Sprintf("%s, fixed before %t", name, isFixedBefore), func(test *testing.T) {
				test.Parallel()
				files := maps.Clone(route.files)
				for index := range 9 {
					files[fmt.Sprintf("Plain%d.ts", index)] = fmt.Sprintf("export const plain%d = 1;\n", index)
				}
				root := writeGuardedProject(test, files)
				unfixed := files["Fixed.ts"]
				if isFixedBefore {
					writeTree(test, root, map[string]string{
						"Fixed.ts": strings.Replace(unfixed, route.unfixed, route.fixed, 1),
					})
				}
				guardedRun(test, root)
				writeTree(test, root, map[string]string{"Fixed.ts": unfixed})
				for run := range 3 {
					// Settings alone, so the run isn't replayed whole and no type moves.
					writeTree(test, root, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(fmt.Sprintf(
						`{"rules":{"prefer-const":"error","@typescript-eslint/method-signature-style":"error",`+
							`"max-lines":["error",%d]}}`, 900+run))})
					found, _ := guardedRun(test, root)
					cold, coldOutput := guardedRun(test, root, "--no-cache")
					if !strings.Contains(cold, "not fixed: ") {
						test.Fatalf("a cold run holds no fix, so this proves nothing:\n%s", coldOutput)
					}
					if found != cold {
						test.Errorf("run %d finds\n%s\nand a cold one\n%s", run+1, found, cold)
					}
				}
				output, exitCode := runInProcess(test, root, nil, "--fix", "--no-format")
				if fixed := readForTest(test, filepath.Join(root, "Fixed.ts")); fixed != unfixed || exitCode != 1 {
					test.Errorf("--fix exits %d and leaves\n%s\n%s", exitCode, fixed, output)
				}
			})
		}
	}
}
