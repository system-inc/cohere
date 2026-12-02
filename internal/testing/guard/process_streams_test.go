package guard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// processStreams are what every run in the process shares, by the import path that declares them: the process's own
// standard streams, the files os holds and the buffered pair package streams writes through over them; the writes of
// the process's environment and working directory; and the ways to start a child outside exec.Cmd, which takes no Env
// or Dir a guard can see.
var processStreams = map[string][]string{
	"os": {"Stdin", "Stdout", "Stderr", "Setenv", "Unsetenv", "Clearenv", "Chdir", "StartProcess"},
	"github.com/system-inc/cohere/internal/command_line/streams": {"Output", "Errors"},
	"syscall": {"Setenv", "Unsetenv", "Clearenv", "Exec", "ForkExec", "StartProcess"},
}

// processReads are the reads of the process a run must take from its request instead (front_door.Request), by the
// import path that declares them: the environment and the answers taken from it, the user's cache and home directories
// and the temporary directory; the command line; the working directory, and filepath.Abs, which resolves against it;
// the executable; and exec.LookPath, which searches the process's PATH.
var processReads = map[string][]string{
	"os": {
		"Getenv", "LookupEnv", "Environ", "ExpandEnv", "UserCacheDir", "UserHomeDir", "TempDir", "Args", "Getwd",
		"Executable", "Getppid",
	},
	"path/filepath": {"Abs"},
	"syscall":       {"Getenv", "Environ"},
	"os/exec":       {"LookPath"},
}

// childStarters are the functions of os/exec that make a child, which a run must place (placeChild).
var childStarters = []string{"Command", "CommandContext"}

// nilLookups are the functions of ours that look a program up on a `PATH` taken from the environment they are
// handed, by the import path that declares them. Handed the literal nil they answer from the process's own `PATH`, so
// the call is a read of the process as a bare name is, and the nil cannot hide it.
var nilLookups = map[string][]string{
	"github.com/system-inc/cohere/internal/program_path": {"InEnvironment"},
}

// localNilLookups are the functions that take a run's environment and answer the process's for a nil, by the directory
// of the package that declares them, called there by their bare names, which the selector walk does not see. As with
// nilLookups, a call handed the literal nil is a read of the process.
var localNilLookups = map[string][]string{
	"internal/release/dispatch": {"baseEnvironment"},
}

// beneath is why a read in a package of ours beneath cohere's run is still the process's.
const beneath = "another team's package beneath the run, which a later unit of #5e6zvke hands the run's own"

// searchesThePath is why a lookup of a child by name still searches the process's PATH, not the run's.
const searchesThePath = "searches the process's PATH; a later unit of #5e6zvke searches the run's"

// bareNames is why a tool still starts by a bare name, which exec.Command looks up in the process's PATH.
const bareNames = "it starts a tool by a bare name on the process's PATH; #228xj46 gives it the run's environment"

// nilIsTheProcesss is why program_path's lookup still searches the process's `PATH`: it does so only for a nil
// environment, which a caller hands when no run's reaches it.
const nilIsTheProcesss = "answers as exec.LookPath does for a nil environment, which a caller hands only where no " +
	"run's environment reaches"

// portsAreTheChilds is why go_language/project's ListPorts still gives its child the process's environment.
const portsAreTheChilds = "cohere-go's alone: the front door imports the package for its records, and only the " +
	"child's early start lists ports"

// finishIsTheProcesss is why streams.Finish still reads the process's command line.
const finishIsTheProcesss = "Finish finishes the process's own pair, for cohere-dev, cohere-dispatch and main's " +
	"cohere-go verb; a run finishes its own streams through FinishOver, under the program its request names"

// dispatchsModuleLookup is why dispatch's FindModuleDirectory still reads the process.
const dispatchsModuleLookup = "cohere-dispatch's lookup from its own process; a cohere run calls " +
	"FindModuleDirectoryFrom with its request's executable and directory"

// askedByAnEmbedder is why cohere.Run still reads the process: the embedder handed no environment, directory or Self,
// which asks for its own process's.
const askedByAnEmbedder = "an embedder that hands no environment, directory or Self asks for its own process's"

// parentIsTheProcesss is why cohere.Run reads its process's parent: the run trusts the Swift resolution the process
// that started this one published, as the binary's main does, and an Invocation names no parent, since no caller could
// name one more truly than the process's own.
const parentIsTheProcesss = "the Swift resolution a run trusts is the one its process's parent published, and that " +
	"parent is the process's"

// memoryPolicyIsTheProcesss is why memory.go still reads the process's environment.
const memoryPolicyIsTheProcesss = "the memory policy is the process's, decided once at initialization from the " +
	"machine, so every run shares it"

// dispatchsFallback is why dispatch still reads the process's environment.
const dispatchsFallback = "cohere-dispatch's fallback when it hands no environment; a cohere run hands its own " +
	"(Run.Environment)"

// keyedReadsIsTheTests is why listed_directories' KeyedReads still reads the process's working directory.
const keyedReadsIsTheTests = "a test's reader of its own test log, called by tests alone, which starts a relative " +
	"path where the test binary runs, as cmd/go does; dispatch's formatter imports the package for its listings"

// processReadsLeft is each read of the process a cohere run still makes, in internal/front_door or in a
// package of ours it imports, keyed per read: `path: declaration: what(argument)`, the declaration a function or a
// package-level `var name`, with ` #2` and on for a declaration's second read of the same argument, and why it stays.
// The guard fails on a read not named and on a name no read stands at, so a read moved to the run's own cannot quietly
// move back.
var processReadsLeft = map[string]string{
	// The public package at the module's root, which a program embedding a run imports.
	"./cohere.go: Run: os.Environ()": askedByAnEmbedder,

	"./cohere.go: Run: os.Executable()": askedByAnEmbedder,

	"./cohere.go: Run: os.Getwd()": askedByAnEmbedder,

	"./cohere.go: Run: os.Getppid()": parentIsTheProcesss,

	// The run, internal/front_door.
	"internal/front_door/memory.go: var activeMemoryPolicy: os.LookupEnv as a value": memoryPolicyIsTheProcesss,

	// The packages beneath it.
	"internal/command_line/streams/streams.go: Finish: os.Args": finishIsTheProcesss,

	"internal/edit/write_root/write_root.go: New: filepath.Abs(root)": beneath,

	"internal/format/format_options/resolver.go: Resolve: filepath.Abs(directory)": beneath,

	"internal/gitignore/gitignore.go: New: filepath.Abs(repositoryRoot)": beneath,

	"internal/go_language/project/gitlink.go: gitOutput: exec.Command(\"git\")'s PATH lookup": bareNames,

	"internal/go_language/project/port.go: ListPorts: exec.Command(\"go\")'s PATH lookup": bareNames,

	"internal/go_language/project/port.go: ListPorts: os.Environ()": portsAreTheChilds,

	"internal/go_language/project/workspace.go: ReadWorkspace: filepath.Abs(root)": beneath,

	"internal/settings/house.go: LoadHouse: filepath.Abs(filepath.Dir(path))": beneath,

	"internal/settings/load.go: LoadFor: filepath.Abs(filepath.Dir(path))": beneath,

	"internal/settings/load.go: readConfigLayers: filepath.Abs(path)": beneath,

	"internal/typescript_language/rules/tailwind/collapse/stylesheet_collector.go: LoadDesignSystem: " +
		"filepath.Abs(options.EntryPoint)": beneath,

	"internal/typescript_language/rules/tailwind/collapse/stylesheet_collector.go: loadFile: " +
		"filepath.Abs(path)": beneath,

	"internal/typescript_language/rules/tailwind/collapse/theme_loader.go: loadFile: filepath.Abs(path)": beneath,

	"internal/program_path/program_path.go: InEnvironment: exec.LookPath(name)": nilIsTheProcesss,

	"internal/release/dispatch/module.go: FindModuleDirectory: os.Executable()": dispatchsModuleLookup,

	"internal/release/dispatch/module.go: FindModuleDirectory: os.Getwd()": dispatchsModuleLookup,

	"internal/release/dispatch/prebuilt.go: HasToolchain: exec.LookPath(\"go\")": searchesThePath,

	"internal/release/dispatch/progress.go: NewProgress: os.LookupEnv(\"NO_COLOR\")": beneath,

	"internal/release/dispatch/run.go: baseEnvironment: os.Environ()": dispatchsFallback,

	"internal/release/dispatch/swift_shared.go: swiftEngineFolder: os.Getenv(variable)": beneath,

	"internal/release/packaging/build.go: GoBuildCommand: exec.Command(\"go\")'s PATH lookup": bareNames,

	"internal/release/packaging/build.go: GoBuildCommand: os.Environ()": beneath,

	"internal/release/packaging/build.go: pinnedCompilerCommitAt: exec.Command(\"git\")'s PATH lookup": bareNames,

	"internal/release/packaging/build.go: checkedOutCompilerCommit: exec.Command(\"git\")'s PATH lookup": bareNames,

	"internal/release/packaging/build.go: checkedOutCompilerCommit: exec.Command(\"git\")'s PATH lookup #2": bareNames,

	"internal/release/packaging/build.go: checkedOutCompilerCommit: filepath.Abs(submoduleDirectory)": beneath,

	"internal/release/packaging/build.go: gitContainsCommit: exec.Command(\"git\")'s PATH lookup": bareNames,

	"internal/release/packaging/build.go: readCompilerUpstream: exec.Command(\"git\")'s PATH lookup": bareNames,

	"internal/release/packaging/build.go: readGoToolchain: exec.Command(\"go\")'s PATH lookup": bareNames,

	"internal/release/packaging/build.go: swiftScratchDirectory: filepath.Abs(options.OutputDirectory)": beneath,

	"internal/release/packaging/build.go: swiftScratchDirectory: filepath.Abs(scratch)": beneath,

	"internal/release/packaging/build.go: swiftScratchDirectory: os.UserCacheDir()": beneath,

	"internal/release/packaging/resolve.go: Resolve: os.Getenv(BinaryOverrideVariable)": beneath,

	"internal/release/packaging/resolve.go: resolveOverride: filepath.Abs(path)": beneath,

	"internal/release/packaging/signing.go: Notarize: exec.Command(\"ditto\")'s PATH lookup": bareNames,

	"internal/release/packaging/signing.go: Notarize: exec.Command(\"xcrun\")'s PATH lookup": bareNames,

	"internal/typescript_submodule/typescript_submodule.go: gitOutput: exec.Command(\"git\")'s PATH lookup": bareNames,

	"internal/release/packaging/signing.go: Notarize: exec.Command(\"xcrun\")'s PATH lookup #2": bareNames,

	"internal/release/packaging/signing.go: Sign: exec.Command(\"codesign\")'s PATH lookup": bareNames,

	"internal/release/packaging/signing.go: runCodesign: exec.Command(\"codesign\")'s PATH lookup": bareNames,

	"internal/release/packaging/swift_package.go: buildSwiftBinary: os.Environ()": beneath,

	"internal/release/packaging/swift_package.go: buildSwiftBinary: os.Environ() #2": beneath,

	"internal/release/packaging/swift_package.go: buildSwiftBinary: os.Environ() #3": beneath,

	"internal/release/packaging/swift_package.go: readReleaseCommit: exec.Command(\"git\")'s PATH lookup": bareNames,

	"internal/release/packaging/swift_package.go: readSwiftTreeState: exec.Command(\"git\")'s PATH lookup": bareNames,

	"internal/release/packaging/swift_package.go: requireArchitecture: exec.Command(\"lipo\")'s PATH lookup": bareNames,

	"internal/release/packaging/swift_package.go: requireMinimumMacOs: " +
		"exec.Command(\"vtool\")'s PATH lookup": bareNames,

	"internal/release/packaging/swift_package.go: swiftCommand: exec.Command(\"swift\")'s PATH lookup": bareNames,

	"internal/release/packaging/swift_resolved.go: SwiftResolvedArguments: os.Getenv(SwiftResolvedVariable)": beneath,

	"internal/release/packaging/swift_resolved.go: swiftResolvedCopy: exec.Command(\"chmod\")'s PATH lookup": bareNames,

	"internal/release/packaging/swift_resolved.go: swiftResolvedCopy: exec.Command(\"cp\")'s PATH lookup": bareNames,

	"internal/release/packaging/swift_resolved.go: swiftResolvedCopy: exec.Command(\"cp\")'s PATH lookup #2": bareNames,

	"internal/testing/listed_directories/keyed_reads.go: KeyedReads: os.Getwd()": keyedReadsIsTheTests,

	"internal/typescript_language/program/program.go: buildOnce: os.Getwd()": beneath,
}

// A run's streams are its own (#5e6zvke): command/cohere prints through the run's streams (runStreams), and the run
// cache's tee records a run by pointing the run's own file variables at its pipes, so two runs in one process never
// write into each other's recording. One write to the process's stream from beneath main writes around the run's
// recording, and one swap of os.Stdout or os.Stderr swaps every run's. A run's environment is its own the same way
// (cohereInvocation.environment): it publishes the Swift resolution and takes the verdict descriptor's variable out of
// its own copy, which every child it starts is given, so a write of the process's environment would reach every
// run's, and a child given none, or started where the process stands rather than where the run does, would escape it.
//
// This reads every Go file of command/cohere, internal/front_door and the public package at the module's root that is
// not a test and names, by path and line, each use outside command/cohere's func main of what processStreams names,
// under whatever name the file imports the package by, a reference as much as a call. command/cohere's main hands the
// process's streams and environment to the run it starts, and the process's streams to the cohere-go child mode, and
// nothing else may name them. A dot import of one of those packages is named too. So is each child exec.Command or
// exec.CommandContext makes that its function does not hold in a variable and hand to placeChild, the type checker
// telling which variable a call is handed, one placed in a literal empty directory, and an exec.Cmd built as a
// literal, which no call places. The process's reads are
// TestTheRunReadsTheProcessOnlyWhereNamed's.
func TestCoheresRunUsesNoProcessStream(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	// The binary's func main is the one place that names the process's streams, so command/cohere is read with its
	// main allowed and must hold one that names them. The run, internal/front_door, is read with none: a func main
	// there would be as much a use as any other function's. So is the public package at the module's root, which a
	// program embedding a run calls, where only embedderStreamDefaults stand. Each has a floor of the files it must
	// have read, which a walk that read too few, or missed main, would fail.
	for _, guarded := range []struct {
		directory string
		holdsMain bool
		floor     int
	}{{"command/cohere", true, 1}, {"internal/front_door", false, 100}, {".", false, 1}} {
		reading, readError := readProcessStreamUses(root, guarded.directory, guarded.holdsMain)
		if readError != nil {
			test.Fatal(readError)
		}
		if reading.read < guarded.floor {
			test.Fatalf("read %d Go files in %s, too few to be the command", reading.read, guarded.directory)
		}
		if guarded.holdsMain && reading.inMain == 0 {
			test.Fatalf("%s's func main names no process stream the walk could see, so it did not read main",
				guarded.directory)
		}
		uses := reading.uses
		if guarded.directory == "." {
			uses = withoutEmbedderStreamDefaults(test, uses)
		}
		if len(uses) > 0 {
			test.Errorf(
				"%d uses of the process's own streams, environment or working directory in %s beneath cohere's "+
					"func main, which write around the run's recording or reach every run's: print through the "+
					"run's streams (invocation.streams), write the run's environment (invocation.setEnvironment), "+
					"and start a child through exec.Cmd placed with the run's environment and directory "+
					"(placeChild):\n  %s",
				len(uses),
				guarded.directory,
				strings.Join(uses, "\n  "),
			)
		}
	}
}

// embedderStreamDefaults are the uses of the process's streams the public package at the module's root makes, each by
// file and name, with why it stands: cohere.Run takes each stream a caller left nil as the process's own, which is
// the caller asking for it by naming none, as command/cohere's main hands its own. Each stands exactly once.
var embedderStreamDefaults = map[string]string{
	"./cohere.go: os.Stdin":  "Invocation.Input left nil is the process's standard input",
	"./cohere.go: os.Stdout": "Invocation.Output left nil is the process's standard output",
	"./cohere.go: os.Stderr": "Invocation.Errors left nil is the process's standard error",
}

// withoutEmbedderStreamDefaults is uses, each `path:line: what`, less one use of each embedderStreamDefaults names,
// which must each stand exactly once: a second use of the same stream in the same file is a use like any other.
func withoutEmbedderStreamDefaults(test *testing.T, uses []string) []string {
	test.Helper()
	seen := map[string]bool{}
	var left []string
	for _, use := range uses {
		filePath, rest, _ := strings.Cut(use, ":")
		_, what, _ := strings.Cut(rest, ": ")
		key := filePath + ": " + what
		if _, isDefault := embedderStreamDefaults[key]; isDefault && !seen[key] {
			seen[key] = true
			continue
		}
		left = append(left, use)
	}
	for key := range embedderStreamDefaults {
		if !seen[key] {
			test.Errorf("embedderStreamDefaults names %s, which the module's root package no longer uses", key)
		}
	}
	return left
}

// A run reads the process only through its request (#5e6zvke): main hands front_door.RunRequest the command line,
// environment, working directory and executable, and everything beneath reads the run's own (invocation.arguments,
// invocation.environmentValue, invocation.workingDirectory with absoluteFrom, invocation.cohereExecutable), so two runs
// in one process, each with a request of its own, read nothing of each other's. This reads command/cohere and every
// package of ours it imports, internal/front_door the run among them, as TestOnlyCoheresMainExitsTheProcess does,
// stopping at the child's root, and names each read processReads lists outside command/cohere's func main, keyed per
// read, a package-level variable's and an init's among them, since what initialization reads every run after it is
// handed, and each child the run starts by a bare name, which exec.Command looks up in the process's PATH. Each must
// be one processReadsLeft names with why it stays, and each name must still stand.
func TestTheRunReadsTheProcessOnlyWhereNamed(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	reads, packages, readError := readProcessReads(root, "command/cohere", childRoot, true)
	if readError != nil {
		test.Fatal(readError)
	}
	// The public package at the module's root, which a program that embeds a run calls and command/cohere does not
	// import, is a second starting point: its reads are the embedder's to ask for, and each is named below.
	embedderReads, _, embedderReadError := readProcessReads(root, ".", childRoot, false)
	if embedderReadError != nil {
		test.Fatal(embedderReadError)
	}
	for _, read := range embedderReads {
		if !slices.Contains(reads, read) {
			reads = append(reads, read)
		}
	}
	// As the exit guard's floor: a walk that lost its imports reads a handful of packages.
	if packages < 90 {
		test.Fatalf("the walk from command/cohere reached %d packages of ours, too few to be what cohere imports",
			packages)
	}
	for _, read := range reads {
		if _, isLeft := processReadsLeft[read]; !isLeft {
			test.Errorf("%s reads the process beneath cohere's func main, which every run in the process shares: "+
				"read the run's own, or name it in processReadsLeft with why it stays", read)
		}
	}
	for read := range processReadsLeft {
		if !slices.Contains(reads, read) {
			test.Errorf("processReadsLeft names %s, which no longer reads the process", read)
		}
	}
}

// The guard names each use of the process's streams and each write of its environment or directory outside main,
// under any name its package is imported by, and each child not placed, and leaves main's own, a method named main,
// the run's own streams, a placed child and test files alone. A child is told from another by the variable the type
// checker resolves, never by its name.
func TestTheStreamGuardTellsTheProcessStreamsFromARunsOwn(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixture(test, root, "command/tool/main.go", `package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	output "github.com/system-inc/cohere/internal/command_line/streams"
)

type runStreams struct{ errors *os.File }

var active = runStreams{}

func main() {
	active = runStreams{errors: os.Stderr}
	os.Exit(output.Finish(run(os.Stdin, os.Stdout)))
}

func (runStreams) main() {
	fmt.Fprintln(os.Stdout, "a method named main") // want
}

func placeChild(command *exec.Cmd, environment []string, directory string) {}

func run(input *os.File, standardOutput *os.File) int {
	fmt.Fprintln(active.errors, "the run's own")
	fmt.Fprintln(output.Errors, "the process's") // want
	writer := output.Output // want
	_, _ = input, standardOutput
	_ = writer
	os.Setenv("NAME", "the process's") // want
	_ = syscall.Setenv("NAME", "the process's") // want
	_ = os.Chdir("/") // want
	placed := exec.Command("/bin/placed")
	placeChild(placed, nil, "/")
	command := exec.Command("/bin/unplaced") // want
	if true {
		command := exec.Command("/bin/shadowed")
		placeChild(command, nil, "/")
	}
	_ = command
	nowhere := exec.Command("/bin/nowhere")
	placeChild(nowhere, nil, "") // want
	_ = exec.Command("/bin/not-held").Run() // want
	_ = &exec.Cmd{Path: "/bin/literal"} // want
	return 0
}
`)
	writeFixture(test, root, "command/tool/other.go", `package main

import . "os"

var _ = Getpid
`)
	writeFixture(test, root, "command/tool/main_test.go", `package main

import "os"

var _ = os.Stdout
`)
	reading, readError := readProcessStreamUses(root, "command/tool", true)
	if readError != nil {
		test.Fatal(readError)
	}
	want := []string{
		"command/tool/main.go:22: os.Stdout",
		"command/tool/main.go:29: streams.Errors",
		"command/tool/main.go:30: streams.Output",
		"command/tool/main.go:33: os.Setenv",
		"command/tool/main.go:34: syscall.Setenv",
		"command/tool/main.go:35: os.Chdir",
		"command/tool/main.go:38: a child not placed (placeChild)",
		"command/tool/main.go:45: a child placed in no directory",
		"command/tool/main.go:46: a child not held, so never placed",
		"command/tool/main.go:47: an exec.Cmd literal, which no call places",
		"command/tool/other.go:3: a dot import of os",
	}
	if strings.Join(reading.uses, "\n") != strings.Join(want, "\n") || reading.read != 2 || reading.inMain != 3 {
		test.Errorf("read %d files, %d uses in main, and found\n  %s\nwant 2 files, 3 in main and\n  %s", reading.read,
			reading.inMain, strings.Join(reading.uses, "\n  "), strings.Join(want, "\n  "))
	}
}

// The stream guard allows a func main only in the binary's own directory: the same planted file, read as the run's,
// names the stream its main uses, so a func main grown inside internal/front_door goes red.
func TestTheStreamGuardAllowsMainOnlyInTheBinarysDirectory(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixture(test, root, "internal/runtool/run.go", `package runtool

import "os"

func main() {
	_ = os.Stdout // want, unless the directory is the binary's
}
`)
	asBinary, binaryError := readProcessStreamUses(root, "internal/runtool", true)
	if binaryError != nil {
		test.Fatal(binaryError)
	}
	if len(asBinary.uses) != 0 || asBinary.inMain != 1 {
		test.Errorf("read as the binary's, found %q with %d in main, want none and 1", asBinary.uses, asBinary.inMain)
	}
	asRun, runError := readProcessStreamUses(root, "internal/runtool", false)
	if runError != nil {
		test.Fatal(runError)
	}
	want := []string{"internal/runtool/run.go:6: os.Stdout"}
	if strings.Join(asRun.uses, "\n") != strings.Join(want, "\n") || asRun.inMain != 0 {
		test.Errorf("read as the run's, found %q with %d in main, want %q and 0", asRun.uses, asRun.inMain, want)
	}
}

// The read guard keys each read by what it reads and the declaration it stands in, follows the run into the packages
// it imports, names initialization's, a function or a value a package-level variable keeps for later, one it takes
// there, and an init's, and leaves main's own and what only the child's root reaches.
func TestTheReadGuardKeysEachReadAndFollowsTheRun(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixture(test, root, "command/tool/main.go", `package main

import (
	"os"
	"os/exec"
	"path/filepath"

	"github.com/system-inc/cohere/internal/child"
	"github.com/system-inc/cohere/internal/helper"
)

const nameVariable = "NAME"

var policy = func() string { value, _ := os.LookupEnv("GOGC"); return value }() // want

var lookup = os.Getenv // want

var (
	commandLine  = os.Args    // want
	directory, _ = os.Getwd() // want
)

func init() { _ = os.Getenv("AT_INITIALIZATION") } // want

func main() {
	helper.Run(os.Getenv("MAIN"))
	child.Main()
}

func run() {
	_ = os.Getenv(nameVariable) // want
	_ = os.Getenv("OTHER") // want
	_ = os.Getenv(nameVariable) // want, as the second
	_ = os.LookupEnv
	_ = exec.Command("xcrun", "--find", "swift") // want, a PATH lookup
	_ = exec.Command("/usr/bin/true")
	_ = os.Args // want
	_, _ = filepath.Abs("relative") // want
}
`)
	writeFixture(test, root, "internal/helper/helper.go", `package helper

import (
	environment "os"
	"os/exec"
	"sync"

	"github.com/system-inc/cohere/internal/program_path"
	"github.com/system-inc/cohere/internal/release/dispatch"
)

var later = sync.OnceValue(func() string { return environment.Getenv("LATER") }) // want

var childEnvironment = []string{}

func Run(string) {
	_, _ = environment.Getwd()
	_, _ = exec.LookPath("code")
	_ = exec.Command("go", "env") // want, a PATH lookup beneath the command too
	_, _ = program_path.InEnvironment(nil, "git") // want, a nil that hides the same lookup
	_, _ = program_path.InEnvironment(childEnvironment, "git")
	dispatch.Use()
}
`)
	writeFixture(test, root, "internal/program_path/program_path.go", `package program_path

func InEnvironment(environment []string, name string) (string, error) { return name, nil }
`)
	writeFixture(test, root, "internal/release/dispatch/run.go", `package dispatch

func baseEnvironment(environment []string) []string { return environment }

func Use() { _ = baseEnvironment(nil) } // want, a nil handed to a function of the package's own
func Keep(environment []string) { _ = baseEnvironment(environment) }
`)
	writeFixture(test, root, "internal/child/child.go", `package child

import "os"

func Main() { _ = os.Getenv("THE_CHILD'S") }
`)
	reads, packages, readError := readProcessReads(root, "command/tool", "internal/child", true)
	if readError != nil {
		test.Fatal(readError)
	}
	want := []string{
		"command/tool/main.go: init: os.Getenv(\"AT_INITIALIZATION\")",
		"command/tool/main.go: run: exec.Command(\"xcrun\")'s PATH lookup",
		"command/tool/main.go: run: filepath.Abs(\"relative\")",
		"command/tool/main.go: run: os.Args",
		"command/tool/main.go: run: os.Getenv(\"OTHER\")",
		"command/tool/main.go: run: os.Getenv(nameVariable)",
		"command/tool/main.go: run: os.Getenv(nameVariable) #2",
		"command/tool/main.go: run: os.LookupEnv as a value",
		"command/tool/main.go: var commandLine: os.Args",
		"command/tool/main.go: var directory, _: os.Getwd()",
		"command/tool/main.go: var lookup: os.Getenv as a value",
		"command/tool/main.go: var policy: os.LookupEnv(\"GOGC\")",
		"internal/helper/helper.go: Run: exec.Command(\"go\")'s PATH lookup",
		"internal/helper/helper.go: Run: exec.LookPath(\"code\")",
		"internal/helper/helper.go: Run: os.Getwd()",
		"internal/helper/helper.go: Run: program_path.InEnvironment(nil, \"git\")'s PATH lookup",
		"internal/helper/helper.go: var later: os.Getenv(\"LATER\")",
		"internal/release/dispatch/run.go: Use: baseEnvironment(nil)'s environment",
	}
	if strings.Join(reads, "\n") != strings.Join(want, "\n") || packages != 4 {
		test.Errorf("read %d packages and found\n  %s\nwant 4 packages and\n  %s", packages,
			strings.Join(reads, "\n  "), strings.Join(want, "\n  "))
	}
}

// processStreamReading is what readProcessStreamUses found: each use outside main as `path:line: what`, sorted, how
// many stand in main, and how many files it read.
type processStreamReading struct {
	uses   []string
	inMain int
	read   int
}

// refusedImporter refuses every import, so the guard type-checks one package's own files and reads no other: which
// variable a call is handed resolves by scope, which needs no other package.
type refusedImporter struct{}

// Import refuses path.
func (refusedImporter) Import(path string) (*types.Package, error) {
	return nil, fmt.Errorf("the guard reads no package but the one it checks: %s", path)
}

// readProcessStreamUses reads every Go file in directory, relative to root, that is not a test, for the process
// streams processStreams names and the children placeChild never places, type-checking the files together so a child
// is told by its variable. holdsMain is whether directory is the binary's, whose func main may name the process: in
// the run's own directory a func main is a function like any other.
func readProcessStreamUses(root string, directory string, holdsMain bool) (processStreamReading, error) {
	reading := processStreamReading{}
	paths, globError := filepath.Glob(filepath.Join(root, filepath.FromSlash(directory), "*.go"))
	if globError != nil {
		return reading, globError
	}
	files := token.NewFileSet()
	var parsedFiles []*ast.File
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		parsed, parseError := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if parseError != nil {
			return reading, parseError
		}
		parsedFiles = append(parsedFiles, parsed)
	}
	information := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	configuration := types.Config{Importer: refusedImporter{}, Error: func(error) {
		// Dropped: every import is refused, and each platform's second declaration of a name is an error too; the
		// information holds the scopes, which is all the child check reads.
	}}
	// Ignored: the errors are the expected ones the comment above names.
	_, _ = configuration.Check("main", files, parsedFiles, information)
	for _, parsed := range parsedFiles {
		reading.read++
		found, readError := processUsesOf(ourFile{
			directory: directory,
			relative:  directory + "/" + filepath.Base(files.Position(parsed.Package).Filename),
			file:      parsed,
			files:     files,
		}, holdsMain, information)
		if readError != nil {
			return reading, readError
		}
		reading.uses = append(reading.uses, found.uses...)
		reading.inMain += found.inMain
	}
	sort.Strings(reading.uses)
	sort.SliceStable(reading.uses, func(first int, second int) bool {
		return processExitLess(reading.uses[first], reading.uses[second])
	})
	return reading, nil
}

// readProcessReads reads the package in mainDirectory, relative to root, and every package of ours it imports, never
// descending into child, and returns each read processReads lists outside mainDirectory's func main, keyed per read,
// sorted, and how many packages it read. holdsMain is whether mainDirectory is a binary's, whose func main may read
// the process: the public package at the module's root is a library, where a func main is a function like any other.
func readProcessReads(root string, mainDirectory string, child string, holdsMain bool) ([]string, int, error) {
	var reads []string
	packages, walkError := walkOurPackages(root, mainDirectory, child, func(found ourFile) ([]string, error) {
		fileUses, readError := processUsesOf(found, holdsMain && found.directory == mainDirectory, nil)
		reads = append(reads, fileUses.reads...)
		return fileUses.imported, readError
	})
	sort.Strings(reads)
	return reads, packages, walkError
}

// fileUses is what one file holds of the process: its imports, each use of processStreams and each child not placed
// outside main as `path:line: what`, how many uses stand in main, and each read of processReads outside main, keyed
// per read.
type fileUses struct {
	imported []string
	uses     []string
	inMain   int
	reads    []string
}

// processUsesOf is found's uses of the process. holdsGuardedMain is whether found is in the binary's package, whose
// func main may name the process. information, the type-checked scopes of a directory read whole, is handed for the
// binary's and the run's own files, whose children are judged, and nil for the packages beneath them.
func processUsesOf(found ourFile, holdsGuardedMain bool, information *types.Info) (fileUses, error) {
	uses := fileUses{}
	// The local name each package of processStreams and processReads goes by in this file.
	processPackages := map[string]string{}
	for _, spec := range found.file.Imports {
		importPath, unquoteError := strconv.Unquote(spec.Path.Value)
		if unquoteError != nil {
			return uses, fmt.Errorf("reading an import path in %s: %w", found.relative, unquoteError)
		}
		uses.imported = append(uses.imported, importPath)
		_, isStreamPackage := processStreams[importPath]
		_, isReadPackage := processReads[importPath]
		_, isLookupPackage := nilLookups[importPath]
		if !isStreamPackage && !isReadPackage && !isLookupPackage {
			continue
		}
		name := filepath.Base(importPath)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name == "." {
			uses.uses = append(uses.uses, fmt.Sprintf("%s:%d: a dot import of %s", found.relative,
				found.files.Position(spec.Pos()).Line, importPath))
			continue
		}
		processPackages[name] = importPath
	}
	// selected is the import path and name a selector on one of processPackages names, or false.
	selected := func(expression ast.Expr) (string, string, bool) {
		selector, isSelector := ast.Unparen(expression).(*ast.SelectorExpr)
		if !isSelector {
			return "", "", false
		}
		owner, isIdentifier := selector.X.(*ast.Ident)
		if !isIdentifier {
			return "", "", false
		}
		importPath, isNamed := processPackages[owner.Name]
		return importPath, selector.Sel.Name, isNamed
	}
	for _, unit := range readUnitsOf(found.file) {
		function := unit.function
		inMain := holdsGuardedMain && function != nil && function.Recv == nil && function.Name.Name == "main"
		// The selectors a call is made through, so a read handed on as a value is told from one called.
		called := map[*ast.SelectorExpr]*ast.CallExpr{}
		ast.Inspect(unit.node, func(node ast.Node) bool {
			if call, isCall := node.(*ast.CallExpr); isCall {
				if selector, isSelector := ast.Unparen(call.Fun).(*ast.SelectorExpr); isSelector {
					called[selector] = call
				}
			}
			return true
		})
		seen := map[string]int{}
		read := func(what string) {
			seen[what]++
			key := fmt.Sprintf("%s: %s: %s", found.relative, unit.where, what)
			if seen[what] > 1 {
				key += fmt.Sprintf(" #%d", seen[what])
			}
			uses.reads = append(uses.reads, key)
		}
		ast.Inspect(unit.node, func(node ast.Node) bool {
			if call, isCall := node.(*ast.CallExpr); isCall && !inMain && len(call.Args) > 0 {
				function, isIdentifier := call.Fun.(*ast.Ident)
				environment, isEnvironmentIdentifier := call.Args[0].(*ast.Ident)
				if isIdentifier && isEnvironmentIdentifier && environment.Name == "nil" &&
					slices.Contains(localNilLookups[found.directory], function.Name) {
					read(function.Name + "(nil)'s environment")
				}
			}
			selector, isSelector := node.(*ast.SelectorExpr)
			if !isSelector {
				return true
			}
			importPath, name, isNamed := selected(selector)
			if !isNamed {
				return true
			}
			what := filepath.Base(importPath) + "." + name
			isRead := slices.Contains(processReads[importPath], name)
			switch {
			case isRead && !inMain && name == "Args":
				read(what)
			case isRead && !inMain:
				if call, isCall := called[selector]; isCall {
					argument := ""
					if len(call.Args) > 0 {
						argument = types.ExprString(call.Args[0])
					}
					read(what + "(" + argument + ")")
				} else {
					read(what + " as a value")
				}
			case slices.Contains(nilLookups[importPath], name):
				if call, isCall := called[selector]; isCall && !inMain && len(call.Args) > 1 {
					if environment, isIdentifier := call.Args[0].(*ast.Ident); isIdentifier &&
						environment.Name == "nil" {
						read(what + "(nil, " + types.ExprString(call.Args[1]) + ")'s PATH lookup")
					}
				}
			case !slices.Contains(processStreams[importPath], name):
				// exec.Command by a bare name looks the child up in the process's PATH, a read like LookPath's.
				if call, isCall := called[selector]; isCall && importPath == "os/exec" &&
					!inMain && slices.Contains(childStarters, name) && len(call.Args) > 0 {
					first := call.Args[0]
					if name == "CommandContext" && len(call.Args) > 1 {
						first = call.Args[1]
					}
					if literal, isLiteral := first.(*ast.BasicLit); isLiteral &&
						!strings.HasPrefix(strings.Trim(literal.Value, "\"`"), "/") {
						read(what + "(" + literal.Value + ")'s PATH lookup")
					}
				}
			case inMain:
				uses.inMain++
			default:
				uses.uses = append(uses.uses, fmt.Sprintf("%s:%d: %s", found.relative,
					found.files.Position(selector.Pos()).Line, what))
			}
			return true
		})
		if function != nil && function.Body != nil && information != nil && !inMain {
			uses.uses = append(uses.uses, childrenNotPlaced(found, function.Body, selected, information)...)
		}
	}
	return uses, nil
}

// readUnit is one declaration the read guard keys a read by: a function, by its name, or one spec of a package-level
// declaration, a variable by the names it declares (`var name`). A variable's initializer runs at initialization, but
// what it reads it keeps for every run after, `var lookup = os.LookupEnv` or `var arguments = os.Args` as surely as a
// value taken there, so its reads are named as a function's are.
type readUnit struct {
	node     ast.Node
	where    string
	function *ast.FuncDecl
}

// readUnitsOf is each declaration of file the read guard keys its reads by.
func readUnitsOf(file *ast.File) []readUnit {
	var units []readUnit
	for _, declaration := range file.Decls {
		switch typed := declaration.(type) {
		case *ast.FuncDecl:
			units = append(units, readUnit{node: typed, where: typed.Name.Name, function: typed})
		case *ast.GenDecl:
			for _, spec := range typed.Specs {
				where := "package level"
				if value, isValue := spec.(*ast.ValueSpec); isValue {
					names := make([]string, 0, len(value.Names))
					for _, name := range value.Names {
						names = append(names, name.Name)
					}
					where = typed.Tok.String() + " " + strings.Join(names, ", ")
				}
				units = append(units, readUnit{node: spec, where: where})
			}
		default:
			units = append(units, readUnit{node: declaration, where: "package level"})
		}
	}
	return units
}

// childrenNotPlaced is each child body makes with one of childStarters that it does not hold in a variable it hands
// to placeChild, each placed in a literal empty directory, and each exec.Cmd built as a literal, as
// `relative:line: what`. A child is told by the variable the type checker resolves, so two children of one name in
// two scopes are two children. A child not placed starts with the process's environment and where the process stands,
// neither of them the run's.
func childrenNotPlaced(
	found ourFile,
	body *ast.BlockStmt,
	selected func(ast.Expr) (string, string, bool),
	information *types.Info,
) []string {
	objectOf := func(expression ast.Expr) types.Object {
		identifier, isIdentifier := ast.Unparen(expression).(*ast.Ident)
		if !isIdentifier {
			return nil
		}
		if defined := information.Defs[identifier]; defined != nil {
			return defined
		}
		return information.Uses[identifier]
	}
	isStarter := func(expression ast.Expr) bool {
		call, isCall := expression.(*ast.CallExpr)
		if !isCall {
			return false
		}
		importPath, name, isNamed := selected(call.Fun)
		return isNamed && importPath == "os/exec" && slices.Contains(childStarters, name)
	}
	held := map[ast.Expr]types.Object{}
	placed := map[types.Object]bool{}
	var missing []string
	line := func(node ast.Node) int { return found.files.Position(node.Pos()).Line }
	ast.Inspect(body, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.AssignStmt:
			for index, written := range typed.Lhs {
				if len(typed.Rhs) == len(typed.Lhs) && isStarter(typed.Rhs[index]) {
					if object := objectOf(written); object != nil {
						held[typed.Rhs[index]] = object
					}
				}
			}
		case *ast.CallExpr:
			callee, isIdentifier := ast.Unparen(typed.Fun).(*ast.Ident)
			if !isIdentifier || callee.Name != "placeChild" || len(typed.Args) != 3 {
				return true
			}
			if object := objectOf(typed.Args[0]); object != nil {
				placed[object] = true
			}
			if literal, isLiteral := typed.Args[2].(*ast.BasicLit); isLiteral && literal.Value == `""` {
				missing = append(missing, fmt.Sprintf("%s:%d: a child placed in no directory", found.relative,
					line(typed)))
			}
		case *ast.CompositeLit:
			if importPath, name, isNamed := selected(typed.Type); isNamed && importPath == "os/exec" && name == "Cmd" {
				missing = append(missing, fmt.Sprintf("%s:%d: an exec.Cmd literal, which no call places",
					found.relative, line(typed)))
			}
		}
		return true
	})
	ast.Inspect(body, func(node ast.Node) bool {
		expression, isExpression := node.(ast.Expr)
		if !isExpression || !isStarter(expression) {
			return true
		}
		object, isHeld := held[expression]
		switch {
		case !isHeld:
			missing = append(missing, fmt.Sprintf("%s:%d: a child not held, so never placed", found.relative,
				line(expression)))
		case !placed[object]:
			missing = append(missing, fmt.Sprintf("%s:%d: a child not placed (placeChild)", found.relative,
				line(expression)))
		}
		return true
	})
	return missing
}

// processStreamHolders is each package-level variable of ours, in a package cohere's run reaches, whose initializer
// names one of the process's own standard streams, by `directory.name`, and why a run may reach it, since every run in
// the process would share what it holds.
var processStreamHolders = map[string]string{
	"internal/command_line/streams.Output": "the process's buffered stdout for cohere-dev and cohere-dispatch, which " +
		"TestCoheresRunUsesNoProcessStream keeps internal/front_door from naming",
	"internal/command_line/streams.Errors": "the process's buffered stderr for cohere-dev and cohere-dispatch, which " +
		"TestCoheresRunUsesNoProcessStream keeps internal/front_door from naming",
	"internal/release/dispatch.Report": "cohere-dispatch's progress on the process's stderr: a cohere run makes its " +
		"own (dispatch.NewProgressOver) and hands it to ResolveSwiftBinary, and reaches no use of this one, which " +
		"TestCoheresRunReachesNoHolderLeftToAnotherCommand checks",
}

// processStreamHoldersLeftToOthers are the holders of processStreamHolders that a cohere run may not reach at all,
// since another command owns them, each as `directory.name`.
var processStreamHoldersLeftToOthers = []string{"internal/release/dispatch.Report"}

// A holder another command owns is one a cohere run must never reach, or the run writes on the process's stderr
// through it (#5e6zvke). For each of processStreamHoldersLeftToOthers this finds what in the holder's package reaches
// it: each function, method and package-level variable that names it, or names one of those, until nothing more does.
// It reads names, not types, so it errs toward reaching: a name shadowed by a local still counts, and a method counts
// under its name on any receiver. Then it reads every package of ours command/cohere or the module's root package
// imports, as the exit guard does, and names each reference from outside the holder's package to the holder or to
// anything that reaches it, a call or a value alike, and each call of a method by a name that reaches it, in a file
// that imports the package. An interface or a function handed into the package from outside could still reach it,
// which a reading of names cannot follow; nothing of command/cohere's hands dispatch either.
func TestCoheresRunReachesNoHolderLeftToAnotherCommand(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	for _, holder := range processStreamHoldersLeftToOthers {
		if _, isHolder := processStreamHolders[holder]; !isHolder {
			test.Errorf("processStreamHoldersLeftToOthers names %s, which processStreamHolders does not", holder)
		}
		// From the binary and from the public package at the module's root, which a program embedding a run calls
		// and command/cohere does not import.
		for _, start := range []string{"command/cohere", "."} {
			reaches, packages, readError := readHolderReaches(root, start, childRoot, holder)
			if readError != nil {
				test.Fatal(readError)
			}
			if packages < 90 {
				test.Fatalf("the walk from %s reached %d packages of ours, too few to be what cohere imports",
					start, packages)
			}
			for _, reach := range reaches {
				test.Errorf("%s, which another command owns, is reached from cohere's run: %s", holder, reach)
			}
		}
	}
}

// The reach guard follows what reaches a holder through its package, a function, a method, a variable holding a
// function and a variable a function assigns it to, and names a reference to any of them from the command, a method
// called in a file that never imports the package among them, and leaves what reaches it not alone.
func TestTheReachGuardFollowsAHolderThroughItsPackage(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixture(test, root, "command/tool/main.go", `package main

import loud "github.com/system-inc/cohere/internal/progress"

var held = loud.Wrapped

func main() {
	loud.Quiet()
	loud.Wraps() // want
	var speaker loud.Speaker
	speaker.Shout() // want
	_ = held // want, at its declaration
	loud.Fallback() // want
}
`)
	writeFixture(test, root, "command/tool/shout.go", `package main

func shout(speaker interface{ Shout() }) {
	speaker.Shout() // want, from a file that imports no progress
}
`)
	writeFixture(test, root, "internal/progress/progress.go", `package progress

import "os"

var Report = os.Stderr

func Loud() { _, _ = Report.WriteString("") }

func Wraps() { Loud() }

var Wrapped = Wraps

func quiet() {}

func Quiet() { quiet() }

type Speaker struct{}

func (Speaker) Shout() { Wraps() }

var fallback *os.File

func init() { fallback = Report }

func Fallback() { _ = fallback }
`)
	reaches, packages, readError := readHolderReaches(
		root,
		"command/tool",
		"internal/child",
		"internal/progress.Report",
	)
	if readError != nil {
		test.Fatal(readError)
	}
	want := []string{
		"command/tool/main.go:5: progress.Wrapped",
		"command/tool/main.go:9: progress.Wraps",
		"command/tool/main.go:11: a method named Shout",
		"command/tool/main.go:13: progress.Fallback",
		"command/tool/shout.go:4: a method named Shout",
	}
	if strings.Join(reaches, "\n") != strings.Join(want, "\n") || packages != 2 {
		test.Errorf("read %d packages and found\n  %s\nwant 2 packages and\n  %s", packages,
			strings.Join(reaches, "\n  "), strings.Join(want, "\n  "))
	}
}

// readHolderReaches is each reference, as `path:line: what`, sorted, from a package of ours mainDirectory imports,
// never descending into child, outside holder's own package, to holder (`directory.name`) or to anything in that
// package that reaches it (holderReachersOf), and how many packages it read.
func readHolderReaches(root string, mainDirectory string, child string, holder string) ([]string, int, error) {
	directory, name, _ := strings.Cut(holder, ".")
	reachers, methods, reachersError := holderReachersOf(root, directory, name)
	if reachersError != nil {
		return nil, 0, reachersError
	}
	importPath := cohereModule + "/" + directory
	var reaches []string
	packages, walkError := walkOurPackages(root, mainDirectory, child, func(found ourFile) ([]string, error) {
		var imported []string
		localNames := map[string]bool{}
		for _, spec := range found.file.Imports {
			path, unquoteError := strconv.Unquote(spec.Path.Value)
			if unquoteError != nil {
				return nil, fmt.Errorf("reading an import path in %s: %w", found.relative, unquoteError)
			}
			imported = append(imported, path)
			if path != importPath {
				continue
			}
			local := filepath.Base(path)
			if spec.Name != nil {
				local = spec.Name.Name
			}
			localNames[local] = true
		}
		// A method is called through a value, which a file holds without importing the package that declares it, so
		// every file but the holder's own package's is read for the methods that reach.
		if found.directory == directory {
			return imported, nil
		}
		ast.Inspect(found.file, func(node ast.Node) bool {
			selector, isSelector := node.(*ast.SelectorExpr)
			if !isSelector {
				return true
			}
			line := found.files.Position(selector.Pos()).Line
			if owner, isIdentifier := selector.X.(*ast.Ident); isIdentifier && localNames[owner.Name] {
				if reachers[selector.Sel.Name] {
					reaches = append(reaches, fmt.Sprintf("%s:%d: %s.%s", found.relative, line,
						filepath.Base(directory), selector.Sel.Name))
				}
				return true
			}
			if methods[selector.Sel.Name] {
				reaches = append(reaches, fmt.Sprintf("%s:%d: a method named %s", found.relative, line,
					selector.Sel.Name))
			}
			return true
		})
		return imported, nil
	})
	sort.Strings(reaches)
	sort.SliceStable(reaches, func(first int, second int) bool {
		return processExitLess(reaches[first], reaches[second])
	})
	return reaches, packages, walkError
}

// holderReachersOf is, in the package in directory below root, each top-level name that reaches the package-level
// variable name: name itself, and each function, package-level variable and method whose declaration names one that
// does, or that a function body assigns one that does, until nothing more does, with the methods apart, since a
// method is called by a name any receiver may hold. A name shadowed by a local counts as the top-level one, and an
// assignment to a local of a reacher's name makes that name reach, so the reading errs toward reaching.
func holderReachersOf(root string, directory string, name string) (map[string]bool, map[string]bool, error) {
	paths, globError := filepath.Glob(filepath.Join(root, filepath.FromSlash(directory), "*.go"))
	if globError != nil {
		return nil, nil, globError
	}
	type declared struct {
		name     string
		isMethod bool
		node     ast.Node
	}
	var declarations []declared
	// Each package-level variable a function body assigns, with what it assigns, so a holder handed on inside a
	// function, `fallback = Report` in an init, reaches as surely as one handed on in an initializer.
	type assigned struct {
		name  string
		value ast.Expr
	}
	var assignments []assigned
	files := token.NewFileSet()
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		parsed, parseError := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if parseError != nil {
			return nil, nil, parseError
		}
		for _, declaration := range parsed.Decls {
			switch typed := declaration.(type) {
			case *ast.FuncDecl:
				declarations = append(declarations, declared{typed.Name.Name, typed.Recv != nil, typed})
				ast.Inspect(typed, func(node ast.Node) bool {
					assignment, isAssignment := node.(*ast.AssignStmt)
					if !isAssignment || len(assignment.Lhs) != len(assignment.Rhs) {
						return true
					}
					for index, written := range assignment.Lhs {
						if identifier, isIdentifier := written.(*ast.Ident); isIdentifier {
							assignments = append(assignments, assigned{identifier.Name, assignment.Rhs[index]})
						}
					}
					return true
				})
			case *ast.GenDecl:
				for _, spec := range typed.Specs {
					if value, isValue := spec.(*ast.ValueSpec); isValue {
						for _, variable := range value.Names {
							declarations = append(declarations, declared{variable.Name, false, value})
						}
					}
				}
			}
		}
	}
	if len(declarations) == 0 {
		return nil, nil, fmt.Errorf("%s declares nothing the reach guard could read", directory)
	}
	reachers, methods := map[string]bool{name: true}, map[string]bool{}
	reachesIn := func(node ast.Node) bool {
		reaches := false
		ast.Inspect(node, func(current ast.Node) bool {
			switch typed := current.(type) {
			case *ast.Ident:
				reaches = reaches || reachers[typed.Name]
			case *ast.SelectorExpr:
				reaches = reaches || methods[typed.Sel.Name]
			}
			return !reaches
		})
		return reaches
	}
	for changed := true; changed; {
		changed = false
		for _, assignment := range assignments {
			if !reachers[assignment.name] && reachesIn(assignment.value) {
				reachers[assignment.name] = true
				changed = true
			}
		}
		for _, current := range declarations {
			if (current.isMethod && methods[current.name]) || (!current.isMethod && reachers[current.name]) {
				continue
			}
			if !reachesIn(current.node) {
				continue
			}
			changed = true
			if current.isMethod {
				methods[current.name] = true
			} else {
				reachers[current.name] = true
			}
		}
	}
	return reachers, methods, nil
}

// A package-level variable that holds a process stream is the process's stream under another name, so a run that
// reaches it writes around its own streams as surely as one that names os.Stderr (#5e6zvke): dispatch.Report did, as
// `NewProgress(os.Stderr, ...)`, and TestCoheresRunUsesNoProcessStream, which then read command/cohere alone, never saw
// it. This reads every package of ours command/cohere or the module's root package imports, directly or not, as
// TestOnlyCoheresMainExitsTheProcess does, stopping at the child's root, and names each package-level variable whose
// initializer names os.Stdin, os.Stdout or os.Stderr, and each init function that does. Each must be one
// processStreamHolders names with why a run may reach it, and each it names must still hold one.
func TestNoPackageBeneathCoheresRunHoldsAProcessStream(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	holders := map[string][]string{}
	// From the binary and from the public package at the module's root, which a program embedding a run calls and
	// command/cohere does not import.
	for _, start := range []string{"command/cohere", "."} {
		found, packages, readError := readProcessStreamHolders(root, start, childRoot)
		if readError != nil {
			test.Fatal(readError)
		}
		// As the exit guard's floor: a walk that lost its imports reads a handful of packages.
		if packages < 90 {
			test.Fatalf("the walk from %s reached %d packages of ours, too few to be what cohere imports", start,
				packages)
		}
		for holder, positions := range found {
			for _, position := range positions {
				if !slices.Contains(holders[holder], position) {
					holders[holder] = append(holders[holder], position)
				}
			}
		}
	}
	for holder, positions := range holders {
		if _, isNamed := processStreamHolders[holder]; !isNamed {
			test.Errorf("%s, at %v, holds a process stream at package level, which every run that reaches it "+
				"shares: hand the run's own stream down instead, or name it in processStreamHolders with why a run "+
				"may reach it", holder, positions)
		}
	}
	for holder := range processStreamHolders {
		if len(holders[holder]) == 0 {
			test.Errorf("processStreamHolders names %s, which holds no process stream at package level", holder)
		}
	}
}

// The holder guard names a package-level variable and an init function holding a process stream, in a package the
// command imports, under any name os is imported by, and leaves a function's use, a package the command does not
// import, and the child's root alone.
func TestTheHolderGuardFindsAStreamHeldAtPackageLevel(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixture(test, root, "command/tool/main.go", `package main

import (
	"os"

	"github.com/system-inc/cohere/internal/child"
	"github.com/system-inc/cohere/internal/progress"
)

func main() { progress.Say(os.Stderr); child.Main() }
`)
	writeFixture(test, root, "internal/progress/progress.go", `package progress

import (
	"io"
	standard "os"
)

var Report, Quiet = writerOver(standard.Stderr), io.Discard

var logged io.Writer

func init() { logged = standard.Stdout }

func writerOver(out io.Writer) io.Writer { return out }

func Say(out io.Writer) { _, _ = out.Write(nil); _ = standard.Stdin }
`)
	writeFixture(test, root, "internal/child/child.go", `package child

import "os"

var Out = os.Stdout

func Main() {}
`)
	writeFixture(test, root, "internal/unimported/unimported.go", `package unimported

import "os"

var Out = os.Stdout
`)
	holders, packages, readError := readProcessStreamHolders(root, "command/tool", "internal/child")
	if readError != nil {
		test.Fatal(readError)
	}
	var found []string
	for holder := range holders {
		found = append(found, holder)
	}
	sort.Strings(found)
	want := []string{"internal/progress.Report", "internal/progress.init"}
	if strings.Join(found, "\n") != strings.Join(want, "\n") || packages != 2 {
		test.Errorf("read %d packages and found\n  %s\nwant 2 packages and\n  %s", packages,
			strings.Join(found, "\n  "), strings.Join(want, "\n  "))
	}
}

// processStandardStreams are os's three standard streams, which a package-level variable must not hold.
var processStandardStreams = []string{"Stdin", "Stdout", "Stderr"}

// readProcessStreamHolders reads the package in mainDirectory, relative to root, and every package of ours it
// imports, never descending into child, and returns each package-level variable and init function that names one of
// processStandardStreams, as `directory.name`, with where it does, and how many packages it read.
func readProcessStreamHolders(root string, mainDirectory string, child string) (map[string][]string, int, error) {
	holders := map[string][]string{}
	packages, walkError := walkOurPackages(root, mainDirectory, child, func(found ourFile) ([]string, error) {
		var imported []string
		osNames := map[string]bool{}
		for _, spec := range found.file.Imports {
			importPath, unquoteError := strconv.Unquote(spec.Path.Value)
			if unquoteError != nil {
				return nil, fmt.Errorf("reading an import path in %s: %w", found.relative, unquoteError)
			}
			imported = append(imported, importPath)
			if importPath != "os" {
				continue
			}
			name := "os"
			if spec.Name != nil {
				name = spec.Name.Name
			}
			osNames[name] = true
		}
		// note records each process stream node names, as held by holder.
		note := func(holder string, node ast.Node) {
			ast.Inspect(node, func(current ast.Node) bool {
				selector, isSelector := current.(*ast.SelectorExpr)
				if !isSelector || !slices.Contains(processStandardStreams, selector.Sel.Name) {
					return true
				}
				if owner, isIdentifier := selector.X.(*ast.Ident); isIdentifier && osNames[owner.Name] {
					key := found.directory + "." + holder
					holders[key] = append(holders[key], fmt.Sprintf("%s:%d", found.relative,
						found.files.Position(selector.Pos()).Line))
				}
				return true
			})
		}
		for _, declaration := range found.file.Decls {
			switch typed := declaration.(type) {
			case *ast.FuncDecl:
				if typed.Recv == nil && typed.Name.Name == "init" && typed.Body != nil {
					note("init", typed.Body)
				}
			case *ast.GenDecl:
				if typed.Tok != token.VAR {
					continue
				}
				for _, spec := range typed.Specs {
					value, isValue := spec.(*ast.ValueSpec)
					if !isValue {
						continue
					}
					for index, name := range value.Names {
						switch {
						case len(value.Values) == len(value.Names):
							note(name.Name, value.Values[index])
						default:
							// One call answers every name, so each holds what it names.
							for _, initializer := range value.Values {
								note(name.Name, initializer)
							}
						}
					}
				}
			}
		}
		return imported, nil
	})
	return holders, packages, walkError
}
