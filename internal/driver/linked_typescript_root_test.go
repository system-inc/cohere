//go:build unix

package driver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// linkedShape is a Shape.ts a WebBrowser runtime with an ES2021 lib cannot compile: Object.hasOwn is ES2022's.
const linkedShape = "export interface Shape {\n    size: number;\n}\n" +
	"export function owns(value: object, key: string): boolean {\n    return Object.hasOwn(value, key);\n}\n"

// linkedRuntimesFiles is the runtimes fixture where WebBrowser's typeRoots hold web-env, whose declaration imports
// Shape.ts, so the compiler reaches Shape.ts through a type root and names it by its real path (pG3).
func linkedRuntimesFiles(extra map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":      runtimesTsconfig(`"lib":["ES2022"],"types":[]`),
		"tsconfig.node.json": runtimesTsconfig(`"lib":["ES2022"],"types":[]`),
		"tsconfig.web.json": runtimesTsconfig(
			`"lib":["ES2021","DOM"],"typeRoots":["./types"],"types":["web-env"]`,
		),
		"types/web-env/index.d.ts": webEnvironment,
		"source/shared/Shape.ts":   linkedShape,
		"source/web/Page.ts":       "'use client';\nexport const page = 1;\n",
		"source/tools/Script.ts":   "export const script = 1;\n",
	}
	for name, contents := range extra {
		files[name] = contents
	}
	return files
}

// linkedRuntimesProject writes the runtimes fixture under settings and makes a link to its directory in another
// temporary directory, returning the directory and the link. Neither is resolved here: the run resolves a root
// itself, and a test that resolved it first would never meet the bug.
func linkedRuntimesProject(test *testing.T, settings string, extra map[string]string) (string, string) {
	test.Helper()
	root := writeRuntimesProject(test, settings, linkedRuntimesFiles(extra))
	link := filepath.Join(test.TempDir(), "linked-project")
	if linkError := os.Symlink(root, link); linkError != nil {
		test.Skipf("this filesystem cannot make symbolic links: %v", linkError)
	}
	return root, link
}

// runAtLink runs cohere in process standing in directory, as a shell that changed into it does, PWD naming it.
func runAtLink(test *testing.T, directory string, arguments ...string) (string, int) {
	test.Helper()
	return runInProcess(test, directory, []string{"PWD=" + directory}, arguments...)
}

// rawTypeErrorPaths is the file of every type error in a `--json` run's output, as it is printed.
func rawTypeErrorPaths(test *testing.T, output string) []string {
	test.Helper()
	var paths []string
	for line := range strings.SplitSeq(output, "\n") {
		if !strings.HasPrefix(line, `{"kind":"finding"`) {
			continue
		}
		var finding printedTypeError
		if decodeError := json.Unmarshal([]byte(line), &finding); decodeError != nil {
			test.Fatalf("a finding line that does not decode (%v): %s", decodeError, line)
		}
		if strings.HasPrefix(finding.Rule, "TS") {
			paths = append(paths, finding.Path)
		}
	}
	return paths
}

// A runtime reports the files its type roots reach under a root reached through a symbolic link, as it does at the
// root's real path (#r7zqw26). The compiler names a type root's declaration, and what it imports, by real path, so
// before the run resolved its root WebBrowser's Shape.ts was not the project's file and its TS2550 was never reported.
// Every path printed names the link, as the person typed it.
func TestARuntimeReportsItsTypeRootsFilesAtALinkedRoot(test *testing.T) {
	test.Parallel()
	root, link := linkedRuntimesProject(test, `{`+twoRuntimes+`}`, nil)

	atReal, realExit := runAtLink(test, root, "--no-fix", "--types", "--json")
	atLink, linkExit := runAtLink(test, link, "--no-fix", "--types", "--json")
	want := []printedTypeError{{
		Path: "source/shared/Shape.ts", Rule: "TS2550", Runtimes: []string{"WebBrowser"},
	}}
	for name, run := range map[string]struct {
		output string
		exit   int
		base   string
	}{"real path": {atReal, realExit, root}, "link": {atLink, linkExit, link}} {
		found := typeErrorsIn(test, run.base, run.output)
		if len(found) != 1 || found[0].Path != want[0].Path || found[0].Rule != want[0].Rule ||
			!slices.Equal(found[0].Runtimes, want[0].Runtimes) {
			test.Errorf("at the %s the type errors are %+v, want one TS2550 at Shape.ts naming WebBrowser\n%s",
				name, found, run.output)
		}
		if run.exit != 1 {
			test.Errorf("at the %s the run exited %d, want 1\n%s", name, run.exit, run.output)
		}
	}
	for _, printed := range rawTypeErrorPaths(test, atLink) {
		if !strings.HasPrefix(printed, link+string(filepath.Separator)) {
			test.Errorf("the run at the link prints %s, which is not under the link %s", printed, link)
		}
	}
	if resolved, resolveError := filepath.EvalSymlinks(link); resolveError == nil && resolved != link &&
		strings.Contains(strings.ReplaceAll(atLink, link, ""), resolved) {
		test.Errorf("the run at the link names the real path %s:\n%s", resolved, atLink)
	}
}

// A path named on the command line under a linked root is the file the program holds (#r7zqw26): typed absolute under
// the link, relative from a directory under the link, or as a directory. Left as typed, `link/source/shared/Shape.ts`
// would be a path outside the program the run resolved, and the run would check nothing.
func TestNamedPathsUnderALinkedRootAreTheProgramsFiles(test *testing.T) {
	test.Parallel()
	_, link := linkedRuntimesProject(test, `{`+twoRuntimes+`}`, nil)
	shared := filepath.Join(link, "source", "shared")
	for _, named := range []struct {
		name      string
		directory string
		path      string
	}{
		{"absolute under the link", link, filepath.Join(shared, "Shape.ts")},
		{"relative from a directory of the link", shared, "Shape.ts"},
		{"a directory", link, shared},
		{"a directory by a relative path", link, filepath.Join("source", "shared")},
	} {
		test.Run(named.name, func(test *testing.T) {
			test.Parallel()
			output, exit := runAtLink(test, named.directory, "--no-fix", "--types", "--json", named.path)
			found := typeErrorsIn(test, link, output)
			if len(found) != 1 || found[0].Path != "source/shared/Shape.ts" || found[0].Rule != "TS2550" || exit != 1 {
				test.Errorf("naming %s the type errors are %+v (exit %d), want one TS2550 at Shape.ts\n%s",
					named.path, found, exit, output)
			}
		})
	}
}

// A cold run at a linked root and its replay print the same paths, each under the link (#r7zqw26, as #k68pw60 did for a
// Go root). The program names files by the real path, so a cold run that printed them so would read one way and its
// replay, which spells the recording under the root as given, another.
func TestAColdTypeScriptRunAndItsReplayAtALinkedRootPrintTheSamePaths(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("source/debug.ts", "export function stop(): void {\n    debugger;\n}\n")
	fixture.commit()
	link := filepath.Join(test.TempDir(), "linked-project")
	if linkError := os.Symlink(fixture.root, link); linkError != nil {
		test.Skipf("this filesystem cannot make symbolic links: %v", linkError)
	}
	environment := []string{"PWD=" + link}
	run := func() string {
		test.Helper()
		output, _ := fixture.runAs(
			inProcessRun{}, link, environment, verboseArguments([]string{"--no-fix", "--no-format"})...)
		return output
	}
	// Primed as TestEverySpellingOfTheRootIsOneCache is: a run over files written this second is not recorded.
	cold := run()
	run()
	replayed := run()
	if isRunCacheReplay(cold) || !isRunCacheReplay(replayed) {
		test.Fatalf("want a cold run then a replay\ncold:\n%s\nreplay:\n%s", cold, replayed)
	}
	want := filepath.Join(link, "source", "debug.ts") + ":"
	paths := func(output string) []string {
		var lines []string
		for line := range strings.SplitSeq(output, "\n") {
			if strings.Contains(line, "debug.ts:") && strings.Contains(line, "[no-debugger/") {
				lines = append(lines, line)
			}
		}
		return lines
	}
	for name, output := range map[string]string{"cold": cold, "replayed": replayed} {
		lines := paths(output)
		if len(lines) != 1 || !strings.HasPrefix(lines[0], want) {
			test.Errorf("the %s run's finding lines are %q, want one starting %s\n%s", name, lines, want, output)
		}
	}
}

// A Cohere.ts override under a linked root governs through the link as it does at the real path (#r7zqw26): a rule off
// for one file stays off there, and on for the file beside it. The settings are looked up by the file's name, so a file
// the program held under a second spelling would have been judged by no override.
func TestAnOverrideStillGovernsAtALinkedRoot(test *testing.T) {
	test.Parallel()
	settings := `{"extends":["cohere:typescript"],"rules":{"no-var":"error"},"overrides":[` +
		`{"files":["source/shared/Shape.ts"],"rules":{"no-var":"off"},"reason":"fixture"}],` + twoRuntimes + `}`
	_, link := linkedRuntimesProject(test, settings, map[string]string{
		"source/shared/Shape.ts": linkedShape + "export var exempt = 1;\n",
		"source/shared/Other.ts": "export var flagged = 1;\n",
	})
	output, _ := runAtLink(test, link, "--no-fix", "--lint", "--json")
	var noVariableFindings []string
	for line := range strings.SplitSeq(output, "\n") {
		if !strings.HasPrefix(line, `{"kind":"finding"`) {
			continue
		}
		var finding printedTypeError
		if decodeError := json.Unmarshal([]byte(line), &finding); decodeError != nil {
			test.Fatalf("a finding line that does not decode (%v): %s", decodeError, line)
		}
		if finding.Rule == "no-var" {
			noVariableFindings = append(noVariableFindings, finding.Path)
		}
	}
	if want := []string{filepath.Join(link, "source", "shared", "Other.ts")}; !slices.Equal(noVariableFindings, want) {
		test.Errorf(
			"no-var is reported at %q, want %q (off for Shape.ts by its override)\n%s",
			noVariableFindings, want, output)
	}
}

// A run that starts in the link to its root started where it checked, so it carries no note that it did not
// (#r7zqw26). The root is its real path and the working directory the link, and the two are compared as real paths.
func TestARunStartedInALinkedRootCarriesNoRootNote(test *testing.T) {
	test.Parallel()
	_, link := linkedRuntimesProject(test, `{}`, nil)
	location, locateError := locateProject(locationRequest{
		WorkingDirectory:      link,
		ConfigurationFileName: "tsconfig.json",
	})
	if locateError != nil {
		test.Fatal(locateError)
	}
	if location.GivenRoot != link || location.Root == link {
		test.Fatalf(
			"the root is %s as given %s, want the real path as given %s", location.Root, location.GivenRoot, link)
	}
	if note := location.rootNote(); note != "" {
		test.Errorf("a run started in the link has the note %q", note)
	}
	below, belowError := locateProject(locationRequest{
		WorkingDirectory:      filepath.Join(link, "source"),
		ConfigurationFileName: "tsconfig.json",
	})
	if belowError != nil {
		test.Fatal(belowError)
	}
	if note := below.rootNote(); !strings.Contains(note, link) || strings.Contains(note, below.Root) {
		test.Errorf("a run started below the root has the note %q, want one naming the root as given, %s", note, link)
	}
}

// A file named through a second link to the root is the program's file too (#r7zqw26): the path is under neither
// spelling of the root as given, and its real path is under the root.
func TestANamedPathThroughASecondLinkIsTheProgramsFile(test *testing.T) {
	test.Parallel()
	root := realTempDirectory(test)
	first := filepath.Join(test.TempDir(), "first")
	second := filepath.Join(test.TempDir(), "second")
	for _, link := range []string{first, second} {
		if linkError := os.Symlink(root, link); linkError != nil {
			test.Skipf("this filesystem cannot make symbolic links: %v", linkError)
		}
	}
	writeTree(test, root, map[string]string{"source/a.ts": "export const a = 1;\n"})
	location := projectLocation{Root: root, GivenRoot: first, ArgumentBase: root}
	named := filepath.Join(second, "source", "a.ts")
	if want := filepath.Join(root, "source", "a.ts"); location.absoluteArgument(named) != want {
		test.Errorf("a path through a second link is %s, want %s", location.absoluteArgument(named), want)
	}
	outside := filepath.Join(test.TempDir(), "elsewhere", "b.ts")
	if location.absoluteArgument(outside) != outside {
		test.Errorf("a path outside the root became %s", location.absoluteArgument(outside))
	}
}
