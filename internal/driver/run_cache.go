package driver

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// The run cache's command half: decide whether this run can be replayed, replay it if so, and
// otherwise record it on the way out.
//
// The package half (internal/typescript_language/program/run_cache.go) proves inputs unchanged. This half decides
// which runs are eligible and which exits are verdicts, and it is deliberately narrow on both.
//
// # Which runs
//
// A bare `cohere`, `cohere --no-fix`, and `cohere --no-fix --format`, and nothing else. Those are the runs
// people repeat, and every other flag widens the set of things the output could depend on. The key covers
// arguments anyway, so admitting more later is a change to one condition rather than to the proof, plus
// declaring whatever the new run reads that the graph build does not.
//
// At a Go root the same runs are admitted, and cohere-go declares what they read (see go_run_cache.go).
//
// # Which exits
//
// A run is recorded only when it ends in a verdict about the tree: clean, findings, or the type bail.
// A run that fails as a tool (an error out of run) is never recorded, since replaying it would replay a
// failure of the tool as if it were a fact about the code. And a run is recorded only if it declared
// its inputs, so any path that never reaches the declaration (Swift, listings, rename, stdin) cannot be
// recorded by construction rather than by a list someone has to keep complete.
//
// # What a replay prints
//
// The recorded report, framed. That report carries the recorded run's durations, and printed bare
// they would claim this run took seconds and built a graph it did not build. So a replay says when the
// report is from before it, and what this run actually cost after it.

// recordRunSummary keeps the run's summary for the record, when this run is being recorded.
//
// Mutates: invocation the summary the run's recording keeps is encoded here
func recordRunSummary(invocation *cohereInvocation, summary runSummary) {
	if invocation.runCache == nil {
		return
	}
	if encoded, encodeError := json.Marshal(summary); encodeError == nil {
		invocation.runCache.summary = encoded
	}
}

// runCacheEligible reports whether this invocation may use the run cache at all.
//
// A bare run and `--no-fix`, each with `--format` or `--no-format` or neither, in any order. `--no-fix`
// runs every phase and writes nothing, so it is a pure report, which suits a cache better than the bare
// run does; it is what a real-tree measurement uses, so the probe asks to write nothing as well as being
// sandboxed. Both format by default (#b1sjy7b), so `--format` names what they already do, and their walk
// declares what it read (see declareFormatWalk); `--no-format` leaves formatting out. A bare run that
// rewrites a file declines its own record (see declineRunCache). The key covers the arguments, so none of
// them replays another.
//
// `--verbose`, `--json` and `--phases` choose how the run is printed and change nothing it computes, so
// each of them may join any of those runs. Each is still its own record, because each prints a different
// body: the key covers the arguments, and whether the output is colored.
//
// `--adamic-readiness` measures what the run without it does not, so it is its own record too, and a run
// with it never replays one without it, nor one without it a run with it (#9tgm3dq).
//
// `--host-build-only` checks a Go project's host build alone, where a run without it checks every build its files
// name (#qqyq61s), so it is its own record as well, and neither replays the other. A run without it is replayed only
// while every build's inputs are unchanged, since cohere-go's inputs record names what every build's load read
// (#e4b08k7), and the integrate job's check of cohere on the tree runs without it (#72n9mq0).
//
// `--timing` is never admitted, on any language, so such a run neither replays nor is recorded. A timing run is a
// measurement, and a replay would print the last run's CPU as this run's, a table of costs this run never spent.
// `--timeline` is never admitted either, for the same reason: it changes nothing the run computes, but its table is
// the run's own clock, and a replay would print when another run's phases began and ended as this one's (#3v2zp7g).
// Each is refused by name in runCacheAdmits, and a test holds each out.
//
// `--profile` is no run the cache replays or records whole either, since a replay would leave nothing to profile. But
// a profile is taken to see the work a run without the flag does, so a TypeScript run given one still reads and records
// its findings, types and shapes as that run would (see runCacheMeasures).
//
// `--no-cache` is refused by name rather than left to the argument shape. Most flags make a run
// ineligible, but the promise that flag makes, nothing read and nothing written, should not rest on which
// arguments happen to be admitted next.
//
// `--cache-directory <path>` chooses where the run's caches live and changes nothing it computes, so it may join any
// of those runs, once. The key holds the path as given, so a run over another folder never replays this one's record,
// which lives in that folder anyway (#1rckjwz).
//
// One of discovery's children is judged by the command line its parent was given (see runCacheArguments).
func runCacheEligible(invocation *cohereInvocation) bool {
	if invocation.cacheOff {
		return false
	}
	return runCacheAdmits(runCacheJudgedArguments(invocation))
}

// askRunCache is runCacheEligible for a language about to replay or record its run, which keeps the argument that
// refuses it, so the run says why the cache never answered it (runCacheRefused).
//
// Mutates: invocation the argument that keeps the run cache from it, when one does
func askRunCache(invocation *cohereInvocation) bool {
	if runCacheEligible(invocation) {
		return true
	}
	if !invocation.cacheOff {
		invocation.runCacheRefused = runCacheRefusal(runCacheJudgedArguments(invocation))
	}
	return false
}

// runCacheMeasures reports whether this run profiles one the run cache serves: its command line is one runCacheAdmits
// once `--profile` is taken off it. Such a run begins a session under the unprofiled run's key, so what it checks,
// replays from the findings and misses on is what that run would, and never replays or records a run whole
// (beginRunCacheSession). Without this a profile of a warm run walked every file through every rule and said nothing,
// so it showed work no run being waited for does (#nxxaehc).
//
// Asked by a TypeScript run alone. A Go or a Swift run's session holds only the run whole, and what its child keeps
// between runs is the child's, which is given its own `--profile`.
func runCacheMeasures(invocation *cohereInvocation) bool {
	if invocation.cacheOff {
		return false
	}
	arguments, profiled := withoutProfile(invocation.commandArguments())
	return profiled && runCacheAdmits(
		runCacheArguments(arguments, invocation.environmentValue(projectKindVariable) != ""),
	)
}

// withoutProfile is a command line with every `--profile <file>` taken off, either way it is spelled, and whether it
// had one. The value of another flag is kept as it is, whatever it reads.
func withoutProfile(arguments []string) (unprofiled []string, profiled bool) {
	unprofiled = make([]string, 0, len(arguments))
	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]
		switch {
		case argument == "--profile" && index+1 < len(arguments):
			profiled = true
			index++
		case strings.HasPrefix(argument, "--profile="):
			profiled = true
		case index+1 < len(arguments) && (argument == "--directory" || argument == "--tsconfig" ||
			argument == "--lint-configuration" || argument == "--cache-directory"):
			index++
			unprofiled = append(unprofiled, argument, arguments[index])
		default:
			unprofiled = append(unprofiled, argument)
		}
	}
	return unprofiled, profiled
}

// runCacheJudgedArguments is the command line the run cache judges for invocation (runCacheArguments).
func runCacheJudgedArguments(invocation *cohereInvocation) []string {
	return runCacheArguments(invocation.commandArguments(), invocation.environmentValue(projectKindVariable) != "")
}

// runCacheArguments is the part of a command line the run cache judges. For one of discovery's children (child, its
// kind variable set) that is what its parent was given: the leading `--directory <project>` and `--tsconfig
// <file>` runProject prepends and the trailing `--lint-configuration <absolute path>` childArguments appends are
// taken off, in exactly those places and nowhere else. Without that, every project of a root holding several,
// cohere's own among them, ran cold every time, since `--directory` admits no run.
//
// Sound because the key already holds what those flags choose: every argument as given, the project's root
// resolved, its tsconfig and lint config, what it yields to nearer projects, and its label (see beginRunCache and
// beginRunCacheSession). A person who types `--directory` is no child, so their run stays ineligible and the runs
// that replay are still the ones runCacheEligible names, run from a root or as one of its projects. The `--no-cache`
// a parent adds for a shared directory makes its child ineligible through cacheOff.
func runCacheArguments(arguments []string, child bool) []string {
	if !child {
		return arguments
	}
	judged := arguments
	if len(judged) >= 2 && judged[0] == "--directory" {
		judged = judged[2:]
		if len(judged) >= 2 && judged[0] == "--tsconfig" {
			judged = judged[2:]
		}
	}
	if last := len(judged) - 2; last >= 0 && judged[last] == "--lint-configuration" && filepath.IsAbs(judged[last+1]) {
		judged = judged[:last]
	}
	return judged
}

// runCacheAdmits reports whether arguments are a command line the run cache serves. See runCacheEligible.
func runCacheAdmits(arguments []string) bool {
	return runCacheRefusal(arguments) == ""
}

// runCacheRefusal is why the run cache serves no run given arguments, naming the argument that keeps it off the
// record, and empty when it serves one. A run it refuses says so under `--verbose` and in `--json` (#1rckjwz), since
// one that is never recorded and says nothing reads as a cache that failed. See runCacheEligible.
func runCacheRefusal(arguments []string) string {
	seen := map[string]bool{}
	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]
		name := argument
		switch {
		case argument == "--no-fix", argument == "--format", argument == "--no-format", argument == "--verbose",
			argument == "--json", argument == "--phases", argument == "--adamic-readiness",
			argument == "--host-build-only", argument == "--no-system-cache":
		// The folder, either way the command line spells it, its value in the next argument or after `=`.
		case argument == "--cache-directory" && index+1 < len(arguments):
			index++
		case strings.HasPrefix(argument, "--cache-directory="):
			name = "--cache-directory"
		// Named, though the default refuses them too, so admitting either above is a duplicate case the compiler
		// refuses rather than a replay of another run's clock (runCacheEligible).
		case argument == "--timing", argument == "--timeline":
			return "the run cache records no run given " + argument
		default:
			return "the run cache records no run given " + argument
		}
		if seen[name] {
			return "the run cache records no run given " + name + " twice"
		}
		seen[name] = true
	}
	// Refused by the command line before anything runs, and never a run to record.
	if seen["--format"] && seen["--no-format"] {
		return "the run cache records no run given both --format and --no-format"
	}
	if seen["--verbose"] && seen["--json"] {
		return "the run cache records no run given both --verbose and --json"
	}
	return ""
}

// beginRunCache replays a recorded run if every input is unchanged, and otherwise starts recording this
// one. It returns the recorder the graph build should report its inputs to, or nil when this run is not
// eligible, and the replay, after which the run ends with the replay's code.
func beginRunCache(invocation *cohereInvocation, location projectLocation) (*program.InputRecorder, runCacheReplay) {
	if !runCacheMeasures(invocation) && !askRunCache(invocation) {
		return nil, runCacheReplay{}
	}
	// No format scope is in the key. Without a formatter (`--no-format`) the scope is a constant. With one,
	// the scope is drawn from a walk that declares every file and directory it read, so a change that would
	// move the scope moves an input instead (see declareFormatWalk). A run that rewrites a file declines its
	// record. The printers need no fact of their own: the key covers the running binary, so any other build
	// of the formatter misses. Whether the output is colored is one, since a body recorded for a terminal
	// carries escape codes that a replay into a pipe must not print.
	// The root resolved, and the files below it from it, so a run through another spelling of the same
	// directory has the same key (#547dhjz).
	anchor := program.NewPathAnchor(location.Root)
	walkSections := program.CacheTableSections{Findings: true, Shapes: true, Types: true}
	session, replay := beginRunCacheSession(invocation, location.Root, anchor, walkSections,
		"root="+anchor.Resolved(),
		"tsconfig="+anchor.Stable(location.ConfigurationFileName),
		"lint-configuration="+anchor.Stable(location.LintConfigFileName),
		fmt.Sprintf("color=%t", invocation.output.Style.color),
		// What the run leaves to nearer projects changes what it reports, and it arrives by a variable the
		// arguments do not show. See ownership.go.
		"yield="+projectYieldFingerprint(invocation),
		"library="+libraryOutcome(location, anchor),
		// The repository the run writes, which its report is about: a run started inside a library formats and
		// checks that library, and one at the project reads the library as nested, from the same root and
		// arguments. Keyed on the repository rather than the directory, so a run from any directory of one
		// repository replays another's.
		"writes="+anchor.Stable(runWriteRepositoryRoot(invocation, location)),
	)
	if session == nil {
		return nil, replay
	}
	return session.recorder, replay
}

// libraryOutcome is which library of ours the project's settings take their sets from, and the module that recognized
// it, detected afresh (settings_chain.DetectionOf): a key on the outcome, never on the module's bytes, so an edit to
// the library's code re-judges nothing while an export gone, or a module newly reached, is a different key.
func libraryOutcome(location projectLocation, anchor program.PathAnchor) string {
	return settings_chain.DetectionOf(location.LintConfigFileName, location.Root, location.EnclosingRoot).Outcome(
		anchor.Stable,
	)
}

// runCacheReplay is whether a run cache's beginning replayed a recorded run in place of this one, and the code
// the run then ends with, the recorded run's.
type runCacheReplay struct {
	replayed bool
	exitCode int
}

// beginRunCacheSession is the half of beginning a run cache every language shares: the key, from this invocation's
// arguments and the facts the child names; the recorded run's check, which replays it on a hit and returns the
// replay, which the caller ends the run with at once; and otherwise the session that records this run, its streams
// teed. sections are the parts of the table beyond the run that the child's walk reuses, read only on a miss, since
// a replay needs nothing else. The session is nil when none began, and then nothing is recorded.
//
// A profiled run is keyed as the run it profiles, which it never replays and is never recorded as (runCacheMeasures).
//
// Mutates: invocation the recording and the stats its check took are the run's, read by everything after
func beginRunCacheSession(
	invocation *cohereInvocation,
	root string,
	anchor program.PathAnchor,
	sections program.CacheTableSections,
	facts ...string,
) (*runCacheSession, runCacheReplay) {
	// The label a project of several is run under, which its summary carries and so a replay prints: the same project
	// run from another root is another label, and must not replay this one's. Empty for a run that is no child.
	//
	// And the build the run is, as its request names it (Request.Provenance). The key covers the running binary
	// already, its path, size and mtime, which for a run main started is that build, so the fact adds no cold run; a
	// run in process runs as the build its request names, the stamps another binary would carry, so a run as one
	// formatter never replays a run as another.
	labeled := append(slices.Clone(facts), "label="+invocation.environmentValue(projectLabelVariable),
		fmt.Sprintf("build=%#v", invocation.provenance),
		// Whether this project's run scans the submodules for the root of several it is one of: a record made
		// without the scan holds none of its listings, so a run that scans must never replay it.
		"submodule-scan="+invocation.environmentValue(submoduleScanVariable))
	arguments, profiled := withoutProfile(invocation.commandArguments())
	keyParts, runCacheKeyPartsOfError := program.RunCacheKeyPartsOfRunning(
		invocation.executable,
		invocation.runningExecutable,
		arguments,
		anchor.Resolved(),
		labeled...,
	)
	if runCacheKeyPartsOfError != nil {
		return nil, runCacheReplay{}
	}
	key := keyParts.Key()

	prepareCacheDirectory(invocation, root)
	directory := invocation.cacheDirectory(root)
	printPreviousNotes(invocation, directory)
	printPreviousCrash(invocation, directory)
	invocation.crashPath = previousCrashPath(directory)
	// The run before this one may still be writing the table after answering its caller, and reading
	// before its renames would miss what it recorded, or see its run beside the findings before them. So the
	// lock is held shared across every file read here. See table_lock.go.
	release := invocation.readTable(directory)
	identity := cacheTableIdentity(invocation)
	// This invocation's run first and alone: a replay needs nothing else, and the run is a sixth of the
	// table's bytes where the whole table was all of them (#45ekc65).
	//
	// A child of discovery's is named by the child too. A Go workspace and the format project at one root are
	// given the same arguments, and they share this directory's table, so one name would hold whichever
	// recorded last and each would miss the other's run every time.
	invocationArguments := arguments
	if kind := invocation.environmentValue(projectKindVariable); kind != "" {
		invocationArguments = append(slices.Clone(invocationArguments), projectKindVariable+"="+kind)
	}
	tableInvocation := program.CacheTableInvocation(invocationArguments)
	table, readCacheTableError := program.ReadCacheTable(
		directory,
		identity,
		program.CacheTableSections{Runs: []string{tableInvocation}},
		anchor,
	)
	stored := table.Runs[tableInvocation]
	// Every input's stat is noted as it is checked, so a run that misses hands them to the content pack rather
	// than statting each file again (#kdee854). See program.StatSnapshot.
	invocation.runCacheCheckStats = program.NewStatSnapshot()
	reused := newReusedSections(directory, identity, sections, anchor)
	checked := stored.CheckNoting(key, invocation.runCacheCheckStats, reused.begin)
	if checked == nil && !profiled {
		release()
		return nil, runCacheReplay{replayed: true, exitCode: replayRunCache(invocation, stored, anchor)}
	}
	sectionsError := reused.takeInto(table)
	release()
	for _, readError := range []error{readCacheTableError, sectionsError} {
		if errors.Is(readError, program.ErrorCacheTableUnreadable) ||
			errors.Is(readError, program.ErrorCacheTablePartlyKept) {
			// Said once, before the recording starts, so it reaches the terminal and never a replay. A table
			// thrown away on every run would otherwise look like a cache that is merely cold.
			fmt.Fprintf(
				accountOutput(invocation, invocation.streams.errors),
				"note: %v; this run starts cold and writes what it drops anew\n",
				readError,
			)
			showWarning(invocation)
		}
	}

	session := &runCacheSession{
		invocation:      invocation,
		directory:       directory,
		tableInvocation: tableInvocation,
		table:           table,
		key:             key,
		keyParts:        keyParts,
		missed:          runCacheMiss(stored, checked, keyParts, readCacheTableError),
		anchor:          anchor,
		recorder:        program.NewInputRecorder(),
		// See startRunCacheClock: before discovery reads anything, after the cache directory exists.
		start:          invocation.runCacheStart,
		clockUnstamped: invocation.runCacheClockUnstamped,
	}
	if profiled {
		session.declined = "a profiled run is never recorded whole"
		if checked == nil {
			session.missed = "no input has changed, and a run given --profile is never replayed whole"
		}
	}
	if startError := session.stdout.start(
		&invocation.streams.outputFile,
		invocation.streams.output,
		&invocation.streams.delivery,
	); startError != nil {
		return nil, runCacheReplay{}
	}
	if startError := session.stderr.start(
		&invocation.streams.errorsFile,
		invocation.streams.errors,
		&invocation.streams.delivery,
	); startError != nil {
		session.stdout.stop(&invocation.streams.outputFile, invocation.streams.output)
		return nil, runCacheReplay{}
	}
	invocation.runCache = session
	return session, runCacheReplay{}
}

// answerOnlyFlags are the flags whose run prints an answer about cohere or its configuration and exits, checking
// nothing: the version, the rule lists, the resolved configuration and the cache table's dump.
var answerOnlyFlags = []string{"version", "rules", "rules-enabled", "print-configuration", "cache-dump"}

// answersOnly reports whether a run was given one of answerOnlyFlags.
func answersOnly(given map[string]bool) bool {
	return slices.ContainsFunc(answerOnlyFlags, func(name string) bool { return given[name] })
}

// startRunCacheClock starts the run cache's clock: after the cache directory exists, since creating it moves the
// project root's time, and before discovery lists the tree. The clock was taken at the session's start, in
// beginRunCache, until discovery's listings came to serve the build's enumeration (#bjv0tg4); discovery runs
// before the session, so a file created between its listing and the session's start was missing from the
// enumeration while its directory's time already counted it, and the next run replayed over it
// (TestAFileCreatedAfterDiscoveryIsNeverReplayedOver). An earlier clock costs only a run whose inputs change in
// that moment, which is then not recorded.
//
// A run that only answers, given one of answerOnlyFlags, checks nothing, so it makes no cache anywhere: `cohere
// --version` in a checkout with submodules made each library's `.cache/cohere`, which the quiet bench, running it
// in its copy to pin the child, read as the copy's tree changing under it (#spdcohere).
//
// Mutates: invocation the run cache's clock is the run's, read when it records
func startRunCacheClock(
	invocation *cohereInvocation,
	location projectLocation,
	locateError error,
	given map[string]bool,
) {
	eligible := locateError == nil && runCacheEligible(invocation)
	if eligible {
		prepareCacheDirectory(invocation, location.Root)
	}
	// Any run that checks and keeps a cache may read the libraries' records, eligible for replay or not.
	if locateError == nil && !invocation.cacheOff && !answersOnly(given) {
		prepareNestedCacheDirectories(invocation, runWriteRepositoryRoot(invocation, location))
	}
	invocation.runCacheStart = program.RunStart{Clock: time.Now()}
	if !eligible {
		return
	}
	directory := invocation.cacheDirectory(location.Root)
	// A test instrument: a directory no stamp can be taken in, as a cache directory that can't be written is.
	// See TestARunWhoseClockIsNoStampIsNeverRecorded.
	if invocation.environmentValue("COHERE_TEST_NO_CLOCK_STAMP") != "" {
		directory = filepath.Join(directory, "no-clock-stamp-here")
	}
	stamp, filesystemClockError := program.FilesystemClock(directory)
	if filesystemClockError != nil {
		invocation.runCacheClockUnstamped = filesystemClockError.Error()
		return
	}
	invocation.runCacheStart = program.NewRunStart(stamp, location.Root)
}

// prepareCacheDirectory creates the project's cache directory before anything is read or recorded, and
// warns once when git's rules do not ignore it, naming the .gitignore beside the `.cache` that holds it
// (cacheHolder): the run root's for a folder the run was handed, and the project's own for its own.
//
// Created first because the run cache records the project root's directory as an input, at modification
// time. Creating `.cache` moves the root's time, and doing it after the inputs were recorded would make
// the first replay of every project a miss that looks merely cold. Writes inside `.cache/cohere` move only
// that directory's time, which no tsconfig enumerates, since a wildcard never matches a dot directory.
//
// A directory this run creates ignores itself (cache_directory.Make), so the warning is said only of one that
// was there already without that file, as an older cohere made it. The warning is a warning rather than a
// refusal: the cache is still the project's to keep, and the line to add is named so it is one edit away. What
// it must never be is a silent write into tracked space.
func prepareCacheDirectory(invocation *cohereInvocation, root string) {
	invocation.prepareCacheDirectoryOnce.Do(func() {
		directory := invocation.cacheDirectory(root)
		if createDirectoryError := cache_directory.Make(directory); createDirectoryError != nil {
			fmt.Fprintf(
				accountOutput(invocation, invocation.streams.errors),
				"note: the cache directory %s could not be created: %v\n",
				directory,
				firstLine(createDirectoryError.Error()),
			)
			showWarning(invocation)
			return
		}
		ignoreFile := filepath.Join(cacheHolder(directory, root), gitignore.IgnoreFileName)
		// Asked as git asks it, from the repository's root down to the project, so a repository whose root
		// `.gitignore` ignores `.cache/` silences it for every project beneath, one of discovery's children among
		// them. Rooted at the project, every such child said its cache would be tracked, which git would not do.
		repository := ignoreRulesRoot(root)
		matcher, newGitignoreError := gitignore.New(repository)
		if newGitignoreError != nil {
			return
		}
		// The directory's own path, which for a project one of several is below the run root's folder rather than
		// the project's (cohere_invocation_handed_cache_directory.go). One outside the repository is nothing git could
		// track.
		directoryFromRepository, relativePathError := filepath.Rel(repository, directory)
		if relativePathError != nil || !filepath.IsLocal(directoryFromRepository) {
			// A folder a parent handed through a link to the root, which this run resolved to name it by its real path.
			directoryFromRepository, relativePathError = filepath.Rel(repository, resolvedPath(directory))
		}
		if relativePathError != nil || !filepath.IsLocal(directoryFromRepository) {
			return
		}
		tablePath := filepath.ToSlash(filepath.Join(directoryFromRepository, "findings.gob"))
		if ignored, _, ignoredPathError := matcher.IgnoredPath(
			tablePath,
			false,
		); ignoredPathError == nil && !ignored {
			fmt.Fprintf(
				accountOutput(invocation, invocation.streams.errors),
				"note: %s does not ignore .cache/, so cohere's cache in %s would be tracked: add the line `.cache/` to it\n",
				ignoreFile,
				directory,
			)
			showWarning(invocation)
		}
	})
}

// cacheHolder is the directory whose `.cache` holds directory, root's cache directory: the run root for a folder the
// run was handed below the root's (cache_directory.For), and root itself for its own. The note names its .gitignore,
// since `.cache/` added to the project's would leave a cache under the run root's tracked all the same (#f2dnhaz).
// A directory under no `.cache` is no folder For names, so the note names root's, as it always did.
func cacheHolder(directory string, root string) string {
	for parent := filepath.Dir(directory); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
		if filepath.Base(parent) == ".cache" {
			return filepath.Dir(parent)
		}
	}
	return root
}

// ignoreRulesRoot is the repository whose ignore rules govern root: the nearest directory at or above it holding a
// `.git`, a clone's directory or a worktree's or submodule's file, and root itself when none does, as a fixture or a
// tarball is read on its own.
func ignoreRulesRoot(root string) string {
	for directory := filepath.Clean(root); ; directory = filepath.Dir(directory) {
		if format_files.HasOwnRepository(directory) {
			return directory
		}
		if filepath.Dir(directory) == directory {
			return filepath.Clean(root)
		}
	}
}

// readFormatSection is the format record's section of this root's table, nil when there is none or the
// table was discarded. The caller decides whether its key still holds.
func readFormatSection(invocation *cohereInvocation, root string) *program.FormatSection {
	if invocation.cacheOff {
		return nil
	}
	release := invocation.readTable(invocation.cacheDirectory(root))
	// Ignored: a table missing or unreadable holds no format record, which is the nil this answers, and costs the
	// run a format of files already formatted, never a skip; beginRunCache is where a discarded table is said.
	table, _ := program.ReadCacheTable(
		invocation.cacheDirectory(root),
		cacheTableIdentity(invocation),
		program.CacheTableSections{Formatted: true},
		program.NewPathAnchor(root),
	)
	release()
	return table.Formatted
}

// writeFormatSection replaces the format record's file and touches no other. The record is saved where the
// format phase ends, mid-run, for any run that formats, writing or not; its own file makes that a write of
// the record alone, about a megabyte on a large project, where it used to be a read and a write of the whole table
// (#45ekc65). It is errorTableHeld when another run holds the table, and nothing is written.
func writeFormatSection(invocation *cohereInvocation, root string, section *program.FormatSection) error {
	if invocation.cacheOff {
		return nil
	}
	prepareCacheDirectory(invocation, root)
	directory := invocation.cacheDirectory(root)
	release, isHeld := invocation.writeTableBeforeAnswer(directory)
	defer release()
	if !isHeld {
		return errorTableHeld
	}
	return program.WriteCacheTable(directory, &program.CacheTable{Formatted: section}, cacheTableIdentity(invocation),
		program.CacheTableSections{Formatted: true}, program.NewPathAnchor(root))
}

// dumpCacheTable is `--cache-dump`: what this project's table holds, read by the same build that would use
// it, so a table this binary would discard says so rather than printing as though it were in use.
func dumpCacheTable(invocation *cohereInvocation, location projectLocation) error {
	directory := invocation.cacheDirectory(location.Root)
	release := invocation.readTable(directory)
	table, readCacheTableError := program.ReadCacheTable(
		directory,
		cacheTableIdentity(invocation),
		program.EveryCacheTableSection,
		program.NewPathAnchor(location.Root),
	)
	release()
	if readCacheTableError != nil {
		if errors.Is(readCacheTableError, os.ErrNotExist) {
			fmt.Fprintf(invocation.streams.output, "no cache table for %s (looked in %s)\n", location.Root, directory)
			return nil
		}
		fmt.Fprintf(invocation.streams.output, "%v\n", readCacheTableError)
		if !errors.Is(readCacheTableError, program.ErrorCacheTablePartlyKept) {
			return nil
		}
	}
	program.DumpCacheTable(invocation.streams.output, directory, table, cacheTableIdentity(invocation))
	return nil
}

// cacheTableIdentity is the build a table must have been written by to be read. Anything about the binary
// that can change what a cached answer means is in it, and the keys inside the table cover the rest.
func cacheTableIdentity(invocation *cohereInvocation) program.CacheTableIdentity {
	provenance := invocation.provenance
	return program.CacheTableIdentity{
		SelfCommit:     provenance.SelfCommit,
		CompilerCommit: provenance.CompilerCommit,
		GoToolchain:    provenance.GoToolchain,
		Platform:       provenance.Platform,
	}
}

// runCacheMiss says why a run was not replayed whole, empty when it was about to be: no run on record for these
// arguments, one under another key and which part moved, or the input that changed. A table thrown away is
// said first, since then nothing else was read.
func runCacheMiss(stored *program.RunCache, checked error, parts program.RunCacheKeyParts, readError error) string {
	if checked == nil {
		return ""
	}
	discarded := ""
	if errors.Is(readError, program.ErrorCacheTableUnreadable) ||
		errors.Is(readError, program.ErrorCacheTablePartlyKept) {
		discarded = firstLine(readError.Error()) + "; "
	}
	switch {
	case stored == nil:
		return discarded + "no run is on record for these arguments"
	case stored.Key != parts.Key():
		return discarded + "the run on record was taken under another key: " + parts.Changed(stored.KeyParts)
	}
	return discarded + strings.TrimPrefix(checked.Error(), program.ErrorRunCacheMiss.Error()+": ")
}

// replayRunCache prints a recorded run, framed so its durations cannot be read as this run's, and
// returns its exit code, which the run ends with. Its paths are printed as this run spells the root (see
// recordedOutput).
func replayRunCache(invocation *cohereInvocation, stored *program.RunCache, anchor program.PathAnchor) int {
	recorded := time.Unix(0, stored.RecordedUnixNanoseconds).Format("15:04:05")
	printed := invocation.streams.printedAnchor(anchor)
	account := accountOutput(invocation, invocation.streams.output)
	fmt.Fprintf(account,
		"cached: no input has changed since the run at %s, so graph, types and lint did not run; its verdict follows\n",
		recorded)
	invocation.streams.output.Write(replayLines(spelledOutput(stored.Output, printed), recorded))
	// The recording's stdout before its stderr, the order a replay always printed them in.
	streams.Show(invocation.streams.output)
	invocation.streams.errors.Write(spelledOutput(stored.Errors, printed))
	streams.Show(invocation.streams.errors)
	// This invocation's, never the recording's (see ignore_account.go).
	writeDiscoveredIgnores(invocation, invocation.streams.output)
	fmt.Fprintf(account, "phases: replayed the run at %s · fix, types and lint did not run\n", recorded)
	fmt.Fprintf(
		account,
		"  this run: %s, after checking %d inputs\n",
		round(time.Since(invocation.started)),
		len(stored.Inputs),
	)
	fmt.Fprintf(account, "  %s\n", memoryLine())

	// The footer is this replay's, rendered from the recorded run's summary: its findings and its counts,
	// with this run's time, nothing checked fresh, every file answered by the cache and nothing rewritten.
	// The recorded run's own footer is not in the recording, since it would claim that run's time.
	var summary runSummary
	if len(stored.Summary) > 0 && json.Unmarshal(spelledOutput(stored.Summary, printed), &summary) == nil {
		summary = replayedSummary(summary, time.Since(invocation.started))
		// The run on record kept none, since what discovery found is this run's to say.
		summary.IgnorePatterns = invocation.discoveredIgnores
		summary.GoModulesIgnored = invocation.discoveredGoModulesIgnored
		summary.Findings += unusedIgnoreCount(invocation.discoveredIgnores)
		summary.Cache = summary.Cache.withRuns(invocation)
		switch invocation.output.Mode {
		case outputVerbose:
			fmt.Fprintln(
				invocation.streams.output,
				footer(
					summary,
					invocation.output.Style,
					footerOptions{Phases: invocation.output.Phases, Verbose: true},
				),
			)
		case outputJson:
			writeSummaryLine(invocation, invocation.streams.output, summaryAsJson(summary))
		default:
			if !handSummaryToRoot(invocation, summary) {
				fmt.Fprintln(
					invocation.streams.output,
					footer(summary, invocation.output.Style, footerOptions{Phases: invocation.output.Phases}),
				)
			}
		}
	}
	return stored.ExitCode
}

// replayedSummary is a recorded run's summary as its replay says it: the same findings and gaps, this
// replay's time, no phase run, nothing checked fresh, every file in scope answered by the cache, and
// nothing rewritten or walked. The recorded run's phases that ran are dropped, since none ran now; the
// ones that did not are kept, since a phase the recorded run never reached is a gap in the verdict this
// replay repeats.
func replayedSummary(recorded runSummary, elapsed time.Duration) runSummary {
	replayed := recorded
	replayed.Total = elapsed
	replayed.Graph, replayed.Formatting = 0, 0
	replayed.Phases = nil
	for _, record := range recorded.Phases {
		if record.Outcome == outcomeSkipped || record.Outcome == outcomeNotReached {
			replayed.Phases = append(replayed.Phases, record)
		}
	}
	// Every file in scope was answered by the cache, so the count says so: --json read 0 here, the number a run
	// that replayed nothing reads, and a reader took a whole replay for a full check (#547dhjz).
	replayed.Cache = cacheUse{Replayed: true, FilesReplayed: recorded.FilesInScope}
	// The child's cache was not consulted by a replay, which started no child, so what it did is the recorded run's.
	replayed.PackageCache = nil
	// Nor did it read any listing, so whether a listing shared its headers is the recorded run's too (#fnsk1jv).
	replayed.HeadersUnshared = ""
	// Nor did it list any package, through go list or otherwise, so it paid nothing for the versions (#10jd42n).
	replayed.GoVersionsDiffer = nil
	// Nor did it sweep the findings store, which only a child does, so what a sweep removed is the recorded run's
	// (#6vbh4x0).
	replayed.StoreSweep = nil
	// Cached is what the recorded run accounted for, checked or cached: a file it never examined, the cache cannot
	// answer for either, and the recorded gap still names it (#1hva1ya).
	replayed.FilesChecked, replayed.FilesCached = 0, recorded.FilesChecked+recorded.FilesCached
	// So was every placed package the recorded run answered for, which the replay judged none of (#qabzp0w).
	if recorded.PlacedPackages != nil {
		replayed.PlacedPackages = &placedPackagesUse{
			Cached: recorded.PlacedPackages.Checked + recorded.PlacedPackages.Cached,
		}
	}
	replayed.Changed = nil
	replayed.Nodes = 0
	return replayed
}

// declareRunCacheInputs marks the build as having succeeded, and adds inputs the command reads itself.
//
// Mutates: invocation the recording's inputs are declared here, so the run may be recorded
func declareRunCacheInputs(invocation *cohereInvocation, files ...string) {
	if invocation.runCache == nil {
		return
	}
	invocation.runCache.declared = true
	invocation.runCache.extraFiles = append(invocation.runCache.extraFiles, files...)
}

// lintConfigSources is the lint config and every source it extends, or the config alone when the chain cannot be read,
// its library recognized by its own directory's tsconfig. An embedded set is named as `cohere:<name>`, which no file
// is; a caller that stats what it is handed takes settings_file.SourcesOnDisk of it.
//
// The fallback is not a way past a broken chain: configureLint loads the same chain and fails the run,
// so a run with an unreadable base is never recorded or replayed, and declareFormatWalk declines one whose base went
// since. It only keeps the callers here, which name inputs, from naming none.
func lintConfigSources(path string) []string {
	sources, sourcesOfError := settings_chain.SourcesOf(path, "", "")
	if sourcesOfError != nil || len(sources) == 0 {
		return []string{path}
	}
	return sources
}

// declareSettingsInputs adds what configuration was read from to this run's inputs, each source present or absent as
// its reader found it, never as the disk has it by now: a file deleted since the read would be on record as absent
// beside answers that used it, and the next run would replay them (#fnxg0d6). One that was there and is gone, or was
// saved since, refuses the record instead (program.RecordRunCacheWithin).
//
// settingsFiles are the files the settings are looked for in. One that is none of the sources wasn't there. Zero config
// is the default settings file missing (#e0tybvv), and its absence is an input, since creating the file changes what
// runs.
func declareSettingsInputs(
	invocation *cohereInvocation,
	configuration *settings.Configuration,
	settingsFiles ...string,
) {
	session := invocation.runCache
	if session == nil {
		return
	}
	named := map[string]bool{}
	for _, source := range configuration.SourceDigests {
		// An embedded set has no file.
		if settings_file.IsSet(source.Path) {
			continue
		}
		named[source.Path] = true
		if source.IsAbsent {
			session.extraAbsent = append(session.extraAbsent, source.Path)
		} else {
			session.extraFiles = append(session.extraFiles, source.Path)
		}
	}
	for _, settingsFile := range settingsFiles {
		if !named[settingsFile] {
			session.extraAbsent = append(session.extraAbsent, settingsFile)
		}
	}
}

// declareNestedLintConfigInputs adds what each nested repository's configuration was read from to this run's inputs,
// as declareSettingsInputs adds the run's: its chain, each file present or absent, and both names of its settings
// file, so one created where a repository kept none misses. And every directory between a program file and the
// settings that govern it, so a settings file or a `.git` created in a plain folder on the way, which the next run
// refuses or reads as a new repository, misses too (#r1wsj43). And the git ignore files and index a nested
// repository's rules were read from to leave a plain folder's settings file out, so the run that no longer leaves it
// out misses and refuses it: the ignore files present or absent, the index keyed on what it decides there.
//
// And the markers and directories a repository's Marker rows looked for, and the enclosing tsconfig chain its
// AliasRoot row read (settings_file.Detection.TreeInputs), each present or absent as the row found it
// (settings_file.Detection.WasThere), a file by its bytes and a directory by its own signature, so a marker written,
// edited away from its export or deleted, a directory made or removed, or an alias moved in a tsconfig the program
// under --tsconfig never reads, misses and the repository is recognized afresh (#c8hbhd2).
// The run's own project needs none of these: its key holds its outcome, detected afresh (libraryOutcome), and holds no
// nested repository's.
func declareNestedLintConfigInputs(
	invocation *cohereInvocation,
	lintConfiguration *settings.Configuration,
	nested nestedConfigurations,
) {
	session := invocation.runCache
	if session == nil {
		return
	}
	for _, repository := range lintConfiguration.Nested() {
		declareSettingsInputs(
			invocation,
			repository.Configuration,
			settings_file.CandidatesIn(repository.Directory)...,
		)
		// The detection its sets were taken from, and one made now where the load kept none: its file names its sets,
		// or it has neither a file nor a library, which a marker written since would change.
		detection := repository.Configuration.Detection
		if detection == nil {
			detection = settings_chain.DetectionOf(repository.SettingsFile, repository.Directory, nested.enclosingRoot)
		}
		for _, path := range detection.TreeInputs() {
			isThere, isLookedAt := detection.WasThere(path)
			information, statError := os.Stat(path)
			switch {
			case isLookedAt && !isThere, !isLookedAt && statError != nil:
				session.extraAbsent = append(session.extraAbsent, path)
			case statError == nil && information.IsDir():
				session.extraDirectories = append(session.extraDirectories, path)
			default:
				session.extraFiles = append(session.extraFiles, path)
			}
		}
	}
	session.extraDirectories = append(session.extraDirectories, nested.walked...)
	for _, ignoreFile := range nested.ignoreFiles {
		if _, statError := os.Stat(ignoreFile); statError == nil {
			session.extraFiles = append(session.extraFiles, ignoreFile)
		} else {
			session.extraAbsent = append(session.extraAbsent, ignoreFile)
		}
	}
	for _, index := range nested.indexes {
		session.extraFiles = append(session.extraFiles, index.index)
		session.trackedIgnored = append(session.trackedIgnored, index)
	}
}

// declareListedWalk adds what a walk that answers a question of the tree read to the run cache's inputs, for a walk
// whose answer is no file the run reads, the submodule scan's or the Swift block reader's: every directory it listed,
// so a file created or deleted in one moves an input; each ignore file it read that is there, since an edit in place
// moves no listing, and one it looked for and found absent only when no listed directory holds it, the exclude file,
// since one created in a listed directory moves that listing; and the repository's index, when the walk read it whole,
// keyed on what it decides there, so a `git add -f` misses too. A directory or file another walk declares as well is
// one input: the record keeps one entry per path (program.RecordRunCacheWithin).
//
// Mutates: invocation the walk's directories, ignore files and index are inputs of its run cache
func declareListedWalk(
	invocation *cohereInvocation,
	directories []string,
	ignoreFiles []string,
	index trackedIgnoredIndex,
) {
	session := invocation.runCache
	if session == nil {
		return
	}
	session.extraDirectories = append(session.extraDirectories, directories...)
	listed := make(map[string]bool, len(directories))
	for _, directory := range directories {
		listed[filepath.Clean(directory)] = true
	}
	for _, ignoreFile := range ignoreFiles {
		if isOnDisk(invocation, ignoreFile) {
			session.extraFiles = append(session.extraFiles, ignoreFile)
		} else if !listed[filepath.Dir(ignoreFile)] {
			session.declareAbsentIgnoreFile(ignoreFile)
		}
	}
	if index.index != "" {
		session.extraFiles = append(session.extraFiles, index.index)
		session.trackedIgnored = append(session.trackedIgnored, index)
	}
}

// isOnDisk is whether something is at path, asked of the run's listings before the disk: a folder they hold that names
// no such entry has none, and a walk asks after a `.gitignore` in every folder it enters, where few hold one. A name
// they do hold is still asked of the disk, since a symbolic link may point at nothing.
func isOnDisk(invocation *cohereInvocation, path string) bool {
	if invocation.listing().Lacks(filepath.Dir(path), filepath.Base(path)) {
		return false
	}
	_, statError := os.Stat(path)
	return statError == nil
}

// noteFormatWalkGaps says, in the run's gaps, what a format walk the run used could not decide: a repository's index
// it fell back from (#14skmqy). Every walk a run uses is declared (declareFormatWalk), and this is called beside it,
// whether or not the run is recorded.
//
// Mutates: invocation the format walk's index fallback is a gap the run's summary names
func noteFormatWalkGaps(invocation *cohereInvocation, enumeration format_files.Enumeration) {
	if enumeration.IndexFallback != "" && invocation.summary.Gaps.IndexFallback == "" {
		invocation.summary.Gaps.IndexFallback = enumeration.IndexFallback
	}
}

// declareFormatWalk adds what one format walk depends on to this run's inputs, so a run that checks
// formatting can be replayed (#13a63n3).
//
// What the walk's answer is a function of: the files it found, whose bytes decide what the formatter
// reports; every directory it listed, whose modification time moves when an entry is added, removed or
// renamed, which is also what catches a new .git, settings file or leftover Prettier config inside the
// tree; and the files it read or would read, each recorded when present, since its directory already
// covers its appearing. Those are the root's .gitmodules, the .prettierignore the walk refuses, and every
// settings file a directory resolves its options from, with the files it extends.
//
// The git ignore files the walk read or looked for (Enumeration.IgnoreFiles: each entered directory's
// .gitignore, info/exclude, and the repository's index, whose tracked paths are never ignored) are recorded
// present or absent. A content edit to a nested .gitignore moves no directory's modification time, and
// info/exclude and the index sit in .git, a directory the walk never lists. An index the walk read whole is keyed on
// what it decides for the walk rather than on its bytes (runCacheSession.trackedIgnored).
// The formatter's own identity needs no input: the run's key covers the running binary (see beginRunCache).
func declareFormatWalk(invocation *cohereInvocation, enumeration format_files.Enumeration) {
	session := invocation.runCache
	if session == nil {
		return
	}
	for _, ignoreFile := range enumeration.IgnoreFiles {
		if isOnDisk(invocation, ignoreFile) {
			session.extraFiles = append(session.extraFiles, ignoreFile)
		} else {
			session.declareAbsentIgnoreFile(ignoreFile)
		}
	}
	if enumeration.Index != "" {
		session.trackedIgnored = append(session.trackedIgnored,
			trackedIgnoredIndex{index: enumeration.Index, root: enumeration.IndexRoot, scope: enumeration.IndexScope})
	}
	read := []string{
		filepath.Join(enumeration.Root, ".gitmodules"),
		filepath.Join(enumeration.Root, ".prettierignore"),
	}
	for _, directory := range enumeration.Directories {
		read = append(read, settings_file.CandidatesIn(directory)...)
	}
	// The settings the root itself resolves to can sit above it, in a directory the walk never listed, and so
	// can the directories between: a settings file created in one of those would take over the options.
	// The walk resolved them too, so settings that can't be read here moved since, a base deleted say. What the walk
	// read can't be named then, and a record that named less would be replayed over another tree.
	resolution, resolveError := format_options.Resolve(enumeration.Root)
	if resolveError != nil {
		declineRunCache(invocation, "a settings file the format walk read can't be read any more")
	}
	if resolveError == nil && resolution.Source != "" {
		read = append(read, resolution.Source)
		for directory := filepath.Clean(
			enumeration.Root,
		); directory != filepath.Dir(resolution.Source); directory = filepath.Dir(directory) {
			session.extraDirectories = append(session.extraDirectories, directory)
			if parent := filepath.Dir(directory); parent == directory {
				break
			}
		}
	}
	for _, path := range read {
		if !isOnDisk(invocation, path) {
			continue
		}
		if settings_file.IsFileName(filepath.Base(path)) {
			session.extraFiles = append(
				session.extraFiles,
				settings_file.SourcesOnDisk(lintConfigSources(path))...,
			)
			continue
		}
		session.extraFiles = append(session.extraFiles, path)
	}
	session.extraFiles = append(session.extraFiles, enumeration.Files...)
	session.extraDirectories = append(session.extraDirectories, enumeration.Directories...)
}

// declineRunCache records why this run must not be replayed. The first reason stands.
//
// Mutates: invocation why the run is not recorded is the recording's, said where it would have been
func declineRunCache(invocation *cohereInvocation, reason string) {
	if invocation.runCache != nil && invocation.runCache.declined == "" {
		invocation.runCache.declined = reason
	}
}

// abandonRunCache stops recording without writing anything, for a run that failed as a tool. It
// restores the real streams first, so the error about to be printed reaches the terminal.
//
// Mutates: invocation the run's recording stops here, unwritten
func abandonRunCache(invocation *cohereInvocation) {
	session := invocation.runCache
	if session == nil {
		return
	}
	invocation.runCache = nil
	session.stdout.stop(&invocation.streams.outputFile, invocation.streams.output)
	session.stderr.stop(&invocation.streams.errorsFile, invocation.streams.errors)
}

// finishRunCache ends a run whose exit is a verdict about the tree: it records the run if it may, and the
// process then finishes with the code (finishProcess). Every verdict exit goes through here, or the cache would
// record a run with the wrong exit code, and a failing tree replayed as exit 0 passes CI while printing a
// failure. The record keeps the tree's own code and the caller is answered with ignoreVerdict's, since discovery
// says its dead ignores again on every run, a replayed one included.
//
// Mutates: invocation the run's recording, or its types section, and each runtime's slot are written and let go here
func finishRunCache(invocation *cohereInvocation, exitCode int) {
	finishOpen(invocation)
	projectDirectory := ""
	session := invocation.runCache
	if session != nil {
		projectDirectory = session.directory
		invocation.runCache = nil
		session.stdout.stop(&invocation.streams.outputFile, invocation.streams.output)
		session.stderr.stop(&invocation.streams.errorsFile, invocation.streams.errors)
		// The report is out, so the caller can have its answer while the run is recorded. See sendVerdict.
		// The answer is the code the process will exit with, which is 1 when the report never reached the
		// terminal, while the record keeps the tree's own code: a replay that prints it whole exits as the tree
		// does. The table's lock is held until the table is in place, and with another run holding it nothing is
		// written. See table_lock.go.
		release, isHeld := answerHoldingTable(invocation, session.directory, exitCode, holdTableLock)
		if isHeld {
			var recorded *program.RunCache
			if session.declared && session.declined == "" {
				recorded = session.record(exitCode)
			}
			session.write(recorded)
		} else {
			keepNoteForNextRun(session.directory, tableNotWritten())
		}
		release()
	} else if record := invocation.pendingTypes; record != nil {
		// A run nothing records still leaves the types section for the next, after its caller has the answer.
		invocation.pendingTypes = nil
		projectDirectory = record.directory
		if record.hasUnsaved() {
			release, isHeld := answerHoldingTable(invocation, record.directory, exitCode, holdTableLock)
			if isHeld {
				record.write(invocation)
			} else {
				keepNoteForNextRun(record.directory, tableNotWritten())
			}
			release()
		}
	}
	// Each runtime's slot after the verdict too, under its own directory's lock. A run under `--no-cache` has none.
	// The answer is sent here when neither branch above sent it, as when the base program's key could not be had or
	// it had nothing to save, and is sent once whatever asks again (sendVerdict).
	if len(invocation.runtimeCaches) > 0 {
		sendVerdict(invocation, invocation.streams.finish(ignoreVerdict(invocation, exitCode)))
	}
	for _, slot := range invocation.runtimeCaches {
		if !slot.hasUnsaved() {
			continue
		}
		release, isHeld := invocation.writeTable(slot.directory)
		if isHeld {
			slot.write(invocation)
		} else {
			// Beside the project's own table, whose notes are the ones the next run reads.
			keepNoteForNextRun(cmp.Or(projectDirectory, slot.directory), tableNotWritten())
		}
		release()
	}
	invocation.runtimeCaches = nil
}
