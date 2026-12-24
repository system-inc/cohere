// Package driver is cohere's run: type-checks, lints, fixes, and formats a TypeScript codebase in one process,
// over one AST, against one type graph. process_boundary.Run, which command/cohere and the stub cohere call, reads the
// process and hands RunRequest a Request; everything else a run does lives here.
package driver

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"
	"weak"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// processStart is stamped before anything else runs, so the phase line can say how much of the run its own numbers
// explain. Package-level because it is stamped at initialization, before the binary's main can hand anything down,
// and it has exactly one writer, there; ProcessStart is the only way out of it.
var processStart = time.Now()

// ProcessStart is when this process's initialization stamped its start, which the binary's main hands to its Request
// as Started.
func ProcessStart() time.Time {
	return processStart
}

// Mutates: invocation the run is what fills its own state, from its flags on
func run(invocation *cohereInvocation) (runEnd, error) {
	// A verdict descriptor the run's own environment names, taken before anything could start a child that would be
	// given its variable: a run in process handed one. In cohere's own process main took it already. See
	// takeRunVerdictFile.
	if file := takeRunVerdictFile(invocation); file != nil {
		invocation.verdictFile = file
	}
	// First, before anything reads them or starts a process that would be given them. See swift_toolchain.go.
	trustInheritedSwiftResolution(invocation)
	// So is the cache directory a parent handed, for the same reason. See cohere_invocation_handed_cache_directory.go.
	if takeHandedCacheDirectoryError := takeHandedCacheDirectory(invocation); takeHandedCacheDirectoryError != nil {
		return runEnd{}, takeHandedCacheDirectoryError
	}
	// A subcommand is matched before the flags are parsed, because the flag package stops at the first
	// argument it does not recognize and would hand `rename` back as a positional while
	// swallowing the flags meant for it. The dispatcher forwards unknown arguments untouched, so the
	// verb arrives here intact.
	//
	// This is a verb rather than a flag on the pipeline for the reason set out on runRenameVerb: a
	// rename is imperative where every other write here is reactive, and it must not inherit the
	// default-on mutation that `--fix` correctly has.
	if isRenameVerb(invocation.commandArguments()) {
		return runEnd{}, runRenameVerb(invocation, invocation.commandArguments()[1:])
	}

	// A run that may keep no cache takes `--no-cache` as the first flag given, so every cache of its own is off by
	// the one switch that turns them off, and every child it starts is handed the switch with the rest of its flags.
	if invocation.cachesOffReason != "" && len(invocation.arguments) > 0 &&
		!slices.Contains(invocation.commandArguments(), "--no-cache") {
		invocation.arguments = slices.Insert(slices.Clone(invocation.arguments), 1, "--no-cache")
	}
	commandLine := newRunFlags(invocation)
	configurationFileName := commandLine.String("tsconfig", projectMarker,
		"the tsconfig that defines the program, relative to --directory or else to where you typed it; unnamed, the file of this name in --directory, or else the nearest one at or above the working directory")
	directory := commandLine.String("directory", "",
		"the project root, which every relative path resolves against (default: the directory of the nearest tsconfig.json or Package.swift at or above the working directory)")
	typesOnly := commandLine.Bool(
		"types",
		false,
		"report TypeScript's own diagnostics only, running no rules and writing no fixes",
	)
	lintOnly := commandLine.Bool(
		"lint",
		false,
		"run the lint rules only, reporting their findings without fixing them and without TypeScript's diagnostics",
	)
	openFiles := commandLine.Bool(
		"open",
		false,
		"open files with remaining findings in code after the run (composes with --types and --lint)",
	)
	lintConfigFileName := commandLine.String("lint-configuration", settings_file.FileName,
		"the settings file that says which rules apply to which files, relative to --directory or else to where you typed it; unnamed, the project root's Cohere.ts, or its Cohere.jsonc where it holds no Cohere.ts")
	singleThreaded := commandLine.Bool("single-threaded", false, "use one checker instead of several")
	// The whole mutating phase, fixes and format (Kirk's ruling, 2026-10-04, reversing b617c98b's fix-only
	// reading), narrowed from the rest of the run; --no-format leaves formatting out.
	fixOnly := commandLine.Bool(
		"fix",
		false,
		"apply fixes and format, running no other phase (--no-format to leave formatting out)",
	)
	// The promise is about the project's source, and it is stated with its boundary because two writes sit
	// outside it on purpose. cohere keeps its cache for the project in the run root's `.cache/cohere/`
	// (cache_directory.For), which is its own and which `--no-cache` turns off. And the launcher rebuilds cohere
	// itself when its rules
	// changed, into the gitignored `.cache/cohere/` of the cohere checkout; withholding that would run a
	// binary that does not match the rules on disk. See recordDevelopmentHash in internal/release/dispatch.
	noFix := commandLine.Bool("no-fix", false,
		"mutate no source in the checked project: report what would change, fixes and formatting both, without "+
			"writing a byte of it, and exit nonzero if anything would (cohere still keeps its own cache in the "+
			"project's .cache/cohere, unless --no-cache). A Go run whose GOFLAGS name an -overlay that places files "+
			"in the workspace checks them at their replacements' paths and runs only with --no-fix; an overlay set "+
			"only through go env -w is not read")
	// The opt-out from formatting by default, for a run that wants fixes, types and lint alone.
	noFormat := commandLine.Bool("no-format", false,
		"leave formatting out of a bare run, --fix or --no-fix: fix, type-check and lint only")
	formatAll := commandLine.Bool(
		"format-all",
		false,
		"format every file, not only the ones not on record as formatted (implies --format)",
	)
	// The fix phase narrowed to formatting, the way --types and --lint narrow the run to theirs, for a gate
	// whose question is formatting alone: a lint finding has no say in its exit.
	formatOnly := commandLine.Bool("format-only", false,
		"format only, proposing no fixes and running no other phase (implies --format); with --no-fix, the commit "+
			"gate's format check: every file formatting would change here or in a nested repository is a finding, and "+
			"so is one the formatter could not read, and the exit is 0 only when there are none")
	// A cold run on purpose: for measuring one, and for anyone who suspects a cache. Every cache cohere
	// keeps for a project is named here, so a cold number cannot be read as a warm one: the cache table
	// (the run replay, the per-file findings, the shapes, the type errors, the format record).
	noCache := commandLine.Bool("no-cache", false,
		"read nothing from and write nothing to this project's caches (the cache table), so every phase computes from source")
	// For a judge step beside others, which may write nothing into the tree it judges (#hc8kmzc).
	cacheDirectory := commandLine.String("cache-directory", "",
		"keep every cache of the run in this absolute folder in place of <root>/.cache/cohere, each project's "+
			"below it as there, so nothing cohere keeps lands in the tree; every key is proven by content, so a "+
			"folder shared across trees replays only what its keys match; --no-cache still reads and writes nothing")
	// Go's alone for now, forwarded to the child (goFlags), and accepted by the others, which keep no system cache:
	// Swift's run answers it at the driver and forwards nothing (swiftFlags), and TypeScript's reads nothing of it.
	commandLine.Bool("no-system-cache", false,
		"in a Go project, neither read nor write cohere-go's system cache, the standard library's entries it "+
			"keeps in the user's cache directory for every project, so the standard library is computed; changes "+
			"nothing in TypeScript and Swift projects yet")
	// Go's alone, forwarded to the child and to nothing else (goFlags, withoutGoOnlySwitches), and read through given.
	// A Go run checks every build its files name by default (#qqyq61s), so a file only another platform, cgo setting
	// or build tag compiles is checked; this narrows the run to the machine's own build, and names each such file as
	// a gap (#72n9mq0).
	commandLine.Bool("host-build-only", false,
		"in a Go project, check only this machine's build, not every build its files name (another GOOS, cgo, a "+
			"build tag), and name each file only another build compiles as not checked")
	// Go's alone, forwarded to the child and to nothing else (goFlags, withoutGoOnlySwitches), and read through given.
	// It changes nothing of the run, where --timing turns the cache off and runs the builds one at a time, so the map
	// it prints is of the run a person makes (#3v2zp7g).
	commandLine.Bool("timeline", false,
		"in a Go project, report when each phase and each build began and ended on the run's clock, with the "+
			"process's CPU at each")
	// A binary that implements no rule and a binary whose rule found nothing produce the same empty
	// finding list, and the differential harness cannot tell them apart from the outside. This is how
	// it asks.
	listRules := commandLine.Bool(
		"rules",
		false,
		"print the rules this cohere implements for the project's language, one per line, and exit",
	)
	// `-rules` answers what the binary can run; this answers what it will. The two differ by every
	// rule the config never names, and that gap is invisible from the outside: a rule the config
	// cannot resolve passes its own fixtures and lints nothing, which reads exactly like a rule that
	// found nothing wrong.
	//
	// Reconstructing the answer by hand is the alternative, and it is worse than it looks. Doing it
	// against this config meant walking a nested rules block, then the overrides, then deciding
	// whether a scoped `off` counts, and the hand-derived set was wrong on 29 of 356 rules when
	// finally checked against the real resolver. ESLint has had `--print-config` for this reason.
	listRulesEnabled := commandLine.Bool("rules-enabled", false,
		"print the rules the lint config resolves for one file (the path given, else index.ts at the project root), with severity, and exit")
	printConfiguration := commandLine.Bool("print-configuration", false,
		"print resolved rules, registered settings, language options and matching overrides as JSON for one file (the path given, else index.ts at the project root), and exit; globals name their TypeScript declaration files; ESLint plugin package versions, parser names and settings.react have no cohere meaning (settings.react is refused)")
	writeCohereTypeScript := commandLine.Bool("write-cohere-ts", false,
		"write Cohere.ts from the Cohere.jsonc in --directory or where you typed it, read back to prove it says the same settings, delete the Cohere.jsonc, and exit")
	// A bare run, --fix and --no-fix format by default, so naming --format there changes nothing. It is
	// accepted rather than refused, so the commands written before the default still mean what they did.
	format := commandLine.Bool(
		"format",
		false,
		"format the files not on record as formatted, or the paths named; a bare run, "+
			"--fix and --no-fix already do, so naming it there changes nothing",
	)
	maximumFixPasses := commandLine.Int(
		"fix-passes",
		edit.DefaultMaximumPasses,
		"how many times a file may be re-linted while fixes keep landing",
	)
	// Readiness is measured only when asked (#9tgm3dq): unasked, none of cohere:adamic's measure-only rules runs,
	// so a default run pays nothing for it. The set's own findings report whenever a project enables it; this
	// flag governs only the measurement.
	adamicReadiness := commandLine.Bool("adamic-readiness", false,
		"say what share of the files are Adamic-ready, measured with cohere:adamic at the set's own options, in the footer and in --json")
	showTiming := commandLine.Bool(
		"timing",
		false,
		"report what building the graph cost and the CPU each rule cost, most expensive rule first",
	)
	explainFile := commandLine.String(
		"explain",
		"",
		"report what every rule did on one file, and why it did or did not run, writing nothing",
	)
	// The counts print on every run; this names every rule once under the one coverage fact that
	// describes it. Behind a flag because 170 per-rule notes on a clean run buried the lines that need
	// action, and in front of nobody's habit because the counts that add up stay on the default line.
	showCoverage := commandLine.Bool(
		"coverage",
		false,
		"name every rule once under the coverage fact that describes it, rather than only counting them",
	)
	unusedReport := commandLine.Bool(
		"unused",
		false,
		"report code that was written and never used: unreferenced exports, and statements nothing can reach",
	)
	unusedAll := commandLine.Bool(
		"unused-all",
		false,
		"list the unused findings already marked cohere-keep rather than only counting them (implies --unused)",
	)
	// Opt-in on purpose. The closure's claim is strictly stronger than the flat one and it fails
	// differently: a wrong root mis-reports one file in the flat view and cascades here, going dark
	// across everything that was alive only through it. Keeping both means the two numbers can be
	// read against each other before the bigger one is trusted.
	unusedDeep := commandLine.Bool(
		"unused-deep",
		false,
		"also compute the transitive closure of unused code and group it into islands (implies --unused)",
	)
	showVersion := commandLine.Bool(
		"version",
		false,
		"print the version, what this binary was built from, and the Swift contract it speaks, and exit",
	)
	cacheDump := commandLine.Bool("cache-dump", false, "print what the cache table for this project holds, and exit")
	// The editor's save: the buffer arrives on stdin and what --fix (and --format) would write for this
	// path leaves on stdout, with nothing written to disk. See stdin.go.
	stdinFilePath := commandLine.String("stdin-filepath", "",
		"with --fix, read one file's text from stdin and print what --fix (and --format, if named) would write for the file at this path, writing nothing to disk")
	// A profiled run is never one the run cache replays whole, which would leave nothing to profile, and otherwise does
	// the work the same run without the flag does, its cached findings and types replayed (see runCacheMeasures), so a
	// profile of a cold run is one given `--no-cache` too. The cohere-go child writes its own beside it, the child's
	// name before the extension (contractProfilePath), since a Go run's work is the child's (#r33n96f).
	// The backquoted word is the argument's name in the help, which is how the flag package spells one.
	profilePath := commandLine.String("profile", "",
		"write a Go CPU profile of the run to `file`, for go tool pprof, and cohere-go's beside it, named go")
	// The view. A run prints the files it rewrote, its findings and one footer line; these widen it.
	verbose := commandLine.Bool("verbose", false,
		"print everything a run can say: each phase, the coverage summary, overrides, skips, notes, memory and the total")
	showPhases := commandLine.Bool("phases", false, "put where the time went first in the footer's parentheses")
	jsonOutput := commandLine.Bool(
		"json",
		false,
		"print newline-delimited JSON for a program to read, described by schema/CohereOutput.schema.json",
	)
	if ending, parsed := parseRunFlags(commandLine, invocation.commandArguments()); !parsed {
		return ending, nil
	}
	flagValue := flagValueOf(commandLine)
	if flagValue("stdin-files") == "true" || flagValue("jobs") != "0" {
		return runStdinFiles(invocation, commandLine)
	}
	if *openFiles {
		invocation.open = &openReport{}
		dropVerdict(invocation)
	}
	invocation.cacheOff = *noCache
	takeGivenCacheDirectoryError := takeGivenCacheDirectory(invocation, *cacheDirectory)
	if takeGivenCacheDirectoryError != nil {
		return runEnd{}, takeGivenCacheDirectoryError
	}
	if *verbose && *jsonOutput {
		return runEnd{}, fmt.Errorf(
			"--verbose and --json contradict each other: --verbose prints the human account in full, --json prints JSON for a program",
		)
	}
	invocation.adamicReadinessRequested = *adamicReadiness
	invocation.summary.AdamicRequested = *adamicReadiness
	_, noColor := invocation.lookupEnvironment("NO_COLOR")
	invocation.output = outputSettings{
		Mode:   outputHuman,
		Phases: *showPhases,
		Style:  styleFor(invocation.streams.outputFile, noColor),
	}
	switch {
	case *verbose:
		invocation.output.Mode = outputVerbose
	case *jsonOutput:
		invocation.output = outputSettings{Mode: outputJson}
	}
	if *profilePath != "" {
		if startProfileError := startProfile(invocation, *profilePath); startProfileError != nil {
			return runEnd{}, startProfileError
		}
	}

	// Where the project is, decided once, before anything reads a path.
	//
	// The failure is held rather than returned here, because `-rules`, `-version` and an explicitly
	// named lint config do not need a project at all, and refusing them for standing outside one would
	// be a refusal with no reason behind it. Every path that does need one returns it at the point of
	// use.
	//
	// Decided before the listings rather than after them, because inside a Swift package every one of
	// them is cohere-swift's question: `cohere --rules` there lists the rules that would run there.
	workingDirectory := invocation.workingDirectory
	if invocation.workingDirectoryError != nil {
		return runEnd{}, fmt.Errorf("resolving the working directory: %w", invocation.workingDirectoryError)
	}
	given := map[string]bool{}
	commandLine.Visit(func(set *flag.Flag) { given[set.Name] = true })
	choice, languageChoiceError := languageChoiceOf(given, flagValue(languagesFlagName), flagValue(formatsFlagName))
	if languageChoiceError != nil {
		return runEnd{}, languageChoiceError
	}
	// Before the project is located, since a directory being moved to Cohere.ts needs to be no project's root.
	if *writeCohereTypeScript {
		written, writeError := writeCohereTypeScriptIn(absoluteFrom(workingDirectory, *directory))
		if writeError != nil {
			return runEnd{}, writeError
		}
		fmt.Fprintln(invocation.streams.output, written)
		return runEnd{}, nil
	}
	location, locateError := locateProject(locationRequest{
		WorkingDirectory:           workingDirectory,
		Directory:                  *directory,
		ConfigurationFileName:      *configurationFileName,
		ConfigurationFileNameGiven: given["tsconfig"],
		LintConfigFileName:         *lintConfigFileName,
		LintConfigFileNameGiven:    given["lint-configuration"],
		Kind:                       projectKind(invocation.environmentValue(projectKindVariable)),
	})
	invocation.streams.respell(location)
	locateHandedCacheRoot(invocation, location, locateError)

	startRunCacheClock(invocation, location, locateError, given)

	// A root holding more than one project, TypeScript and Swift side by side or nested, checks each with
	// its own child and reports them as one (#f9nftxz). One project is checked here, as it always was.
	atNamedDirectory := namedDirectoryHoldsSeveral(invocation, given, commandLine.Args(), location, locateError, choice)
	discovers := discoveryApplies(given, commandLine.Args()) || atNamedDirectory
	if chooseError := chooseNamedRunLanguages(invocation, discovers, choice, location, locateError, commandLine.Args(),
		flagValue("stdin-filepath")); chooseError != nil {
		return runEnd{}, chooseError
	}
	// A lint config the command line named, absolute, which every project's run started here gets, since a path typed
	// here would resolve against each project's directory there.
	namedLintConfiguration := ""
	if given["lint-configuration"] {
		namedLintConfiguration = absoluteFrom(workingDirectory, *lintConfigFileName)
	}
	// A run formats unless it names only the type check or the lint rules, or leaves formatting out.
	formats := !given["no-format"] && (given["format"] || given["format-all"] || given["format-only"] ||
		given["fix"] || !(given["types"] || given["lint"]))
	// Parsing stops at the first path, so the paths are the arguments' tail.
	flags := invocation.arguments[1 : len(invocation.arguments)-len(commandLine.Args())]
	// A named path goes to the project that owns it, as the run naming none gives it (#sx0kc64). When that is the
	// located project for every one, the run goes on in this process below, as it always did.
	if !discovers && routesNamedPaths(invocation, given, commandLine.Args(), location, locateError, choice) {
		exitCode, routed, checkNamedPathOwnersError := checkNamedPathOwners(
			invocation,
			location,
			workingDirectory,
			namedLintConfiguration,
			formats,
			flags,
			commandLine.Args(),
		)
		if checkNamedPathOwnersError != nil {
			return runEnd{}, checkNamedPathOwnersError
		}
		if routed {
			return runEnd{exitCode: exitCode, skipsRunCache: true}, nil
		}
	}
	if discovers {
		exitCode, checked, checkDiscoveredProjectsError := checkDiscoveredProjects(
			invocation,
			location,
			locateError,
			workingDirectory,
			namedLintConfiguration,
			formats,
			given,
			flagValue,
			atNamedDirectory,
			choice,
		)
		if checkDiscoveredProjectsError != nil {
			return runEnd{}, checkDiscoveredProjectsError
		}
		if checked {
			return runEnd{exitCode: exitCode, skipsRunCache: true}, nil
		}
		// A test instrument: a file created in the moment after discovery listed the tree and before anything else
		// reads it, holding COHERE_TEST_CREATE_AFTER_DISCOVERY_TEXT when that is set. See
		// TestAFileCreatedAfterDiscoveryIsNeverReplayedOver and TestAFileCreatedAfterDiscoveryIsFormattedNextRun.
		if created := invocation.environmentValue("COHERE_TEST_CREATE_AFTER_DISCOVERY"); created != "" {
			text := "export const late: number = \"x\";\n"
			if given, set := invocation.lookupEnvironment("COHERE_TEST_CREATE_AFTER_DISCOVERY_TEXT"); set {
				text = given
			}
			if writeError := os.WriteFile(created, []byte(text), 0o644); writeError != nil {
				return runEnd{}, writeError
			}
		}
	} else if lintsWhole, formatsRoot := lintsWholeLocatedProject(
		invocation, given, commandLine.Args(), locateError, location,
	), formatsWholeLocatedRoot(
		invocation, given, commandLine.Args(), locateError, location, formats, choice,
	); lintsWhole || formatsRoot {
		// A narrowed run of a whole project judges its folders as discovery would (#zyq63kk), and so does one given
		// its root as its path, which is the bare run (#xd2q11d). One formatting the whole of a Go or Swift project
		// formats the root's other files with the format project discovery would add there (#gzngx0d).
		exitCode, reported, checkNarrowedProjectRootError := checkNarrowedProjectRoot(invocation, location,
			namedLintConfiguration, flags, given, flagValue, lintsWhole, formatsRoot)
		if checkNarrowedProjectRootError != nil {
			return runEnd{}, checkNarrowedProjectRootError
		}
		if reported {
			return runEnd{exitCode: exitCode, skipsRunCache: true}, nil
		}
	} else if len(commandLine.Args()) > 0 && lintsLocatedProject(invocation, given, locateError) {
		// Paths below the root: the folder check is skipped, and the summary names it (#xd2q11d).
		if noteFolderCheckSkippedError := noteFolderCheckSkipped(
			invocation,
			location,
		); noteFolderCheckSkippedError != nil {
			return runEnd{}, noteFolderCheckSkippedError
		}
	}

	if locateError == nil && location.Kind == projectKindSwiftPackage {
		// Through the run cache, which records a Swift verdict (see beginSwiftRunCache), as a Go run's exit goes.
		return runSwiftProject(invocation, location, given, flagValue, commandLine.Args())
	}
	if locateError == nil && location.Kind == projectKindGoModule {
		// Through the run cache, which records a Go verdict (see beginGoRunCache): a failing tree's exit is one, and
		// exiting around it would leave the run unrecorded and the last of its output in the tee's pipe.
		return runGoProject(invocation, location, given, flagValue, commandLine.Args())
	}
	if goOnlyError := refuseGoOnlySwitches(given, flagValue); goOnlyError != nil {
		return runEnd{}, goOnlyError
	}
	if noRulesLinkedError := refuseNoRulesLinked(registry.All()); noRulesLinkedError != nil {
		return runEnd{}, noRulesLinkedError
	}

	if *listRules {
		// Sorted so two binaries can be diffed directly. The registry's own order is the order rules
		// were added, which is meaningful to a reader and useless to `diff`.
		names := make([]string, 0, len(registry.All()))
		for _, registered := range registry.All() {
			names = append(names, registered.Name)
		}
		sort.Strings(names)
		for _, name := range names {
			fmt.Fprintln(invocation.streams.output, name)
		}
		// The provenance travels with the list rather than waiting behind `-version`.
		//
		// A development build implements whatever was on disk when it was compiled, which in a shared
		// worktree includes another author's uncommitted work. Three of us read a count off this
		// surface on one night and reported it as the repository's, and `-version` had been saying so
		// the whole time. A disclosure that has to be sought is a disclosure that will be skipped,
		// especially when the number it qualifies looks plausible, so the qualification has to travel
		// with the number a reader carries away rather than sitting one command to the side.
		//
		// It goes to stderr so the rule list on stdout stays diffable between two binaries.
		if provenance := invocation.provenance; provenance.IsDevelopment() {
			fmt.Fprintln(invocation.streams.errors, rulesProvenanceNote(provenance, len(names)))
		}
		return runEnd{}, nil
	}

	if *listRulesEnabled || *printConfiguration {
		// Resolution is per file, because an override can turn a rule off for one path and leave it
		// on everywhere else, so there is no single answer for the whole tree. The probe path names
		// which file the answer is about, and it defaults to a plain TypeScript source at the root
		// rather than to nothing: a caller who forgets to pass one gets the ordinary case rather
		// than an error, and a caller who wants the generated-file answer asks for it by name.
		//
		// A typed probe is resolved where it was typed. Left relative, the config reads it as relative
		// to its own directory, so asking about `Thing.ts` from `modules/tasks` answered for a file at
		// the root that does not exist.
		probePath := "index.ts"
		if arguments := commandLine.Args(); len(arguments) > 0 {
			probePath = location.placedUnderRoot(absoluteFrom(absoluteFrom(workingDirectory, *directory), arguments[0]))
		}
		lintConfigPath := location.LintConfigFileName
		projectDirectory := location.Root
		// Whether the probe is answered by a nested repository's own settings, whose `cohere` pin this run reports
		// rather than refuses, as its lint does (LoadNestedFor).
		nestedProbe := false
		// The run's own root when the probe is answered by a submodule's settings, as a run loads that submodule's.
		enclosingDirectory := ""
		if locateError != nil {
			if !given["lint-configuration"] {
				return runEnd{}, locateError
			}
			lintConfigPath = absoluteFrom(absoluteFrom(workingDirectory, *directory), *lintConfigFileName)
			projectDirectory = ""
		} else if !given["lint-configuration"] && filepath.IsAbs(probePath) {
			// A typed probe is answered by the settings that govern it: the Cohere.ts at the root of its own
			// repository, a submodule's when it sits in one (#r1wsj43). Its library is recognized beside that file
			// unless it is the project's own.
			probeSettings, governingSettingsFileError := governingSettingsFileFrom(
				location.Root,
				filepath.Dir(probePath),
			)
			if governingSettingsFileError != nil {
				return runEnd{}, governingSettingsFileError
			}
			if probeSettings != lintConfigPath {
				lintConfigPath, projectDirectory = probeSettings, ""
				nestedProbe, enclosingDirectory = true, location.Root
			}
		}
		// Zero config is asked of the file that answers, so a probe in a submodule that keeps no Cohere.ts is told its
		// sets are decided per file, as one in a project with none is.
		answering := location
		answering.LintConfigFileName = lintConfigPath
		answering.EnclosingRoot = enclosingDirectory
		if projectDirectory == "" {
			answering.Root = filepath.Dir(lintConfigPath)
		}
		if locateError == nil && usesDetectedSets(answering) {
			return runEnd{}, errorDetectedSetsPerFile
		}
		if refuseMissingNamedSettingsError := refuseMissingNamedSettings(
			lintConfigPath,
			given["lint-configuration"],
		); refuseMissingNamedSettingsError != nil {
			return runEnd{}, refuseMissingNamedSettingsError
		}
		lintConfiguration, excluded, loadForError := loadProbeSettings(invocation, location, lintConfigPath,
			projectDirectory, nestedProbe, probePath)
		if loadForError != nil || excluded {
			return runEnd{}, probeLoadError(lintConfigPath, loadForError)
		}
		resolved := lintConfiguration.Resolve(probePath)
		if resolved.Ignored {
			fmt.Fprintf(
				invocation.streams.errors,
				"note: %s is excluded by ignore pattern %q, so no rule applies to it\n",
				probePath,
				resolved.IgnoredBy,
			)
			return runEnd{}, nil
		}
		if *printConfiguration {
			return runEnd{}, writeResolvedConfiguration(
				invocation.streams.output,
				lintConfiguration,
				resolved,
				location,
				probePath,
			)
		}

		// Only rules the binary actually implements. A config key naming a rule this build does not
		// have resolves to a severity and still runs nothing, and printing it here would report a
		// rule as enabled that cannot fire. That gap is real rather than hypothetical: this config
		// carries several keys spelled for an older name, and they are exactly the rules whose
		// standing decision silently stopped applying.
		implemented := make(map[string]bool, len(registry.All()))
		for _, registered := range registry.All() {
			implemented[registered.Name] = true
		}

		type enabledRule struct {
			name     string
			severity string
		}
		var enabled []enabledRule
		unimplemented := 0
		for name, setting := range resolved.Rules {
			if setting.Severity == settings.SeverityOff {
				continue
			}
			if !implemented[name] {
				unimplemented++
				continue
			}
			enabled = append(enabled, enabledRule{name: name, severity: setting.Severity.String()})
		}
		sort.Slice(enabled, func(first, second int) bool { return enabled[first].name < enabled[second].name })
		for _, rule := range enabled {
			fmt.Fprintf(invocation.streams.output, "%s\t%s\n", rule.name, rule.severity)
		}

		fmt.Fprintf(invocation.streams.errors, "note: %d rules enabled for %s, of %d implemented by this binary\n",
			len(enabled), probePath, len(implemented))
		if unimplemented > 0 {
			fmt.Fprintf(invocation.streams.errors,
				"note: %d config keys name a rule this binary does not implement, so their setting applies to nothing\n",
				unimplemented)
		}
		return runEnd{}, nil
	}

	if *showVersion {
		// The full provenance rather than a bare number, because the number alone does not identify
		// what ran: the pinned typescript-go commit is most of the code in this binary and moves
		// independently of the version. A bug report that names all of it is reproducible.
		fmt.Fprintln(invocation.streams.output, versionReport(invocation))
		return runEnd{}, nil
	}

	if *cacheDump {
		if locateError != nil {
			return runEnd{}, locateError
		}
		return runEnd{}, dumpCacheTable(invocation, location)
	}

	// The format project at a root no TypeScript project holds is formatting and nothing else: there is no
	// program to type-check or lint, so whatever its parent was given, a bare run, `--fix` or `--no-fix`, it
	// formats alone, writing or not as the parent's run does. Discovery adds it only to a run that formats.
	duplicatesRequested := flagValue("duplicates") == "true"
	// The run in this process is the TypeScript pipeline's, or the format project's, which formats alone (#q5bqgkx).
	invocation.summary.Language = typeScriptSummaryLanguage
	if locateError == nil && location.Kind == projectKindFolder {
		*fixOnly = false
		*formatOnly = true
		*unusedReport, *unusedAll, *unusedDeep, duplicatesRequested = false, false, false, false
		invocation.summary.FormatProject = true
		invocation.summary.Language = formatSummaryLanguage
	}

	// A bare `cohere` runs the whole pipeline. The phase flags isolate one phase for someone
	// debugging it; they are not the default path, and nothing about running the tool with no
	// arguments should be a partial check.
	anyPhaseNamed := *typesOnly || *lintOnly || *fixOnly || *formatOnly
	runFix := *fixOnly || *formatOnly || !anyPhaseNamed
	runTypes := *typesOnly || !anyPhaseNamed
	runLint := *lintOnly || !anyPhaseNamed

	// `--unused` is the one phase a bare `cohere` does not run, and it is deliberately absent from
	// `anyPhaseNamed` above rather than folded into it.
	//
	// Two separate things follow from that, and both are the point. It does not run unless named, so
	// the gate people run constantly stays the correctness gate and nothing else. And naming it does
	// not narrow the run the way `--lint` does: `cohere --unused` still fixes, type-checks, and
	// lints, because unused leans on the type graph being sound and a narrowing flag would encourage
	// running it against a tree whose symbols do not resolve.
	//
	// The reason it is opt-in rather than merely quiet: this is a report someone asks for, not part
	// of the correctness gate. An export kept for an external consumer is unused and correct, so
	// there is no answer here a build can enforce, and a phase that cannot fail honestly should not
	// be in the path of a phase that can.
	runUnused := *unusedReport || *unusedAll || *unusedDeep

	// Carried to every bail site so an opt-in phase that was genuinely cut off reads differently
	// from one nobody asked for. Without it a bail prints "unused did not run (types bailed)" on
	// every ordinary run, which manufactures a gap out of a run where nothing was withheld.
	unusedRequest := requestedPhases{phaseUnused: runUnused}

	// `--explain` explains the file as it stands, so it writes nothing: it is a `--no-fix` run with an
	// explanation after it. It used to run the writing fix phase, so `cohere --explain SecretRow.tsx` in
	// ahra rewrote two other files, rebuilt the graph, and explained a tree that was no longer the one
	// asked about (#sm79kfv). Naming it with `--fix`, which only writes, is refused by name.
	if *explainFile != "" {
		if *fixOnly {
			return runEnd{}, fmt.Errorf(
				"--explain and --fix contradict each other: --explain reads the file as it stands and writes nothing, --fix only writes",
			)
		}
		*noFix = true
	}

	// `--no-format` leaves formatting out, so a flag that asks for formatting beside it is a contradiction.
	if *noFormat {
		for _, other := range []struct {
			named bool
			flag  string
		}{{*format, "--format"}, {*formatAll, "--format-all"}, {*formatOnly, "--format-only"}} {
			if other.named {
				return runEnd{}, fmt.Errorf(
					"--no-format and %s contradict each other: --no-format leaves formatting out, and %s asks for it",
					other.flag,
					other.flag,
				)
			}
		}
	}

	// `--format-only` is formatting and nothing else, so naming it beside a flag that asks for other work
	// is a contradiction, refused by name like `--fix --no-fix` rather than resolved one way silently.
	if *formatOnly {
		for _, other := range []struct {
			named bool
			flag  string
			asks  string
		}{
			{*fixOnly, "--fix", "applies lint fixes"},
			{*typesOnly, "--types", "runs the type check"},
			{*lintOnly, "--lint", "runs the lint rules"},
			{runUnused, "--unused", "runs the unused-code report"},
			{*explainFile != "", "--explain", "explains what the rules did"},
		} {
			if other.named {
				return runEnd{}, fmt.Errorf(
					"--format-only and %s contradict each other: --format-only runs formatting alone, and %s %s",
					other.flag,
					other.flag,
					other.asks,
				)
			}
		}
	}

	// `--no-fix` mutates nothing, which is what continuous integration needs and what anyone asking
	// "what would this change" needs. The fix phase still runs under it, in memory: every file a
	// writing run would rewrite is reported as a finding, so an unformatted file cannot pass a clean
	// run. Naming it with `--fix` is refused below.
	mutate := runFix && !*noFix
	if *noFix && *fixOnly {
		// Naming both is a contradiction the user should hear about rather than have silently
		// resolved, since one of the two was certainly not what they meant.
		return runEnd{}, fmt.Errorf(
			"--fix and --no-fix contradict each other: --fix runs only the mutating phase, --no-fix mutates nothing",
		)
	}

	backgroundContext := context.Background()

	// Everything from here checks a project, so standing outside one stops the run, naming where it
	// looked.
	if locateError != nil {
		return runEnd{}, locateError
	}

	if given["stdin-filepath"] {
		// One file, from stdin, to stdout: no other phase runs and no report is printed, because stdout
		// is the file's text. --fix is required rather than implied, so the command line says what the
		// output means.
		if !*fixOnly || *noFix || *typesOnly || *lintOnly || len(commandLine.Args()) > 0 {
			return runEnd{}, errorStdinNeedsFix
		}
		return runEnd{}, runStdin(invocation, backgroundContext, stdinRequest{
			Location:         location,
			WorkingDirectory: workingDirectory,
			FilePath:         *stdinFilePath,
			NoFormat:         *noFormat,
			MaximumPasses:    *maximumFixPasses,
			SingleThreaded:   *singleThreaded,
		}, invocation.streams.inputFile, invocation.streams.outputFile)
	}

	// The repository's own way of printing, from its settings, under whatever the command line named.
	block, readOutputBlockError := readOutputBlock(location.LintConfigFileName)
	if readOutputBlockError != nil {
		return runEnd{}, readOutputBlockError
	}
	if block.Phases != nil && !given["phases"] {
		invocation.output.Phases = *block.Phases
	}

	// The run cache: a bare run whose every input is unchanged replays its recorded report here and
	// ends, before the graph is built. Otherwise this starts recording. See run_cache.go.
	runCacheInputs, replay := beginRunCache(invocation, location)
	if replay.replayed {
		return runEnd{exitCode: replay.exitCode, skipsRunCache: true}, nil
	}
	// After the replay check, so a replay pays nothing for the scan, whose listings are this run's inputs.
	if checkNestedPlainFolderSettingsError := checkNestedPlainFolderSettings(
		invocation,
		location,
	); checkNestedPlainFolderSettingsError != nil {
		return runEnd{}, checkNestedPlainFolderSettingsError
	}

	// The formatter, built here rather than in the fix phase, so a bare run can start the format walk now,
	// beside the graph build, instead of after it: the walk reads only the disk, and on ahra it was about
	// 100ms between the graph and the fix phase on a cold run (#679s763). A formatter that cannot load is
	// reported where it always was. See startFormatWalkAhead.
	var formatter fileFormatter
	var formatterError error
	if runFix {
		formatter, formatterError = configuredFormatter(
			workingDirectory,
			!*noFormat && (*explainFile == "" || *format || *formatAll),
		)
	}
	// And the repository the run may write: the project's, or, for a run started inside a library that is a
	// repository of its own (libraries/structure in ahra), that library's. Writes stay inside one
	// repository (@system_cohere, 2026-10-03), so the run there formats and fixes the library, and its
	// check still reads the whole program. See nested_repository.go. Computed once, here, since the format
	// walk ahead and the early format pass read the tree it names before the fix phase does.
	repositoryRoot := runWriteRepositoryRoot(invocation, location)
	if formatter != nil && len(commandLine.Args()) == 0 {
		// Walked from discovery's listings where it has them (#g3046x5), when discovery ran.
		var listing gitignore.Listing
		if invocation.discoveredListings != nil {
			listing = invocation.discoveredListings.Listing
		}
		startFormatWalkAhead(invocation, formatter, repositoryRoot, listing)
	}

	// The format transform's findings about format-ignore directives, gathered for the fix phase to report, and on a
	// run that writes, taken out where they cover a node the formatter prints the same.
	invocation.formatIgnores = newFormatIgnores(mutate)

	// A bare run's format pass begins now, on the cores the graph build leaves idle, rather than with the walk
	// (#g3046x5). Only the default scope, the one a bare run takes below. See earlyFormat.
	var early *earlyFormat
	if formatter != nil && len(commandLine.Args()) == 0 && runFix && !*formatAll && !*formatOnly &&
		*explainFile == "" && parallelFormatWorkers() != 0 {
		earlyRecord := formatRecordOff(invocation, "the cache is off (--no-cache)")
		if !invocation.cacheOff {
			earlyRecord = loadFormatRecord(invocation, repositoryRoot)
		}
		early = startEarlyFormat(invocation, formatter, earlyRecord, repositoryRoot, *maximumFixPasses, mutate)
	}

	// What this run leaves to nearer projects, when it is one project of several (see ownership.go).
	yield, yieldError := invocation.yield()
	if yieldError != nil {
		return runEnd{}, yieldError
	}

	// Under --timing the build says what it was made of, not only how long it took (#cazsft3).
	var graphTiming *program.GraphTiming
	if *showTiming {
		graphTiming = &program.GraphTiming{}
	}
	// `--format-only` builds no graph (#m0dktbn). Formatting reads the disk, never the program: its scope is
	// the format walk, it asks no rule for a fix, and no type check or lint runs, so the build was about
	// 250ms of every commit gate spent on a program nothing read. Without it graph stays nil and the
	// project files empty, and every use below is on a path `--format-only` does not take.
	var graph *program.Graph
	var buildDuration time.Duration
	var contentPackOpened time.Duration
	// Read beside the build rather than after it, when the config needs nothing from the program. See
	// lintConfigAhead.
	var lintAhead *lintConfigAhead
	if *formatOnly {
		// The run cache records a run only once its inputs are declared. The format walk declares its own
		// (declareFormatWalk), settings chain included, so there is nothing else to name: the run reads no
		// tsconfig and no lint config.
		declareRunCacheInputs(invocation)
	} else {
		if runFix || runLint {
			lintAhead = startLintConfigAhead(invocation, location)
		}
		buildStart := time.Now()
		contentPack := openContentPack(invocation, location.Root)
		contentPackOpened = time.Since(buildStart)
		built, buildError := program.Build(program.Options{
			ConfigurationFileName: location.ConfigurationFileName,
			FallbackModules:       cohereFallbackModules(),
			CurrentDirectory:      location.Root,
			SingleThreaded:        *singleThreaded,
			Checkers:              testCheckerCount(invocation),
			Inputs:                runCacheInputs,
			ContentPack:           contentPack,
			CheckedStats:          invocation.runCacheCheckStats,
			Timing:                graphTiming,
			Yielded:               yield.yieldedFiles(),
			Listings:              invocation.discoveredListings,
		})
		if buildError != nil {
			// A program that fails to build is a loud failure and never an empty result. An empty file list
			// is indistinguishable from a clean tree, and that confusion is what let the gate this replaces
			// print green over zero files for days.
			return runEnd{}, fmt.Errorf("building the type graph: %w", buildError)
		}
		if built.EmptyProject() {
			if emptyProjectError := checkEmptyProject(invocation, location); emptyProjectError != nil {
				return runEnd{}, fmt.Errorf("building the type graph: %w", emptyProjectError)
			}
		}
		graph = built
		buildDuration = time.Since(buildStart)
		if early != nil {
			early.programs.offer(graph)
		}
		// A test instrument: every file walked on a checker other than its own. See program.walkQueue.
		graph.WalkOnForeignCheckers = invocation.environmentValue("COHERE_TEST_FOREIGN_CHECKERS") != ""

		// The checkers are created now, alongside the work before the walk, rather than by the walk's first
		// lookup: 74 to 95ms on ahra that otherwise sits on the path to the first worker (#zqsdzbq, lever B).
		// Upstream's pool creates them once, whoever asks first, so the walk and the types check just find
		// them. Any phase that runs reads them.
		if projectFiles := graph.ProjectFiles(); len(projectFiles) > 0 && (runFix || runTypes || runLint) {
			// Weakly, so one that starts only after the run let go of the program finds it gone and never keeps it.
			go func(warmed weak.Pointer[compiler.Program]) {
				if built := warmed.Value(); built != nil {
					_, release := built.GetTypeCheckerForFile(backgroundContext, projectFiles[0])
					release()
				}
			}(weak.Make(graph.Program))
		}

		// The build saw every file the compiler read. The lint config is read by the command, not the
		// compiler, so it is named here, with every file it extends: a base edited alone changes what runs.
		declareLintConfigInputs(invocation, location.LintConfigFileName, location.Root)
		declareRunCacheInputs(invocation, location.ConfigurationFileName)
	}

	var projectFiles []*ast.SourceFile
	if graph != nil {
		projectFiles = graph.ProjectFiles()
	}
	wholeProgramCount := len(projectFiles)

	// A named path narrows every phase below, because this slice is what they are handed. The type
	// graph is untouched: it still holds the whole program, so a rule that reads a declaration out
	// of a file nobody named still finds it. Only the walk list shrinks.
	//
	// Before this, a positional path was parsed and discarded. `cohere --lint OneFile.ts` took
	// 3.042s and printed 5,201 findings; the whole tree took 3.003s and printed 5,201. Same cost,
	// same output, and nothing in either run said the argument had been ignored.
	lintScope := formatScope{Everything: true}

	// What this run may write, which is a different set from what it checks and is decided once,
	// here, from what the caller stated. Nothing below widens it.
	//
	// The checked set grows on purpose: a named file's importers are checked because its exported
	// types reach them, and past the closure limit the whole tree is. Both are about seeing more.
	// Writing used to ride along with them, so `cohere --fix app` in www-phi-health fell back to the
	// whole tree and rewrote 15 files in libraries/structure and 2 in its nested nexus, none of them
	// named. A caller who names paths has said which files the run is about, and a fixable finding
	// outside them is reported, not repaired. With nothing named the whole project is the caller's.
	writeScope := formatScope{Everything: true}

	if len(commandLine.Args()) > 0 && !*listRules && !*listRulesEnabled {
		scope, namedPathsScopeError := namedPathsScope(location, commandLine.Args())
		if namedPathsScopeError != nil {
			return runEnd{}, namedPathsScopeError
		}
		writeScope = scope
		if graph != nil {
			lintScope, projectFiles = narrowToClosure(invocation, graph, scope, projectFiles)
		}
	} else if graph != nil {
		lintScope, projectFiles = narrowToStartingRepository(invocation, location.Root, repositoryRoot, projectFiles)
	}

	switch {
	case graph == nil:
		printInvocation(invocation, accountOutput(invocation, invocation.streams.output),
			"graph not built: --format-only reads the disk, not the program\n")
	case lintScope.Everything:
		printInvocation(invocation, accountOutput(invocation, invocation.streams.output),
			"graph built in %s: %d files in the program, %d of them ours\n",
			round(buildDuration), len(graph.SourceFiles()), wholeProgramCount,
		)
	default:
		// Both numbers, because a reader who sees only the narrowed count cannot tell a scoped run
		// from a tree that shrank, and those want opposite reactions.
		// The scope's own count is the paths it enumerated, which is not the number checked: a named
		// directory holds markdown and data files the program never contained. Reporting the walked
		// count beside the enumerated one made `58 in scope (2685 named paths)`, two true numbers
		// that read as a contradiction. The enumerated count is dropped and the description says
		// what was asked for instead.
		// The dependent count is named rather than folded into the total, because a reader who asked
		// for one file and sees eleven checked should be told why without having to know that this
		// binary walks imports at all.
		if lintScope.DependentCount > 0 {
			printInvocation(invocation, accountOutput(invocation, invocation.streams.output),
				"graph built in %s: %d files in the program, %d of them ours, %d in scope (%s plus %d that import it)\n",
				round(buildDuration), len(graph.SourceFiles()), wholeProgramCount,
				len(projectFiles), lintScope.RequestDescription, lintScope.DependentCount,
			)
		} else {
			printInvocation(invocation, accountOutput(invocation, invocation.streams.output),
				"graph built in %s: %d files in the program, %d of them ours, %d in scope (%s)\n",
				round(buildDuration), len(graph.SourceFiles()), wholeProgramCount,
				len(projectFiles), lintScope.RequestDescription,
			)
		}
	}

	// A file the tsconfig includes and a nearer one owns is that one's run's to report, so this one's count
	// says where the rest went (see ownership.go).
	if graph != nil && graph.YieldedFiles > 0 {
		printInvocation(
			invocation,
			accountOutput(invocation, invocation.streams.output),
			"left %d files the tsconfig includes to the nearer tsconfigs that own them, whose runs check them\n",
			graph.YieldedFiles,
		)
	}

	// The graph's line is out before the fix phase's wait.
	streams.Show(invocation.streams.output)

	if graphTiming != nil && graph != nil {
		printGraphTiming(invocation.streams.output, graphTiming, buildDuration, contentPackOpened, graph.Workers())
	}

	findings := 0
	// What the footer says, filled in as the phases finish. Checked is what a phase examined, so it starts at none:
	// the type check sets it to the files it reports on (finishScopedTypeCheck), and lint replaces the counts with
	// its own (#1hva1ya). Whether that is nothing is decided once they are done (settleNothingChecked).
	invocation.summary.FilesInScope, invocation.summary.FilesChecked = len(projectFiles), 0

	// A generated file the program asks for and nobody has generated yet (#wxsqavy) leads the output, and
	// while one is missing every lint fix is held (#46ern7e): a rule reads the names that file declares as
	// unresolved, and on a fresh Next clone one renamed PageProps to PageProperties in 39 files. Any other
	// input the program could not load, a package, a types entry or a source file, holds them the same way
	// (#4jxsbzr). Formatting reads no names, so it still runs. See missing_generated.go.
	var missingInputs []program.MissingInput
	if graph != nil {
		missingInputs = graph.MissingInputs(generatedOutputUnder(location.Root))
	}
	printMissingInputs(invocation, missingInputs)
	invocation.summary.Gaps.MissingGenerated = missingGeneratedTargets(missingInputs, location.Root)
	invocation.summary.Gaps.FormattingNotChecked = !runFix
	report := &pipelineReport{
		invocation:     invocation,
		graph:          buildDuration,
		processStart:   invocation.started,
		filesInScope:   len(projectFiles),
		filesInProgram: wholeProgramCount,
		graphSkipped:   graph == nil,
		rootNote:       location.rootNote(),
		cacheOff:       invocation.cacheOff,
	}

	// Phase 2: fix and format. Mutation runs before anything reports, so every phase downstream sees
	// the repaired tree rather than findings a fixer would have silently repaired.
	//
	// The lint config is loaded here because fixing needs to know which rules apply to which files,
	// and loading it once serves both this phase and lint below.
	var lintConfiguration *settings.Configuration
	// The settings files with rules their projects no longer have to set, for the fix phase to mend.
	var restated []restatedSettings

	// The fix phase's walk, kept when it is still valid for the lint phase to reuse.
	//
	// Nil means lint must walk for itself: either the fix phase did not run, or it rewrote a file and
	// the graph was rebuilt underneath these diagnostics. Both cases are the same instruction, which
	// is why one nil check covers them.
	var reusableWalk *program.Result
	// walkStands is why that walk is lint's to reuse, as the run says it.
	walkStands := "nothing was rewritten"
	// The repairs the fix phase held, for the lint phase to say beside their findings.
	var repairsHeld heldRepairs
	// The type check the fix phase made over its fixes, for the types phase to read. See typeGuard.
	var guard *typeGuard

	// `--format-only` proposes no fixes, so it reads no rules and its verdict cannot hang on their config.
	if (runFix && !*formatOnly) || runLint {
		loaded, configureLintError := configureLint(invocation, graph, location, lintAhead)
		if configureLintError != nil {
			return runEnd{}, configureLintError
		}
		lintConfiguration = loaded
		found, restatedSettingsError := restatedSettingsOf(lintConfiguration, yield, writeScope, lintScope,
			repositoryRoot)
		if restatedSettingsError != nil {
			return runEnd{}, restatedSettingsError
		}
		restated = found
		// What a library's run leaves of the test material rule, for the summary's gaps.
		invocation.testSupportFilesNotJudged = testSupportFilesNotJudged(lintConfiguration)
		writeSetsLine(accountOutput(invocation, invocation.streams.output), lintConfiguration)
		// What release judged each nested repository whose own pin names another: its pin never refuses the run.
		invocation.summary.NestedPins = nestedPinsOf(lintConfiguration, runningRelease(invocation))
		noteUntracedWorkers(invocation, lintConfiguration)
		noteKnownBuilds(invocation, lintConfiguration)
		// The run cache's second layer, attached once the config is known and before anything walks.
		attachFindingsCache(invocation, graph, location)
	}
	// A run the run cache does not record still replays and records the types section. See programCaches.
	if runTypes {
		attachTypesCache(invocation, graph, location)
	}

	// The types phase's checking is done inside the fix phase's walk: each worker checks every file its checkers
	// report before any rule of its runs, so what a rule asks a checker can never reach the verdict (#hd4yar8), and
	// the check and the walk never fight over a checker (#679s763). With the types section, only the files whose
	// shape moved are checked there, and the rest replay. Its result is used only if the walk leaves this graph in
	// place. See program.FusedCheck.
	if runTypes && runFix && !*formatOnly && len(projectFiles) > 0 {
		fuseTypeCheck(invocation, graph)
	}

	switch {
	case !runFix:
		report.record(phaseFix, outcomeSkipped, 0, "not requested")
	default:
		// Under `--no-fix` everything below runs exactly as it does for a writing run, scope and
		// formatter included, and only the write is withheld: see applyProposedFixes. It used to skip
		// the phase, and a tree with an unformatted file printed `lint: 0 findings` over it on every
		// clean run, with `fix skipped (--no-fix)` the only word on the phase that would have seen it.
		//
		// Built before the scope rather than after it, so a formatter that cannot load its bundles stops
		// the run here with a reason rather than degrading into the nil that means nobody asked for one,
		// and so the scope can know whether there is anything to format at all.
		//
		// `--format-all` asks for formatting by naming its scope, so it turns the formatter on. Alone it
		// used to configure none: `cohere --format-all` formatted nothing, and `cohere --no-fix
		// --format-all` checked nothing, each printing a clean run.
		//
		// A run formats by default (Kirk's ruling, 2026-10-04: "running cohere should type check lint fix
		// format all in one call"), unless --no-format leaves it out or the run is --explain, which explains
		// the rules on one file and writes nothing.
		if formatterError != nil {
			return runEnd{}, formatterError
		}
		invocation.summary.Gaps.FormattingNotChecked = formatter == nil
		var formatLeftOut string
		if formatter == nil && *noFormat {
			formatLeftOut = "formatting left out (--no-format)"
		}

		// The format record: which bytes cohere has already seen formatted. Every formatting run adds to
		// it, and the default scope is read from it. See format_record.go.
		var record *formatRecord
		switch {
		case early != nil:
			record = early.record
		case formatter != nil && invocation.cacheOff:
			record = formatRecordOff(invocation, "the cache is off (--no-cache)")
		case formatter != nil:
			// The record lives with the repository the run writes, because saving it prunes every entry
			// outside the universe it was saved with: a run inside a library keeping ahra's record would
			// drop all of ahra's entries.
			record = loadFormatRecord(invocation, repositoryRoot)
		}
		// Every file the default scope was drawn from, so the record can drop entries outside it. Nil for a
		// narrower scope, which says nothing about the files it did not look at.
		var recordUniverse []string

		// The format phase gets its own universe, and this is where the two narrowings part.
		//
		// A proposed fix comes from a rule that ran over the program, so its candidate must be in the
		// program. A format candidate comes from the disk, and intersecting it with the type graph is
		// what made css, markdown, json and yaml invisible: a tsconfig enumerates TypeScript by
		// construction. Formatting is the only phase whose subject is not the program.
		var scope formatScope
		// Drawn on the main goroutine, but not always before the walk. A bare run's default scope is the early
		// pass's, which is ready only once that pass has enumerated the whole format universe, and on a cold run
		// that came 36 to 51ms after the graph, with the walk waiting on it at 6 to 9 busy cores (#g3046x5). The
		// walk needs neither the scope nor that enumeration, so with an early pass the fix phase draws the scope
		// after its walk, through formatPlan. Every other scope is drawn here, as it always was.
		scopeDrawn := false
		drawScope := func() {
			if scopeDrawn {
				return
			}
			scopeDrawn = true
			switch {
			case formatter == nil && writeScope.Everything:
				// Nothing will be formatted, so there is nothing to find. This used to ask git what changed on
				// every bare run, which was about half of a cached replay, and every file it found then reported
				// as not formatted because nobody asked: a cost and a count that were both about nothing.
				description := "nothing, since formatting was not requested"
				if formatLeftOut != "" {
					description = "nothing: " + formatLeftOut
				}
				scope = formatScope{index: map[string]struct{}{}, Description: description}

			case formatter == nil:
				// No formatter, and paths were named. The scope keeps its type-graph narrowing so the fix
				// phase's own reporting is unchanged.
				//
				// Narrowed against the whole program rather than against the named scope, because the format
				// phase has its own universe: reporting the intersection with the scope instead made `7 changed
				// files, 0 of them in the program` on a tree where three of them were.
				wholeProgram := graph.ProjectFiles()
				inProgram := make(map[string]struct{}, len(wholeProgram))
				for _, sourceFile := range wholeProgram {
					// Cleaned to the form the named paths have, which on Windows is the `\` the compiler's
					// names do not use.
					inProgram[filepath.Clean(sourceFile.FileName().AsString())] = struct{}{}
				}
				scope = writeScope.narrowTo(inProgram)

			case !writeScope.Everything && len(writeScope.FileNames) == 0:
				// Named paths that hold no file, so the walk cannot affect the outcome. The scope already names
				// where it looked, which is the honest thing to print here.
				scope = writeScope

			case !writeScope.Everything || *formatAll:
				// A caller who named paths has already said which files this run is about, and formatting
				// files they did not name would be a surprise in the one mode where they were explicit. It reads
				// the write scope and not the check scope: the check scope becomes the whole tree past the
				// closure limit, and keying on it sent a named run down to the default below, formatting every
				// changed file in every submodule. It also comes before `--format-all`, because with paths
				// stated, all of them is all of the stated paths.
				//
				// `--format-all` alone is the whole walk, asked for by name.
				//
				// The enumeration walks the tree through ignore layers, which are inputs the run cache does not
				// observe. Declining here costs a miss in this configuration and never a stale hit.
				scope = wholeTreeScope()
				if !writeScope.Everything {
					scope = writeScope
				}
				declineRunCache(invocation, "a formatter enumerated the tree")
				enumeration, enumerateError := enumerateFormatTree(invocation, formatter, repositoryRoot)
				if enumerateError != nil {
					// A failed walk withholds formatting and says why, rather than falling back to a universe
					// that would format the wrong set. Fixing still runs.
					scope = formatScope{
						Description: fmt.Sprintf("nothing (could not enumerate the tree: %v)", enumerateError),
						failure:     enumerateError,
					}
				} else {
					scope = scope.narrowToEnumeration(enumeration)
				}

			default:
				// What changed since cohere last looked: every file the formatter handles, here and in each
				// declared submodule, whose bytes are not on record as formatted. Measured on ahra's 3,084
				// formattable files, the native printers format the whole tree in about 10 seconds, which the
				// first run with no record pays once; every run after formats what was edited.
				//
				// The walk declares what it read, so a run that only checks can be replayed (#13a63n3). The scope it
				// draws also reads the format record, which changes nothing a replay could print wrongly: an entry is
				// a proof that bytes are already formatted, so the record decides how much is formatted again, never
				// what would change.
				if early != nil {
					scope, recordUniverse = early.formatScopeOf()
				} else {
					scope, recordUniverse = unformattedScope(invocation, formatter, record, repositoryRoot)
				}
			}

			// The Adamic `.a` files the program holds join the format scope now that there is a program to ask
			// (#6mhafvb). The walk held every `.a` back, since one could as well be a static library, and the early
			// pass never saw one. A held `.a` git ignores is checked and not formatted, and the run says so. A nested
			// repository's drift check has no program to ask, so it reads none of a library's `.a` files: their
			// drift is the library's own run to find, not this one's.
			if formatter != nil {
				held := adamicHeld(graph)
				if graph == nil && len(scope.adamic) > 0 {
					// The tsconfig is an input this run declared it never reads, so it is not replayed.
					declineRunCache(invocation, "the tsconfig says which .a files are source")
					included, includedError := adamicIncluded(location.ConfigurationFileName)
					if includedError != nil {
						// Said rather than swallowed: the `.a` files stay out of the scope, and the reason is the
						// run's.
						fmt.Fprintf(
							invocation.streams.errors,
							"⚠ the Adamic .a files were not formatted: reading the tsconfig to see which are source: %v\n",
							includedError,
						)
					}
					held = included
				}
				var claimedAdamic []string
				scope, claimedAdamic = scope.claimAdamic(held)
				if recordUniverse != nil {
					recordUniverse = slices.Concat(recordUniverse, claimedAdamic)
				}
				// The program's files under testdata join as the walk would have offered them, had it entered testdata.
				var joinedFixtures []string
				scope, joinedFixtures = joinFixtures(invocation, scope, formatter, location, graph)
				invocation.summary.FormatJoinedFromTestdata = scope.fixturesJoined
				if recordUniverse != nil {
					recordUniverse = slices.Concat(recordUniverse, joinedFixtures)
				}
				invocation.summary.Gaps.AdamicIgnored = reportIgnoredAdamic(
					invocation.streams.errors,
					repositoryRoot,
					held,
				)
				showWarning(invocation)
			}
		}
		if early == nil {
			drawScope()
		}

		// The submodules this repository declares are formatted as its own files are (#s1jv8bs): on a run that
		// writes nothing each file formatting would rewrite is a finding here, so a library's drift fails the
		// project's check. Only on a whole-tree run with a formatter, since a run that named paths has said which
		// files it is about. A run that writes nothing starts it here, beside the fix phase, and joins it below;
		// one that writes runs it once the fix phase has written (see startNestedCheck).
		nestedPass := formatter != nil && writeScope.Everything
		var nestedCheck <-chan nestedCheckResult
		if !mutate && nestedPass {
			nestedCheck = startNestedCheck(invocation, formatter, repositoryRoot, *formatAll, nil)
		}

		// `--format-only` asks no rule for a fix: no program files to walk, no rules to walk them with, so the
		// fix phase's candidates are the format scope's and nothing else.
		fixFiles, fixRules := projectFiles, registry.All()
		if *formatOnly {
			fixFiles, fixRules = nil, nil
		}
		// Held, as `--format-only` holds them, while an input the program was told to load is missing. See
		// above.
		fixesHeld := !*formatOnly && len(missingInputs) > 0
		if fixesHeld {
			fixFiles, fixRules = nil, nil
			invocation.summary.Gaps.Held = &heldGap{Files: len(projectFiles), By: heldBy(missingInputs, location.Root)}
		}

		writeRoot := fixWriteRoot(invocation, location.Root, mutate)
		fixStart := time.Now()
		formatting := newFormatClock()
		if early != nil {
			formatting = early.formatting
		}
		formatPlan := func() (edit.Transform, []string) {
			drawScope()
			judged := record.observe(
				invocation.formatIgnores.judging(savedDuringFormat(invocation, formatTransform(formatter)), formatter),
				optionsFingerprintOf(formatter),
				invocation.formatIgnores,
			)
			return formatting.timing(scopedTransform(judged, scope)), scope.formatCandidates()
		}
		// The files the runtimes will lint and type-check, where the repairs they may judge otherwise are asked of
		// them, read only when the fix walk proposes one. See runtimeFixHoldBeforeFix.
		runtimeHoldOver := func(over *program.Graph) func() (runtimeFixHold, error) {
			return func() (runtimeFixHold, error) {
				return runtimeFixHoldBeforeFix(invocation, location, over, lintConfiguration, runTypes || runLint)
			}
		}
		// The program over the fixes, checked before any is written. See typeGuard.
		rebuild := func(overlay map[string]string) (*program.Graph, time.Duration, error) {
			return rebuildGraph(invocation, location.ConfigurationFileName, location.Root, *singleThreaded,
				lintConfiguration, yield.yieldedFiles(), overlay, runCacheInputs)
		}
		guardOf := func(over *program.Graph) *typeGuard {
			return newTypeGuard(invocation, backgroundContext, location, over, rebuild)
		}
		rebuilding := programRebuild{
			invocation: invocation, build: rebuild, everything: lintScope.Everything, guardOf: guardOf,
		}
		outcome, fixed, applyProposedFixesError := settleFixes(
			fixedProgram{graph: graph, files: projectFiles, guard: guardOf(graph)},
			mutate,
			func(over fixedProgram, round int) (fixOutcome, error) {
				files, plan, speculated := fixFiles, formatPlan, early
				if round > 1 {
					// The first round formatted every candidate, so a later one formats only what it fixes.
					transform, _ := formatPlan()
					files, speculated = over.toWalk(), nil
					plan = func() (edit.Transform, []string) { return transform, nil }
				}
				return applyProposedFixes(
					invocation,
					backgroundContext, over.graph, files, fixRules,
					plan,
					writeScope,
					repositoryRoot, writeRoot,
					*maximumFixPasses,
					mutate,
					speculated,
					runtimeHoldOver(over.graph),
					over.guard,
					restated,
				)
			},
			func(over fixedProgram, written int) (fixedProgram, error) {
				next, rebuildError := rebuilding.next(over, written)
				if rebuildError != nil {
					return next, rebuildError
				}
				if runTypes && !next.guard.stands() {
					fuseTypeCheck(invocation, next.graph)
				}
				// The run's own hold on the program before goes with it, and with it that program's files.
				graph, projectFiles, fixFiles = next.graph, next.files, nil
				return next, nil
			},
		)
		graph, projectFiles, guard = fixed.graph, fixed.files, fixed.guard
		heldRepairs, lineEndings := outcome.held, outcome.lineEndings
		invocation.fixCrashes = outcome.crashes
		// Lint names its own, which are these where it reuses this walk. A run that only fixes has no other to name.
		nameStoppedRules(invocation, accountOutput(invocation, invocation.streams.output), outcome.walk.Coverage)
		fixDuration := time.Since(fixStart)
		repairsHeld = heldRepairsOf(heldRepairs)
		// What the fix phase held; the lint phase, when it runs, counts the findings it says it beside instead.
		invocation.summary.RepairsHeld = len(heldRepairs)
		// With no formatter the transform only declines each file, which is not formatting.
		if formatter != nil {
			invocation.summary.Formatting = formatting.Total()
		}
		if applyProposedFixesError != nil {
			// The bail condition here is a failure to produce valid output, never a finding. A fixer
			// that cannot write a parseable file means the edit was malformed and everything after it
			// is meaningless, so the pipeline stops and says which phases never ran.
			outcome.reportStopped(invocation, writeScope, location.Root, mutate)
			report.record(phaseFix, outcomeRan, fixDuration, "")
			report.markRemainingNotReachedFor(phaseFix, applyProposedFixesError.Error(), unusedRequest)
			writeRunEnd(invocation, report, invocation.streams.output)
			return runEnd{}, fmt.Errorf("fix: %w", applyProposedFixesError)
		}
		fixSummary := outcome.report(invocation, writeScope, mutate)
		// True of the tree and actionable, so a replay keeps it, but it says which run produced it.
		printProvenance(invocation, accountOutput(invocation, invocation.streams.output), "%v\n", fixSummary)
		for _, refusal := range fixSummary.Refusals() {
			printProvenance(invocation, accountOutput(invocation, invocation.streams.output), "%s\n", "  "+refusal)
		}
		// The files the fix phase rewrote, above the findings, and those it would have and did not.
		recordFixedFiles(invocation, fixSummary, location.Root, mutate)
		findings += reportLeftAsSaved(invocation, invocation.streams.output, fixSummary.LeftAsSaved)
		findings += guard.reportHeld(invocation.streams.output, heldRepairs, lintConfiguration, runLint)
		// The fix phase's line is out before the format record's write.
		streams.Show(invocation.streams.output)

		// The files a run that writes changed: the fix phase's, and the nested repositories' it formats once the fix
		// phase is done, inside the run's root as the fix phase writes.
		filesChanged := fixSummary.FilesChanged
		// writtenSince is those graph, the program of the last round of fixes, doesn't have.
		writtenSince := outcome.writtenLast
		if mutate && nestedPass {
			nestedStart := time.Now()
			nestedFindings, nestedWritten := takeNestedCheck(
				invocation,
				<-startNestedCheck(invocation, formatter, repositoryRoot, *formatAll, &writeRoot),
				location.Root,
				nil,
			)
			findings += nestedFindings
			fixDuration += time.Since(nestedStart)
			filesChanged += nestedWritten
			writtenSince += nestedWritten
			streams.Show(invocation.streams.output)
		}

		// Not writing the record costs the next run a format of files already formatted, never a skip,
		// so it is a note rather than a failure.
		if saveError := record.save(recordUniverse); saveError != nil {
			fmt.Fprintf(
				accountOutput(invocation, invocation.streams.errors),
				"note: the format record could not be written: %v\n",
				firstLine(saveError.Error()),
			)
			showWarning(invocation)
		}

		// A run that rewrote files must not be replayed. The run cache stats inputs when it records, which
		// is after the rewrite, so the manifest would match the fixed tree and the next run would replay
		// "files rewritten" over a tree it never touched.
		if mutate && filesChanged > 0 {
			declineRunCache(invocation, "the fix phase rewrote files")
		}

		// The scope is stated on every run rather than inferred from a file count. Named paths, the whole
		// tree, and what is not on record as formatted are three different answers to "what was
		// formatted", and a reader cannot tell which one they got from a number alone. It describes the run
		// that drew the scope, record included, so a replay says which run that was.
		printProvenance(
			invocation,
			accountOutput(invocation, invocation.streams.output),
			"format scope: %s\n",
			scope.Description,
		)
		// And its scope before the nested repositories' wait.
		streams.Show(invocation.streams.output)

		// A run whose verdict is formatting alone counts every file it could not read: an empty scope from
		// a failed walk, or a file the formatter declined because it does not parse, or broke on, would
		// otherwise read as a clean tree. Other runs leave those that do not parse to the phases that report them, and
		// say the ones the formatter broke on (reportFormatFailures).
		if *formatOnly {
			findings += reportFormatOnly(invocation, invocation.streams.output, fixSummary, scope, recordUniverse)
		} else {
			findings += reportFormatFailures(invocation, invocation.streams.output, fixSummary, formatter)
		}
		// Each format-ignore directive without a reason, or over a node the formatter prints the same, is a finding on
		// every run that formats, a run that writes included: it removed the second kind, and the first has no fix.
		findings += invocation.formatIgnores.report(invocation, invocation.streams.output)
		if mutate {
			report.record(phaseFix, outcomeRan, fixDuration, "")
		} else {
			// Each file a writing run would change is a finding, and the count joins the verdict: a
			// `--no-fix` run over a tree `--fix` would rewrite is not clean.
			printWouldChange(invocation, invocation.streams.output, fixSummary.ChangedFiles, lineEndings)
			findings += len(fixSummary.ChangedFiles)
			invocation.summary.WouldChange += len(fixSummary.ChangedFiles)
			invocation.summary.WouldChangeConsidered += fixSummary.FilesConsidered

			// The nested check started beside the fix phase. What it adds to the phase is only the wait
			// past the fix phase's own end.
			if nestedCheck != nil {
				waitStart := time.Now()
				answer := <-nestedCheck
				fixDuration += time.Since(waitStart)
				reported := make(map[string]bool, len(fixSummary.ChangedFiles))
				for _, file := range fixSummary.ChangedFiles {
					reported[filepath.Clean(file.FileName)] = true
				}
				nestedFindings, _ := takeNestedCheck(invocation, answer, location.Root, reported)
				findings += nestedFindings
			}
			report.recordChecked(phaseFix, fixDuration, len(fixSummary.ChangedFiles))
		}
		switch {
		case *formatOnly:
			report.narrow(phaseFix, "formatting only, no fixes proposed")
		case fixesHeld && generatedMissing(missingInputs):
			report.narrow(phaseFix, "formatting only, fixes held while a generated file is missing")
		case fixesHeld:
			report.narrow(phaseFix, "formatting only, fixes held while an input did not load")
		case formatLeftOut != "":
			report.narrow(phaseFix, formatLeftOut)
		}

		// Files were rewritten, so the graph built from the old bytes no longer describes the tree.
		// Every phase after this must read the new text or it reports findings against source that no
		// longer exists, which is the same stale-read corruption the fix pass refuses internally,
		// one level up. The guard lets go of that graph too, on a run where it then held every fix.
		walkedGraph := graph
		if (mutate && writtenSince > 0 || graph.IsLetGo()) &&
			(runTypes || runLint || runUnused || duplicatesRequested) {
			rebuilt, rebuildGraphError := rebuilding.after(fixed, writtenSince-outcome.writtenLast, filesChanged)
			if rebuildGraphError != nil {
				report.markRemainingNotReachedFor(
					phaseFix,
					fmt.Sprintf("the graph could not be rebuilt after fixing: %v", rebuildGraphError),
					unusedRequest,
				)
				writeRunEnd(invocation, report, invocation.streams.output)
				return runEnd{}, fmt.Errorf("rebuilding the type graph after fixing: %w", rebuildGraphError)
			}
			// The rebuilt graph is checked in the types phase below, before any rule asks it anything.
			graph, projectFiles, guard = rebuilt.graph, rebuilt.files, rebuilt.guard
			// The rebuild's line is out before the types phase's wait.
			streams.Show(invocation.streams.output)
		}

		// The fix phase's walk is reusable by lint only when nothing was rewritten after it: a run that fixes goes
		// round until a walk finds nothing more to fix, so that walk is usually of what the run leaves.
		//
		// The condition is the same one the rebuild above turns on, and deliberately so: if any file
		// changed, the graph those diagnostics came from has been replaced and they describe bytes
		// that no longer exist. That is the stale-read the rebuild exists to prevent, and reusing the
		// walk across it would reintroduce it one level up while looking like an optimisation.
		//
		// When nothing changed, the graph is provably the same object the walk ran against, so the
		// result is exactly what a second walk would produce. Measured on the ahra tree: a run costs
		// about 0.9s fixed plus 1.1s per walk, so this removes roughly a third of a default run.
		//
		// With no program file in scope the fix phase did not walk at all, and its empty result is not a
		// walk to reuse: lint walks for itself and refuses the empty set, as it always has. The same holds
		// when fixes were held, since the walk then had no file and no rule.
		//
		// A checked run wrote nothing whatever its count, so its walk is always the graph's own.
		if (!mutate || writtenSince == 0) && graph == walkedGraph && len(projectFiles) > 0 && !fixesHeld {
			reusableWalk = &outcome.walk
			if filesChanged > 0 {
				walkStands = "nothing was rewritten after it"
			}
		}
	}

	// Before the types phase, whose errors would end the run with these unsaid.
	findings += reportRestatedSettings(invocation, invocation.streams.output, restated)

	// The files the type phase reported in, which no readiness can call ready. See readiness.go.
	typeErrorFiles := map[string]bool{}

	// What each runtime's program found, its type errors and its lint walk, and what a run that lints hands each walk.
	// See checkRuntimes.
	var runtimeChecks runtimePrograms
	runtimeLintRules := runtimeLintRequestOf(runLint, *showTiming)

	// Phase 3: types. This is the phase that bails alone and loudly.
	if !runTypes {
		report.record(phaseTypes, outcomeSkipped, 0, "not requested")
	} else {
		typesStart := time.Now()
		// The project's own check was done in the fix phase's walk, which the check here assembles. See
		// program.FusedCheck.
		check := guard.checkOr(graph, func() *typeCheck {
			return startTypeCheck(backgroundContext, graph, invocation.baseCaches())
		})
		typesSettings, typesSettingsError := typesPhaseSettings(graph, location, lintConfiguration)
		if typesSettingsError != nil {
			return runEnd{}, typesSettingsError
		}
		// Each runtime's program is built here, after the fix phase and any rebuild, so it checks the bytes the fixes
		// left, and the files a runtime holds are its to report, and the files it loads its to lint. See
		// checkRuntimes.
		checkedRuntimes, runtimesError := checkRuntimes(invocation, backgroundContext, location, graph, check,
			typesSettings, projectFiles, *singleThreaded, runCacheInputs, runtimeLintRules, runUnused)
		if runtimesError != nil {
			return runEnd{}, runtimesError
		}
		runtimeChecks = checkedRuntimes
		typeChecked, typeDiagnostics := finishScopedTypeCheck(invocation, check, graph, location,
			typesSettings, projectFiles, runtimeChecks.held)
		// The check's own time plus what finishing it took, rather than the wait here. The checking the fix phase's
		// walk did is the walk's (program.FusedCheck), so the phase line can add up to more than the run, and says by
		// how much.
		finishing := check.finished
		if typesStart.After(finishing) {
			finishing = typesStart
		}
		typesDuration := check.elapsed + time.Since(finishing)

		// One finding per type error, however many programs found it, each naming the runtimes that did.
		typeFindings := mergeTypeFindings(typeFindingsOf(graph, typeDiagnostics), runtimeChecks.checks)
		printTypeFindings(invocation, missingInputs, typeFindings, typeErrorFiles)
		findings += len(typeFindings)
		invocation.summary.TypeErrors += len(typeFindings)

		// Counted among the files reported on: the check covers the whole program whatever the scope.
		replayedClause := ""
		if check.replayed > 0 {
			if inScope := check.reuse.ReplayedAmong(typeChecked); inScope > 0 {
				invocation.summary.Cache.TypesReplayed += inScope
				replayedClause = fmt.Sprintf("; %d of %d files' semantic diagnostics replayed from cache",
					inScope, len(typeChecked))
			}
		}
		printInvocation(invocation, accountOutput(invocation, invocation.streams.output),
			"types: %d diagnostics over %d files in %s%s\n",
			len(typeFindings), len(typeChecked), round(typesDuration), replayedClause,
		)
		printRuntimeTypeLines(invocation, runtimeChecks.checks)
		// The types phase's line is out before the lint phase's wait.
		streams.Show(invocation.streams.output)
		report.record(phaseTypes, outcomeRan, typesDuration, "")

		// Types gate lint. Rule findings against code whose semantics are wrong are noise the reader
		// has to re-read after fixing the real problem, so one type error alone at the top beats one
		// type error buried under a hundred style findings in a file that does not compile.
		//
		// Bailing here is only honest because the phase line says lint did not run. Without it, a
		// bailed run and a clean lint print the same absence of findings.
		//
		// Only source diagnostics stop it. One about the compiler options, `baseUrl` removed in TypeScript
		// 7 say, is still counted in the verdict above, but it does not make the semantics wrong; where it
		// does, the source fails to type-check and that stops lint. See program.IsOptionsDiagnostic.
		sourceDiagnostics := sourceTypeFindings(typeFindings)
		if sourceDiagnostics > 0 && runLint {
			// Under a hold the type check fails on what did not load, so lint's findings are held too, and the
			// run says so beside the files it holds (#zhgt22a).
			if held := invocation.summary.Gaps.Held; held != nil {
				held.Lint = true
			}
			// The type check counted the files in scope, its own types-only and lint-excluded ones out of it.
			invocation.summary.Gaps.Held.countInScope(invocation.summary.FilesInScope)
			report.markRemainingNotReachedFor(
				phaseTypes,
				fmt.Sprintf("%d type diagnostics; lint findings against wrong semantics are noise", sourceDiagnostics),
				unusedRequest,
			)
			// Lint will not report, but the fix phase walked the same rules, and its skips are the ones lint
			// would have named. A skip the types phase covers is a gap here, since that phase stopped the run.
			if reusableWalk != nil {
				invocation.summary.Skips = rulesSkippingEveryFile(
					sumRuleNotes(reusableWalk.Notes),
					reusableWalk.Coverage.RulesOffered,
				)
				declineRunCacheOnPatternTimeouts(invocation, patternTimeoutsIn(reusableWalk.Notes))
			}
			if invocation.adamicReadinessRequested {
				invocation.summary.Adamic = notMeasured("types bailed")
			}
			writeDuplicatesNotRun(invocation, duplicatesRequested,
				fmt.Sprintf("types bailed with %d type diagnostics", sourceDiagnostics))
			sayNothingIsKept(invocation, backgroundContext, report, graph, location.Root)
			writeRunEnd(invocation, report, invocation.streams.output)
			return runEnd{exitCode: 1}, nil
		}
	}

	if !runLint {
		report.record(phaseLint, outcomeSkipped, 0, "not requested")
	}

	// A run that lints and doesn't type-check builds each runtime's program for its walk alone. See checkRuntimes.
	if runLint && !runTypes {
		checkedRuntimes, runtimesError := checkRuntimes(invocation, backgroundContext, location, graph, nil,
			lintConfiguration, projectFiles, *singleThreaded, runCacheInputs, runtimeLintRules, runUnused)
		if runtimesError != nil {
			return runEnd{}, runtimesError
		}
		runtimeChecks = checkedRuntimes
	}

	if runLint {
		rules := registry.All()

		// The config was loaded above, before the fix phase, because fixing needs to know which rules
		// apply to which files. Only the timing switch is per-phase.
		graph.CollectTimings = *showTiming

		lintStart := time.Now()

		// Reuse the fix phase's walk when it is still valid, rather than walking the same graph with
		// the same rules a second time.
		//
		// Two walks over one graph was the largest single cost in a default run: measured on the ahra
		// tree, roughly 0.9s fixed plus 1.1s per walk, and the fix phase's own comment described its
		// walk as cheap on the assumption that a reporting walk had already happened. It had not.
		// Fix is phase 2 and this runs after phase 3, so the fix walk was the first and this was the
		// repeat.
		//
		// Validity is decided at the fix phase, not here, because only it knows whether a file was
		// rewritten. See where reusableWalk is set.
		//
		// A run with --timing still walks here, because per-rule timings are collected during the
		// walk and the fix phase ran before CollectTimings was set. Reusing that walk would print an
		// empty timing table, which is a report that looks like a measurement.
		var result program.Result
		reusedWalk := reusableWalk != nil && !*showTiming
		// The files no runtime lints are the base program's: every file in scope when the project names none.
		baseFiles, runtimeFiles, runtimesLint := baseLintFiles(projectFiles, runtimeChecks.linted)
		if reusedWalk {
			// The fix phase walked every file in scope, and what it says of the runtimes' files is theirs to say.
			result = program.ResultForFiles(
				*reusableWalk,
				func(fileName string) bool { return !runtimesLint[fileName] },
			)
		} else {
			// Named paths that reached no program file are refused with the reason rather than with
			// the walk's bare "the file set is empty", which could not say that the file was left out
			// by the tsconfig or ignored by git. See explainNamedPathsOutsideProgram.
			if len(projectFiles) == 0 && !lintScope.Everything && len(commandLine.Args()) > 0 {
				return runEnd{}, namedPathsOutsideProgramError(location, commandLine.Args())
			}
			// A config that matched no file leaves lint nothing to ask, as the fix phase does for no file in scope,
			// and the walk refuses an empty set; the run reads as the project with no file of its language it is.
			// Every file in scope may be a runtime's to lint, and then the base program walks nothing; baseFiles is
			// empty whenever projectFiles is.
			if !graph.EmptyProject() && len(baseFiles) > 0 {
				walked, walkError := graph.Walk(backgroundContext, baseFiles, rules)
				if walkError != nil {
					return runEnd{}, fmt.Errorf("running rules: %w", walkError)
				}
				result = walked
				reportForeignCheckers(invocation, graph, walked, len(baseFiles))
				reportTestCheckers(invocation, graph)
			}
		}
		// One finding per lint finding, however many programs made it, each naming the runtimes that did.
		// The rules that read other files judge the files runtimes lint here, in the project's own program, whose
		// view of the project is whole; a runtime's holds only what its roots load (lintBaseShare).
		var baseShare *runtimeLint
		if !graph.EmptyProject() {
			var shareReuse *program.FindingsReuse
			if len(runtimeFiles) > 0 {
				shareReuse = attachBaseShareFindingsCache(invocation, graph, location)
			}
			walkedShare, shareError := lintBaseShare(backgroundContext, graph, runtimeFiles, runtimeLintRules,
				shareReuse)
			if shareError != nil {
				return runEnd{}, shareError
			}
			baseShare = walkedShare
		}
		merged := mergeLint(result, baseShare, runtimeChecks.lints)
		noteRuntimeUnreadImports(invocation, merged.lints)
		lintCounts := lintFileCountsOf(merged, projectFiles, lintConfiguration)
		result = merged.result
		lintDuration := time.Since(lintStart)

		// How the walk was paid for, rather than a duration that would read as this phase's cost.
		//
		// A reused walk timed here measures the pointer copy, so it prints as `in 0s`: a coverage line
		// stating that 212 rules visited 2 million nodes for free. The counts are real and the
		// duration is the lie, which is the harder kind to spot because everything around it checks
		// out. Naming the phase that did the walking keeps the line checkable.
		lintWalkCost := fmt.Sprintf("in %s", round(lintDuration))
		if reusedWalk {
			lintWalkCost = "walked by the fix phase (" + walkStands + ", so its findings still hold)"
		}

		findings += len(result.Diagnostics) - lintWarningCount(result.Diagnostics, lintConfiguration)
		if invocation.adamicReadinessRequested {
			invocation.summary.Adamic = readinessOf(graph, result, runTypes, typeErrorFiles, merged.lints)
		}

		// The findings, the lint line, and the coverage block, which prints unconditionally. See
		// writeLintReport.
		writeLintReport(invocation, invocation.streams.output, lintReport{
			Result:            result,
			Rules:             rules,
			LintConfiguration: lintConfiguration,
			WalkCost:          lintWalkCost,
			Details:           *showCoverage,
			TrustsWithdrawn:   graph.WithdrawnTrusts(rules),
			NestedOffs:        nestedOffsOf(graph, lintConfiguration),
			FindingRuntimes:   merged.runtimes,
			RuntimeLints:      merged.lints,
			BaseShareLint:     merged.baseShare,
			Counts:            lintCounts,
			RepairsHeld:       repairsHeld,
		})
		// The lint phase's line and its coverage are out before whatever runs next, the unused report among it.
		streams.Show(invocation.streams.output)

		// Every phase ran and a file still went unchecked. The phase line cannot express that, so the
		// closing warning names it rather than letting a run that lost a file to a panic end on a clean
		// bill of health. The Swift renderer says the same sentence for the same fact.
		switch {
		case len(result.Coverage.FilesCrashed) > 0:
			report.incompleteBeyondPhases = namedGapsSentence
		case len(rulesThatCrashed(result.Coverage)) > 0:
			report.incompleteBeyondPhases = namedRuleGapsSentence
			invocation.summary.Gaps.Unread = missingVerdicts(len(rulesThatCrashed(result.Coverage)))
		}

		if *showTiming {
			printTimings(invocation.streams.output, result.Timings, lintDuration)
		}

		if *explainFile != "" {
			if explainError := explainAfterRun(invocation, backgroundContext, graph, projectFiles, location,
				*explainFile, rules, lintConfiguration); explainError != nil {
				return runEnd{}, explainError
			}
		}

		if reusedWalk {
			// Zero elapsed on purpose: the walk's cost belongs to the phase that performed it, and
			// recording it here too would bill one walk to two rows.
			report.record(phaseLint, outcomeReused, 0, "the fix phase's walk ("+walkStands+")")
		} else {
			report.record(phaseLint, outcomeRan, lintDuration, "")
		}
	}

	// Phase 5: unused. A report, run only when asked for, and never a reason to fail a build.
	if unusedError := runUnusedPhase(invocation, backgroundContext, report, graph, projectFiles, runUnused, runTypes,
		*unusedDeep, *unusedAll, runtimeChecks.referencedExports); unusedError != nil {
		return runEnd{}, unusedError
	}
	writeTypeScriptDuplicates(
		invocation,
		backgroundContext,
		duplicatesRequested,
		graph,
		projectFiles,
		lintConfiguration,
		location,
	)
	settleNothingChecked(invocation, graph, projectFiles, lintConfiguration, location, runTypes, runLint)
	if runLint {
		nameTypesThatRanOut(invocation, backgroundContext, graph, runtimeChecks.lints, location.Root)
	}
	sayNothingIsKept(invocation, backgroundContext, report, graph, location.Root)

	// The phase line prints on every run, success included. A run that checked nothing must not be
	// able to print like a run that checked everything and found it clean, and a phase summary that
	// only appeared on failure would reintroduce exactly that ambiguity for the successful case.
	writeRunEnd(invocation, report, invocation.streams.output)

	// A crash fails the run as a finding does, though it is not one: see runCrash. So does a generated file
	// the program asks for that does not exist, even with no type error after it, since what it declares
	// was never checked (#wxsqavy), and so does a run that kept every file it had out of its checks (#08cv2mp).
	if findings > 0 || invocation.summary.Gaps.CrashedFiles > 0 || invocation.summary.Gaps.RuleCrashes > 0 ||
		len(invocation.summary.Gaps.MissingGenerated) > 0 || invocation.summary.Gaps.nothingChecked() {
		return runEnd{exitCode: 1}, nil
	}
	return runEnd{}, nil
}

// optionsBase is where a rule's path options are anchored: the lint config's own directory for a
// relative path, and the project root this run discovered for an absent one.
//
// Built at both places a graph receives its options, so the graph rebuilt after fixing anchors the
// same way the first one did. A rebuilt graph that decoded with no base would refuse a relative root
// the first graph accepted, and fail the run halfway through for a reason the config never changed.
// configureLint loads the lint config and hands it to the graph, which is what fixing and linting
// both need before either runs: which rules apply to which files, with their options. One function
// because the gate and the editor's save (stdin.go) must configure rules the same way, or a save would
// write what the gate does not.
//
// ahead, when not nil, is the same config already read beside the graph build (lintConfigAhead), and its
// load and settings check are taken from it rather than done again here.
//
// Mutates: graph the caller's graph is what fixes and lints, so it is handed the config, options and rules here
func configureLint(
	invocation *cohereInvocation,
	graph *program.Graph,
	location projectLocation,
	ahead *lintConfigAhead,
) (*settings.Configuration, error) {
	// A config that cannot be read is a hard failure and never a permissive default. Linting
	// everything with nothing configured produces output indistinguishable from a clean run, and
	// that exact confusion is what this tool exists to make impossible.
	var lintConfiguration *settings.Configuration
	var loadError error
	if ahead != nil {
		<-ahead.done
		lintConfiguration, loadError = ahead.configuration, ahead.loadError
	} else {
		lintConfiguration, loadError = loadLintConfiguration(graph, location)
	}
	if loadError != nil {
		return nil, fmt.Errorf("loading the lint config: %w", loadError)
	}
	// Before the workers and the Base folders are looked for, so a rule a nested repository turns on for its files
	// counts as on somewhere.
	nested, attachNestedConfigurationsError := attachNestedConfigurations(graph, location, lintConfiguration)
	if attachNestedConfigurationsError != nil {
		return nil, attachNestedConfigurationsError
	}
	declareNestedLintConfigInputs(invocation, lintConfiguration, nested)
	// A wrangler config that can't be read fails the run as an unreadable lint config does: read as "no workers", every
	// file it runs on workerd would go unjudged without a word.
	if attachWorkersError := attachWorkers(graph, lintConfiguration, location.Root); attachWorkersError != nil {
		return nil, fmt.Errorf("finding which files run on workerd: %w", attachWorkersError)
	}
	attachBaseFolders(graph, lintConfiguration)
	// The project's own file, which discovery may not have read: a run naming a directory, a tsconfig or a
	// path discovers nothing. A file the command line named is cohere-swift's to read wherever it sits
	// (see configuration.CheckSwiftBlockHasAReader), and a missing one is zero config, with no block.
	if !location.LintConfigFileNameGiven && isRegularFile(location.LintConfigFileName) {
		if checkSwiftBlockHasAReaderError := settings_file.CheckSwiftBlockHasAReader(
			location.LintConfigFileName,
			func() (bool, error) { return searchSwiftProject(invocation, filepath.Dir(location.LintConfigFileName)) },
		); checkSwiftBlockHasAReaderError != nil {
			return nil, fmt.Errorf("loading the lint config: %w", checkSwiftBlockHasAReaderError)
		}
	}
	// Validated against the whole program rather than against a narrowed scope. The question
	// this check asks is whether a config override reaches any file at all, which is a property
	// of the tree and not of one run: scoping to a single file legitimately leaves `modules/**`
	// matching nothing, and failing there would make every scoped run report a broken config.
	//
	// Measured while building the scope: `--lint OneFile.ts` refused to run, naming three
	// overrides as vacuous, because the validator was handed the one file in scope.
	//
	// Each configuration is validated over the files it governs (attachNestedConfigurations), so an override in the
	// run's file that reaches only a nested repository's files is refused, naming where it belongs.
	if validateSelectorsError := lintConfiguration.ValidateSelectorsGoverning(
		nested.rootFiles,
		nested.governed,
	); validateSelectorsError != nil {
		return nil, fmt.Errorf("validating the lint config: %w", validateSelectorsError)
	}
	base := optionsBase(directoryNoter(invocation), lintConfiguration, location.Root)
	if ahead != nil {
		if ahead.settingsError != nil {
			return nil, fmt.Errorf("validating the lint config: %w", ahead.settingsError)
		}
		graph.RuleOptions = ahead.options
		// The options made ahead were made before the program was built, so from a base with no workers and no Base
		// folders in it; with either found they are made again from the base that holds them.
		if len(base.Workers) > 0 || base.BaseWorkersFolder != "" {
			graph.RuleOptions = registry.OptionsAt(base)
		}
	} else {
		if checkSettingsError := registry.CheckSettings(base); checkSettingsError != nil {
			return nil, fmt.Errorf("validating the lint config: %w", checkSettingsError)
		}
		graph.RuleOptions = registry.OptionsAt(base)
	}
	if checkNestedConfigurationsError := checkNestedConfigurations(
		invocation,
		graph,
		location,
		lintConfiguration,
		nested,
	); checkNestedConfigurationsError != nil {
		return nil, checkNestedConfigurationsError
	}
	graph.LintConfiguration = lintConfiguration
	graph.RegisteredRuleNames = directiveRuleNames()
	graph.RuleAliases = registry.Aliases()
	graph.Readiness = requestedReadiness(invocation)
	return lintConfiguration, nil
}

// directoryNoter is what makes a directory an input of invocation's run (rule.OptionsBase.NoteDirectory), nil when the
// run isn't recorded.
func directoryNoter(invocation *cohereInvocation) func(directory string) {
	if invocation.runCache == nil {
		return nil
	}
	return invocation.runCache.recorder.NoteDirectory
}

// optionsBase is what the options in lintConfiguration are decoded against. noteDirectory is directoryNoter's, nil for
// a command that runs no rule.
func optionsBase(
	noteDirectory func(directory string),
	lintConfiguration *settings.Configuration,
	projectRoot string,
) rule.OptionsBase {
	base := rule.OptionsBase{ProjectRoot: projectRoot, NoteDirectory: noteDirectory}
	if lintConfiguration != nil {
		base.ConfigurationDirectory = lintConfiguration.Root
		base.Settings = lintConfiguration.Settings
		base.ProjectKind = lintConfiguration.ProjectKind
		base.Workers = lintConfiguration.Workers.Entries
		base.BaseModulesFolder = lintConfiguration.BaseFolders.Modules
		base.BaseWorkersFolder = lintConfiguration.BaseFolders.Workers
	}
	return base
}

// round trims a duration to milliseconds, the resolution any of these numbers means anything at.
func round(duration time.Duration) time.Duration {
	return duration.Round(time.Millisecond)
}
