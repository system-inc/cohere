package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestContractRunRendersAGoStreamInGoWords renders a clean cohere-go's stream through the renderer Swift
// uses, and holds that every sentence names cohere-go's world: a Swift word in a Go run's output would
// tell a reader the wrong language checked their code.
// Not parallel: it renders a check run through contractRun, whose record acceptors set testInvocation's
// summary
func TestContractRunRendersAGoStreamInGoWords(test *testing.T) {
	restorePackageStateAfter(test)
	testInvocation.summary = runSummary{}
	output, exitCode, renderRecordsInError := renderRecordsIn(test, goLanguage("module"), contractModeCheck,
		contractFixture(test, "GoClean.jsonl"), 0, nil)
	if renderRecordsInError != nil || exitCode != 0 {
		test.Fatalf("exit %d, err %v\n%s", exitCode, renderRecordsInError, output)
	}
	requireLines(test, output,
		"module described in 96ms",
		"4 Go files in the module, 3 of them ours\n",
		"types: 0 diagnostics over 3 files in 240ms\n",
		"  not checked: /project/internal/schema/schema_generated.go (ignored by git)\n",
		" module 96ms",
	)
	forbidLines(test, output, "Swift", "swift", "package")
	// The fixture leaves out only a file git ignores, which nobody expects checked, so a clean run keeps no gap.
	// It carried `marked // Code generated`, which the child stopped giving when a generated file stayed ours,
	// and every other reason is a gap (TestAGoRunNamesAFileOnlyAnotherPlatformBuilds).
	if len(testInvocation.summary.Gaps.Unchecked) != 0 {
		test.Errorf("a clean Go run kept the gap %v", testInvocation.summary.Gaps.Unchecked)
	}
}

// TestAGoRunNamesAFileOnlyAnotherPlatformBuilds: under `--host-build-only` cohere-go checks the host's build
// alone, so a file only another platform builds was never loaded, whatever it holds, and an `_windows.go` file's
// finding is one no run on a Mac reports. A green run there names each such file as a Go file not checked: an
// `_windows.go` file, a file `//go:build linux`, and one that imports "C" while cgo is off, in the footer, under
// `--json` with its reason, and in the account file by file. It stays green with the exit it had, since a gap is
// never a failure. A file git ignores is one nobody expects checked and stays out of the gap, and so is one a run of
// every build says another build checked, whose reason names the build and whose account line says that build
// checked it (#72n9mq0).
// Not parallel: it renders a check run through contractRun, whose record acceptors set testInvocation's
// summary, which it reads back
func TestAGoRunNamesAFileOnlyAnotherPlatformBuilds(test *testing.T) {
	restorePackageStateAfter(test)
	// The child's words on a Mac (internal/go_language/load/excluded.go).
	const constraintsReason = "excluded by build constraints on darwin/arm64"
	const cgoReason = `imports "C", and cgo is off for darwin/arm64`
	stream := contractFixture(test, "GoClean.jsonl")
	stream[1] = projectRecordAt(test, stream[1], "/project", []excludedFile{
		{"/project/internal/native/native.go", cgoReason},
		{"/project/internal/open/open_linux.go", constraintsReason},
		{"/project/internal/open/open_windows.go", constraintsReason},
		{"/project/internal/separator/separator_windows.go", "checked by the windows/arm64 build"},
		{"/project/scratch.go", "ignored by git"},
	})

	testInvocation.summary = runSummary{}
	output, exitCode, renderRecordsInError := renderRecordsIn(test, goLanguage("module"), contractModeCheck, stream, 0,
		nil)
	if renderRecordsInError != nil || exitCode != 0 {
		test.Fatalf("a clean Go run with a gap exited %d, err %v, want the 0 it exits without one:\n%s",
			exitCode, renderRecordsInError, output)
	}
	wantGap := []uncheckedContractFile{
		{File: "/project/internal/native/native.go", Reason: cgoReason, Language: "Go"},
		{File: "/project/internal/open/open_linux.go", Reason: constraintsReason, Language: "Go"},
		{File: "/project/internal/open/open_windows.go", Reason: constraintsReason, Language: "Go"},
	}
	if !reflect.DeepEqual(testInvocation.summary.Gaps.Unchecked, wantGap) {
		test.Errorf("the gap is %v, want %v: every file only another platform builds, and not what git ignores "+
			"or another build checked",
			testInvocation.summary.Gaps.Unchecked, wantGap)
	}
	for _, file := range wantGap {
		requireLines(test, output, "  not checked: "+file.File+" ("+file.Reason+")\n")
	}
	// The file another build checked was checked, and the account says by which build, never "not checked".
	requireLines(test, output,
		"  checked by the windows/arm64 build: /project/internal/separator/separator_windows.go\n")
	forbidLines(test, output, "not checked: /project/internal/separator/separator_windows.go")

	if testInvocation.summary.failed() {
		test.Errorf("the gap failed the run: %+v", testInvocation.summary.Gaps)
	}
	line := footer(testInvocation.summary, plain, footerOptions{})
	if !strings.HasPrefix(line, "✓ 💎") || !strings.Contains(line, " • ⚠ 3 Go files not checked") {
		test.Errorf("the footer is %q, want a green verdict with the three files counted in Go's words", line)
	}
	if strings.Contains(line, "Swift") {
		test.Errorf("the footer counts a Go run's files in Swift's words: %q", line)
	}

	// The list as `--json` writes it: each file with its reason and its language, under the key the schema names.
	encoded, encodeError := json.Marshal(summaryAsJson(testInvocation.summary))
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	var decoded struct {
		Verdict string `json:"verdict"`
		Gaps    struct {
			Unchecked []map[string]string `json:"unchecked"`
		} `json:"gaps"`
	}
	if decodeError := json.Unmarshal(encoded, &decoded); decodeError != nil {
		test.Fatal(decodeError)
	}
	wantJson := []map[string]string{}
	for _, file := range wantGap {
		wantJson = append(wantJson, map[string]string{"file": file.File, "reason": file.Reason, "language": "Go"})
	}
	if !reflect.DeepEqual(decoded.Gaps.Unchecked, wantJson) {
		test.Errorf("under --json the gap is %v, want %v:\n%s", decoded.Gaps.Unchecked, wantJson, encoded)
	}
	if decoded.Verdict != "pass" {
		test.Errorf("under --json the verdict is %q, want the pass a gap never turns:\n%s", decoded.Verdict, encoded)
	}
}

// goStreamWithheld is the Go contract's clean stream with the two withheld fields added to its types record as
// given, as a Linux load reaching `net` writes them.
func goStreamWithheld(test *testing.T, withheldFields string) []string {
	test.Helper()
	lines := contractFixture(test, "GoClean.jsonl")
	for index, line := range lines {
		if strings.HasPrefix(line, `{"kind":"types"`) {
			lines[index] = strings.TrimSuffix(line, "}") + "," + withheldFields + "}"
			return lines
		}
	}
	test.Fatal("GoClean.jsonl holds no types record")
	return nil
}

// renderGoStreamAs renders a Go stream under one output mode from a fresh summary, and gives the output with the
// summary the run left.
func renderGoStreamAs(test *testing.T, mode outputMode, lines []string) (string, runSummary) {
	test.Helper()
	return renderGoStreamStartedAt(test, mode, lines, time.Now())
}

// renderGoStreamStartedAt is renderGoStreamAs for a process that started at processStart (see renderRecordsStartedAt).
func renderGoStreamStartedAt(
	test *testing.T,
	mode outputMode,
	lines []string,
	processStart time.Time,
) (string, runSummary) {
	test.Helper()
	testInvocation.output, testInvocation.summary = outputSettings{Mode: mode}, runSummary{}
	output, exitCode, renderRecordsError := renderRecordsStartedAt(
		test,
		goLanguage("module"),
		contractModeCheck,
		lines,
		0,
		nil,
		processStart,
	)
	if renderRecordsError != nil || exitCode != 0 {
		test.Fatalf("exit %d, err %v\n%s", exitCode, renderRecordsError, output)
	}
	return output, testInvocation.summary
}

// summaryJsonOf is the summary line a `--json` run printed, or a failure naming the output when there is none.
func summaryJsonOf(test *testing.T, output string) string {
	test.Helper()
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, `"kind":"summary"`) {
			return line
		}
	}
	test.Fatalf("no summary line in:\n%s", output)
	return ""
}

// A Go run that withheld type errors in a dependency's cgo files, and gave some of its declarations without bodies,
// says so: one count line under the types line and each file by name in the account `--verbose` prints, one
// marker in the footer every view ends with, both fields in `--json`'s gaps, and neither fails the run, since
// what was withheld is not the project's to fix.
// Not parallel: it swaps testInvocation's output and summary, which the record acceptors set
func TestContractRunSaysWhatAGoRunWithheldForCgo(test *testing.T) {
	restorePackageStateAfter(test)
	withheld := goStreamWithheld(test,
		`"withheldInDependencyCgo":[{"package":"net","file":"/goroot/src/net/cgo_unix.go","errors":1}],`+
			`"withheldDependencyCgoDeclarations":14`)

	verbose, summary := renderGoStreamAs(test, outputVerbose, withheld)
	requireLines(test, verbose,
		"types: 0 diagnostics over 3 files in 240ms\n"+
			"  types: withheld 1 type error in 1 file of dependencies with cgo, and 14 of their declarations were "+
			"given without bodies or initial values, since no cgo tool ran\n"+
			"  types: withheld 1 type error in /goroot/src/net/cgo_unix.go (package net)\n",
	)
	wantFiles := []withheldCgoFile{{Package: "net", File: "/goroot/src/net/cgo_unix.go", Errors: 1}}
	if !reflect.DeepEqual(summary.Gaps.WithheldInDependencyCgo, wantFiles) {
		test.Errorf("the gap's files are %v, want %v", summary.Gaps.WithheldInDependencyCgo, wantFiles)
	}
	if summary.Gaps.WithheldDependencyCgoDeclarations != 14 {
		test.Errorf("the gap counts %d declarations, want 14", summary.Gaps.WithheldDependencyCgoDeclarations)
	}
	if summary.failed() {
		test.Errorf("what a run withheld for cgo failed it: %+v", summary.Gaps)
	}

	const marker = " • ⚠ cgo withheld: 1 type error in 1 dependency file, 14 declarations"
	requireLines(test, verbose, marker)
	human, _ := renderGoStreamAs(test, outputHuman, withheld)
	requireLines(test, human, marker)
	forbidLines(test, human, "types: withheld", "cgo_unix.go")

	jsonOutput, _ := renderGoStreamAs(test, outputJson, withheld)
	var decoded struct {
		Verdict string `json:"verdict"`
		Gaps    struct {
			WithheldInDependencyCgo           []withheldCgoFile `json:"withheldInDependencyCgo"`
			WithheldDependencyCgoDeclarations int               `json:"withheldDependencyCgoDeclarations"`
		} `json:"gaps"`
	}
	summaryLine := summaryJsonOf(test, jsonOutput)
	if decodeError := json.Unmarshal([]byte(summaryLine), &decoded); decodeError != nil {
		test.Fatalf("the summary line does not decode: %v\n%s", decodeError, summaryLine)
	}
	if !reflect.DeepEqual(decoded.Gaps.WithheldInDependencyCgo, wantFiles) ||
		decoded.Gaps.WithheldDependencyCgoDeclarations != 14 || decoded.Verdict != "pass" {
		test.Errorf("under --json the summary is %+v, want both gaps and a pass:\n%s", decoded, summaryLine)
	}
}

// A Go run that withheld nothing, as on macOS, says nothing of it: no line in the account, no marker in the
// footer, and neither field in `--json`'s gaps.
// Not parallel: it swaps testInvocation's output and summary, which the record acceptors set
func TestContractRunSaysNothingWhenAGoRunWithheldNothing(test *testing.T) {
	restorePackageStateAfter(test)
	nothing := goStreamWithheld(test, `"withheldInDependencyCgo":[],"withheldDependencyCgoDeclarations":0`)

	verbose, _ := renderGoStreamAs(test, outputVerbose, nothing)
	requireLines(test, verbose, "types: 0 diagnostics over 3 files in 240ms\n")
	forbidLines(test, verbose, "withheld", "cgo")
	human, _ := renderGoStreamAs(test, outputHuman, nothing)
	forbidLines(test, human, "withheld", "cgo")

	jsonOutput, _ := renderGoStreamAs(test, outputJson, nothing)
	forbidLines(test, summaryJsonOf(test, jsonOutput), "withheldInDependencyCgo", "withheldDependencyCgoDeclarations")
}

// A Go run whose go list ran beside a go.work with no side copy of it says go may have rewritten its go.work.sum: the
// file by name in the account `--verbose` prints, one marker in the footer every view ends with, and the file in
// `--json`'s gaps. It fails nothing, since every file was checked (#34r3v1y), and a run whose summary names none says
// nothing.
// Not parallel: it swaps testInvocation's output and summary, which the record acceptors set
func TestContractRunNamesEachGoWorkSumGoListMayHaveRewritten(test *testing.T) {
	restorePackageStateAfter(test)
	unguarded := contractFixture(test, "GoClean.jsonl")
	summaryIndex := slices.IndexFunc(unguarded, func(line string) bool {
		return strings.HasPrefix(line, `{"kind":"summary"`)
	})
	if summaryIndex < 0 {
		test.Fatal("GoClean.jsonl holds no summary record")
	}
	unguarded[summaryIndex] = strings.TrimSuffix(unguarded[summaryIndex], "}") +
		`,"unguardedWorkspaceSums":["/work/go.work.sum"]}`

	verbose, summary := renderGoStreamAs(test, outputVerbose, unguarded)
	requireLines(test, verbose, "  go list may have rewritten /work/go.work.sum\n")
	if !slices.Equal(summary.Gaps.UnguardedWorkspaceSums, []string{"/work/go.work.sum"}) {
		test.Errorf("the gap names %q, want /work/go.work.sum", summary.Gaps.UnguardedWorkspaceSums)
	}
	if summary.failed() {
		test.Errorf("a go.work.sum go may have rewritten failed the run: %+v", summary.Gaps)
	}
	const marker = " • ⚠ go list may have rewritten go.work.sum"
	requireLines(test, verbose, marker)
	human, _ := renderGoStreamAs(test, outputHuman, unguarded)
	requireLines(test, human, marker)
	jsonOutput, _ := renderGoStreamAs(test, outputJson, unguarded)
	requireLines(test, summaryJsonOf(test, jsonOutput), `"unguardedWorkspaceSums":["/work/go.work.sum"]`)

	clean, _ := renderGoStreamAs(test, outputVerbose, contractFixture(test, "GoClean.jsonl"))
	forbidLines(test, clean, "go.work.sum")
	cleanJson, _ := renderGoStreamAs(test, outputJson, contractFixture(test, "GoClean.jsonl"))
	forbidLines(test, summaryJsonOf(test, cleanJson), "unguardedWorkspaceSums")
}

// A Go run whose go command is another release than cohere-go's, so go list listed its packages, says both versions
// and the way out: in the account `--verbose` prints, as one note in the footer every view ends with, and in
// `--json`'s summary. It is no gap and fails nothing, the exit 0 and the pass unmoved, since go list's listing is exact
// (#10jd42n), and a run whose summary says nothing of the versions says nothing.
// Not parallel: it swaps testInvocation's output and summary, which the record acceptors set
func TestContractRunSaysTheGoVersionsWhenTheyDiffer(test *testing.T) {
	restorePackageStateAfter(test)
	differing := contractFixture(test, "GoClean.jsonl")
	summaryIndex := slices.IndexFunc(differing, func(line string) bool {
		return strings.HasPrefix(line, `{"kind":"summary"`)
	})
	if summaryIndex < 0 {
		test.Fatal("GoClean.jsonl holds no summary record")
	}
	differing[summaryIndex] = strings.TrimSuffix(differing[summaryIndex], "}") +
		`,"goVersionsDiffer":{"goCommand":"go1.27.4","builtWith":"go1.27.1"}}`

	// renderGoStreamAs holds every rendering to exit 0, so the note moving the exit fails there.
	verbose, summary := renderGoStreamAs(test, outputVerbose, differing)
	requireLines(test, verbose, "  listing: the go command is go1.27.4 and cohere was built with go1.27.1, so go "+
		"list listed the packages, which is slower; install Go go1.27.1, or build cohere from source, to list in "+
		"process\n")
	clean, cleanRun := renderGoStreamAs(test, outputVerbose, contractFixture(test, "GoClean.jsonl"))
	if summary.failed() || !reflect.DeepEqual(summary.Gaps, cleanRun.Gaps) {
		test.Errorf("the versions differing failed the run or read as a gap: %+v", summary.Gaps)
	}
	const note = " • ⚠ the go command is go1.27.4 and cohere was built with go1.27.1, so go list listed the " +
		"packages, which is slower; install Go go1.27.1, or build cohere from source, to list in process"
	requireLines(test, verbose, note)
	human, _ := renderGoStreamAs(test, outputHuman, differing)
	requireLines(test, human, note)
	forbidLines(test, human, "✗")
	jsonOutput, _ := renderGoStreamAs(test, outputJson, differing)
	summaryLine := summaryJsonOf(test, jsonOutput)
	requireLines(test, summaryLine, `"goVersionsDiffer":{"goCommand":"go1.27.4","builtWith":"go1.27.1"}`,
		`"verdict":"pass"`)

	forbidLines(test, clean, "listing:", "cohere was built with")
	cleanJson, _ := renderGoStreamAs(test, outputJson, contractFixture(test, "GoClean.jsonl"))
	forbidLines(test, summaryJsonOf(test, cleanJson), "goVersionsDiffer")
}

// The count line says each part only when there is some, in the singular where there is one.
func TestWithheldCgoSentenceCountsEachPartItHas(test *testing.T) {
	test.Parallel()
	net := withheldCgoFile{Package: "net", File: "/goroot/src/net/cgo_unix.go", Errors: 1}
	user := withheldCgoFile{Package: "os/user", File: "/goroot/src/os/user/cgo_lookup_unix.go", Errors: 2}
	for _, check := range []struct {
		files        []withheldCgoFile
		declarations int
		want         string
	}{
		{nil, 0, ""},
		{[]withheldCgoFile{}, 0, ""},
		{[]withheldCgoFile{net}, 1, "withheld 1 type error in 1 file of dependencies with cgo, and 1 of their " +
			"declarations was given without bodies or initial values, since no cgo tool ran"},
		{[]withheldCgoFile{net, user}, 0, "withheld 3 type errors in 2 files of dependencies with cgo, since no cgo " +
			"tool ran"},
		{nil, 1, "1 declaration of dependencies with cgo was given without bodies or initial values, since no cgo " +
			"tool ran"},
		{nil, 14, "14 declarations of dependencies with cgo were given without bodies or initial values, since no " +
			"cgo tool ran"},
	} {
		if got := withheldCgoSentence(check.files, check.declarations); got != check.want {
			test.Errorf("%v and %d declarations:\n got  %q\n want %q", check.files, check.declarations, got, check.want)
		}
	}
}

// TestContractRunLabelsAGoCompilerFindingGo holds that a compiler finding with no group of its own carries
// the Go compiler's label where a rule goes, as a Swift one carries swiftc's.
// Not parallel: it swaps testInvocation's output and summary, and acceptFinding counts into
// its summary
func TestContractRunLabelsAGoCompilerFindingGo(test *testing.T) {
	restorePackageStateAfter(test)
	testInvocation.output, testInvocation.summary = outputSettings{Mode: outputHuman}, runSummary{}

	var out bytes.Buffer
	stream := bufio.NewWriter(&out)
	run := newContractRun(testInvocation, stream, contractModeCheck, goLanguage("module"), "", time.Now())
	record := &contractFindingRecord{Source: "compiler", File: "internal/thing/thing.go", Line: 3, Column: 7,
		Severity: "error", Message: "undefined: missing"}
	if acceptFindingError := run.acceptFinding(record); acceptFindingError != nil {
		test.Fatal(acceptFindingError)
	}
	flushStream(test, stream)
	if want := "internal/thing/thing.go:3:7 error go undefined: missing\n"; out.String() != want {
		test.Errorf("finding:\n got  %q\n want %q", out.String(), want)
	}
}

// TestContractRunVersionInGoWords holds cohere-go's `--version` lines: its own provenance line, the
// modified-tree warning when its provenance says so, and never a source-commit line, since nothing builds
// cohere-go from a commit on the front door's behalf.
func TestContractRunVersionInGoWords(test *testing.T) {
	test.Parallel()
	provenance := contractFixture(test, "GoClean.jsonl")[0]

	render := func(provenanceLine string, sourceCommit string) string {
		var out bytes.Buffer
		stream := bufio.NewWriter(&out)
		run := newContractRun(testInvocation, stream, contractModeVersion, goLanguage("module"), "", time.Now())
		run.swiftSourceCommit = sourceCommit
		if acceptError := run.accept([]byte(provenanceLine)); acceptError != nil {
			test.Fatal(acceptError)
		}
		if _, finishError := run.finish(0, "exited 0"); finishError != nil {
			test.Fatal(finishError)
		}
		flushStream(test, stream)
		return out.String()
	}

	clean := render(provenance, "a97349d9534c52c831ec0835fe7ceba880637fd1")
	requireLines(
		test,
		clean,
		"\n  swift contract: 4\ngo: cohere-go 0.1.0 (commit dev, go1.27.0 darwin/arm64, contract 4)\n",
	)
	forbidLines(test, clean, "modified tree", "identical to commit", "swift:", "Swift", "swift-syntax")

	modified := render(strings.Replace(provenance, `"sourceTreeModified":false`, `"sourceTreeModified":true`, 1), "")
	requireLines(test, modified,
		"go: cohere-go 0.1.0 (commit dev, go1.27.0 darwin/arm64, contract 4)\n",
		"  cohere-go was built from a modified tree, so no commit reproduces it\n",
	)
}
