package driver

import (
	"context"
	"fmt"
	"time"
	"weak"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// runPipeline is what the phases of one run hand each other. Only what a later phase reads is a field: a field lives as
// long as the run, and what a phase holds for itself goes when it ends, a second program among it.
type runPipeline struct {
	// yield is what this run leaves to nearer projects, when it is one project of several (see ownership.go).
	yield          projectYield
	repositoryRoot string
	runCacheInputs *program.InputRecorder

	// graph is the program, nil for a run that only formats, and projectFiles its files in scope. The fix phase
	// replaces both when it writes.
	graph        *program.Graph
	projectFiles []*ast.SourceFile
	// wholeProgramCount is how many files of ours the program held before the scope narrowed them.
	wholeProgramCount int
	buildDuration     time.Duration
	contentPackOpened time.Duration
	// graphTiming is what the build was made of, nil unless `--timing` asked.
	graphTiming *program.GraphTiming
	// lintAhead is the settings read beside the build, when they need nothing from the program. See
	// lintConfigurationAhead.
	lintAhead *lintConfigurationAhead

	// lintScope is what the run checks, and writeScope what it may write, which nothing widens.
	lintScope  formatScope
	writeScope formatScope

	missingInputs []program.MissingInput
	report        *pipelineReport
	findings      int

	lintConfiguration *settings.Configuration
	// restated is the settings files with rules their projects no longer have to set, for the fix phase to mend.
	restated []restatedSettings

	// reusableWalk is the fix phase's walk, while it is still valid for lint to reuse. Nil means lint walks for itself:
	// the fix phase did not run, or it rewrote a file and the graph was rebuilt underneath these diagnostics.
	reusableWalk *program.Result
	// walkStands is why that walk is lint's to reuse, as the run says it.
	walkStands string
	// repairsHeld is the repairs the fix phase held, for lint to say beside their findings.
	repairsHeld heldRepairs
	// guard is the type check the fix phase made over its fixes, for the types phase, which takes it: a guard can hold
	// a program of its own, and the runtimes' are built next. See typeGuard.
	guard *typeGuard

	// typeErrorFiles is the files the types phase reported in, which no readiness can call ready. See readiness.go.
	typeErrorFiles map[string]bool
	// runtimeChecks is what each runtime's program found, its type errors and its lint walk. See checkRuntimes.
	runtimeChecks runtimePrograms
}

// build builds the program, unless the run only formats, and declares what the build read to the run cache.
//
// Mutates: invocation the build is noted on it, and what a test set for the program is read from it
//
// Mutates: early the pass is offered the program's files
func (pipeline *runPipeline) build(
	invocation *cohereInvocation,
	backgroundContext context.Context,
	options *runOptions,
	location projectLocation,
	early *earlyFormat,
) error {
	// What this run leaves to nearer projects, when it is one project of several (see ownership.go).
	yield, yieldError := invocation.yield()
	if yieldError != nil {
		return yieldError
	}
	pipeline.yield = yield

	// Under --timing the build says what it was made of, not only how long it took (#cazsft3).
	if options.showTiming {
		pipeline.graphTiming = &program.GraphTiming{}
	}
	// `--format-only` builds no graph (#m0dktbn). Formatting reads the disk, never the program: its scope is
	// the format walk, it asks no rule for a fix, and no type check or lint runs, so the build was about
	// 250ms of every commit gate spent on a program nothing read. Without it graph stays nil and the
	// project files empty, and every use below is on a path `--format-only` does not take.

	// Read beside the build rather than after it, when the config needs nothing from the program. See
	// lintConfigurationAhead.

	if options.formatOnly {
		// The run cache records a run only once its inputs are declared. The format walk declares its own
		// (declareFormatWalk), settings chain included, so there is nothing else to name: the run reads no
		// tsconfig and no lint config.
		declareRunCacheInputs(invocation)
	} else {
		if options.runFix || options.runLint {
			pipeline.lintAhead = startLintConfigurationAhead(invocation, location)
			startNestedSettingsAhead(invocation, location)
		}
		buildStart := time.Now()
		contentPack := openContentPack(invocation, location.Root)
		pipeline.contentPackOpened = time.Since(buildStart)
		built, buildError := program.Build(program.Options{
			ConfigurationFileName: location.ConfigurationFileName,
			FallbackModules:       cohereFallbackModules(),
			CurrentDirectory:      location.Root,
			SingleThreaded:        options.singleThreaded,
			Checkers:              testCheckerCount(invocation),
			Inputs:                pipeline.runCacheInputs,
			ContentPack:           contentPack,
			CheckedStats:          invocation.runCacheCheckStats,
			Timing:                pipeline.graphTiming,
			Yielded:               pipeline.yield.yieldedFiles(),
			OtherProjects:         pipeline.yield.OtherProjects,
			Listings:              invocation.discoveredListings,
			LibraryParses:         invocation.libraryParses,
		})
		if buildError != nil {
			// A program that fails to build is a loud failure and never an empty result. An empty file list
			// is indistinguishable from a clean tree, and that confusion is what let the gate this replaces
			// print green over zero files for days.
			return fmt.Errorf("building the type graph: %w", buildError)
		}
		if built.EmptyProject() {
			if emptyProjectError := checkEmptyProject(invocation, location); emptyProjectError != nil {
				return fmt.Errorf("building the type graph: %w", emptyProjectError)
			}
		}
		invocation.programBuilt(location.ConfigurationFileName)
		pipeline.graph = built
		pipeline.buildDuration = time.Since(buildStart)
		if early != nil {
			early.programs.offer(pipeline.graph)
		}
		setTestInstruments(invocation, pipeline.graph)

		// The checkers are created now, alongside the work before the walk, rather than by the walk's first
		// lookup: 74 to 95ms on a large project that is otherwise on the path to the first worker (#zqsdzbq, lever B).
		// Upstream's pool creates them once, whoever asks first, so the walk and the types check just find
		// them. Any phase that runs reads them.
		if builtFiles := pipeline.graph.ProjectFiles(); len(builtFiles) > 0 && (options.runFix || options.runTypes ||
			options.runLint) {
			// Weakly, so one that starts only after the run let go of the program finds it gone and never keeps it.
			go func(warmed weak.Pointer[compiler.Program]) {
				if built := warmed.Value(); built != nil {
					_, release := built.GetTypeCheckerForFile(backgroundContext, builtFiles[0])
					release()
				}
			}(weak.Make(pipeline.graph.Program))
			// What the caches' keys are made of reads the program alone, so it's made beside the settings.
			if invocation.runCache != nil {
				pipeline.graph.StartTypeGraph()
			}
		}

		// The build saw every file the compiler read. The lint config is read by the command, not the compiler, so
		// configureLint names what that was.
		declareRunCacheInputs(invocation, location.ConfigurationFileName)
	}
	return nil
}

// narrow decides which files the run checks and which it may write, from the paths named or where it was started, and
// says what the build cost.
//
// Mutates: invocation the build's lines are printed on its streams
func (pipeline *runPipeline) narrow(invocation *cohereInvocation, options *runOptions, location projectLocation) error {
	if pipeline.graph != nil {
		pipeline.projectFiles = pipeline.graph.ProjectFiles()
	}
	pipeline.wholeProgramCount = len(pipeline.projectFiles)

	// A named path narrows every phase below, because this slice is what they are handed. The type
	// graph is untouched: it still holds the whole program, so a rule that reads a declaration out
	// of a file nobody named still finds it. Only the walk list shrinks.
	//
	// Before this, a positional path was parsed and discarded. `cohere --lint OneFile.ts` took
	// 3.042s and printed every finding in the tree; the whole tree took 3.003s and printed the same
	// ones. Same cost, same output, and nothing in either run said the argument had been ignored.
	pipeline.lintScope = formatScope{Everything: true}

	// What this run may write, which is a different set from what it checks and is decided once,
	// here, from what the caller stated. Nothing below widens it.
	//
	// The checked set grows on purpose: a named file's importers are checked because its exported
	// types reach them, and past the closure limit the whole tree is. Both are about seeing more.
	// Writing used to ride along with them, so `cohere --fix app` in a large project fell back to
	// the whole tree and rewrote files in two nested libraries, none of them named. A caller who
	// names paths has said which files the run is about, and a fixable finding outside them is
	// reported, not repaired. With nothing named the whole project is the caller's.
	pipeline.writeScope = formatScope{Everything: true}

	if len(options.paths) > 0 && !options.listRules && !options.listRulesEnabled {
		named, namedPathsScopeError := namedPathsScope(location, options.paths)
		if namedPathsScopeError != nil {
			return namedPathsScopeError
		}
		pipeline.writeScope = named
		if pipeline.graph != nil {
			pipeline.lintScope, pipeline.projectFiles = narrowToClosure(invocation, pipeline.graph, named,
				pipeline.projectFiles)
		}
	} else if pipeline.graph != nil {
		pipeline.lintScope, pipeline.projectFiles = narrowToStartingRepository(invocation, pipeline.graph,
			location.Root,
			pipeline.repositoryRoot, pipeline.projectFiles)
	}

	switch {
	case pipeline.graph == nil:
		printInvocation(invocation, accountOutput(invocation, invocation.streams.output),
			"graph not built: --format-only reads the disk, not the program\n")
	case pipeline.lintScope.Everything:
		printInvocation(invocation, accountOutput(invocation, invocation.streams.output),
			"graph built in %s: %d files in the program, %d of them ours\n",
			round(pipeline.buildDuration), len(pipeline.graph.SourceFiles()), pipeline.wholeProgramCount,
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
		if pipeline.lintScope.DependentCount > 0 {
			printInvocation(invocation, accountOutput(invocation, invocation.streams.output),
				"graph built in %s: %d files in the program, %d of them ours, %d in scope (%s plus %d that import it)\n",
				round(pipeline.buildDuration), len(pipeline.graph.SourceFiles()), pipeline.wholeProgramCount,
				len(pipeline.projectFiles), pipeline.lintScope.RequestDescription, pipeline.lintScope.DependentCount,
			)
		} else {
			printInvocation(invocation, accountOutput(invocation, invocation.streams.output),
				"graph built in %s: %d files in the program, %d of them ours, %d in scope (%s)\n",
				round(pipeline.buildDuration), len(pipeline.graph.SourceFiles()), pipeline.wholeProgramCount,
				len(pipeline.projectFiles), pipeline.lintScope.RequestDescription,
			)
		}
	}

	// A file the tsconfig includes and a nearer one owns is that one's run's to report, so this one's count
	// says where the rest went (see ownership.go).
	if pipeline.graph != nil && pipeline.graph.YieldedFiles > 0 {
		printInvocation(
			invocation,
			accountOutput(invocation, invocation.streams.output),
			"left %d files the tsconfig includes to the nearer tsconfigs that own them, whose runs check them\n",
			pipeline.graph.YieldedFiles,
		)
	}

	// The graph's line is out before the fix phase's wait.
	streams.Show(invocation.streams.output)

	if pipeline.graphTiming != nil && pipeline.graph != nil {
		printGraphTiming(invocation.streams.output, pipeline.graphTiming, pipeline.buildDuration,
			pipeline.contentPackOpened, pipeline.graph.Workers())
	}
	return nil
}

// openReport opens the run's account of its phases, and leads the output with what the program couldn't load.
//
// Mutates: invocation the summary is given the files in scope and what is missing
func (pipeline *runPipeline) openReport(invocation *cohereInvocation, options *runOptions, location projectLocation) {
	// What the footer says, filled in as the phases finish. Checked is what a phase examined, so it starts at none:
	// the type check sets it to the files it reports on (finishScopedTypeCheck), and lint replaces the counts with
	// its own (#1hva1ya). Whether that is nothing is decided once they are done (settleNothingChecked).
	invocation.summary.FilesInScope, invocation.summary.FilesChecked = len(pipeline.projectFiles), 0

	// A generated file the program asks for and nobody has generated yet (#wxsqavy) leads the output, and
	// while one is missing every lint fix is held (#46ern7e): a rule reads the names that file declares as
	// unresolved, and on a fresh Next clone one renamed PageProps to PageProperties in 39 files. Any other
	// input the program could not load, a package, a types entry or a source file, holds them the same way
	// (#4jxsbzr). Formatting reads no names, so it still runs. See missing_generated.go.
	if pipeline.graph != nil {
		pipeline.missingInputs = pipeline.graph.MissingInputs(generatedOutputUnder(location.Root))
	}
	printMissingInputs(invocation, pipeline.missingInputs)
	invocation.summary.Gaps.MissingGenerated = missingGeneratedTargets(pipeline.missingInputs, location.Root)
	invocation.summary.Gaps.FormattingNotChecked = !options.runFix
	pipeline.report = &pipelineReport{
		invocation:     invocation,
		graph:          pipeline.buildDuration,
		processStart:   invocation.started,
		filesInScope:   len(pipeline.projectFiles),
		filesInProgram: pipeline.wholeProgramCount,
		graphSkipped:   pipeline.graph == nil,
		rootNote:       location.rootNote(),
		cacheOff:       invocation.cacheOff,
	}
	pipeline.walkStands = "nothing was rewritten"
}

// configure gives the program its rules and attaches the caches, once for the fix phase and lint alike: fixing needs to
// know which rules apply to which files as much as lint does.
//
// Mutates: invocation the caches are attached to it, and the summary says what the settings turned off
func (pipeline *runPipeline) configure(invocation *cohereInvocation, options *runOptions,
	location projectLocation) error {
	// `--format-only` proposes no fixes, so it reads no rules and its verdict cannot hang on their config.
	if (options.runFix && !options.formatOnly) || options.runLint {
		loaded, configureLintError := configureLint(invocation, pipeline.graph, location, pipeline.lintAhead)
		if configureLintError != nil {
			return configureLintError
		}
		pipeline.lintConfiguration, pipeline.graph.ReportsTypes = loaded, options.runTypes
		found, restatedSettingsError := restatedSettingsOf(pipeline.lintConfiguration, pipeline.yield,
			pipeline.writeScope, pipeline.lintScope,
			pipeline.repositoryRoot)
		if restatedSettingsError != nil {
			return restatedSettingsError
		}
		pipeline.restated = found
		// What a library's run leaves of the test material rule, for the summary's gaps.
		invocation.testSupportFilesNotJudged = testSupportFilesNotJudged(pipeline.lintConfiguration)
		writeSetsLine(accountOutput(invocation, invocation.streams.output), pipeline.lintConfiguration)
		// What release judged each nested repository whose own pin names another: its pin never refuses the run.
		invocation.summary.NestedPins = nestedPinsOf(pipeline.lintConfiguration, runningRelease(invocation))
		noteUntracedWorkers(invocation, pipeline.lintConfiguration)
		noteKnownBuilds(invocation, pipeline.lintConfiguration)
		// The run cache's second layer, attached once the config is known and before anything walks.
		attachFindingsCache(invocation, pipeline.graph, location)
		attachSavedFindings(invocation, pipeline.graph, location)
	}
	// A run the run cache does not record still replays and records the types section. See programCaches.
	if options.runTypes {
		attachTypesCache(invocation, pipeline.graph, location)
	}

	// Once the findings, the shapes and the types section are all attached, since a fingerprint reads what they set.
	// Beside the types plan and what else comes before the walk, whose workers wait for the slowest of them.
	if pipeline.graph != nil && (options.runLint || options.runFix) {
		pipeline.graph.BeginProgramFingerprints(pipeline.projectFiles, registry.All())
	}

	// The types phase's checking is done inside the fix phase's walk: each worker checks every file its checkers
	// report before any rule of its runs, so what a rule asks a checker can never reach the verdict (#hd4yar8), and
	// the check and the walk never fight over a checker (#679s763). With the types section, only the files whose
	// shape moved are checked there, and the rest replay. Its result is used only if the walk leaves this graph in
	// place. See program.FusedCheck.
	if options.runTypes && options.runFix && !options.formatOnly && len(pipeline.projectFiles) > 0 {
		fuseTypeCheck(invocation, pipeline.graph)
	}
	return nil
}
