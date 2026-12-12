package driver

import (
	"bufio"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// fixturesTsconfig is the program's: the files under lib/testdata.
const fixturesTsconfig = `{
    "compilerOptions": {
        "target": "ES2022",
        "module": "esnext",
        "moduleResolution": "bundler",
        "strict": true,
        "noEmit": true
    },
    "include": ["lib/testdata/*.ts"]
}
`

// fixturesProject is a project whose tsconfig includes lib/testdata, so its program compiles member.ts there, with an
// unformatted member.ts beside an unformatted other/testdata/loose.ts that no program claims.
func fixturesProject(test *testing.T, extra map[string]string) string {
	test.Helper()
	root := test.TempDir()
	files := map[string]string{
		"tsconfig.json": fixturesTsconfig,
		// Formatted as NexusCohere.jsonc has it, which holds no house format, so it is the formatter's own.
		"Cohere.ts": "import type { CohereConfigurationInterface } " +
			"from \"@system-inc/cohere/CohereConfiguration\";\n\n" +
			"export default {\n  extends: \"./NexusCohere.jsonc\",\n  rules: {},\n} satisfies CohereConfigurationInterface;\n",
		"NexusCohere.jsonc":       `{"format":{"ignore":["tsconfig.json","*.jsonc"]}}`,
		".gitignore":              ".cache/\n",
		"lib/testdata/member.ts":  "export const   member  =  1;\n",
		"other/testdata/loose.ts": "export const   loose  =  1;\n",
	}
	maps.Copy(files, extra)
	writeTree(test, root, files)
	return root
}

// A file the program compiles under testdata is formatted, and one no program claims is left alone: the walk never
// enters testdata, and the program's files there join its scope (#rsq6txd).
func TestAProgramFileUnderTestdataIsFormatCheckedAndAnUnclaimedOneIsNot(test *testing.T) {
	test.Parallel()
	root := fixturesProject(test, nil)

	output, code := runCohereInProcess(test, root, "--no-fix")
	if code == 0 || !strings.Contains(output, "lib/testdata/member.ts") {
		test.Errorf("the program's file under testdata was not judged by format (exit %d):\n%s", code, output)
	}
	if strings.Contains(output, "loose.ts") {
		test.Errorf("a testdata file no program claims was judged:\n%s", output)
	}

	runCohereInProcess(test, root, "--format-only")
	if got := readForTest(test, root+"/lib/testdata/member.ts"); got != "export const member = 1;\n" {
		test.Errorf("member.ts after the writing run:\n%s", got)
	}
	if got := readForTest(test, root+"/other/testdata/loose.ts"); got != "export const   loose  =  1;\n" {
		test.Errorf("a fixture no program claims was rewritten:\n%s", got)
	}
}

// The scope line and `--json` both say how many program files joined from testdata.
func TestTheFormatScopeCountsTheProgramFilesJoinedFromTestdata(test *testing.T) {
	test.Parallel()
	root := fixturesProject(test, nil)

	output, _ := runCohereInProcess(test, root, "--no-fix", "--verbose")
	if !strings.Contains(output, "format scope: ") || !strings.Contains(output, "· and 1 program file under testdata") {
		test.Errorf("the scope line does not count the joined file:\n%s", output)
	}
	output, _ = runCohereInProcess(test, root, "--no-fix", "--json", "--no-cache")
	if !strings.Contains(output, `"formatJoinedFromTestdata":1`) {
		test.Errorf("--json does not carry the joined count:\n%s", output)
	}
}

// The walk's rules hold under testdata: a claimed file a `.gitignore` there names is not joined, while the claimed file
// beside it is.
func TestAClaimedTestdataFileGitIgnoresIsNotJoined(test *testing.T) {
	test.Parallel()
	root := fixturesProject(test, map[string]string{
		"lib/testdata/.gitignore": "member.ts\n",
		"lib/testdata/kept.ts":    "export const   kept  =  1;\n",
	})

	output, _ := runCohereInProcess(test, root, "--no-fix", "--json", "--no-cache")
	if !strings.Contains(output, "kept.ts") || !strings.Contains(output, `"formatJoinedFromTestdata":1`) {
		test.Errorf("the claimed file beside the ignored one was not joined alone:\n%s", output)
	}
	if strings.Contains(output, "member.ts") {
		test.Errorf("a file git ignores was joined:\n%s", output)
	}
}

// A replay of a run that joined testdata files ends when the ignore file the join read changes, when a settings file
// in a directory it entered is edited, and when a joined file changes (a program file, so also keyed as one).
func TestAnEditUnderTestdataEndsTheReplayOfAFormatRun(test *testing.T) {
	test.Parallel()
	root := fixturesProject(test, map[string]string{
		"lib/testdata/.gitignore": "member.ts\n",
		"lib/testdata/Cohere.ts": "import type { CohereConfigurationInterface } " +
			"from \"@system-inc/cohere/CohereConfiguration\";\n\n" +
			"export default {\n  extends: \"../../NexusCohere.jsonc\",\n  rules: {},\n} satisfies CohereConfigurationInterface;\n",
	})
	run := func() (string, int) {
		test.Helper()
		return runInProcess(test, root, nil, "--verbose", "--no-fix", "--format")
	}

	run()
	if output, code := run(); !strings.HasPrefix(output, "cached: ") || code != 0 {
		test.Fatalf("a clean unchanged tree did not replay (exit %d):\n%s", code, output)
	}

	writeTree(test, root, map[string]string{"lib/testdata/.gitignore": "\n"})
	output, code := run()
	if strings.HasPrefix(output, "cached: ") || code == 0 || !strings.Contains(output, "member.ts") {
		test.Fatalf("an edit to the ignore file under testdata did not end the replay (exit %d):\n%s", code, output)
	}

	writeTree(test, root, map[string]string{"lib/testdata/member.ts": "export const member = 1;\n"})
	run()
	if output, code := run(); !strings.HasPrefix(output, "cached: ") || code != 0 {
		test.Fatalf("the formatted tree did not replay (exit %d):\n%s", code, output)
	}
	// Only the join declares this directory's settings file, and an edit in place moves no directory's stamp.
	writeTree(test, root, map[string]string{
		"lib/testdata/Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends":"../../NexusCohere.jsonc","rules":{"x":"off"}}`,
		),
	})
	if output, _ := run(); strings.HasPrefix(output, "cached: ") {
		test.Fatalf("an edit to a settings file under testdata did not end the replay:\n%s", output)
	}
	writeTree(test, root, map[string]string{"lib/testdata/member.ts": "export const   member  =  1;\n"})
	if output, code := run(); strings.HasPrefix(output, "cached: ") || code == 0 {
		test.Fatalf("an edit to a joined file did not end the replay (exit %d):\n%s", code, output)
	}
}

// A program file under a testdata directory inside a nested project's directory is formatted by that project's run,
// so the root's run, which yields the directory, never joins it.
func TestAProgramFileUnderANestedProjectsTestdataIsLeftToThatProject(test *testing.T) {
	test.Parallel()
	root := fixturesProject(test, map[string]string{
		"tsconfig.json": strings.Replace(
			fixturesTsconfig,
			`["lib/testdata/*.ts"]`,
			`["lib/testdata/*.ts", "nested/testdata/*.ts"]`,
			1,
		),
		"nested/testdata/inner.ts": "export const   inner  =  1;\n",
	})
	resolvedRoot, evalSymlinksError := filepath.EvalSymlinks(root)
	if evalSymlinksError != nil {
		test.Fatal(evalSymlinksError)
	}
	yieldFile, yieldError := writeProjectYield(
		projectYield{
			Files:       []string{},
			Directories: []string{filepath.Join(resolvedRoot, "nested"), filepath.Join(root, "nested")},
		},
		test.TempDir(),
	)
	if yieldError != nil {
		test.Fatal(yieldError)
	}

	output, _ := runInProcess(
		test,
		root,
		[]string{projectYieldVariable + "=" + yieldFile},
		"--no-fix",
		"--json",
		"--no-cache",
	)
	if strings.Contains(output, "inner.ts") {
		test.Errorf("a file the nested project formats was judged by the root's run:\n%s", output)
	}
	if !strings.Contains(output, "member.ts") || !strings.Contains(output, `"formatJoinedFromTestdata":1`) {
		test.Errorf("the root's own file under testdata was not joined alone:\n%s", output)
	}
}

// The format project at a Go root has no program, so nothing under its testdata can join: its run says nothing of
// testdata and still replays.
func TestAFormatProjectAtAGoRootJoinsNothingAndStillReplays(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"go.mod":            "module example.com/formats\n\ngo 1.27\n",
		".gitignore":        ".cache/\n",
		"README.md":         "# Title\n\nSome   text.\n",
		"x/testdata/a.json": "{ \"a\":   1 }\n",
	})
	environment := []string{projectKindVariable + "=" + string(projectKindFolder)}
	run := func() (string, string, int) {
		test.Helper()
		return runInProcessApart(test, root, environment, "--directory", ".", "--verbose", "--no-fix")
	}

	_, stderr, _ := run()
	if strings.Contains(stderr, "under testdata") {
		test.Errorf("a project with no program warned about testdata:\n%s", stderr)
	}
	stdout, stderr, _ := run()
	if !strings.HasPrefix(stdout, "cached: ") || strings.Contains(stderr, "under testdata") {
		test.Errorf("the second run did not replay, or warned:\n%s\n%s", stdout, stderr)
	}
}

// Once the joined file is formatted and on record, the scope still counts it: the count is the program's files under
// testdata, not the ones left to format.
func TestTheJoinedCountSurvivesAFormattedTree(test *testing.T) {
	test.Parallel()
	root := fixturesProject(test, nil)

	runCohereInProcess(test, root, "--format-only")
	output, _ := runCohereInProcess(test, root, "--no-fix", "--json")
	if !strings.Contains(output, `"formatJoinedFromTestdata":1`) {
		test.Errorf("a formatted tree lost the joined count:\n%s", output)
	}
	output, _ = runCohereInProcess(test, root, "--no-fix", "--verbose", "--no-cache")
	if !strings.Contains(output, "· and 1 program file under testdata") {
		test.Errorf("the scope line lost the joined file:\n%s", output)
	}
	output, _ = runCohereInProcess(test, root, "--no-fix", "--verbose")
	if !strings.Contains(output, "· and 0 of 1 program file under testdata") {
		test.Errorf("the scope line does not say how many of the joined files are left to format:\n%s", output)
	}
}

// A join that fails leaves the files out, says so, and keeps the run from being recorded, so a transient failure is
// never replayed with its warning.
func TestAFailedJoinDeclinesTheRunCache(test *testing.T) {
	test.Parallel()
	root := fixturesProject(test, map[string]string{"Cohere.ts": "export default { not valid"})
	invocation := &cohereInvocation{streams: &runStreams{}}
	invocation.runCache = &runCacheSession{invocation: invocation}
	var errorsOutput strings.Builder
	invocation.streams.errors = bufio.NewWriter(&errorsOutput)
	scope := formatScope{
		joinsClaimed: true,
		fixtures: &format_files.Enumeration{
			Root:            root,
			SkippedFixtures: []string{filepath.Join(root, "lib", "testdata")},
		},
	}
	held := map[string]struct{}{filepath.Join(root, "lib", "testdata", "member.ts"): {}}

	joined, joinedFiles := joinHeld(invocation, scope, &fakeFormatter{handled: []string{".ts"}}, held)
	if flushError := invocation.streams.errors.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	if len(joinedFiles) != 0 || joined.fixturesJoined != 0 {
		test.Errorf("a failed join joined %v", joinedFiles)
	}
	if !strings.Contains(errorsOutput.String(), "were not formatted") {
		test.Errorf("a failed join said nothing:\n%s", errorsOutput.String())
	}
	if invocation.runCache.declined == "" {
		test.Error("a failed join left the run eligible for the run cache")
	}
}

// A run that names a directory keeps the program's files under testdata inside it.
func TestANamedDirectoryKeepsTheProgramFilesUnderItsTestdata(test *testing.T) {
	test.Parallel()
	root := fixturesProject(test, nil)

	output, code := runCohereInProcess(test, root, "--no-fix", "lib/")
	if code == 0 || !strings.Contains(output, "lib/testdata/member.ts") {
		test.Errorf("the named directory did not judge the program's testdata file (exit %d):\n%s", code, output)
	}
	if strings.Contains(output, "loose.ts") {
		test.Errorf("a testdata file no program claims was judged:\n%s", output)
	}
}
