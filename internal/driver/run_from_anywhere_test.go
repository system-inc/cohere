package driver

import (
	"bytes"
	"cmp"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/release/provenance"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/go_telemetry"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// incrementalFixtureConfiguration is a tsconfig that names a build-info path inside the project, so a test can watch
// that cohere never writes there, and keeps its own build info in the cache directory instead.
const incrementalFixtureConfiguration = `{
    "compilerOptions": {
        "target": "ES2022",
        "module": "esnext",
        "moduleResolution": "bundler",
        "strict": true,
        "noEmit": true,
        "incremental": true,
        "tsBuildInfoFile": "./tsconfig.tsbuildinfo"
    },
    "include": ["**/*.ts"]
}`

// typesBuildInfos is every incremental build info a run at root kept in its cache directory, and fails the test when
// the config's own build-info path in the tree holds one: cohere keeps its build info in the cache alone.
func typesBuildInfos(test *testing.T, root string) []string {
	test.Helper()
	if _, statError := os.Stat(filepath.Join(root, "tsconfig.tsbuildinfo")); !os.IsNotExist(statError) {
		test.Fatalf("a run wrote the build info into the tree it judged (stat: %v)", statError)
	}
	kept, globError := filepath.Glob(filepath.Join(cache_directory.For(root, "."), "*.tsbuildinfo"))
	if globError != nil {
		test.Fatal(globError)
	}
	return kept
}

// keptTypesBuildInformation is the one build info a writing run at root kept, failing the test when there is none or
// more.
func keptTypesBuildInformation(test *testing.T, root string) string {
	test.Helper()
	kept := typesBuildInfos(test, root)
	if len(kept) != 1 {
		test.Fatalf("a writing run kept %d build infos in its cache directory, want one: %v", len(kept), kept)
	}
	return kept[0]
}

// fixtureProject writes a small project: a tsconfig at the root, a lint config beside it, and a file
// two directories down so a run can start somewhere other than the root.
func fixtureProject(test *testing.T) string {
	test.Helper()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json":       incrementalFixtureConfiguration,
		"Cohere.ts":           settings_fixture.CohereTypeScript(`{"rules":{}}`),
		"index.ts":            "export const value = 1;\n",
		"sub/deeper/Thing.ts": "export const thing = 2;\n",
		".gitignore":          "tsconfig.tsbuildinfo\n",
	})
	return root
}

// sharedBinary is this command, built once for the whole package run and removed by TestMain. Every
// test that runs the binary runs this one: about 39 builds of the same source used to cost most of
// the package's wall time (#nxgt2ca). A test that needs a binary of its own, stamped or installed
// somewhere particular, builds it itself.
var sharedBinary struct {
	once       sync.Once
	directory  string
	path       string
	output     []byte
	buildError error
}

// stampedBinaries is this command built once per version stamp for the package run, each in a directory
// TestMain removes. Declared here rather than beside stampedCohere, which builds them on Unix only, because
// TestMain cleans them up on every platform (#tejf9bc).
var stampedBinaries = struct {
	sync.Mutex
	byVersion map[string]*stampedBinary
}{byVersion: map[string]*stampedBinary{}}

type stampedBinary struct {
	once       sync.Once
	directory  string
	path       string
	output     []byte
	buildError error
}

// runWithSwiftBinary runs cohere from a directory with the cohere-swift the override names, or none when it is empty.
// Here rather than beside the Swift tests, which build on Unix only, because the TypeScript-only ownership tests
// call it with no child on every platform (#tejf9bc).
func runWithSwiftBinary(
	test *testing.T,
	binary string,
	swiftBinary string,
	directory string,
	arguments ...string,
) (string, int) {
	test.Helper()
	command := exec.Command(binary, verboseArguments(arguments)...)
	command.Dir = directory
	command.Env = append(os.Environ(), "COHERE_SWIFT_BINARY="+swiftBinary, "COHERE_VERDICT_FD=")
	output, outputError := command.CombinedOutput()
	if outputError == nil {
		return string(output), 0
	}
	exited, isExit := outputError.(*exec.ExitError)
	if !isExit {
		test.Fatalf("running cohere: %v\n%s", outputError, output)
	}
	return string(output), childExitCode(test, exited)
}

// runInProcessWithSwiftBinary is runWithSwiftBinary through the seam: cohere run in process as run names, from a
// directory, under --verbose unless the test asked for a view, with the cohere-swift the override names, or none when
// it is empty.
func runInProcessWithSwiftBinary(
	test *testing.T,
	run inProcessRun,
	swiftBinary string,
	directory string,
	arguments ...string,
) (string, int) {
	test.Helper()
	return runInProcessAs(test, run, directory, []string{"COHERE_SWIFT_BINARY=" + swiftBinary},
		verboseArguments(arguments)...)
}

// binaryPackage is the binary's own package, relative to this one: the run lives here, but only command/cohere's main
// builds into a program, so a test that needs the built cohere names it.
const binaryPackage = "../../command/cohere"

// buildCohere returns this command's binary, built on the first call. A build failure is fatal rather
// than a skip: a skipped binary test reads exactly like a passing one, which is the failure this suite
// is about.
func buildCohere(test *testing.T) string {
	test.Helper()
	// The binary's own code is mostly dead in this test binary, so Go keys the result on its sources only
	// through this (#4p82x8d).
	build_inputs.Record(test, ".", binaryPackage)
	sharedBinary.once.Do(func() {
		sharedBinary.directory, sharedBinary.buildError = os.MkdirTemp("", "cohere-test-binary-")
		if sharedBinary.buildError != nil {
			return
		}
		sharedBinary.path = filepath.Join(sharedBinary.directory, "cohere")
		// Unstamped, as this test binary is, since go test stamps none: a build stamped from a modified tree says so
		// in its report, which a run in this process never would.
		build := exec.Command("go", "build", "-buildvcs=false", "-o", sharedBinary.path, binaryPackage)
		sharedBinary.output, sharedBinary.buildError = build.CombinedOutput()
	})
	if sharedBinary.buildError != nil {
		test.Fatalf("cannot build cohere: %v\n%s", sharedBinary.buildError, sharedBinary.output)
	}
	return sharedBinary.path
}

// runCohere runs the binary from a directory and returns its combined output and exit code.
func runCohere(test *testing.T, binary string, directory string, arguments ...string) (string, int) {
	test.Helper()
	return runCohereWithEnvironment(test, binary, directory, nil, arguments...)
}

// runCohereWithEnvironment is runCohere with variables set for the binary alone, each "NAME=value"
// overriding this process's own. A test that sets them this way rather than with test.Setenv can run in
// parallel (#nxgt2ca).
func runCohereWithEnvironment(
	test *testing.T,
	binary string,
	directory string,
	environment []string,
	arguments ...string,
) (string, int) {
	test.Helper()
	command := exec.Command(binary, verboseArguments(arguments)...)
	command.Dir = directory
	if environment != nil {
		// A later "NAME=value" wins over an earlier one for the same name.
		command.Env = append(os.Environ(), environment...)
	}
	output, outputError := command.CombinedOutput()
	if outputError == nil {
		return string(output), 0
	}
	exitError, isExit := outputError.(*exec.ExitError)
	if !isExit {
		test.Fatalf("running cohere: %v\n%s", outputError, output)
	}
	return string(output), childExitCode(test, exitError)
}

// runCohereInProcess is runCohere through the seam rather than the binary: the same arguments, under --verbose
// unless the test asked for a view, and the same combined output and exit code, with the run in this process.
func runCohereInProcess(test *testing.T, directory string, arguments ...string) (string, int) {
	test.Helper()
	return runInProcess(test, directory, nil, verboseArguments(arguments)...)
}

// runCohereInProcessWithEnvironment is runCohereWithEnvironment through the seam: runCohereInProcess with environment
// over the test's own, each "NAME=value".
func runCohereInProcessWithEnvironment(
	test *testing.T,
	directory string,
	environment []string,
	arguments ...string,
) (string, int) {
	test.Helper()
	return runInProcess(test, directory, environment, verboseArguments(arguments)...)
}

// runCohereInProcessAs is runCohereInProcess as run names, its build, its binary and its children.
func runCohereInProcessAs(test *testing.T, run inProcessRun, directory string, arguments ...string) (string, int) {
	test.Helper()
	return runInProcessAs(test, run, directory, nil, verboseArguments(arguments)...)
}

// runCohereInProcessWithEnvironmentAs is runCohereInProcessWithEnvironment as run names.
func runCohereInProcessWithEnvironmentAs(
	test *testing.T,
	run inProcessRun,
	directory string,
	environment []string,
	arguments ...string,
) (string, int) {
	test.Helper()
	return runInProcessAs(test, run, directory, environment, verboseArguments(arguments)...)
}

// runInProcess runs cohere in this process through RunRequest, with arguments exactly as given, in directory, with
// environment over the test's own, each "NAME=value". Its output and errors go to one file, as a binary's do to the
// one pipe CombinedOutput gives both, so the two read back interleaved as a person sees them. The run starts no
// child (inProcessRun).
func runInProcess(
	test *testing.T,
	directory string,
	environment []string,
	arguments ...string,
) (string, int) {
	test.Helper()
	return runInProcessAs(test, inProcessRun{}, directory, environment, arguments...)
}

// inProcessRun is what a test's run in process is beyond its directory, environment and arguments: the build it runs
// as, the stamps a linker would have written into a binary built for the test, this test binary's when it names
// none; the binary it is keyed on, a file the run cache and the format record read as the running binary, this test
// binary when it names none; and the cohere it starts as its children, none when it names none, which it is then keyed
// on too. A run that starts none fails loudly where it would start a child, cohere-go or a project's run, rather than
// starting the test binary: a root with Go or several projects names a built cohere (buildCohere).
// Its standard input is input, the nothing a null device reads when it names none, as an editor's save hands a
// buffer on stdin. Its parent is the pid parent names, the process's own parent when it names none, as a binary the
// test started would see the test's. Its runningExecutableError is why the binary doing the work could not be named,
// nil when it could.
type inProcessRun struct {
	provenance             provenance.Provenance
	executable             string
	children               string
	input                  string
	parent                 int
	runningExecutableError error
}

// runInProcessAs is runInProcess as run names, its build and its children.
func runInProcessAs(
	test *testing.T,
	run inProcessRun,
	directory string,
	environment []string,
	arguments ...string,
) (string, int) {
	test.Helper()
	combined, createError := os.CreateTemp(test.TempDir(), "output")
	if createError != nil {
		test.Fatal(createError)
	}
	exitCode := runRequestForTest(test, run, directory, environment, combined, combined, arguments)
	return readForTest(test, combined.Name()), exitCode
}

// runInProcessApart is runInProcess with the run's output and errors kept apart, for a test about which stream
// carries what.
func runInProcessApart(
	test *testing.T,
	directory string,
	environment []string,
	arguments ...string,
) (string, string, int) {
	test.Helper()
	return runInProcessApartAs(test, inProcessRun{}, directory, environment, arguments...)
}

// runInProcessApartAs is runInProcessApart as run names, its build, its binary and its children.
func runInProcessApartAs(
	test *testing.T,
	run inProcessRun,
	directory string,
	environment []string,
	arguments ...string,
) (string, string, int) {
	test.Helper()
	files := test.TempDir()
	output, createError := os.CreateTemp(files, "output")
	if createError != nil {
		test.Fatal(createError)
	}
	errorsFile, createError := os.CreateTemp(files, "errors")
	if createError != nil {
		test.Fatal(createError)
	}
	exitCode := runRequestForTest(test, run, directory, environment, output, errorsFile, arguments)
	return readForTest(test, output.Name()), readForTest(test, errorsFile.Name()), exitCode
}

// inProcessHomes is each test's own home for its runs in process, made on its first run and kept for the rest, so a
// test's later run finds what its earlier ones left there and no other test's.
var inProcessHomes = struct {
	sync.Mutex
	byTest map[*testing.T]string
}{byTest: map[*testing.T]string{}}

// inProcessHome is test's own home (inProcessHomes), with go's telemetry off (go_telemetry), so a go cohere-go runs
// under it starts no child that writes into the home as the test's cleanup removes it.
func inProcessHome(test *testing.T) string {
	test.Helper()
	inProcessHomes.Lock()
	defer inProcessHomes.Unlock()
	if home, isMade := inProcessHomes.byTest[test]; isMade {
		return home
	}
	home := go_telemetry.OffHome(test)
	inProcessHomes.byTest[test] = home
	test.Cleanup(func() {
		inProcessHomes.Lock()
		defer inProcessHomes.Unlock()
		delete(inProcessHomes.byTest, test)
	})
	return home
}

// childRefusal is why a test's run in process starts no cohere child. The run reads its message only where it would
// start one, since each caller of cohereExecutable wraps it with fmt.Errorf, which formats it at once. So a read is
// the run reaching a child it was never handed, and runRequestForTest fails the test then: the refusal exits 1, and a
// test that only wants a nonzero exit would otherwise pass on the seam's refusal instead of the path it tests.
type childRefusal struct {
	reached atomic.Bool
}

func (refusal *childRefusal) Error() string {
	refusal.reached.Store(true)
	return "a test's run in process starts no cohere child, and this run would: " +
		"hand it a built cohere (inProcessRun.children)"
}

// runRequestForTest runs one request in this process as run names and closes the run's output and errors, which may
// be one file, before returning its exit code. The request is the test's own: directory, a home of the test's own
// (inProcessHome), and environment, where a later "NAME=value" wins over the process's, as it does in a child's.
func runRequestForTest(
	test *testing.T,
	run inProcessRun,
	directory string,
	environment []string,
	output *os.File,
	errorsFile *os.File,
	arguments []string,
) int {
	test.Helper()
	// The run reads the first of two variables of one name, and its children the last, so each name is given once:
	// the test's own, its last where it names one twice, else the default here, else the process's.
	given := make([]string, 0, len(environment))
	lastGiven := map[string]string{}
	for _, variable := range environment {
		name, _, _ := strings.Cut(variable, "=")
		if _, isGiven := lastGiven[name]; !isGiven {
			given = append(given, name)
		}
		lastGiven[name] = variable
	}
	once := make([]string, 0, len(given))
	for _, name := range given {
		once = append(once, lastGiven[name])
	}
	defaults := withoutVariables([]string{"HOME=" + inProcessHome(test), "XDG_CACHE_HOME="}, given...)
	inputPath := os.DevNull
	if run.input != "" {
		inputPath = filepath.Join(test.TempDir(), "input")
		if writeError := os.WriteFile(inputPath, []byte(run.input), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	input, openError := os.Open(inputPath)
	if openError != nil {
		test.Fatal(openError)
	}
	// Ignored: read from, never written, and the run is over by the close.
	defer input.Close()
	refusal := &childRefusal{}
	request := Request{
		Arguments: append([]string{"cohere"}, arguments...),
		Environment: append(
			withoutVariables(os.Environ(), append([]string{"HOME", "XDG_CACHE_HOME"}, given...)...),
			append(defaults, once...)...,
		),
		WorkingDirectory: directory,
		// Keyed on the test binary it runs in unless run names another, and never started as a child.
		Executable:      cmp.Or(run.executable, testExecutable()),
		ExecutableError: refusal,
		Input:           input,
		Output:          output,
		Errors:          errorsFile,
		Started:         time.Now(),
		Provenance:      run.provenance,
		ParentProcess:   cmp.Or(run.parent, os.Getppid()),
		// Nil unless the test names why the running binary could not be named.
		RunningExecutableError: run.runningExecutableError,
	}
	if run.children != "" {
		request.Executable, request.ExecutableError = run.children, nil
	}
	exitCode := RunRequest(request)
	if refusal.reached.Load() {
		test.Errorf("the run in %s reached a cohere child it was never handed, so its exit %d is the seam's refusal, "+
			"not the path the test holds: hand it a built cohere (inProcessRun.children)", directory, exitCode)
	}
	files := []*os.File{output}
	if errorsFile != output {
		files = append(files, errorsFile)
	}
	for _, file := range files {
		if closeError := file.Close(); closeError != nil {
			test.Fatal(closeError)
		}
	}
	return exitCode
}

// TestCohereRunsFromAnywhere holds the behaviors of the command a caller sees from a shell:
// where it finds the project and whether `--no-fix` writes.
//
// Each subtest runs the whole command, in process, standing where a shell would have started it (the request's
// working directory), because each asserts a property of the live command rather than of a helper. The helpers
// have their own fixtures; these are the composition, which is where the lint config's path, the type phase's
// write, and the empty change set each went wrong before. That the binary's main hands the run the process's
// directory is a process claim of its own, and these need none of it.
func TestCohereRunsFromAnywhere(test *testing.T) {
	test.Parallel()

	// From two directories down, with a path typed relative to there. Before discovery this failed
	// with "no tsconfig at .../sub/deeper/tsconfig.json".
	test.Run("from a subdirectory, with a path typed there", func(test *testing.T) {
		test.Parallel()
		root := fixtureProject(test)
		deeper := filepath.Join(root, "sub", "deeper")

		output, code := runCohereInProcess(test, deeper, "--no-fix", "--lint", "Thing.ts")
		if code != 0 {
			test.Fatalf("exit %d from a subdirectory of a clean project:\n%s", code, output)
		}
		if !strings.Contains(output, "1 in scope (Thing.ts)") {
			test.Errorf("the typed path did not resolve where it was typed:\n%s", output)
		}
		if !strings.Contains(output, "checked the project at ") || !strings.Contains(output, "sub/deeper") {
			test.Errorf("the report did not say which project it checked from where:\n%s", output)
		}
	})

	// The control on the note: started at the root, the run says nothing about roots.
	test.Run("from the root, no root note", func(test *testing.T) {
		test.Parallel()
		root := fixtureProject(test)
		output, code := runCohereInProcess(test, root, "--no-fix", "--lint")
		if code != 0 {
			test.Fatalf("exit %d at the root of a clean project:\n%s", code, output)
		}
		if strings.Contains(output, "checked the project at") {
			test.Errorf("a run at its own root printed a root note:\n%s", output)
		}
	})

	test.Run("outside any project, a loud failure", func(test *testing.T) {
		test.Parallel()
		outside := test.TempDir()
		output, code := runCohereInProcess(test, outside, "--no-fix", "--lint")
		if code == 0 {
			test.Fatalf("a run with no tsconfig anywhere above exited 0:\n%s", output)
		}
		if !strings.Contains(output, "No tsconfig.json, Package.swift, go.work or go.mod in") {
			test.Errorf("the failure does not say what it looked for:\n%s", output)
		}
	})

	// `--no-fix` promised not to write a byte, and the type phase rewrote the build info on every
	// run. The source edit between the runs is what makes the comparison mean something: a writing
	// run would record the new file's hash, so identical bytes prove the write was withheld rather
	// than that it happened to produce the same content.
	test.Run("--no-fix writes no build info", func(test *testing.T) {
		test.Parallel()
		root := fixtureProject(test)

		if output, code := runCohereInProcess(test, root, "--no-fix", "--types"); code != 0 {
			test.Fatalf("exit %d:\n%s", code, output)
		}
		if kept := typesBuildInfos(test, root); len(kept) != 0 {
			test.Fatalf("a --no-fix run created the build info %v", kept)
		}

		// The control: without --no-fix the same run writes it, so the absence above is the flag. The run above
		// recorded the types section, which this one would replay without opening the build info at all, so
		// the table goes first.
		removeCacheTable(test, root)
		if output, code := runCohereInProcess(test, root, "--types"); code != 0 {
			test.Fatalf("exit %d:\n%s", code, output)
		}
		buildInformation := keptTypesBuildInformation(test, root)
		before, readError := os.ReadFile(buildInformation)
		if readError != nil {
			test.Fatalf("a writing run left no build info, so this fixture cannot tell writing from not: %v", readError)
		}
		information, statError := os.Stat(buildInformation)
		if statError != nil {
			test.Fatal(statError)
		}
		modified := information.ModTime()

		writeTree(
			test,
			root,
			map[string]string{"index.ts": "export const value: number = 3;\nexport const more = 4;\n"},
		)
		// Past the filesystem's timestamp resolution, so a write would move the mtime visibly.
		time.Sleep(20 * time.Millisecond)

		if output, code := runCohereInProcess(test, root, "--no-fix", "--types"); code != 0 {
			test.Fatalf("exit %d:\n%s", code, output)
		}
		after, readError := os.ReadFile(buildInformation)
		if readError != nil {
			test.Fatal(readError)
		}
		if !bytes.Equal(before, after) {
			test.Error("a --no-fix run rewrote the build info")
		}
		if information, statError := os.Stat(
			buildInformation,
		); statError != nil || !information.ModTime().Equal(modified) {
			test.Errorf(
				"a --no-fix run touched the build info: mtime %v, was %v (stat: %v)",
				information.ModTime(),
				modified,
				statError,
			)
		}
	})
}

// TestAScopedRunKeepsItsScopeAfterAFixRewritesAFile holds the scope across the rebuild the fix phase
// triggers.
//
// The rebuild reset the file list to every project file, so a run asked about one file reported
// `1 in scope` on the graph line and then type-checked and linted the whole program. Three files is
// enough to see it: the scoped one carries a debugger statement for the fixer to remove, and the two
// unrelated ones must not appear in either phase's count.
func TestAScopedRunKeepsItsScopeAfterAFixRewritesAFile(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": incrementalFixtureConfiguration,
		"Cohere.ts":     settings_fixture.CohereTypeScript(`{"rules":{"no-debugger":"error"}}`),
		"Scoped.ts":     "export function scoped(): number {\n    debugger;\n    return 1;\n}\n",
		"Other.ts":      "export const other: number = 2;\n",
		"Another.ts":    "export const another: number = 3;\n",
	})

	output, code := runCohereInProcess(test, root, "Scoped.ts")
	if code != 0 {
		test.Fatalf("exit %d:\n%s", code, output)
	}

	// The precondition: a fix landed and the graph was rebuilt. Without it this test would pass on a
	// run that never reached the code it is about.
	if !strings.Contains(output, "graph rebuilt") {
		test.Fatalf("no fix was applied, so the rebuild this test is about never ran:\n%s", output)
	}
	if fixed, readError := os.ReadFile(
		filepath.Join(root, "Scoped.ts"),
	); readError != nil || strings.Contains(string(fixed), "debugger") {
		test.Fatalf("the debugger statement was not removed (read error %v):\n%s", readError, fixed)
	}

	for _, want := range []string{"types: 0 diagnostics over 1 files", "rules over 1 files"} {
		if !strings.Contains(output, want) {
			test.Errorf("the scope did not survive the rebuild, want %q in:\n%s", want, output)
		}
	}
}

// TestTheTypePhaseReadsButDoesNotWriteWhenAskedNotTo holds collectTypeDiagnostics' own half of the
// `--no-fix` promise, below the flag wiring the whole-command test covers.
//
// Both halves are asserted. Not writing is the fix; still reading is what keeps a `--no-fix` run warm,
// and a version that skipped the session entirely would satisfy the first half while making every
// CI run cold. The warm half is observed through findings: a planted error must still be found on a
// run that read a build info recorded before the error existed.
func TestTheTypePhaseReadsButDoesNotWriteWhenAskedNotTo(test *testing.T) {
	test.Parallel()
	ownInvocation := isolatedInvocation()
	root := fixtureProject(test)
	cacheDirectory := test.TempDir()
	store := program.BuildInformationStore{Directory: cacheDirectory, Binary: "a test's binary"}
	// The build info is kept in the cache directory alone, and the config's own path in the tree stays empty.
	treeBuildInformation := filepath.Join(root, "tsconfig.tsbuildinfo")
	keptBuildInformation := func() string {
		test.Helper()
		kept, globError := filepath.Glob(filepath.Join(cacheDirectory, "*.tsbuildinfo"))
		if globError != nil {
			test.Fatal(globError)
		}
		if len(kept) != 1 {
			return ""
		}
		return kept[0]
	}

	build := func() *program.Graph {
		test.Helper()
		graph, buildError := program.Build(
			program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: root},
		)
		if buildError != nil {
			test.Fatal(buildError)
		}
		return graph
	}

	graph := build()
	collectTypeDiagnostics(ownInvocation, context.Background(), graph, graph.ProjectFiles(), store, false)
	if kept := keptBuildInformation(); kept != "" {
		test.Fatalf("persist=false wrote the build info %s", kept)
	}

	graph = build()
	collectTypeDiagnostics(ownInvocation, context.Background(), graph, graph.ProjectFiles(), store, true)
	buildInformation := keptBuildInformation()
	if _, statError := os.Stat(treeBuildInformation); !os.IsNotExist(statError) {
		test.Fatalf("persist=true wrote the build info into the tree it judged (stat: %v)", statError)
	}
	before, readError := os.ReadFile(buildInformation)
	if readError != nil {
		test.Fatalf("persist=true wrote nothing, so the assertion above cannot distinguish the flag: %v", readError)
	}

	writeTree(test, root, map[string]string{"index.ts": "export const value: number = \"planted\";\n"})
	graph = build()
	diagnostics := collectTypeDiagnostics(
		ownInvocation,
		context.Background(),
		graph,
		graph.ProjectFiles(),
		store,
		false,
	)
	if len(diagnostics) == 0 {
		test.Error("a planted type error was not found by a run that read a build info and did not write one")
	}
	after, readError := os.ReadFile(buildInformation)
	if readError != nil {
		test.Fatal(readError)
	}
	if !bytes.Equal(before, after) {
		test.Error("persist=false rewrote an existing build info")
	}
}

// verboseArguments asks for the verbose view, which is the account these tests read: everything a run
// printed before the footer existed, with the footer after it. The default view has its own golden tests
// (footer_test.go, human_output_test.go) and its own end-to-end test (default_output_test.go). The flag goes
// first, before any path, since flags stop at the first argument that is not one; a verb, which must come
// first itself, is left as it is.
func verboseArguments(arguments []string) []string {
	if isRenameVerb(arguments) {
		return arguments
	}
	for _, argument := range arguments {
		if argument == "--json" || argument == "--verbose" {
			return arguments
		}
	}
	return append([]string{"--verbose"}, arguments...)
}
