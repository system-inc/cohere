package driver

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// startingRepositoryFindings is a `--json` run's findings, one line each as `path:line:column rule`, sorted, with each
// path relative to root, so two runs started in different directories compare by the files they judged.
func startingRepositoryFindings(test *testing.T, output string, root string) []string {
	test.Helper()
	finding := regexp.MustCompile(`"path":"([^"]*)","line":(\d+),"column":(\d+),"severity":"\w+","rule":"([^"]+)"`)
	var findings []string
	for _, match := range finding.FindAllStringSubmatch(output, -1) {
		path := match[1]
		if relative, relativeError := filepath.Rel(root, path); relativeError == nil && filepath.IsAbs(path) {
			path = filepath.ToSlash(relative)
		}
		findings = append(findings, path+":"+match[2]+":"+match[3]+" "+match[4])
	}
	sort.Strings(findings)
	return findings
}

// startingRepositoryRoot is a repository whose program holds Root.ts and the files of its submodule library/, which
// holds no tsconfig of its own, each file with one debugger statement that its own repository's settings report.
func startingRepositoryRoot(test *testing.T) string {
	test.Helper()
	return writeLibraryRepository(test,
		`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
		`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
		map[string]string{
			"Root.ts":                  debuggedSource,
			"library/Thing.ts":         debuggedSource,
			"library/source/Deeper.ts": debuggedSource,
		})
}

// A run started inside a nested repository whose root holds no project of its own judges that repository's files
// alone (#r1wsj43): the program above is built whole, and the run reports and counts the library's files only, with
// the findings the run at the root reports for those same files. Started in a plain folder of the library, it narrows
// to the library, never to the folder. Started at the root, it judges every file, as it always did.
func TestARunStartedInsideANestedRepositoryJudgesOnlyItsFiles(test *testing.T) {
	test.Parallel()
	root := startingRepositoryRoot(test)
	atRoot, _ := runCohereInProcess(test, root, "--no-fix", "--lint", "--json")
	rootFindings := startingRepositoryFindings(test, atRoot, root)
	var libraryFindings []string
	for _, finding := range rootFindings {
		if strings.HasPrefix(finding, "library/") {
			libraryFindings = append(libraryFindings, finding)
		}
	}
	if len(libraryFindings) != 2 || len(rootFindings) != 3 {
		test.Fatalf("the root run found %v, want Root.ts's finding and the library's two:\n%s", rootFindings, atRoot)
	}

	if text, _ := runCohereInProcess(test, root, "--no-fix", "--lint"); strings.Contains(text, "in scope (") {
		test.Errorf("the run started at the root narrowed its scope:\n%s", text)
	}
	inLibrary, _ := runCohereInProcess(test, filepath.Join(root, "library"), "--no-fix", "--lint")
	if want := "in scope (the files of nested repository library)"; !strings.Contains(inLibrary, want) {
		test.Errorf("the run started in library/ does not say %q:\n%s", want, inLibrary)
	}

	for _, start := range []string{"library", filepath.Join("library", "source")} {
		inside, _ := runCohereInProcess(test, filepath.Join(root, start), "--no-fix", "--lint", "--json")
		if found := startingRepositoryFindings(test, inside, root); strings.Join(found, "\n") !=
			strings.Join(libraryFindings, "\n") {
			test.Errorf("started in %s the run found %v, want the root run's for the library's files, %v:\n%s",
				start, found, libraryFindings, inside)
		}
		if !strings.Contains(inside, `"checked":2,`) {
			test.Errorf("started in %s the run did not check the library's two files alone:\n%s", start, inside)
		}
	}
}

// A run started inside a nested repository and one started at the root are recorded apart (#r1wsj43): neither
// replays the other's record, so the library's run never reports the root's file, and the root's always does.
func TestARunStartedInsideANestedRepositoryNeverReplaysTheRootsRecord(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write(".gitmodules", "[submodule \"source/library\"]\n\tpath = source/library\n\turl = ../library\n")
	fixture.write("source/library/.git", "gitdir: ../../.git/modules/library\n")
	fixture.write("source/library/Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{"no-debugger":"error"}}`))
	fixture.write("source/library/Thing.ts", debuggedSource)
	fixture.write("source/Root.ts", debuggedSource)
	fixture.commit()
	library := filepath.Join(fixture.root, "source", "library")
	run := func(directory string) string {
		test.Helper()
		output, _ := fixture.runAs(inProcessRun{}, directory, nil, verboseArguments([]string{"--no-fix",
			"--no-format"})...)
		return output
	}
	rootFile := filepath.Join(fixture.root, "source", "Root.ts") + ":2:5 "
	for range 3 {
		run(fixture.root)
	}
	if output := run(library); isRunCacheReplay(output) || strings.Contains(output, rootFile) {
		test.Errorf("the library's run replayed the root's record, or reported the root's file:\n%s", output)
	}
	for range 3 {
		run(library)
	}
	if output := run(fixture.root); !strings.Contains(output, rootFile) {
		test.Errorf("the root's run did not report its own file after the library's was recorded:\n%s", output)
	}
}
