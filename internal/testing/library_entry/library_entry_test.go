package library_entry_test

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/system-inc/cohere"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/sealed_git"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// builtProgram is one command built once for this package's run, in a directory TestMain removes.
type builtProgram struct {
	once       sync.Once
	directory  string
	path       string
	output     []byte
	buildError error
}

// The two programs the tests run: the cohere binary, and the host that embeds cohere as `host cohere`.
var (
	cohereBinary builtProgram
	hostBinary   builtProgram
	// Two builds of the host that differ in one stamped value alone, which makes them two binaries.
	hostVariantA builtProgram
	hostVariantB builtProgram
)

// builtPrograms are every program a test may have built, for TestMain to remove.
var builtPrograms = []*builtProgram{&cohereBinary, &hostBinary, &hostVariantA, &hostVariantB}

func TestMain(main *testing.M) {
	// Every git this test binary starts reads none of the machine's configuration: the run it links starts git.
	if sealError := sealed_git.Seal(); sealError != nil {
		// Ignored: the process exits failed whether or not the reason reaches standard error.
		_, _ = fmt.Fprintln(os.Stderr, sealError)
		os.Exit(1)
	}
	// And every go it starts, the builds of the programs the tests run, reads none of the machine's Go configuration:
	// a cache of the process's own with no cache program, no `GOFLAGS` and no go env file.
	goCacheError := own_go_cache.Seal()
	if goCacheError != nil {
		// Ignored: the process exits failed whether or not the reason reaches standard error.
		_, _ = fmt.Fprintln(os.Stderr, goCacheError)
		os.Exit(1)
	}
	code := main.Run()
	fixtureCopiesError := fixture_copy.Remove()
	if fixtureCopiesError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}

	for _, built := range builtPrograms {
		if built.directory == "" {
			continue
		}
		if removeError := os.Remove(built.path); removeError != nil && !os.IsNotExist(removeError) {
			panic(removeError)
		}
		if removeError := os.Remove(built.directory); removeError != nil {
			panic(removeError)
		}
	}
	os.Exit(code)
}

// build is the program at packagePath, built on the first call into a directory of its own. A failure to build is
// fatal, never a skip, since a skipped comparison reads exactly like a passing one.
func (built *builtProgram) build(test *testing.T, packagePath string, name string, flags ...string) string {
	test.Helper()
	// The program's code is dead in this test binary, so Go keys a cached pass on its sources only through this.
	build_inputs.Record(test, ".", packagePath)
	built.once.Do(func() {
		built.directory, built.buildError = os.MkdirTemp("", "cohere-embed-test-")
		if built.buildError != nil {
			return
		}
		built.path = filepath.Join(built.directory, name)
		// Unstamped, as this test binary is, since go test stamps none: a build stamped from a modified tree says so
		// in its report, which the run in this process never would.
		build := exec.Command("go", append([]string{"build", "-buildvcs=false"},
			append(flags, "-o", built.path, packagePath)...)...)
		built.output, built.buildError = build.CombinedOutput()
	})
	if built.buildError != nil {
		test.Fatalf("cannot build %s: %v\n%s", packagePath, built.buildError, built.output)
	}
	return built.path
}

// buildCohere is the real binary, command/cohere.
func buildCohere(test *testing.T) string {
	test.Helper()
	return cohereBinary.build(test, "../../../command/cohere", "cohere")
}

// buildHost is the program that embeds cohere as `host cohere`.
func buildHost(test *testing.T) string {
	test.Helper()
	return hostBinary.build(test, "./host", "host")
}

// buildHostVariants are two builds of the host that differ only in the value stamped into variant.
func buildHostVariants(test *testing.T) (string, string) {
	test.Helper()
	return hostVariantA.build(test, "./host", "host", "-ldflags", "-X main.variant=A"),
		hostVariantB.build(test, "./host", "host", "-ldflags", "-X main.variant=B")
}

// writeFiles writes each file of files under directory.
func writeFiles(test *testing.T, directory string, files map[string]string) {
	test.Helper()
	for name, contents := range files {
		path := filepath.Join(directory, name)
		if createError := os.MkdirAll(filepath.Dir(path), 0o755); createError != nil {
			test.Fatal(createError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// writeProject writes a TypeScript project at directory with one lint finding, a `debugger` statement.
func writeProject(test *testing.T, directory string) {
	test.Helper()
	writeFiles(test, directory, map[string]string{
		"tsconfig.json":   "{ \"compilerOptions\": { \"strict\": true, \"noEmit\": true }, \"include\": [\"source\"] }\n",
		"Cohere.ts":       settings_fixture.CohereTypeScript(`{"rules":{"no-debugger":"error"}}`),
		"source/Thing.ts": "export function thing(): number {\n  debugger;\n  return 1;\n}\n",
	})
}

// elapsedTime matches a duration as the report prints it, `1.2s`, `35ms` or `1m02s`.
var elapsedTime = regexp.MustCompile(`\b\d+(\.\d+)?(ms|s|m\d+s)\b`)

// memoryLine matches the report's account of the collector, whole lines.
var memoryLine = regexp.MustCompile(`(?m)^\s*memory: .*\n`)

// memorySize matches an amount of memory as that line prints it.
var memorySize = regexp.MustCompile(`\d+(\.\d+)? [GM]B`)

// memoryLines are the report's accounts of the collector, one per run or child that printed one, with each amount of
// memory, which is the machine's at that moment, made a placeholder.
func memoryLines(report string) []string {
	var lines []string
	for _, line := range memoryLine.FindAllString(report, -1) {
		lines = append(lines, memorySize.ReplaceAllString(strings.TrimSpace(line), "<size>"))
	}
	return lines
}

// normalized is a report with every elapsed time replaced, since two runs of one project never take the same time, and
// the memory lines replaced by memoryLines' answer, which each test states for itself.
func normalized(report string) string {
	return elapsedTime.ReplaceAllString(memoryLine.ReplaceAllString(report, "<memory>\n"), "<time>")
}

// projectRoot is a temporary directory by its real path, which is where a program started in it says it stands.
func projectRoot(test *testing.T) string {
	test.Helper()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	return root
}

// environmentFor is the process's environment with a home and cache of its own, so two runs start cold and neither
// reads what the other recorded, and with each variable of extra over it, each `NAME=value`.
func environmentFor(home string, extra ...string) []string {
	given := []string{"HOME", "XDG_CACHE_HOME", "COHERE_VERDICT_FD"}
	for _, variable := range extra {
		name, _, _ := strings.Cut(variable, "=")
		given = append(given, name)
	}
	kept := slices.DeleteFunc(os.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		return slices.Contains(given, name)
	})
	return append(kept, append([]string{"HOME=" + home, "XDG_CACHE_HOME=", "COHERE_VERDICT_FD="}, extra...)...)
}

// result is what a run said and how it ended.
type result struct {
	output string
	errors string
	code   int
}

// runProgram runs the program at path in directory with the environment given, and returns what it said.
func runProgram(test *testing.T, path string, directory string, environment []string, arguments ...string) result {
	test.Helper()
	command := exec.Command(path, arguments...)
	command.Dir = directory
	command.Env = environment
	var output strings.Builder
	var errorsText strings.Builder
	command.Stdout, command.Stderr = &output, &errorsText
	runError := command.Run()
	if runError == nil {
		return result{output.String(), errorsText.String(), 0}
	}
	exitError, isExit := runError.(*exec.ExitError)
	if !isExit {
		test.Fatalf("running %s: %v", path, runError)
	}
	return result{output.String(), errorsText.String(), exitError.ExitCode()}
}

// runEmbedded runs cohere.Run in this process with invocation, its files made here, and returns what it said.
func runEmbedded(test *testing.T, invocation cohere.Invocation) result {
	test.Helper()
	files := test.TempDir()
	output, outputError := os.Create(filepath.Join(files, "output"))
	if outputError != nil {
		test.Fatal(outputError)
	}
	errorsFile, errorsError := os.Create(filepath.Join(files, "errors"))
	if errorsError != nil {
		test.Fatal(errorsError)
	}
	input, inputError := os.Open(os.DevNull)
	if inputError != nil {
		test.Fatal(inputError)
	}
	invocation.Input, invocation.Output, invocation.Errors = input, output, errorsFile
	exitCode := cohere.Run(invocation)
	for _, file := range []*os.File{input, output, errorsFile} {
		if closeError := file.Close(); closeError != nil {
			test.Fatal(closeError)
		}
	}
	read := func(name string) string {
		contents, readError := os.ReadFile(filepath.Join(files, name))
		if readError != nil {
			test.Fatal(readError)
		}
		return string(contents)
	}
	return result{read("output"), read("errors"), exitCode}
}

// requireSame fails the test where got differs from want, in code, output or errors, once times and memory lines are
// normalized.
func requireSame(test *testing.T, want result, got result) {
	test.Helper()
	if got.code != want.code {
		test.Errorf("exit %d, want %d\n%s\n%s", got.code, want.code, got.output, got.errors)
	}
	if normalized(got.output) != normalized(want.output) {
		test.Errorf("output differs\ngot:\n%s\nwant:\n%s", normalized(got.output), normalized(want.output))
	}
	if normalized(got.errors) != normalized(want.errors) {
		test.Errorf("errors differ\ngot:\n%s\nwant:\n%s", normalized(got.errors), normalized(want.errors))
	}
}

// requireMemoryLines fails the test unless every memory line in report, and at least one, starts with prefix.
func requireMemoryLines(test *testing.T, report string, prefix string) {
	test.Helper()
	lines := memoryLines(report)
	if len(lines) == 0 {
		test.Errorf("the report has no memory line, want one starting %q:\n%s", prefix, report)
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, prefix) {
			test.Errorf("memory line %q, want it to start %q", line, prefix)
		}
	}
}

// verboseArguments is the command line every comparison runs: no fix, no cache, the full report.
var verboseArguments = []string{"--no-fix", "--no-cache", "--verbose"}

// writeTwoProjects writes a root of two projects, each with a finding, and a directory named name in it, which a
// program named the same as that directory must never be mistaken for.
func writeTwoProjects(test *testing.T, name string) string {
	test.Helper()
	root := projectRoot(test)
	writeProject(test, filepath.Join(root, "first"))
	writeProject(test, filepath.Join(root, "second"))
	if name != "" {
		if makeError := os.Mkdir(filepath.Join(root, name), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	return root
}

// TestRunInProcessIsTheBinary holds Run, called in this process, to what the binary does: the same exit code, and the
// same standard output and standard error once elapsed times and the memory line are normalized, for one project,
// which the run checks itself, and for a root of two, where each project is a child started through Self. The
// memory line differs by design, and truthfully: this process is a test binary, which keeps Go's default collector.
func TestRunInProcessIsTheBinary(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	// The memory line each says: this process's own for the one project the run checks itself, and the built binary's
	// for each child of a root of two, which applied the policy as the binary does.
	oneProject := projectRoot(test)
	writeProject(test, oneProject)
	cases := []struct {
		name         string
		root         string
		memoryPrefix string
	}{
		{"one project", oneProject, "memory: the collector runs at Go's default, since this is a test binary"},
		{"two projects, each a child", writeTwoProjects(test, ""), "memory: collector off"},
	}
	for _, each := range cases {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			want := runProgram(test, binary, each.root, environmentFor(test.TempDir()), verboseArguments...)
			if want.code == 0 || !strings.Contains(want.output, "no-debugger") {
				test.Fatalf("the finding did not reach the binary's report, exit %d:\n%s\n%s",
					want.code, want.output, want.errors)
			}
			got := runEmbedded(test, cohere.Invocation{
				Program:          "cohere",
				Arguments:        verboseArguments,
				WorkingDirectory: each.root,
				Environment:      environmentFor(test.TempDir()),
				Self:             []string{binary},
			})
			requireSame(test, want, got)
			requireMemoryLines(test, got.output, each.memoryPrefix)
		})
	}
}

// TestAHostThatAppliesTheMemoryPolicyIsTheBinary runs the host as `host cohere`, a real program started as a person
// starts a toolchain, over a root of two projects whose children are the host again (Self is {host, cohere}), and holds
// its report to the binary's: equal once normalized, and its memory lines, its children's among them, say the collector
// is off, since the host applied the policy as the binary does.
func TestAHostThatAppliesTheMemoryPolicyIsTheBinary(test *testing.T) {
	test.Parallel()
	binary, host := buildCohere(test), buildHost(test)
	root := writeTwoProjects(test, "")
	want := runProgram(test, binary, root, environmentFor(test.TempDir()), verboseArguments...)
	got := runProgram(test, host, root,
		environmentFor(test.TempDir(), "HOST_SELF="+host, "HOST_APPLY_MEMORY_POLICY=1"),
		append([]string{"cohere"}, verboseArguments...)...)
	requireSame(test, want, got)
	requireMemoryLines(test, got.output, "memory: collector off")
}

// TestAHostThatKeepsItsCollectorSaysSo is the same host that never applied the policy: its report must not say the
// collector is off, anywhere, since nothing set it.
func TestAHostThatKeepsItsCollectorSaysSo(test *testing.T) {
	test.Parallel()
	host := buildHost(test)
	root := writeTwoProjects(test, "")
	got := runProgram(test, host, root, environmentFor(test.TempDir(), "HOST_SELF="+host),
		append([]string{"cohere"}, verboseArguments...)...)
	if got.code == 0 {
		test.Fatalf("the findings did not fail the run:\n%s\n%s", got.output, got.errors)
	}
	requireMemoryLines(test, got.output, "memory: the collector is the host's own")
}

// TestSelfIsFoundOnTheInvocationsPath is Self {adamic, cohere} as a toolchain names itself: the first element a bare
// name, found on the `PATH` the Invocation was given and not on the process's own. Where the run stands holds a
// directory of the same name in the case of the children, which a stat of the name as given would take for the program,
// and none in the case of the cache, where a stat of the name as given fails.
//
// It holds three things at once. Children start by the path found: the process's `PATH` does not hold the name, so a
// child started by the bare name would not start. The prefix after Self[0] reaches every child: a child that lost
// it is the host with no command. And the run's cache is keyed on the file found: a second run of one project
// replays the first, which it cannot when its key is a stat that failed or found the directory.
func TestSelfIsFoundOnTheInvocationsPath(test *testing.T) {
	test.Parallel()
	binary, host := buildCohere(test), buildHost(test)
	pathOfHost := filepath.Dir(host)
	// The bare name is `host`, as the file is; the process's `PATH` does not have its directory, the Invocation's does.
	environment := func(home string) []string {
		return environmentFor(home, "HOST_SELF=host",
			"HOST_PATH="+pathOfHost+string(os.PathListSeparator)+os.Getenv("PATH"))
	}

	test.Run("children are started by the path found, with Self's prefix", func(test *testing.T) {
		test.Parallel()
		root := writeTwoProjects(test, "host")
		want := runProgram(test, binary, root, environmentFor(test.TempDir()), verboseArguments...)
		got := runProgram(test, host, root, environment(test.TempDir()),
			append([]string{"cohere"}, verboseArguments...)...)
		if !strings.Contains(got.output, "2 projects") {
			test.Fatalf("the root's two projects were not both checked:\n%s\n%s", got.output, got.errors)
		}
		requireSame(test, want, got)
	})

	test.Run("the cache is keyed on the file found", func(test *testing.T) {
		test.Parallel()
		root := projectRoot(test)
		writeProject(test, root)
		home := test.TempDir()
		arguments := []string{"cohere", "--no-fix", "--verbose"}
		first := runProgram(test, host, root, environment(home), arguments...)
		second := runProgram(test, host, root, environment(home), arguments...)
		if strings.Contains(first.output, "replayed the run") || !strings.Contains(second.output, "replayed the run") {
			test.Errorf("the second run did not replay the first, so its cache was off or keyed on the wrong file:\n"+
				"first:\n%s\nsecond:\n%s", first.output, second.output)
		}
	})
}

// TestSelfIsRefusedWhenItNamesNoExecutable holds Run's refusal: exit 2 and one sentence on Errors, for a Self[0] that
// is empty, names nothing on the `PATH`, or names a directory or a file that does not run, and no refusal for a
// relative one, which is taken from the working directory.
func TestSelfIsRefusedWhenItNamesNoExecutable(test *testing.T) {
	test.Parallel()
	host := buildHost(test)
	root := projectRoot(test)
	writeProject(test, root)
	if makeError := os.Mkdir(filepath.Join(root, "adirectory"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	writeFiles(test, root, map[string]string{"notexecutable": "#!/bin/sh\n"})
	if linkError := os.Symlink(host, filepath.Join(root, "link-to-host")); linkError != nil {
		test.Fatal(linkError)
	}
	refused := []string{"", "no-such-program-on-the-path", "adirectory", "./adirectory", "./notexecutable", "./absent"}
	for _, name := range refused {
		test.Run("refuses "+name, func(test *testing.T) {
			test.Parallel()
			got := runProgram(test, host, root, environmentFor(test.TempDir(), "HOST_SELF="+name), "cohere", "--no-fix")
			if got.code != 2 || got.output != "" || strings.Count(strings.TrimSpace(got.errors), "\n") != 0 ||
				!strings.HasPrefix(got.errors, "host cohere: ") || !strings.Contains(got.errors, "Self") {
				test.Errorf("Self %q ended %d with output %q and errors %q, want 2, none, and one sentence naming Self",
					name, got.code, got.output, got.errors)
			}
		})
	}
	test.Run("a relative path is taken from the working directory, links followed", func(test *testing.T) {
		test.Parallel()
		got := runProgram(test, host, root, environmentFor(test.TempDir(), "HOST_SELF=./link-to-host"),
			"cohere", "--no-fix", "--no-cache")
		if got.code == 2 {
			test.Errorf("a relative Self was refused:\n%s", got.errors)
		}
	})
}

// TestARelativeWorkingDirectoryIsRefused: a directory that is not absolute would be read against the one process
// directory it was not given.
func TestARelativeWorkingDirectoryIsRefused(test *testing.T) {
	test.Parallel()
	got := runEmbedded(test, cohere.Invocation{Arguments: []string{"--no-fix"}, WorkingDirectory: "relative/path"})
	if got.code != 2 || !strings.Contains(got.errors, "not an absolute path") {
		test.Errorf("a relative working directory ended %d with errors %q, want 2 and the reason", got.code, got.errors)
	}
}

// TestARunLeavesTheHostsSignalIgnoresAlone: a host that ignored hangup keeps the ignore through a run that has
// children, which taking the signal with Notify and releasing it with Stop would clear.
//
// Not parallel: a signal's disposition is the process's, and the tests that run beside it would see it change.
func TestARunLeavesTheHostsSignalIgnoresAlone(test *testing.T) {
	binary := buildCohere(test)
	root := writeTwoProjects(test, "")
	signal.Ignore(syscall.SIGHUP)
	test.Cleanup(func() { signal.Reset(syscall.SIGHUP) })
	got := runEmbedded(test, cohere.Invocation{
		Arguments:        verboseArguments,
		WorkingDirectory: root,
		Environment:      environmentFor(test.TempDir()),
		Self:             []string{binary},
	})
	if !strings.Contains(got.output, "2 projects") {
		test.Fatalf("the run did not check both projects, so it never took a signal:\n%s\n%s", got.output, got.errors)
	}
	if !signal.Ignored(syscall.SIGHUP) {
		test.Error("the run cleared the host's ignore of hangup")
	}
}

// TestARunLeavesTheHostsCollectorAlone: after a Run in this process the collector percent and the memory limit are
// the host's own, as they were.
//
// Not parallel: the collector percent and the memory limit are the process's, and tests beside it would change them.
func TestARunLeavesTheHostsCollectorAlone(test *testing.T) {
	root := projectRoot(test)
	writeProject(test, root)
	percent := debug.SetGCPercent(123)
	limit := debug.SetMemoryLimit(1 << 40)
	test.Cleanup(func() {
		debug.SetGCPercent(percent)
		debug.SetMemoryLimit(limit)
	})
	runEmbedded(test, cohere.Invocation{
		Arguments:        verboseArguments,
		WorkingDirectory: root,
		Environment:      environmentFor(test.TempDir()),
	})
	if got := debug.SetGCPercent(123); got != 123 {
		test.Errorf("the collector percent is %d after a run, want the host's 123", got)
	}
	if got := debug.SetMemoryLimit(1 << 40); got != 1<<40 {
		test.Errorf("the memory limit is %d after a run, want the host's %d", got, int64(1)<<40)
	}
}

// TestTheRunningBinaryIsPartOfTheCacheKey: two hosts that differ only in their own bytes, run over one project with one
// Self and one home, never share a record. The first host's second run replays its first, which shows the project is
// cached at all, and the second host's run does not replay either: the code that computed the record was another
// binary's, though the cohere its children are (Self) was the same file.
func TestTheRunningBinaryIsPartOfTheCacheKey(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	hostA, hostB := buildHostVariants(test)
	if hostA == hostB {
		test.Fatal("the two hosts are one file")
	}
	root := projectRoot(test)
	writeProject(test, root)
	home := test.TempDir()
	// Self names the built cohere for both, and no child is started: one project is checked by the host itself.
	environment := environmentFor(home, "HOST_SELF="+binary)
	arguments := []string{"cohere", "--no-fix", "--verbose"}
	replays := func(report result) bool { return strings.Contains(report.output, "replayed the run") }
	first := runProgram(test, hostA, root, environment, arguments...)
	again := runProgram(test, hostA, root, environment, arguments...)
	other := runProgram(test, hostB, root, environment, arguments...)
	if replays(first) || !replays(again) {
		test.Fatalf("the first host's second run did not replay its first, so nothing shows a cache:\n%s\n%s",
			first.output, again.output)
	}
	if replays(other) {
		test.Errorf("the second host replayed the first host's record, though it is another binary:\n%s", other.output)
	}
}
