package driver

import (
	"errors"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/release/dispatch"
	"github.com/system-inc/cohere/internal/release/provenance"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// cohereInvocation is one run's state (#5e6zvke): everything a run reads and writes that used to be package-level,
// handed down from main to every function that reaches it, so two runs in one process share none of it.
type cohereInvocation struct {
	// streams are the run's standard streams, the files main handed it and the writers over them.
	streams *runStreams
	// output is how the run prints: the human view, --verbose or --json, set from the flags.
	output outputSettings
	// summary is the run's summary, filled as the phases finish and rendered at the end.
	summary runSummary
	// outsideScopeReason is why the program's files outside the run's scope were left out, as a run that checked
	// nothing says it: a run started inside a nested repository sets it (narrowToStartingRepository), and empty means
	// the named paths' narrowing (outsideNamedPaths).
	outsideScopeReason string
	// open is the --open report, nil when the run was not asked to open files.
	open *openReport
	// cacheOff is `--no-cache`: no cache is read or written for the project. The run cache, the format record and
	// the types phase each consult it, and it has one writer, the flag.
	cacheOff bool
	// adamicReadinessRequested is --adamic-readiness: whether this run measures readiness at all.
	adamicReadinessRequested bool
	// summaryWritten is whether this run printed its summary line under `--json`, so a run that then fails
	// prints no second one. See writeFailedRunSummary.
	summaryWritten bool
	// profileFile is the open `--profile` file while the CPU profile is running, nil otherwise.
	profileFile *os.File
	// verdictFile is where this run's exit code goes the moment the report is out, nil when nobody listens.
	//
	// Taken by main before anything else, or as the run starts from the run's own environment (takeRunVerdictFile),
	// marked close-on-exec and its variable taken out, so a process the run starts, cohere-swift or anything else,
	// neither holds the descriptor nor finds the variable pointing at a number that means something else in it.
	verdictFile *os.File
	// verdictSent is whether the caller has already been answered, so whatever this process says afterward
	// must go to the next run instead of to a terminal it no longer owns.
	verdictSent bool
	// releaseStandardFiles lets go of the process's stdout and stderr once the verdict is sent, nil when the process
	// is not this run's alone. See Request.ReleaseStandardFiles.
	releaseStandardFiles func(crashPath string)
	// crashPath is the file whose crash the next run says (printPreviousCrash), empty until this run has a cache
	// directory, and for a run that keeps none.
	crashPath string
	// listener is whoever listens for the verdict, watched so a run nobody waits for any more stops.
	listener verdictListener
	// discoveredIgnores are the root's ignorePatterns as this run's discovery counted them, then cohere's defaults,
	// nil when the run did not discover.
	discoveredIgnores []ignoreAccount
	// discoveredGoModulesIgnored are the Go modules this run's discovery skipped, every Go file of each left out by
	// its ignorePatterns (discovery.IgnoredGoModules), carried in `--json` beside the ignores.
	discoveredGoModulesIgnored []ignoredGoModule
	// discoveredIgnoresWritten is whether this run has said them, which it does once (see writeDiscoveredIgnores).
	discoveredIgnoresWritten bool
	// discoveredListings are the directory listings discovery read, when the one project it found runs in this
	// process, and those the submodule scan read (checkNestedPlainFolderSettings), for the build to serve the
	// tsconfig's include enumeration from. Nil when neither ran. See #bjv0tg4.
	discoveredListings *program.DirectoryListings
	// folderCheckSkipped is why this run's folder check judged no folder though its project turns the check on, for the
	// summary's gaps (runGaps.FolderCheckSkipped), and empty when the check ran or is off.
	folderCheckSkipped string
	// testSupportFilesNotJudged is what a library's run leaves of the test material rule to the cross-repository
	// census, for the summary's gaps (runGaps.TestSupportFilesNotJudged), and empty for every other run.
	testSupportFilesNotJudged string
	// untracedWorkers is a line for each worker whose `main` the program doesn't hold, for the summary's gaps
	// (runGaps.UntracedWorkers), and nil when every worker the run found is traced.
	untracedWorkers []string
	// knownBuilds is a line for each worker that runs a build cohere knows, Next's as OpenNext writes it, for the
	// summary (runSummary.KnownBuilds), and nil when no worker runs one.
	knownBuilds []string
	// namedRunLeftOutExtensions are the extensions a run that names its project, rather than one discovery started,
	// leaves out of its format walk under the two flags, set by run; a project's run one of several reads its own from
	// its yield instead.
	namedRunLeftOutExtensions []string
	// aheadFormatWalk is the walk startFormatWalkAhead began, nil once taken or when none was.
	aheadFormatWalk *formatWalkAhead

	// nestedSettingsAhead is the submodules' settings startNestedSettingsAhead began reading, nil when none was begun.
	nestedSettingsAhead *nestedSettingsAhead

	// formatIgnores gathers the format transform's findings about format-ignore directives, nil until the run
	// decides whether it writes (see format_ignores.go).
	formatIgnores *formatIgnores
	// fixCrashes are the crashes of the fix phase, on the files as found and on what its fixes made of them, and the
	// files the formatter failed on (reportFormatFailures), until the run's end names those lint didn't
	// (nameFixCrashes).
	fixCrashes []runCrash
	// unparsed are the files the fix phase could not parse, until the types phase has said which of them it reports
	// (reportUnparsed).
	unparsed []uncheckedFile
	// stdinCheckers is how many checkers the graph of an editor's save is built with, zero for the build's default of
	// one per core. A batch of saves (stdin_files.go) sets it to one while several records run at once, so the records
	// share the cores rather than each asking for all of them.
	stdinCheckers int
	// stdinShared is the disk and the parses the records of one batch share, nil for a save that is no batch's.
	stdinShared *stdinFilesShared
	// programBuilds are this invocation's builds, in the order they ran.
	programBuilds struct {
		lock   sync.Mutex
		builds []programBuild
	}
	// tableWaits is how long this run has waited for other runs to let go of its cache directories (table_lock.go).
	tableWaits tableWaits
	// lastRunNotes are what the last run had to say of the cache after its report, read once (printPreviousNotes).
	lastRunNotes []string
	// contentPack is the pack this run's builds read through, and contentPackRoot the project it
	// belongs to. Nil when the cache is off or nothing was built.
	contentPack     *program.ContentPack
	contentPackRoot string
	// runCache is the recording in progress, nil when this run is not being recorded.
	runCache *runCacheSession

	// runCacheRefused is the argument that kept the run cache from this run, from runCacheRefusal, said under
	// `--verbose` and in `--json`; empty when the run cache served it, every cache is off, or no language asked
	// (#1rckjwz).
	runCacheRefused string
	// runCacheStart is when the run began reading its inputs, the time a recording's inputs must not have changed
	// since, with the folders its project was under then. Set by startRunCacheClock.
	runCacheStart program.RunStart
	// runCacheClockUnstamped is why its clock is the process's clock rather than a filesystem stamp, empty when it
	// is a stamp. A run whose clock is not a stamp is never recorded (see runCacheSession.record).
	runCacheClockUnstamped string
	// runCacheCheckStats is what the run cache's check statted this run, nil when no check ran. A pack opened after
	// it validates against these rather than statting each file again. See program.StatSnapshot.
	runCacheCheckStats *program.StatSnapshot
	// pendingTypes is the base program's slot for a run the run cache does not record, holding its types section
	// and shapes, and for a run that only fixes the findings it reads (attachSavedFindings). Nil for every other run.
	pendingTypes *programCaches
	// runtimeCaches are each runtime's slot this run, its own types section and shapes (attachRuntimeTypesCache),
	// written by finishRunCache whether or not the run cache records the run. None under `--no-cache`.
	runtimeCaches []*programCaches

	// arguments are the run's command line as os.Args spells one, the program's name first.
	arguments []string
	// workingDirectory is where the run stands, which every relative path it is given resolves against, and where
	// every child it starts begins. workingDirectoryError is why there is none, which the run reports before it reads
	// a path.
	workingDirectory      string
	workingDirectoryError error
	// executable is the binary the run is, which its caches are keyed on, and the cohere it starts as cohere-go and as
	// each project's run, beside which a released cohere's cohere-swift ships. executableError is why the run may
	// start none, reported only by a run that needs one: a test's run in process is keyed on the test binary and
	// starts no child of it.
	executable      string
	executableError error
	// parentProcess is the pid of the process that started the run, as its request named it: the one process whose
	// published Swift resolution the run trusts (trustInheritedSwiftResolution).
	parentProcess int
	// self is the command line that starts this same cohere as a child, nil when it is executable alone (Request.Self).
	// The caches are keyed on executable, which an embedder makes self[0] (cohere.Run), and on runningExecutable.
	self []string
	// runningExecutable is the binary whose code does the run's work in this process, empty when it is executable
	// (Request.RunningExecutable). The caches are keyed on both: executable is the cohere the children are, and this is
	// the code that computes what a cache holds, which are one file except in a host that embeds the run.
	runningExecutable string
	// cachesOffReason is why the run keeps no cache though nobody gave `--no-cache`, empty when it may keep them: a
	// clause the report says after "which the run set since". Set from Request.RunningExecutableError, and read by run,
	// which then takes `--no-cache` as given.
	cachesOffReason string
	// provenance is the build the run is, as its request named it (Request.Provenance): what its version
	// report says, and what its caches are keyed on.
	provenance provenance.Provenance
	// started is when the run began, as close to it as the caller can say: main hands it ProcessStart, so a run's
	// phase line says how much of the process its own numbers explain.
	started time.Time
	// environment is the run's own copy of the environment it was handed, and every child the run starts is given
	// it. The run edits it, never the process's: it drops Swift values a parent did not publish and publishes its
	// own (see swift_toolchain.go), and it takes the verdict descriptor's variable out (takeRunVerdictFile).
	// environmentLock guards it, since the run's goroutines read it while another may publish.
	environment     []string
	environmentLock sync.Mutex
	// prepareCacheDirectoryOnce makes the project's cache directory once in the run (prepareCacheDirectory).
	prepareCacheDirectoryOnce sync.Once
	// handedCacheDirectory is the cache directory this run's parent handed it for its project
	// (cache_directory.Variable), and handedCacheRoot that project's root once the run has located it, both empty for a
	// run that is its own run root. See cohere_invocation_handed_cache_directory.go.
	handedCacheDirectory string
	handedCacheRoot      string
	// cacheOutsideTree is set when the run's folder came from `--cache-directory`, given to this run or to the run that
	// discovered it (cache_directory.OutsideTreeVariable): every cache it keeps lives under that folder, none in the
	// tree.
	cacheOutsideTree bool
	// yield is what this run yields, read once from the file its parent named, and empty for any run that is not one
	// project of several (readProjectYield).
	yield func() (projectYield, error)
	// swiftVersionOutput is what `swift --version` printed, asked once in the run, or inherited from the parent that
	// asked (readSwiftVersionOutput).
	swiftVersionOutput func() (string, error)
	// suggestionsSaid is each suggestion the run's text view has printed, so a rule offering one repair for many
	// findings says it under the first (suggestionLines). Nil until one is printed.
	suggestionsSaid map[saidSuggestion]bool
	// progress is the launcher's progress for this run, a cohere-swift build's step and SwiftPM's lines, said on
	// the stderr the run was handed, unbuffered, as dispatch.Report says cohere-dispatch's on the process's. Made
	// over the file the run was handed, never one the run cache's tee points at, so progress stays out of a
	// recording as it always did.
	progress *dispatch.Progress
	// afterBuild is told the tsconfig of each program the run builds, once it is built and before anything else reads
	// one. Only a test sets it, to save a file at that very moment.
	afterBuild func(configurationFileName string)
	// afterSettings is told when the run has read every settings file and has yet to declare one as an input. Only a
	// test sets it, to delete a file at that very moment.
	afterSettings func()
	// libraryParses is the parse of TypeScript's own library files every program the run builds shares, nil for each
	// program to parse them itself. Only a test sets it, since a test binary runs cohere thousands of times in one
	// process and those files are compiled into it.
	libraryParses *program.LibraryParses
}

// newCohereInvocation is a run's state before anything has run: the streams it was handed, the verdict descriptor main
// took for it (TakeVerdictFile), nil when nobody listens, the environment it was handed, a copy of which is the run's
// own, when it started, and the human view until its flags say otherwise.
func newCohereInvocation(
	standardStreams *runStreams,
	verdictFile *os.File,
	environment []string,
	started time.Time,
) *cohereInvocation {
	invocation := &cohereInvocation{
		streams:     standardStreams,
		verdictFile: verdictFile,
		output:      outputSettings{Mode: outputHuman},
		started:     started,
		environment: slices.Clone(environment),
		progress:    dispatch.NewProgressOver(standardStreams.errorsFile, false),
	}
	invocation.armOnces()
	return invocation
}

// listing answers from the directory listings this run has read, nil when it has read none.
func (invocation *cohereInvocation) listing() gitignore.Listing {
	if invocation.discoveredListings == nil {
		return nil
	}
	return invocation.discoveredListings.Listing
}

// armOnces makes the run's onces over its environment afresh: the yield, read from the file the environment names,
// and `swift --version`, asked once or read from the environment, whose answer it publishes there. Made with the
// invocation, and again by a test that puts testInvocation's environment back, so a once and the environment it read
// and wrote stay one.
func (invocation *cohereInvocation) armOnces() {
	invocation.yield = sync.OnceValues(func() (projectYield, error) { return readProjectYield(invocation) })
	invocation.swiftVersionOutput = sync.OnceValues(func() (string, error) {
		return readSwiftVersionOutput(invocation)
	})
}

// programBuilt says that the program of configurationFileName is built (afterBuild).
func (invocation *cohereInvocation) programBuilt(configurationFileName string) {
	if invocation.afterBuild != nil {
		invocation.afterBuild(configurationFileName)
	}
}

// environmentValue is the run's value of the variable name, empty when it has none.
func (invocation *cohereInvocation) environmentValue(name string) string {
	value, _ := invocation.lookupEnvironment(name)
	return value
}

// lookupEnvironment is the run's value of the variable name, and whether the run has it at all, as os.LookupEnv
// answers for the process.
func (invocation *cohereInvocation) lookupEnvironment(name string) (string, bool) {
	invocation.environmentLock.Lock()
	defer invocation.environmentLock.Unlock()
	return lookupVariable(runtime.GOOS, invocation.environment, name)
}

// lookupVariable is environment's value of the variable name, each `NAME=value`, and whether it has one at all, as
// os.LookupEnv answers on the system goos names (variableNamesMatch).
func lookupVariable(goos string, environment []string, name string) (string, bool) {
	for _, variable := range environment {
		if variableName, value, _ := strings.Cut(variable, "="); variableNamesMatch(goos, variableName, name) {
			return value, true
		}
	}
	return "", false
}

// variableNamesMatch is whether first and second name one variable on the system goos names: in any case on Windows,
// whose own lookup (os.LookupEnv) and a child's environment (exec.Cmd) read `Path` and `PATH` as one, and letter for
// letter everywhere else.
func variableNamesMatch(goos string, first string, second string) bool {
	if goos == "windows" {
		return strings.EqualFold(first, second)
	}
	return first == second
}

// temporaryDirectory is the directory the run makes its temporary files in, as os.TempDir answers for the process,
// from the run's own environment (temporaryDirectoryOf).
func (invocation *cohereInvocation) temporaryDirectory() string {
	return temporaryDirectoryOf(runtime.GOOS, invocation.lookupEnvironment)
}

// temporaryDirectoryOf is the temporary directory os.TempDir answers with on the system goos names, read from an
// environment through lookup. On Windows it is GetTempPath's, the first of `TMP`, `TEMP` and `USERPROFILE` set, and
// otherwise the Windows directory, which only the system can say, so it is "" there, and os.MkdirTemp asks
// os.TempDir for it. A process running as `SYSTEM` is the one difference: Go asks GetTempPath2 there, which answers
// with a directory of the system's own rather than `TMP`. Everywhere else it is `TMPDIR`, or /tmp without one, and
// /data/local/tmp on Android.
func temporaryDirectoryOf(goos string, lookup func(string) (string, bool)) string {
	if goos == "windows" {
		for _, name := range []string{"TMP", "TEMP", "USERPROFILE"} {
			if value, _ := lookup(name); value != "" {
				return value
			}
		}
		return ""
	}
	if value, _ := lookup("TMPDIR"); value != "" {
		return value
	}
	if goos == "android" {
		return "/data/local/tmp"
	}
	return "/tmp"
}

// programName is the run's program, as its command line names it first, and cohere for a run handed none.
func (invocation *cohereInvocation) programName() string {
	if len(invocation.arguments) == 0 {
		return "cohere"
	}
	return invocation.arguments[0]
}

// commandArguments are the run's arguments after its program's name.
func (invocation *cohereInvocation) commandArguments() []string {
	if len(invocation.arguments) == 0 {
		return nil
	}
	return invocation.arguments[1:]
}

// cohereExecutable is the cohere the run starts as its children, or why there is none.
func (invocation *cohereInvocation) cohereExecutable() (string, error) {
	if invocation.executableError != nil {
		return "", invocation.executableError
	}
	if invocation.executable == "" {
		return "", errors.New("the run was handed no executable")
	}
	return invocation.executable, nil
}

// childCommand is the command line that starts this same cohere as a child with arguments: the run's Self, whose first
// element is the program and the rest what precedes the child's own arguments (an embedder's `adamic cohere`), or the
// executable alone when the run was handed no Self. It is a fresh slice, so a caller may append to it.
func (invocation *cohereInvocation) childCommand(
	arguments ...string,
) (program string, commandArguments []string, commandError error) {
	if len(invocation.self) == 0 {
		executable, executableError := invocation.cohereExecutable()
		if executableError != nil {
			return "", nil, executableError
		}
		return executable, slices.Clone(arguments), nil
	}
	return invocation.self[0], append(slices.Clone(invocation.self[1:]), arguments...), nil
}

// setEnvironment gives the run's variable name value, for the run and every child it starts after.
func (invocation *cohereInvocation) setEnvironment(name string, value string) {
	invocation.environmentLock.Lock()
	defer invocation.environmentLock.Unlock()
	invocation.environment = append(withoutVariable(invocation.environment, name), name+"="+value)
}

// unsetEnvironment takes the run's variable name out, for the run and every child it starts after.
func (invocation *cohereInvocation) unsetEnvironment(name string) {
	invocation.environmentLock.Lock()
	defer invocation.environmentLock.Unlock()
	invocation.environment = withoutVariable(invocation.environment, name)
}

// childEnvironment is the environment a child of the run starts with: the run's own, as it stands now.
func (invocation *cohereInvocation) childEnvironment() []string {
	invocation.environmentLock.Lock()
	defer invocation.environmentLock.Unlock()
	return slices.Clone(invocation.environment)
}

// baseCaches is the base program's slot in this run: the run cache's when the run is recorded, the run's own when
// it is not, nil when the cache is off or the run never reached a walk.
func (invocation *cohereInvocation) baseCaches() *programCaches {
	if invocation.runCache != nil {
		return invocation.runCache.caches
	}
	return invocation.pendingTypes
}
