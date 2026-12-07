package go_language

import (
	"encoding/json"
	"go/format"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// formatFinding is a finding record as these tests read it: where it stands and which rule made it.
type formatFinding struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Rule string `json:"rule"`
}

// findingsIn are the finding records of stream, in order.
func findingsIn(test *testing.T, stream string) []formatFinding {
	test.Helper()
	var found []formatFinding
	for line := range strings.Lines(stream) {
		if !strings.HasPrefix(line, `{"kind":"finding"`) {
			continue
		}
		var finding formatFinding
		if decodeError := json.Unmarshal([]byte(line), &finding); decodeError != nil {
			test.Fatalf("reading the finding %s: %v", line, decodeError)
		}
		found = append(found, finding)
	}
	return found
}

// ruleLinesIn are the lines rule reports in file, in the stream's order.
func ruleLinesIn(test *testing.T, stream string, file string, rule string) []int {
	test.Helper()
	var lines []int
	for _, finding := range findingsIn(test, stream) {
		if finding.File == file && finding.Rule == rule {
			lines = append(lines, finding.Line)
		}
	}
	return lines
}

// misformatted is source with three blank lines after its first line, which gofmt makes one, so every line below
// moves up two once it is formatted.
func misformatted(source string) string {
	firstLine, rest, _ := strings.Cut(source, "\n")
	return firstLine + "\n\n\n" + rest
}

// gofmtOf is source as gofmt writes it.
func gofmtOf(test *testing.T, source string) string {
	test.Helper()
	formatted, formatError := format.Source([]byte(source))
	if formatError != nil {
		test.Fatal(formatError)
	}
	return string(formatted)
}

// resolvedTempDirectory is a directory of test's own with its links resolved, as the run names the files below it.
func resolvedTempDirectory(test *testing.T) string {
	test.Helper()
	directory, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	return directory
}

// readText is file's bytes as text.
func readText(test *testing.T, file string) string {
	test.Helper()
	contents, readError := os.ReadFile(file)
	if readError != nil {
		test.Fatal(readError)
	}
	return string(contents)
}

// formatsAtItsOwnPath checks that gofmt reads file, which a build other than the host's checks, as it reads every file
// of ours (#wb98e07): a check reports it unformatted at its own path, a fixing run writes gofmt's bytes there, and a
// check after it is clean. lintRule's findings in file stand on the lines a check of the written file reports, so
// whatever build checked the file read the bytes gofmt wrote, never the ones before. It returns the fixing run's
// stream.
func formatsAtItsOwnPath(test *testing.T, root string, file string, lintRule string, wantExit int) string {
	test.Helper()
	before := readText(test, file)
	// Raw, so each finding names the file as the run did, never the normalized root.
	run := func(extra ...string) string {
		_, stream := runOverRaw(test, root, wantExit, append([]string{"--no-cache"}, extra...)...)
		return stream
	}
	checked := run("--no-fix")
	if lines := ruleLinesIn(test, checked, file, ruleRequireFormatting); len(lines) != 1 {
		test.Fatalf("a check reports %d formatting findings at %s, want 1:\n%s", len(lines), file, checked)
	}
	beforeLines := ruleLinesIn(test, checked, file, lintRule)
	if len(beforeLines) == 0 {
		test.Fatalf("a check reports no %s finding at %s, so its line proves nothing:\n%s", lintRule, file, checked)
	}
	fixed := run()
	if written := readText(test, file); written != gofmtOf(test, before) {
		test.Fatalf("the fixing run left %s as\n%s\nwant gofmt's\n%s", file, written, gofmtOf(test, before))
	}
	after := run("--no-fix")
	if lines := ruleLinesIn(test, after, file, ruleRequireFormatting); len(lines) != 0 {
		test.Errorf("a check after the fixing run still reports %s unformatted:\n%s", file, after)
	}
	fixedLines := ruleLinesIn(test, fixed, file, lintRule)
	afterLines := ruleLinesIn(test, after, file, lintRule)
	if !slices.Equal(fixedLines, afterLines) || slices.Equal(fixedLines, beforeLines) {
		test.Errorf("%s's %s findings stand on lines %v in the fixing run, %v in a check of the written file and %v "+
			"before it, so the fixing run read bytes gofmt had not written", file, lintRule, fixedLines, afterLines,
			beforeLines)
	}
	return fixed
}

// A file only another build compiles is formatted at its own path, and the build that lints it reads the bytes gofmt
// wrote, so its findings stand on the written file's lines.
func TestAFileOnlyAnotherBuildCompilesIsFormatted(test *testing.T) {
	test.Parallel()
	root := resolvedTempDirectory(test)
	windowsOnly := filepath.Join(root, "only_windows.go")
	writeTreeAt(test, root, map[string]string{
		"go.mod":  "module example.com/everyfile\n\ngo 1.27\n",
		"host.go": "package everyfile\n\n// Host is a fixture.\nfunc Host() int {\n\treturn 1\n}\n",
		"only_windows.go": misformatted("package everyfile\n\nimport \"fmt\"\n\n// Windows is a fixture.\n" +
			"func Windows() string {\n\treturn fmt.Sprintf(\"%d\", \"text\")\n}\n"),
	})
	formatsAtItsOwnPath(test, root, windowsOnly, "cohere-go/printf", exitFindings)
}

// A placed file of ours is formatted at its own path, never at a name in the module it is placed in, whose tree is
// byte for byte what it was, and its placed build reads the bytes gofmt wrote.
func TestAPlacedFileIsFormattedAtItsOwnPath(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	alpha := filepath.Join(root, "oracles", "rules", "alpha", "oracle.go")
	writeTreeAt(test, root, map[string]string{"oracles/rules/alpha/oracle.go": misformatted(readText(test, alpha))})
	module := filepath.Join(root, "tool")
	before := treeBytes(test, module)
	formatsAtItsOwnPath(test, root, alpha, "cohere-go/consistency-no-uppercase-initialism", exitFindings)
	after := treeBytes(test, module)
	if len(after) != len(before) {
		test.Errorf("the module holds %d files after the run, %d before", len(after), len(before))
	}
	for file, contents := range before {
		if after[file] != contents {
			test.Errorf("the run changed %s, a file of the module the package is placed in", file)
		}
	}
}

// A file the ignore patterns leave out is never ours, so gofmt neither reads nor counts it, whichever build compiles
// it.
func TestAnIgnoredFileOnlyAnotherBuildCompilesIsNeverFormatted(test *testing.T) {
	test.Parallel()
	root := resolvedTempDirectory(test)
	ignored := misformatted("package vendored\n\n// Windows is a fixture.\nfunc Windows() int {\n\treturn 1\n}\n")
	writeTreeAt(test, root, map[string]string{
		"go.mod":  "module example.com/ignored\n\ngo 1.27\n",
		"host.go": "package ignored\n\n// Host is a fixture.\nfunc Host() int {\n\treturn 1\n}\n",
		"Cohere.jsonc": `{"ignorePatterns": [{"pattern": "vendored/**", "reason": "Vendored code, kept byte for ` +
			`byte.", "kind": "ThirdParty"}], "rules": {}}`,
		"vendored/only_windows.go": ignored,
	})
	file := filepath.Join(root, "vendored", "only_windows.go")
	_, fixed := runOverRaw(test, root, exitClean, "--no-cache")
	if written := readText(test, file); written != ignored {
		test.Errorf("the run rewrote %s, which the ignore patterns leave out:\n%s", file, written)
	}
	if !strings.Contains(fixed, `"filesConsidered":1,`) {
		test.Errorf("the fix record counts more than the host's one file:\n%s", fixed)
	}
	if lines := ruleLinesIn(test, fixed, file, ruleRequireFormatting); len(lines) != 0 {
		test.Errorf("the run reports %s, which the ignore patterns leave out:\n%s", file, fixed)
	}
}
