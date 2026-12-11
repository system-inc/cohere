package dispatch

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// To a pipe or a file, a step and a note print nothing; a failure always prints (#ytqqv8v).
func TestProgressOffATerminalSaysOnlyFailures(test *testing.T) {
	test.Parallel()

	var out bytes.Buffer
	progress := NewProgress(&out, false, false)
	progress.Step("cohere: building from commit %s", "abc")
	progress.Note("cohere: pruned %d", 3)
	progress.Clear()
	if out.Len() != 0 {
		test.Fatalf("a step and a note printed off a terminal: %q", out.String())
	}
	progress.Fail("cohere: the cache was not pruned: %s", "denied")
	if out.String() != "cohere: the cache was not pruned: denied\n" {
		test.Fatalf("a failure printed %q", out.String())
	}
}

// On a terminal a step is one dim line that the next step rewrites and Clear removes, so the report
// that follows starts on a clean row; a failure clears it first; a long step is kept to one row.
//
// Not parallel: it sets and clears NO_COLOR with test.Setenv, which a parallel test may not call.
func TestProgressOnATerminalIsOneLineThatClears(test *testing.T) {
	test.Setenv("NO_COLOR", "")
	if unsetError := os.Unsetenv("NO_COLOR"); unsetError != nil {
		test.Fatal(unsetError)
	}
	var out bytes.Buffer
	progress := NewProgress(&out, false, true)
	progress.Step("cohere: building from commit %s", "abc")
	progress.Step("cohere: extracting the compiler")
	progress.Note("cohere: pruned 3")
	progress.Clear()
	want := "\r\x1b[2K\x1b[2mcohere: building from commit abc\x1b[22m" +
		"\r\x1b[2K\x1b[2mcohere: extracting the compiler\x1b[22m" +
		"\r\x1b[2K"
	if out.String() != want {
		test.Fatalf("on a terminal:\n got %q\nwant %q", out.String(), want)
	}

	out.Reset()
	progress.Step("%s", strings.Repeat("x", 200))
	progress.Fail("cohere: failed")
	got := out.String()
	if !strings.Contains(got, strings.Repeat("x", stepWidth-1)+"…") ||
		strings.Contains(got, strings.Repeat("x", stepWidth)) {
		test.Errorf("a long step was not kept to one row: %q", got)
	}
	if !strings.HasSuffix(got, "\r\x1b[2Kcohere: failed\n") {
		test.Errorf("a failure did not clear the step first: %q", got)
	}

	out.Reset()
	test.Setenv("NO_COLOR", "1")
	NewProgress(&out, false, true).Step("cohere: building")
	if strings.Contains(out.String(), "\x1b[2m") {
		test.Errorf("NO_COLOR still dimmed the step: %q", out.String())
	}
}

// With --verbose every step and note prints in full, a line each, as it always did.
func TestProgressVerboseSaysEverything(test *testing.T) {
	test.Parallel()

	var out bytes.Buffer
	progress := NewProgress(&out, true, true)
	progress.Step("cohere: building from commit %s", "abc")
	progress.Note("cohere: pruned %d", 3)
	progress.Clear()
	if out.String() != "cohere: building from commit abc\ncohere: pruned 3\n" {
		test.Fatalf("verbose printed %q", out.String())
	}
}

// The golden case, through the real launcher on a checkout written as git leaves one: a run that rebuilds, and
// a run after it that does not, each print exactly what cohere prints and nothing of the launcher's, when stderr
// is not a terminal. --verbose still names the build. The fixture's cohere prints one line, standing in for the
// footer. The launcher is a child, out of reach of the git its paths run, so its git is this test binary, first on
// the child's own `PATH`, replaying the fixture's recorded answers; this process's `PATH` is left alone.
func TestALaunchedRunPrintsOnlyCoheresOwnOutputOffATerminal(test *testing.T) {
	test.Parallel()

	fixture := newCommittedFixture(test)
	recordedGit := recordedGitDirectory(test)
	replay := fixture.replay.writeFile()
	launcher := filepath.Join(test.TempDir(), "cohere-dispatch")
	build_inputs.Record(test, ".", "../../../command/cohere-dispatch")
	if output, outputError := exec.Command(
		"go",
		"build",
		"-o",
		launcher,
		"../../../command/cohere-dispatch",
	).CombinedOutput(); outputError != nil {
		test.Fatalf("building the launcher: %v\n%s", outputError, output)
	}
	// The launcher keeps its cache in the checkout, and builds through the toolchain's own Go cache.
	if createDirectoryError := os.MkdirAll(
		filepath.Join(fixture.superproject, ".cache", "cohere"),
		0o755,
	); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}

	launch := func(arguments ...string) string {
		test.Helper()
		command := exec.Command(launcher, arguments...)
		command.Dir = fixture.superproject
		// The launcher lives outside the fixture's checkout, so the checkout is named, as a person names theirs.
		command.Env = append(
			os.Environ(),
			SourceVariable+"="+fixture.superproject,
			"COHERE_WAIT=1",
			"PATH="+recordedGit+string(os.PathListSeparator)+os.Getenv("PATH"),
			replay,
		)
		output, outputError := command.CombinedOutput()
		if outputError != nil {
			test.Fatalf("the launcher failed: %v\n%s", outputError, output)
		}
		return string(output)
	}

	for _, run := range []string{"a run that rebuilds", "a run that does not"} {
		if output := launch(); output != "rule=one compiler=pinned\n" {
			test.Fatalf("%s printed more than cohere's own output:\n%q", run, output)
		}
	}

	writeFile(
		test,
		filepath.Join(fixture.superproject, "rules", "rules.go"),
		"package rules\n\nconst Value = \"two\"\n",
	)
	fixture.commit(test, committedFixtureRulesTwo, "rules/rules.go")
	output := launch("--verbose")
	if !strings.Contains(output, "cohere: building from commit") ||
		!strings.HasSuffix(output, "rule=two compiler=pinned\n") {
		test.Fatalf("a --verbose rebuild does not name the build, or lost cohere's output:\n%s", output)
	}
}

// What a prune removed is in the prune log and, under --verbose, on screen; a default run says nothing of
// it. The cache here has binaries the prune removes, so the silence is not a prune that found nothing.
//
// Not parallel: it swaps the package variable Report, which every build and prune writes through.
func TestAPruneIsSilentUnlessVerbose(test *testing.T) {
	for _, verbose := range []bool{false, true} {
		paths, _ := seedPruneCache(test)
		var out bytes.Buffer
		previous := Report
		Report = NewProgress(&out, verbose, false)
		pruneAfterBuild(paths, filepath.Join(paths.BinaryDirectory(), "cohere-"+platformTag()+"-keepme0000000000"), "")
		Report = previous

		log, readError := os.ReadFile(paths.PruneLogPath())
		if readError != nil || !strings.Contains(string(log), "removed") {
			test.Fatalf("the prune removed nothing, so its silence proves nothing: %q, %v", log, readError)
		}
		switch {
		case !verbose && out.Len() != 0:
			test.Errorf("a default run printed the prune: %q", out.String())
		case verbose && !strings.Contains(out.String(), "cohere: pruned "):
			test.Errorf("a --verbose run did not print the prune: %q", out.String())
		}
	}
}

// SwiftPM's own lines are kept off a default run, stream under --verbose, and are quoted by a build that
// fails. The swift on the path here prints what SwiftPM prints and, asked where it put the product, names
// a directory holding one.
//
// Not parallel: it swaps the package variable Report, which every build writes through, and puts a fake
// swift first on `PATH` with test.Setenv.
func TestSwiftPmSpeaksOnlyUnderVerboseOrOnFailure(test *testing.T) {
	bin := test.TempDir()
	product := test.TempDir()
	writeFile(test, filepath.Join(product, "cohere-swift"), "#!/bin/sh\n")
	fake := "#!/bin/sh\ncase \"$*\" in\n*--show-bin-path*) echo " + product + " ;;\n" +
		"*) echo 'Building for production...'; echo '[Computing dependencies]'; exit ${FAKE_SWIFT_EXIT:-0} ;;\nesac\n"
	if writeError := executable_testing.WriteFile(filepath.Join(bin, "swift"), []byte(fake), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	build := func(verbose bool) (string, error) {
		test.Helper()
		var out bytes.Buffer
		previous := Report
		Report = NewProgress(&out, verbose, false)
		defer func() { Report = previous }()
		buildSwiftProductWithSwiftPmError := buildSwiftProductWithSwiftPm(
			Run{Progress: Report},
			test.TempDir(),
			test.TempDir(),
			filepath.Join(test.TempDir(), "bin", "cohere-swift"),
			nil,
		)
		return out.String(), buildSwiftProductWithSwiftPmError
	}

	if output, buildError := build(false); buildError != nil || output != "" {
		test.Fatalf("a default build printed %q (%v)", output, buildError)
	}
	if output, buildError := build(true); buildError != nil || !strings.Contains(output, "Building for production...") {
		test.Fatalf("a --verbose build did not stream SwiftPM's lines: %q (%v)", output, buildError)
	}
	test.Setenv("FAKE_SWIFT_EXIT", "1")
	if _, buildError := build(
		false,
	); buildError == nil || !strings.Contains(buildError.Error(), "[Computing dependencies]") {
		test.Fatalf("a failed build does not quote what SwiftPM said: %v", buildError)
	}
}
