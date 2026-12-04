package driver

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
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
		"tsconfig.json":           fixturesTsconfig,
		"Cohere.jsonc":            `{"extends":"./NexusCohere.jsonc","rules":{}}`,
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

// A replay of a run that joined testdata files ends when the ignore file the join read changes, and when a joined
// file does.
func TestAnEditUnderTestdataEndsTheReplayOfAFormatRun(test *testing.T) {
	test.Parallel()
	root := fixturesProject(test, map[string]string{"lib/testdata/.gitignore": "member.ts\n"})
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
