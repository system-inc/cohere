// Package driver is cohere's run: type-checks, lints, fixes, and formats a TypeScript codebase in one process,
// over one AST, against one type graph. process_boundary.Run, which command/cohere and the stub cohere call, reads the
// process and hands RunRequest a Request; everything else a run does lives here.
package driver

import (
	"context"
	"flag"
	"fmt"
	"slices"
	"time"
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
	options := &runOptions{}
	defineRunOptions(commandLine, options)
	if ending, parsed := parseRunFlags(commandLine, invocation.commandArguments()); !parsed {
		return ending, nil
	}
	options.paths = commandLine.Args()
	flagValue := flagValueOf(commandLine)
	if flagValue("stdin-files") == "true" || flagValue("jobs") != "0" {
		return runStdinFiles(invocation, commandLine)
	}
	if optionsError := takeRunOptions(invocation, options); optionsError != nil {
		return runEnd{}, optionsError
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
	if options.writeCohereTypeScript {
		written, writeError := writeCohereTypeScriptIn(absoluteFrom(workingDirectory, options.directory))
		if writeError != nil {
			return runEnd{}, writeError
		}
		fmt.Fprintln(invocation.streams.output, written)
		return runEnd{}, nil
	}
	location, locateError := locateProject(locationRequest{
		WorkingDirectory:               workingDirectory,
		Directory:                      options.directory,
		ConfigurationFileName:          options.configurationFileName,
		ConfigurationFileNameGiven:     given["tsconfig"],
		LintConfigurationFileName:      options.lintConfigurationFileName,
		LintConfigurationFileNameGiven: given["lint-configuration"],
		Kind:                           projectKind(invocation.environmentValue(projectKindVariable)),
	})
	invocation.streams.respell(location)
	locateHandedCacheRoot(invocation, location, locateError)

	startRunCacheClock(invocation, location, locateError, given)

	if ending, isOver, elsewhereError := checkElsewhere(invocation, options, given, flagValue, choice, workingDirectory,
		location, locateError); isOver {
		return ending, elsewhereError
	}

	if ending, isOver, listingError := answerListing(invocation, options, given, workingDirectory, location,
		locateError); isOver {
		return ending, listingError
	}

	if requestError := settleRequest(invocation, options, flagValue, location, locateError); requestError != nil {
		return runEnd{}, requestError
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
		if !options.fixOnly || options.noFix || options.typesOnly || options.lintOnly || len(options.paths) > 0 {
			return runEnd{}, errorStdinNeedsFix
		}
		return runEnd{}, runStdin(invocation, backgroundContext, stdinRequest{
			Location:         location,
			WorkingDirectory: workingDirectory,
			FilePath:         options.stdinFilePath,
			NoFormat:         options.noFormat,
			MaximumPasses:    options.maximumFixPasses,
			SingleThreaded:   options.singleThreaded,
		}, invocation.streams.inputFile, invocation.streams.outputFile)
	}

	// The repository's own way of printing, from its settings, under whatever the command line named.
	block, readOutputBlockError := readOutputBlock(location.LintConfigurationFileName)
	if readOutputBlockError != nil {
		return runEnd{}, readOutputBlockError
	}
	if block.Phases != nil && !given["phases"] {
		invocation.output.Phases = *block.Phases
	}

	// The run cache: a bare run whose every input is unchanged replays its recorded report here and
	// ends, before the graph is built. Otherwise this starts recording. See run_cache.go.
	pipeline := &runPipeline{}
	runCacheInputs, replay := beginRunCache(invocation, location)
	pipeline.runCacheInputs = runCacheInputs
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
	// beside the graph build, instead of after it: the walk reads only the disk, and on a large project it was about
	// 100ms between the graph and the fix phase on a cold run (#679s763). A formatter that cannot load is
	// reported where it always was. See startFormatWalkAhead.
	var formatter fileFormatter
	var formatterError error
	if options.runFix {
		formatter, formatterError = configuredFormatter(
			workingDirectory,
			!options.noFormat && (options.explainFile == "" || options.format || options.formatAll),
		)
	}
	// And the repository the run may write: the project's, or, for a run started inside a library that is a
	// repository of its own (a project's libraries/structure), that library's. Writes stay inside one
	// repository (@system_cohere, 2026-10-03), so the run there formats and fixes the library, and its
	// check still reads the whole program. See nested_repository.go. Computed once, here, since the format
	// walk ahead and the early format pass read the tree it names before the fix phase does.
	pipeline.repositoryRoot = runWriteRepositoryRoot(invocation, location)
	if formatter != nil && len(options.paths) == 0 {
		// Walked from discovery's listings where it has them (#g3046x5), when discovery ran.
		startFormatWalkAhead(invocation, formatter, pipeline.repositoryRoot, invocation.listing())
	}

	// The format transform's findings about format-ignore directives, gathered for the fix phase to report, and on a
	// run that writes, taken out where they cover a node the formatter prints the same.
	invocation.formatIgnores = newFormatIgnores(options.mutate)

	// A bare run's format pass begins now, on the cores the graph build leaves idle, rather than with the walk
	// (#g3046x5). Only the default scope, the one a bare run takes below. See earlyFormat.
	var early *earlyFormat
	if formatter != nil && len(options.paths) == 0 && options.runFix && !options.formatAll && !options.formatOnly &&
		options.explainFile == "" && parallelFormatWorkers() != 0 {
		earlyRecord := formatRecordOff(invocation, "the cache is off (--no-cache)")
		if !invocation.cacheOff {
			earlyRecord = loadFormatRecord(invocation, pipeline.repositoryRoot)
		}
		early = startEarlyFormat(invocation, formatter, earlyRecord, pipeline.repositoryRoot, options.maximumFixPasses,
			options.mutate)
	}

	if buildError := pipeline.build(invocation, backgroundContext, options, location, early); buildError != nil {
		return runEnd{}, buildError
	}

	if narrowError := pipeline.narrow(invocation, options, location); narrowError != nil {
		return runEnd{}, narrowError
	}

	pipeline.openReport(invocation, options, location)
	if configureError := pipeline.configure(invocation, options, location); configureError != nil {
		return runEnd{}, configureError
	}

	switch {
	case !options.runFix:
		pipeline.report.record(phaseFix, outcomeSkipped, 0, "not requested")
	default:
		if fixError := pipeline.fix(invocation, backgroundContext, options, location, formatter, formatterError,
			early); fixError != nil {
			return runEnd{}, fixError
		}
	}

	// Before the types phase, whose errors would end the run with these unsaid.
	pipeline.findings += reportRestatedSettings(invocation, invocation.streams.output, pipeline.restated)

	pipeline.typeErrorFiles = map[string]bool{}

	// What a run that lints hands each runtime's walk. See checkRuntimes.
	runtimeLintRules := runtimeLintRequestOf(options.runLint, options.showTiming)

	// Phase 3: types. This is the phase that bails alone and loudly.
	if !options.runTypes {
		pipeline.findings += reportUnparsed(invocation, invocation.streams.output, nil)
		pipeline.report.record(phaseTypes, outcomeSkipped, 0, "not requested")
	} else if ending, isOver, typesError := pipeline.checkTypes(invocation, backgroundContext, options, location,
		runtimeLintRules); isOver {
		return ending, typesError
	}

	if !options.runLint {
		pipeline.report.record(phaseLint, outcomeSkipped, 0, "not requested")
	}

	// A run that lints and doesn't type-check builds each runtime's program for its walk alone. See checkRuntimes.
	if options.runLint && !options.runTypes {
		checkedRuntimes, runtimesError := checkRuntimes(invocation, backgroundContext, location, pipeline.graph, nil,
			pipeline.lintConfiguration, pipeline.projectFiles, pipeline.lintScope, options.singleThreaded,
			pipeline.runCacheInputs, runtimeLintRules, options.runUnused)
		if runtimesError != nil {
			return runEnd{}, runtimesError
		}
		pipeline.runtimeChecks = checkedRuntimes
	}

	if options.runLint {
		if lintError := pipeline.lint(invocation, backgroundContext, options, location,
			runtimeLintRules); lintError != nil {
			return runEnd{}, lintError
		}
	}

	return pipeline.finish(invocation, backgroundContext, options, location)
}

// round trims a duration to milliseconds, the resolution any of these numbers means anything at.
func round(duration time.Duration) time.Duration {
	return duration.Round(time.Millisecond)
}
