package driver

import (
	"flag"
	"fmt"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// runOptions is what one run was asked for: its flags as given, and what settleRequest makes of them. A flag's words
// are its usage, in defineRunOptions.
type runOptions struct {
	configurationFileName     string
	directory                 string
	lintConfigurationFileName string
	cacheDirectory            string
	stdinFilePath             string
	explainFile               string
	profilePath               string
	maximumFixPasses          int

	typesOnly             bool
	lintOnly              bool
	fixOnly               bool
	noFix                 bool
	noFormat              bool
	format                bool
	formatAll             bool
	formatOnly            bool
	noCache               bool
	singleThreaded        bool
	openFiles             bool
	listRules             bool
	listRulesEnabled      bool
	printConfiguration    bool
	writeCohereTypeScript bool
	adamicReadiness       bool
	showTiming            bool
	showCoverage          bool
	showVersion           bool
	showPhases            bool
	unusedReport          bool
	unusedAll             bool
	unusedDeep            bool
	cacheDump             bool
	verbose               bool
	jsonOutput            bool

	// paths are the files and directories named after the flags.
	paths []string

	// runFix, runTypes, runLint and runUnused are the phases that run, and duplicatesRequested the report beside them.
	runFix              bool
	runTypes            bool
	runLint             bool
	runUnused           bool
	duplicatesRequested bool
	// mutate is whether the fix phase writes: a run with `--no-fix` proposes the same and writes nothing.
	mutate bool
	// unusedRequest is the opt-in phases asked for, which a run that stops early names as cut off.
	unusedRequest requestedPhases
}

// defineRunOptions defines the flags a run parses into options, beside those newRunFlags defined already.
//
// Mutates: commandLine the flags are defined on it
//
// Mutates: options each flag is parsed into its field
func defineRunOptions(commandLine *flag.FlagSet, options *runOptions) {
	commandLine.StringVar(&options.configurationFileName, "tsconfig", projectMarker,
		"the tsconfig that defines the program, relative to --directory or else to where you typed it; unnamed, the file of this name in --directory, or else the nearest one at or above the working directory")
	commandLine.StringVar(&options.directory, "directory", "",
		"the project root, which every relative path resolves against (default: the directory of the nearest tsconfig.json or Package.swift at or above the working directory)")
	commandLine.BoolVar(&options.typesOnly, "types",
		false,
		"report TypeScript's own diagnostics only, running no rules and writing no fixes",
	)
	commandLine.BoolVar(&options.lintOnly, "lint",
		false,
		"run the lint rules only, reporting their findings without fixing them and without TypeScript's diagnostics",
	)
	commandLine.BoolVar(&options.openFiles, "open",
		false,
		"open files with remaining findings in code after the run (composes with --types and --lint)",
	)
	commandLine.StringVar(&options.lintConfigurationFileName, "lint-configuration", settings_file.FileName,
		"the settings file that says which rules apply to which files, relative to --directory or else to where you typed it; unnamed, the project root's Cohere.ts, or its Cohere.jsonc where it holds no Cohere.ts")
	commandLine.BoolVar(&options.singleThreaded, "single-threaded", false,
		"use one type checker instead of 12, which may read otherwise a type nested close to TypeScript's limit, or "+
			"types inferred from each other in a circle")
	// The whole mutating phase, fixes and format, narrowed from the rest of the run; --no-format
	// leaves formatting out.
	commandLine.BoolVar(&options.fixOnly, "fix",
		false,
		"apply fixes and format, running no other phase (--no-format to leave formatting out)",
	)
	// The promise is about the project's source, and it is stated with its boundary because two writes sit
	// outside it on purpose. cohere keeps its cache for the project in the run root's `.cache/cohere/`
	// (cache_directory.For), which is its own and which `--no-cache` turns off. And the launcher rebuilds cohere
	// itself when its rules
	// changed, into the gitignored `.cache/cohere/` of the cohere checkout; withholding that would run a
	// binary that does not match the rules on disk. See recordDevelopmentHash in internal/release/dispatch.
	commandLine.BoolVar(&options.noFix, "no-fix", false,
		"mutate no source in the checked project: report what would change, fixes and formatting both, without "+
			"writing a byte of it, and exit nonzero if anything would (cohere still keeps its own cache in the "+
			"project's .cache/cohere, unless --no-cache). A Go run whose GOFLAGS name an -overlay that places files "+
			"in the workspace checks them at their replacements' paths and runs only with --no-fix; an overlay set "+
			"only through go env -w is not read")
	// The opt-out from formatting by default, for a run that wants fixes, types and lint alone.
	commandLine.BoolVar(&options.noFormat, "no-format", false,
		"leave formatting out of a bare run, --fix or --no-fix: fix, type-check and lint only")
	commandLine.BoolVar(&options.formatAll, "format-all",
		false,
		"format every file, not only the ones not on record as formatted (implies --format)",
	)
	// The fix phase narrowed to formatting, the way --types and --lint narrow the run to theirs, for a gate
	// whose question is formatting alone: a lint finding has no say in its exit.
	commandLine.BoolVar(&options.formatOnly, "format-only", false,
		"format only, proposing no fixes and running no other phase (implies --format); with --no-fix, the commit "+
			"gate's format check: every file formatting would change here or in a nested repository is a finding, and "+
			"so is one the formatter could not read, and the exit is 0 only when there are none")
	// A cold run on purpose: for measuring one, and for anyone who suspects a cache. Every cache cohere
	// keeps for a project is named here, so a cold number cannot be read as a warm one: the cache table
	// (the run replay, the per-file findings, the shapes, the type errors, the format record).
	commandLine.BoolVar(&options.noCache, "no-cache", false,
		"read nothing from and write nothing to this project's caches (the cache table), so every phase computes from source")
	// For a judge step beside others, which may write nothing into the tree it judges (#hc8kmzc).
	commandLine.StringVar(&options.cacheDirectory, "cache-directory", "",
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
	commandLine.BoolVar(&options.listRules, "rules",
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
	commandLine.BoolVar(&options.listRulesEnabled, "rules-enabled", false,
		"print the rules the lint config resolves for one file (the path given, else index.ts at the project root), with severity, and exit")
	commandLine.BoolVar(&options.printConfiguration, "print-configuration", false,
		"print resolved rules, registered settings, language options and matching overrides as JSON for one file (the path given, else index.ts at the project root), and exit; globals name their TypeScript declaration files; ESLint plugin package versions, parser names and settings.react have no cohere meaning (settings.react is refused)")
	commandLine.BoolVar(&options.writeCohereTypeScript, "write-cohere-ts", false,
		"write Cohere.ts from the Cohere.jsonc in --directory or where you typed it, read back to prove it says the same settings, delete the Cohere.jsonc, and exit")
	// A bare run, --fix and --no-fix format by default, so naming --format there changes nothing. It is
	// accepted rather than refused, so the commands written before the default still mean what they did.
	commandLine.BoolVar(&options.format, "format",
		false,
		"format the files not on record as formatted, or the paths named; a bare run, "+
			"--fix and --no-fix already do, so naming it there changes nothing",
	)
	commandLine.IntVar(&options.maximumFixPasses, "fix-passes",
		edit.DefaultMaximumPasses,
		"how many times a file may be re-linted while fixes keep landing",
	)
	// Readiness is measured only when asked (#9tgm3dq): unasked, none of cohere:adamic's measure-only rules runs,
	// so a default run pays nothing for it. The set's own findings report whenever a project enables it; this
	// flag governs only the measurement.
	commandLine.BoolVar(&options.adamicReadiness, "adamic-readiness", false,
		"say what share of the files are Adamic-ready, measured with cohere:adamic at the set's own options, in the footer and in --json")
	commandLine.BoolVar(&options.showTiming, "timing",
		false,
		"report what building the graph cost and the CPU each rule cost, most expensive rule first",
	)
	commandLine.StringVar(&options.explainFile, "explain",
		"",
		"report what every rule did on one file, and why it did or did not run, writing nothing",
	)
	// The counts print on every run; this names every rule once under the one coverage fact that
	// describes it. Behind a flag because 170 per-rule notes on a clean run buried the lines that need
	// action, and in front of nobody's habit because the counts that add up stay on the default line.
	commandLine.BoolVar(&options.showCoverage, "coverage",
		false,
		"name every rule once under the coverage fact that describes it, rather than only counting them",
	)
	commandLine.BoolVar(&options.unusedReport, "unused",
		false,
		"report code that was written and never used: unreferenced exports, and statements nothing can reach",
	)
	commandLine.BoolVar(&options.unusedAll, "unused-all",
		false,
		"list the unused findings already marked cohere-keep rather than only counting them (implies --unused)",
	)
	// Opt-in on purpose. The closure's claim is strictly stronger than the flat one and it fails
	// differently: a wrong root mis-reports one file in the flat view and cascades here, going dark
	// across everything that was alive only through it. Keeping both means the two numbers can be
	// read against each other before the bigger one is trusted.
	commandLine.BoolVar(&options.unusedDeep, "unused-deep",
		false,
		"also compute the transitive closure of unused code and group it into islands (implies --unused)",
	)
	commandLine.BoolVar(&options.showVersion, "version",
		false,
		"print the version, what this binary was built from, and the Swift contract it speaks, and exit",
	)
	commandLine.BoolVar(&options.cacheDump, "cache-dump", false,
		"print what the cache table for this project holds, and exit")
	// The editor's save: the buffer arrives on stdin and what --fix (and --format) would write for this
	// path leaves on stdout, with nothing written to disk. See stdin.go.
	commandLine.StringVar(&options.stdinFilePath, "stdin-filepath", "",
		"with --fix, read one file's text from stdin and print what --fix (and --format, if named) would write for the file at this path, writing nothing to disk")
	// A profiled run is never one the run cache replays whole, which would leave nothing to profile, and otherwise does
	// the work the same run without the flag does, its cached findings and types replayed (see runCacheMeasures), so a
	// profile of a cold run is one given `--no-cache` too. The cohere-go child writes its own beside it, the child's
	// name before the extension (contractProfilePath), since a Go run's work is the child's (#r33n96f).
	// The backquoted word is the argument's name in the help, which is how the flag package spells one.
	commandLine.StringVar(&options.profilePath, "profile", "",
		"write a Go CPU profile of the run to `file`, for go tool pprof, and cohere-go's beside it, named go")
	// The view. A run prints the files it rewrote, its findings and one footer line; these widen it.
	commandLine.BoolVar(&options.verbose, "verbose", false,
		"print everything a run can say: each phase, the coverage summary, overrides, skips, notes, memory and the total")
	commandLine.BoolVar(&options.showPhases, "phases", false,
		"put where the time went first in the footer's parentheses")
	commandLine.BoolVar(&options.jsonOutput, "json",
		false,
		"print newline-delimited JSON for a program to read, described by schema/CohereOutput.schema.json",
	)
}

// takeRunOptions gives the invocation what the options say of the whole run: what opens after it, where its caches are,
// how it prints and whether it is profiled.
//
// Mutates: invocation its caches, its output and its profile are set here
func takeRunOptions(invocation *cohereInvocation, options *runOptions) error {
	if options.openFiles {
		invocation.open = &openReport{}
		dropVerdict(invocation)
	}
	invocation.cacheOff = options.noCache
	takeGivenCacheDirectoryError := takeGivenCacheDirectory(invocation, options.cacheDirectory)
	if takeGivenCacheDirectoryError != nil {
		return takeGivenCacheDirectoryError
	}
	if options.verbose && options.jsonOutput {
		return fmt.Errorf(
			"--verbose and --json contradict each other: --verbose prints the human account in full, --json prints JSON for a program",
		)
	}
	invocation.adamicReadinessRequested = options.adamicReadiness
	invocation.summary.AdamicRequested = options.adamicReadiness
	_, noColor := invocation.lookupEnvironment("NO_COLOR")
	invocation.output = outputSettings{
		Mode:   outputHuman,
		Phases: options.showPhases,
		Style:  styleFor(invocation.streams.outputFile, noColor),
	}
	switch {
	case options.verbose:
		invocation.output.Mode = outputVerbose
	case options.jsonOutput:
		invocation.output = outputSettings{Mode: outputJson}
	}
	if options.profilePath != "" {
		if startProfileError := startProfile(invocation, options.profilePath); startProfileError != nil {
			return startProfileError
		}
	}
	return nil
}
