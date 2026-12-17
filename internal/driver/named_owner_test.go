package driver

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// namedOwnerOptions are the compiler options every project here shares, less its types: no DOM, so `process` is
// declared only where a project names node's types.
const namedOwnerOptions = `"strict":true,"noEmit":true,"lib":["ES2022"]`

// namedEnvironmentFile reads an environment variable, which type-checks only where node's types are loaded.
const namedEnvironmentFile = "export const environmentValue = process.env.X;\n"

// nodeTypesStandIn declares what node's types would that a file here reads, so a project naming them loads no
// package from outside the fixture.
const nodeTypesStandIn = "declare var process: { env: Record<string, string | undefined> };\n"

// solutionRepository writes a solution root, `files: []` with two references, beside a file outside both: node's
// project loads node's types, a stand-in of them under node_modules, and plain's loads none, so `process` is TS2591
// there alone.
func solutionRepository(test *testing.T) string {
	test.Helper()
	return newRepository(test, map[string]string{
		"tsconfig.json":            `{"files":[],"references":[{"path":"./node"},{"path":"./plain"}]}`,
		"node/tsconfig.json":       namedOwnerTsconfig(`,"types":["node"]`, `["src"]`),
		"plain/tsconfig.json":      namedOwnerTsconfig(`,"types":[]`, `["src"]`),
		"node/src/environment.ts":  namedEnvironmentFile,
		"plain/src/environment.ts": namedEnvironmentFile,
		"loose.ts":                 "export const   loose = 1;\n",
		"tidy.ts":                  "export const tidy = 1;\n",
		"Cohere.ts":                settings_fixture.CohereTypeScript(`{"rules":{}}`),
		filepath.Join("node_modules", "@types", "node", "index.d.ts"): nodeTypesStandIn,
	})
}

// namedOwnerTsconfig is a tsconfig of namedOwnerOptions and the options in more, each led by its comma. include is
// the value of its `include`, with any keys that follow it.
func namedOwnerTsconfig(more string, include string) string {
	return `{"compilerOptions":{` + namedOwnerOptions + more + `},"include":` + include + `}`
}

// A file named at a solution root is checked under the options of the project that owns it, as a run naming no
// path checks it (#sx0kc64), where it once stopped on "matched no files", the solution's own tsconfig being the
// only one the run built. A file no project includes is formatted and explained as outside every program.
func TestASolutionRootChecksEachNamedFileInItsOwnProject(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	root := solutionRepository(test)
	nodeFile := filepath.Join("node", "src", "environment.ts")
	plainFile := filepath.Join("plain", "src", "environment.ts")

	output, exitCode := runCohere(test, binary, root, "--no-fix", nodeFile)
	if exitCode != 0 || strings.Contains(output, "TS2591") || strings.Contains(output, "matched no files") {
		test.Errorf("the node project's file was not checked under node's types (exit %d):\n%s", exitCode, output)
	}

	output, exitCode = runCohere(test, binary, root, "--no-fix", plainFile)
	if exitCode == 0 || !strings.Contains(output, plainFile+":1:33") || !strings.Contains(output, "TS2591") {
		test.Errorf("the plain project's file was not checked under its own options (exit %d):\n%s", exitCode, output)
	}

	output, exitCode = runCohere(test, binary, root, "--no-fix", nodeFile, plainFile)
	if exitCode == 0 || strings.Count(output, "TS2591") != 1 || !strings.Contains(output, plainFile+":1:33") {
		test.Errorf("naming both files did not report TS2591 once, in plain's file (exit %d):\n%s", exitCode, output)
	}

	output, exitCode = runCohere(test, binary, root, "--no-fix", "loose.ts")
	for _, want := range []string{"loose.ts:1:1 - --fix would rewrite this file", "loose.ts is in no program here"} {
		if !strings.Contains(output, want) {
			test.Errorf("a file outside every program lacks %q:\n%s", want, output)
		}
	}
	if exitCode == 0 || strings.Contains(output, "matched no files") {
		test.Errorf("a file outside every program exited %d, want a failure naming why, not the build's:\n%s",
			exitCode, output)
	}
}

// A formatted file no program holds, named alone at a solution root, is formatted and reads green there, and the run
// that checked nothing else never prints a green verdict over it: the root's format project once handed back a green
// the combined line printed, `✓ 💎 0.02s (1 checked)`, above the refusal. Named beside a file a project checks, it is
// named on the verdict line as a gap, and the run exits as the project's did, as a run in this process says it.
func TestANamedPathInNoProgramIsNeverAGreenOverNothing(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	root := solutionRepository(test)

	// The default view, which ends on the combined line; `--verbose` keeps each project's own footer, the format
	// project's green among them, which is true of what it checked.
	defaultView := func(arguments ...string) (string, int) {
		command := exec.Command(binary, append([]string{"--no-fix"}, arguments...)...)
		command.Dir = root
		output, runError := command.CombinedOutput()
		exitError, isExit := runError.(*exec.ExitError)
		switch {
		case runError == nil:
			return string(output), 0
		case !isExit:
			test.Fatalf("running cohere: %v\n%s", runError, output)
		}
		return string(output), childExitCode(test, exitError)
	}

	output, exitCode := defaultView("tidy.ts")
	if exitCode == 0 || strings.Contains(output, "✓") || !strings.Contains(output, "tidy.ts is in no program here") ||
		!strings.Contains(output, "⚠ 1 named path in no program") {
		test.Errorf("a formatted file in no program, named alone, read green or lacks its gap (exit %d):\n%s",
			exitCode, output)
	}

	output, exitCode = defaultView(filepath.Join("node", "src", "environment.ts"), "tidy.ts")
	if exitCode != 0 || !strings.Contains(output, "⚠ 1 named path in no program") {
		test.Errorf("a file in no program beside a green project's lacks its gap on the line (exit %d):\n%s",
			exitCode, output)
	}
}

// A run given the terminator `--` before its paths routes them as one without it does: each project's run gets its
// flags and the lint config before its own paths, where it once got `-- --lint-configuration <path>` and refused,
// finding no file named `--lint-configuration`.
func TestATerminatorBeforeTheNamedPathsRoutesThem(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	root := solutionRepository(test)
	output, exitCode := runCohere(test, binary, root, "--no-fix", "--lint-configuration", "Cohere.ts", "--",
		filepath.Join("node", "src", "environment.ts"))
	// The cache's line names the flag that keeps the run off its record, which is no misrouting.
	routed := regexp.MustCompile(`(?m)^ *cache: not replayed whole: .*\n`).ReplaceAllString(output, "")
	if exitCode != 0 || strings.Contains(routed, "--lint-configuration") {
		test.Errorf("a run given `--` did not route its path (exit %d):\n%s", exitCode, output)
	}
}

// A file the root's tsconfig excludes and a nested one includes is checked in the nested project when named from
// the root, as a run naming no path checks it there (#sx0kc64), where it once read as outside the program.
func TestANamedFileANestedTsconfigOwnsIsCheckedThere(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	root := newRepository(test, map[string]string{
		"tsconfig.json":     namedOwnerTsconfig(``, `["**/*.ts"],"exclude":["sub"]`),
		"index.ts":          "export const index = 1;\n",
		"sub/tsconfig.json": namedOwnerTsconfig(``, `["inner.ts"]`),
		"sub/inner.ts":      "export const count: number = \"text\";\n",
		"Cohere.ts":         settings_fixture.CohereTypeScript(`{"rules":{}}`),
	})
	output, exitCode := runCohere(test, binary, root, "--no-fix", filepath.Join("sub", "inner.ts"))
	if exitCode == 0 || !strings.Contains(output, filepath.Join("sub", "inner.ts")+":1:14") ||
		!strings.Contains(output, "TS2322") || strings.Contains(output, "nothing to check") {
		test.Fatalf("the nested project's file was not checked in its project (exit %d):\n%s", exitCode, output)
	}
}

// A named file whose owner is the project the run stands in is checked in this process, as it always was, with no
// run of its own started. Proved with runDepthVariable set, the mark of a project's run, under which a run that would
// start one refuses with exit 2 (#excff9x): once where discovery decides, beside a nested tsconfig that does not
// include the file, and once in a repository of one project, which never discovers.
func TestANamedFileTheLocatedProjectOwnsStaysInProcess(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	typeError := "export const count: number = \"text\";\n"
	for name, files := range map[string]map[string]string{
		"beside a nested project": {
			"tsconfig.json":         namedOwnerTsconfig(``, `["**/*.ts"]`),
			"sub/tsconfig.json":     namedOwnerTsconfig(``, `["source"]`),
			"sub/source/inner.ts":   "export const inner = 1;\n",
			"sub/scripts/script.ts": typeError,
			"Cohere.ts":             settings_fixture.CohereTypeScript(`{"rules":{}}`),
		},
		"in one project": {
			"tsconfig.json":         namedOwnerTsconfig(``, `["**/*.ts"]`),
			"sub/scripts/script.ts": typeError,
			"Cohere.ts":             settings_fixture.CohereTypeScript(`{"rules":{}}`),
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := newRepository(test, files)
			named := filepath.Join("sub", "scripts", "script.ts")
			output, exitCode := runCohereWithEnvironment(test, binary, root, []string{runDepthVariable + "=1"},
				"--no-fix", named)
			if exitCode != 1 || !strings.Contains(output, named+":1:14") ||
				strings.Contains(output, "was about to start runs") {
				test.Fatalf("the located project's file was not checked in this process (exit %d):\n%s",
					exitCode, output)
			}
		})
	}
}

// Files named in two projects are checked by two runs, and the run exits with the worst of their codes: the one a
// run of the failing project alone gives, here a type error's, beside a green.
func TestNamedFilesInTwoProjectsExitWithTheWorst(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	root := solutionRepository(test)
	nodeFile := filepath.Join("node", "src", "environment.ts")
	plainFile := filepath.Join("plain", "src", "environment.ts")

	inProject := filepath.Join("src", "environment.ts")
	nodeOutput, nodeAlone := runCohere(test, binary, root, "--no-fix", "--directory", "node", inProject)
	plainOutput, plainAlone := runCohere(test, binary, root, "--no-fix", "--directory", "plain", inProject)
	if nodeAlone != 0 || plainAlone == 0 {
		test.Fatalf("the fixture is not one green project and one red: node exited %d, plain %d:\n%s\n%s",
			nodeAlone, plainAlone, nodeOutput, plainOutput)
	}
	output, exitCode := runCohere(test, binary, root, "--no-fix", nodeFile, plainFile)
	if exitCode != plainAlone {
		test.Errorf("the merged run exited %d, want %d, the worst of its projects':\n%s", exitCode, plainAlone, output)
	}
	for _, want := range []string{"  node (TypeScript): green", "  plain (TypeScript): failed, exit"} {
		if !strings.Contains(output, want) {
			test.Errorf("the report lacks %q:\n%s", want, output)
		}
	}
}
