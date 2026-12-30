package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/release/provenance"
	"github.com/system-inc/cohere/internal/settings/carried_sets"
	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/git_index_testing"
	"github.com/system-inc/cohere/internal/testing/go_root"
	"github.com/system-inc/cohere/internal/testing/go_telemetry"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/sealed_git"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/testing/system_cache_testing"
	"github.com/system-inc/cohere/internal/testing/test_log"
)

// usersCacheDirectory is the user cache directory of the person running the tests, read before TestMain moved the
// home, empty when the machine has none.
var usersCacheDirectory string

// testInvocation is the run state the in-process tests share, as they shared the package-level state it replaced:
// a test that reads or swaps a field of it is not parallel, as it was not before, and one that drives a run, or a
// piece of one, restores it after (restorePackageStateAfter).
var testInvocation *cohereInvocation

// TestMain gives every binary this package's tests launch a user cache of its own, cohere-go a system cache of its
// own, every git a configuration of none but a repository's own (sealed_git), and every go none of the machine's Go
// configuration (own_go_cache).
//
// Child processes inherit the test process's environment, so without this every test that runs the
// binary would read and write the developer's real cache table and system cache. Each fixture is a fresh directory and
// the table is keyed by the project root, so no two tests share a table; a test that needs a cold run
// says `--no-cache`, and TestRunCacheEndToEnd sets a home of its own for its runs.
func TestMain(suite *testing.M) {
	// These tests read the rule sets cohere carries, which a program installs at its start.
	carried_sets.Install()
	// Taken first, as cohere's main takes it, so this binary and every child it starts, its own among them, holds
	// no verdict descriptor and finds no variable naming one. See TakeVerdictFile.
	verdictFile := TakeVerdictFile(os.Getenv(VerdictVariable))
	// Ignored: Unsetenv fails only for a name holding "=" or a NUL, and VerdictVariable holds neither.
	_ = os.Unsetenv(VerdictVariable)
	// Every git this process starts, and every one its children start, reads no configuration of the machine's
	// (sealed_git): cohere-go's `git ls-files` at a go.work's root sets no environment of its own.
	if sealError := sealed_git.Seal(); sealError != nil {
		panic(sealError)
	}
	// A child a test started from this binary plays its role and runs no test (own_child_test.go).
	if role, isOwnChild := os.LookupEnv(ownChildVariable); isOwnChild {
		os.Exit(playOwnChild(ownChildRole(role), os.Args[1:]))
	}
	// Every go this process starts, the builds of the binaries the tests run and cohere-go's go commands among them,
	// builds into a Go cache of the process's own with no cache program, and reads none of the machine's `GOFLAGS`
	// and no go env file: a box's cache program would serve them through itself, and a person's flags would change
	// what they answer (#v0ncj77). Sealed before the module cache is pinned, so the pin reads no go env file either.
	goCacheError := own_go_cache.Seal()
	if goCacheError != nil {
		panic(goCacheError)
	}
	pinGoEnvironment()
	// Ignored: a machine with no user cache directory has none a test could reach, which the guard's test reads as
	// nothing to compare with.
	usersCacheDirectory, _ = os.UserCacheDir()
	home, temporaryDirectoryError := os.MkdirTemp("", "cohere-test-home-")
	if temporaryDirectoryError != nil {
		panic(temporaryDirectoryError)
	}
	// Go's telemetry off in it, since every go cohere-go runs under it would otherwise start telemetry's child, which
	// writes into the home after go exits.
	if turnOffError := go_telemetry.TurnOff(home); turnOffError != nil {
		panic(turnOffError)
	}
	// Ignored: Setenv fails only for a name holding "=" or a NUL, and neither name here does.
	_ = os.Setenv("HOME", home)
	_ = os.Setenv("XDG_CACHE_HOME", "") // Ignored: as the line above.
	// See held_output_guard_test.go: a command whose output never closes fails the binary with its holder
	// named, rather than at -timeout with nothing said.
	stopWatching := watchForHeldOutput(heldOutputDeadline, 10*time.Second, pipeHolders, failHeldOutput)
	// cohere-go's system cache, a directory of this test binary's own, whatever the shell set (#syscache).
	removeSystemCache, isolateError := system_cache_testing.Isolate()
	if isolateError != nil {
		panic(isolateError)
	}
	// In-process, the tests read the verbose account, as the binary tests do through verboseArguments, and print
	// through the test process's own streams, as main hands a run the process's. Made last, so the environment its
	// runs hand their children is the one set above, with the tests' own home and caches.
	testInvocation = newCohereInvocation(
		newRunStreams(os.Stdin, os.Stdout, os.Stderr),
		verdictFile,
		os.Environ(),
		processStart,
	)
	testInvocation.output = outputSettings{Mode: outputVerbose}
	// The test process's own command line, directory and executable, as main hands a run the process's.
	testInvocation.arguments = os.Args
	testInvocation.streams.program = os.Args[0]
	testInvocation.workingDirectory, testInvocation.workingDirectoryError = os.Getwd()
	testInvocation.executable, testInvocation.executableError = os.Executable()
	testInvocation.provenance = provenance.Current()
	// Its log keeps only the lines go reads back, so a replay of its results takes seconds (#pp8rm6e).
	code := test_log.Trim(suite.Run(), os.Stderr)
	fixtureCopiesError := fixture_copy.Remove()
	if fixtureCopiesError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}
	stopWatching()
	removeSystemCache()

	// Ignored: a temporary directory of this test binary's own, which costs only its space if it outlives the
	// run, and the run's verdict is already decided. So for each removal below.
	_ = os.RemoveAll(home)
	if sharedBinary.directory != "" {
		_ = os.RemoveAll(sharedBinary.directory) // Ignored: as home's, above.
	}
	if plantedPanicBinary.directory != "" {
		_ = os.RemoveAll(plantedPanicBinary.directory) // Ignored: as home's, above.
	}
	for _, stamped := range stampedBinaries.byVersion {
		if stamped.directory != "" {
			_ = os.RemoveAll(stamped.directory) // Ignored: as home's, above.
		}
	}
	os.Exit(code)
}

// Every binary the tests start, and every language run in process, reads a system cache of the tests' own, never the
// person's: `COHERE_SYSTEM_CACHE` is set, absolute, and outside their user cache directory (#syscache).
func TestTheTestsSystemCacheIsNotTheUsers(test *testing.T) {
	test.Parallel()

	system_cache_testing.ExpectIsolated(test, usersCacheDirectory)
}

// nodeCounts is the lint line's node account: what the walk visited, and what the cache covered by replay.
var nodeCounts = regexp.MustCompile(`(\d+) nodes visited(?:, (\d+) more covered by replay)?`)

// foldNodeCounts writes each lint line's node account as one total, the form a warm run and a cold run agree on:
// the warm one walked fewer nodes and replayed the rest (#kdee854).
func foldNodeCounts(output string) string {
	return nodeCounts.ReplaceAllStringFunc(output, func(account string) string {
		parts := nodeCounts.FindStringSubmatch(account)
		// Ignored: the pattern captures digits.
		visited, _ := strconv.Atoi(parts[1])
		// Ignored: digits, or nothing when no file was replayed, which reads as the 0 it means.
		replayed, _ := strconv.Atoi(parts[2])
		return fmt.Sprintf("%d nodes visited", visited+replayed)
	})
}

// runCacheFixture is a repository TestRunCacheEndToEnd's scenarios run cohere in, in process: a small project whose
// index tracks it, written without git (commit), with a home of its own. Each scenario has its own, so they run in
// parallel; on one shared repository they ran one after another, each undoing its change for the next (#nxgt2ca).
type runCacheFixture struct {
	test *testing.T
	root string
	home string
}

func newRunCacheFixture(test *testing.T) *runCacheFixture {
	test.Helper()
	fixture := &runCacheFixture{test: test, root: test.TempDir(), home: test.TempDir()}
	fixture.write(
		"tsconfig.json",
		`{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext","moduleResolution":"bundler","incremental":true,"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo"},"include":["source"]}`,
	)
	fixture.write(
		"Cohere.ts",
		settings_fixture.CohereTypeScript(
			`{"rules":{"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off","no-debugger":"error","no-var":"error"}}`,
		),
	)
	fixture.write("package.json", `{"name":"fixture","private":true,"type":"module"}`)
	fixture.write(".gitignore", ".cache/\nnode_modules/\n")
	fixture.write("source/a.ts", "export const a: number = 1;\n")
	fixture.write("source/nested/b.ts", "import { a } from \"../a\";\nexport const b = a + 1;\n")
	fixture.write("documentation/keep.md", "keep\n")
	fixture.commit()
	return fixture
}

func (fixture *runCacheFixture) write(name, contents string) {
	fixture.test.Helper()
	path := filepath.Join(fixture.root, name)
	if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
		fixture.test.Fatal(createDirectoryError)
	}
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		fixture.test.Fatal(writeError)
	}
}

// requireConfigurationReadAhead fails the scenario unless the fixture's lint config is one startLintConfigurationAhead
// reads beside the build. A config that names no set is zero config, read after the build as it always was, so a
// scenario meant for the ahead path would pass on the other one and prove nothing about it.
func (fixture *runCacheFixture) requireConfigurationReadAhead() {
	fixture.test.Helper()
	if usesDetectedSets(projectLocation{LintConfigurationFileName: filepath.Join(fixture.root, "Cohere.ts")}) {
		fixture.test.Fatal("the fixture's lint config is zero config, so it is read after the build, not ahead of it")
	}
}

func (fixture *runCacheFixture) remove(name string) {
	fixture.test.Helper()
	if removeError := os.RemoveAll(filepath.Join(fixture.root, name)); removeError != nil {
		fixture.test.Fatal(removeError)
	}
}

// commit is `git add -A && git commit` as far as a run reads it: the repository's index, written without git
// (git_index_testing), tracking every file in the tree but the ones the fixture's .gitignore leaves out, .cache/ and
// node_modules/. A run reads no commit, history or object, so none is written.
func (fixture *runCacheFixture) commit() {
	fixture.test.Helper()
	tracked := []string{}
	walkError := filepath.WalkDir(fixture.root, func(path string, entry os.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if entry.IsDir() {
			if name := entry.Name(); name == ".git" || name == ".cache" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		relative, relativeError := filepath.Rel(fixture.root, path)
		if relativeError != nil {
			return relativeError
		}
		tracked = append(tracked, filepath.ToSlash(relative))
		return nil
	})
	if walkError != nil {
		fixture.test.Fatal(walkError)
	}
	if writeError := git_index_testing.Write(filepath.Join(fixture.root, ".git"), tracked...); writeError != nil {
		fixture.test.Fatalf("writing the index: %v", writeError)
	}
}

// run runs cohere in process, bare unless arguments are given; bare and `--no-fix` are the shapes the run cache
// serves. cached false is the cold truth every cached result is held against.
func (fixture *runCacheFixture) run(cached bool, arguments ...string) (string, int) {
	fixture.test.Helper()
	commandLine := verboseArguments(arguments)
	if !cached {
		commandLine = append(commandLine, "--no-cache")
	}
	// What the cache notices is the subject here, not formatting: the fixture's JSON is written unformatted
	// on purpose, and a run that formats it is a run that writes, which is never recorded.
	return fixture.runAs(inProcessRun{}, fixture.root, nil, append(commandLine, "--no-format")...)
}

// runAs runs cohere in process as run names, in directory, under the fixture's home with environment beside it,
// with arguments exactly as given.
func (fixture *runCacheFixture) runAs(
	run inProcessRun,
	directory string,
	environment []string,
	arguments ...string,
) (string, int) {
	fixture.test.Helper()
	return runInProcessAs(fixture.test, run, directory, append([]string{"HOME=" + fixture.home}, environment...),
		arguments...)
}

// establishHit runs twice with arguments and requires the second to replay the first.
func (fixture *runCacheFixture) establishHit(arguments ...string) {
	fixture.test.Helper()
	fixture.run(true, arguments...)
	if output, _ := fixture.run(true, arguments...); !isRunCacheReplay(output) {
		fixture.test.Fatalf(
			"an unchanged tree did not replay, so nothing below can show a change was noticed:\n%s",
			output,
		)
	}
}

// isRunCacheReplay reports a run the cache answered: a replay says so on its first line.
func isRunCacheReplay(output string) bool { return strings.HasPrefix(output, "cached: ") }

// pinGoEnvironment sets the go command's module cache and path in the environment as the caller has them, before
// TestMain moves `HOME`. The go command finds both under `HOME`, so under the fake home a build of this command
// would find none of the modules it needs, and a sealed test fetches none. The build cache, `GOFLAGS` and the go env
// file are the seal's (own_go_cache), set before this runs. A variable the caller already set is left as it is. They
// are read in this process, as go env answers them (go_root.Settings), so the test binary starts no go to learn them.
func pinGoEnvironment() {
	settings, settingsError := go_root.Settings()
	if settingsError != nil {
		panic(fmt.Sprintf("reading the go environment: %v", settingsError))
	}
	for _, name := range []string{"GOMODCACHE", "GOPATH"} {
		if _, set := os.LookupEnv(name); !set && settings[name] != "" {
			// Ignored: Setenv fails only for a name holding "=" or a NUL, and none of these does.
			_ = os.Setenv(name, settings[name])
		}
	}
}

// TestAReplayThatCannotBeWrittenFailsTheRun: a replay whose stdout cannot be written exits nonzero and says so,
// as a run that computed its report does. A replay used to write straight to the terminal's files and drop every
// error, so the review's `cohere --no-fix 1</dev/null`, run three times, exited 1 on the miss and 0 on both
// replays, with nothing said. Here stdout is a file opened for reading only, which every write fails on, as on
// that descriptor.
func TestAReplayThatCannotBeWrittenFailsTheRun(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": fixScopeTsconfig,
		".gitignore":    ".cache/\n",
		"Clean.ts":      "export const clean = 1;\n",
	})
	arguments := []string{"--no-fix", "--no-format", "--verbose"}

	// The first is the miss, which records the run; the other two replay it.
	for _, run := range []string{"the miss", "the first replay", "the second replay"} {
		// Opened for reading only, so every write the run makes to its output fails. The run closes it.
		unwritable, openError := os.Open(filepath.Join(root, "Clean.ts"))
		if openError != nil {
			test.Fatal(openError)
		}
		errorsFile, createError := os.CreateTemp(test.TempDir(), "errors")
		if createError != nil {
			test.Fatal(createError)
		}
		exitCode := runRequestForTest(test, inProcessRun{}, root, nil, unwritable, errorsFile, arguments)
		said := readForTest(test, errorsFile.Name())
		if exitCode == 0 {
			test.Fatalf("%s, into output it could not write, ended 0, want a nonzero exit:\n%s", run, said)
		}
		if !strings.Contains(said, "Writing the output failed") {
			test.Errorf("%s does not say its output did not arrive:\n%s", run, said)
		}
	}
	// And the runs above had a recorded run to replay: the tree, unchanged, replays now.
	if output, _ := runInProcess(test, root, nil, arguments...); !isRunCacheReplay(output) {
		test.Fatalf("an unchanged tree did not replay, so the runs above may not have been replays:\n%s", output)
	}
}
