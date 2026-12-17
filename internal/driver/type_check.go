package driver

import (
	"context"
	"fmt"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/command_line/sentence"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// collectTypeDiagnostics gathers the compiler's own findings for our files.
//
// The program is checked as a whole and then filtered down, rather than asked file by file. That
// ordering is load-bearing for speed and not at all for correctness: see Graph.AllDiagnostics. It
// does mean the compiler also checks the 6,500 third-party declarations, which is unavoidable (they
// have to be checked for our files to mean anything), and their findings are dropped here because
// nobody working in this repo can act on them.
//
// When the tsconfig is incremental, the check runs warm: files whose contents have not changed
// since the last run are not re-checked. Measured on the ahra tree, 1149ms cold against 380ms
// warm, with the finding set identical in both directions. A tsconfig without `incremental`
// falls back to the full pass, which is also what happens on the first run, after a toolchain
// version change, and any time the build info cannot be read.
//
// The build info is written even when this run reports findings, and that is deliberate: it
// records which files were checked, not whether they passed. A file that type-checked and
// produced a diagnostic was still checked. Discarding that on failure would make the slow path
// the one a person hits while iterating on an error, which is exactly the loop where the pause
// costs most.
//
// buildInformation is where the build info is kept, the run's cache directory for the project, and the zero store under
// `--no-cache`, when the build info is neither read nor written: the whole program is checked, as it is for a
// tsconfig that is not incremental. It is never the config's own build-info path, which is in the tree being
// judged (see program.Graph.NewIncrementalSession). typesBuildInformationStore names it.
//
// persist is false under `--no-fix`. The build info is still read, so the run is as warm as the last
// writing run left it, and only the write is withheld. A `--no-fix` run is therefore warm against a
// slightly older snapshot rather than cold, which costs it the files changed since then and nothing
// else; reading costs nothing the promise forbids, and refusing to read would make every CI run cold
// for no reason.
func collectTypeDiagnostics(
	invocation *cohereInvocation,
	callerContext context.Context,
	graph *program.Graph,
	files []*ast.SourceFile,
	buildInformation program.BuildInformationStore,
	persist bool,
) []*ast.Diagnostic {
	return finishTypeCheck(
		invocation,
		callerContext,
		startTypeCheck(invocation, callerContext, graph, buildInformation, invocation.baseCaches()),
		files,
		persist,
	)
}

// typeCheck is TypeScript's own checking of a graph, under way or done.
type typeCheck struct {
	graph   *program.Graph
	session *program.IncrementalSession
	checked []*ast.Diagnostic
	done    chan struct{}

	// reuse is the types section of the run cache's table, nil when this run is not recorded. replayed is
	// how many files' semantic diagnostics the check took from it rather than checking.
	reuse    *program.TypeDiagnosticsReuse
	replayed int

	// elapsed is how long the checking itself took, and finished when it ended, both set as it finishes. The
	// phase reports these rather than its wait, which is nothing when the check ran alongside the walk.
	elapsed  time.Duration
	finished time.Time
}

// startTypeCheck begins checking every file, and returns at once.
//
// It runs alongside the fix phase's walk rather than after it. Both use the same checkers, each file under
// its own checker's lock, so on one checker the two take turns while different checkers go on in parallel:
// the run ends when the slowest checker has done its walk and its check, rather than after the slowest
// walk and then the whole check. Traced on ahra (#zqsdzbq), the check was a separate 0.1 to 0.2s after a
// walk whose slowest checker set its end.
//
// Only the per-file checking starts early. What reads every checker at once, the global and config
// diagnostics, waits for finishTypeCheck, when the walk has let go of them.
//
// Nothing ever cancels it. The compiler's whole-program check is not cancellable part way: a checker that
// sees its context end marks itself cancelled and the compiler hands it the next file anyway, where it
// panics on a goroutine nothing here can recover. A check whose graph is replaced is retired instead (see
// program.Graph.Retire), left to finish, and its result dropped.
func startTypeCheck(
	invocation *cohereInvocation,
	callerContext context.Context,
	graph *program.Graph,
	buildInformation program.BuildInformationStore,
	caches *programCaches,
) *typeCheck {
	checkContext := callerContext
	check := &typeCheck{graph: graph, done: make(chan struct{})}
	if caches != nil {
		check.reuse = caches.types
	}
	// One session across check-then-write. The build info has to be emitted from the same
	// incremental program that did the checking: that program's snapshot is what records which
	// files were checked, and emitting from a second one writes a build info that skips nothing
	// while looking correct. See program.IncrementalSession.
	go func() {
		// A test instrument: hold the check until the fix phase and any rebuild are over, so a test can put
		// the rebuild ahead of the check every time rather than by luck. See releaseEarlyTypeCheck.
		if invocation.environmentValue("COHERE_TEST_HOLD_EARLY_CHECK") != "" {
			<-invocation.earlyTypeCheckReleased
		}
		start := time.Now()
		defer close(check.done)
		defer func() { check.elapsed, check.finished = time.Since(start), time.Now() }()
		// Begun here rather than before, since reading the build info and snapshotting the program is work
		// too, and it overlaps the walk as well as the check does.
		// Files whose shape fingerprint has not moved replay their semantic diagnostics, and only the rest are
		// checked. See program.TypeDiagnosticsReuse.
		if check.reuse != nil {
			if parts, reused := graph.CheckReusing(checkContext, check.reuse); reused {
				check.checked, check.replayed = parts.All(), check.reuse.Replayed()
				return
			}
		}
		check.session = graph.NewIncrementalSession(buildInformation)
		var parts program.TypeDiagnosticParts
		switch {
		case graph.FusedCheck != nil && check.session == nil:
			// The walk checked the files it visited, and this checks the rest.
			parts = graph.FusedCheck.DiagnosticParts(checkContext, graph)
		case check.session != nil:
			parts = check.session.DiagnosticParts(checkContext)
		default:
			parts = graph.AllDiagnosticParts(checkContext)
		}
		check.checked = parts.All()
		if check.reuse != nil {
			graph.RecordFull(checkContext, check.reuse, parts)
		}
	}()
	return check
}

// wait returns once the check is done.
func (check *typeCheck) wait() {
	<-check.done
}

// typesBuildInformationStore is where the type check keeps the incremental build info for the project at root: the
// run's cache directory for it, under this binary's identity, or none under `--no-cache`, which reads and writes no
// cache.
//
// The identity is the run cache's binary part, its resolved path, size and modification time, and the build a run in
// process runs as (Request.Provenance), as beginRunCacheSession keys a run: a build info another cohere wrote holds
// its checker's verdicts, which this one must never take. A binary it cannot read is no store, so a cold check.
func typesBuildInformationStore(invocation *cohereInvocation, root string) program.BuildInformationStore {
	if invocation.cacheOff {
		return program.BuildInformationStore{}
	}
	keyParts, keyError := program.RunCacheKeyPartsOfRunning(
		invocation.executable, invocation.runningExecutable, nil, "", fmt.Sprintf("build=%#v", invocation.provenance),
	)
	if keyError != nil {
		return program.BuildInformationStore{}
	}
	return program.BuildInformationStore{
		Directory: invocation.cacheDirectory(root),
		Binary:    keyParts.Binary + " " + keyParts.Facts,
	}
}

// releaseEarlyTypeCheck lets a held check start. Called when the fix phase is over, whether or not anything
// was held.
func releaseEarlyTypeCheck(invocation *cohereInvocation) {
	invocation.releaseEarlyTypeCheckOnce.Do(func() { close(invocation.earlyTypeCheckReleased) })
}

// finishTypeCheck waits for the check, writes the build info if asked, and returns the diagnostics that
// belong to files, plus the program's own.
func finishTypeCheck(
	invocation *cohereInvocation,
	callerContext context.Context,
	check *typeCheck,
	files []*ast.SourceFile,
	persist bool,
) []*ast.Diagnostic {
	<-check.done

	// The read already happened when the session began; only the write is conditional.
	if check.session != nil && persist {
		if writeDiagnostics := check.session.Write(callerContext); len(writeDiagnostics) > 0 {
			// A failed build-info write must not pass silently. The next run would be cold while
			// this one reported success, and the symptom is a saving that quietly never appears.
			for _, diagnostic := range writeDiagnostics {
				fmt.Fprintf(invocation.streams.errors, "cohere: %s\n",
					sentence.Of(fmt.Sprintf("writing the incremental cache: %s", diagnostic.MessageKey())))
			}
			showWarning(invocation)
		}
	}

	ours := make(map[*ast.SourceFile]struct{}, len(files))
	for _, sourceFile := range files {
		ours[sourceFile] = struct{}{}
	}
	diagnostics := check.graph.ConfigurationDiagnostics(callerContext)
	if check.reuse != nil {
		check.reuse.FinishGlobals(len(check.graph.Program.GetGlobalDiagnostics(callerContext)) == 0)
	}
	for _, diagnostic := range check.checked {
		// A diagnostic with no file is about the program rather than about any one file, so it is ours
		// by default: dropping it would hide exactly the configuration errors that matter most.
		if sourceFile := diagnostic.File(); sourceFile != nil {
			if _, isOurs := ours[sourceFile]; !isOurs {
				continue
			}
		}
		diagnostics = append(diagnostics, diagnostic)
	}
	return diagnostics
}

// finishScopedTypeCheck finishes the check over the files the settings leave type-checked, and returns them with
// the diagnostics of those no runtime holds (#cxeq6jw). The settings say which files a plain ignore keeps out of every
// check: the caller loads them when lint did not, since `--types` once reported the type errors of files the settings
// never check. Until lint counts its own, the summary counts here as in a run lint reaches: a file a plain ignore
// matched is not checked, and one an entry keeping the type check matched is types-only. Every file lint checks the
// type check reports on, so with none to report on the run checked nothing, and what kept each file out is counted
// here, where the settings are (#08cv2mp).
//
// heldByRuntimes is every project file some runtime's program holds (checkRuntimeTypes), whose type errors that
// runtime reports, so the base program reports the rest; nil when the project names no runtime. The counts are over
// the whole scoped list either way: every file a runtime reports on is in it, and a file two runtimes hold is still
// one file.
//
// Mutates: invocation the files the type check judged are the run's summary counts
func finishScopedTypeCheck(
	invocation *cohereInvocation,
	callerContext context.Context,
	check *typeCheck,
	graph *program.Graph,
	location projectLocation,
	projectSettings *settings.Configuration,
	projectFiles []*ast.SourceFile,
	heldByRuntimes map[tspath.PathKey]struct{},
	persist bool,
) ([]*ast.SourceFile, []*ast.Diagnostic) {
	typeChecked, typesOnly := typeCheckedFiles(projectFiles, projectSettings)
	invocation.summary.FilesInScope = len(typeChecked) - typesOnly
	invocation.summary.FilesChecked, invocation.summary.FilesTypesOnly = invocation.summary.FilesInScope, typesOnly
	if len(typeChecked) == 0 {
		addTypeScriptExcluded(invocation, graph, projectFiles, projectSettings, location.Root)
	}
	reported := typeChecked
	if heldByRuntimes != nil {
		reported = make([]*ast.SourceFile, 0, len(typeChecked))
		for _, sourceFile := range typeChecked {
			if _, held := heldByRuntimes[sourceFile.PathKey()]; !held {
				reported = append(reported, sourceFile)
			}
		}
	}
	return typeChecked, finishTypeCheck(invocation, callerContext, check, reported, persist)
}

// typesPhaseSettings is the settings the types phase reads, which say which files a plain ignore keeps out of every
// check and which runtimes each repository's files run in: lintConfiguration when the fix phase or lint loaded it, and
// otherwise loaded here, for a run that neither fixes nor lints, with each nested repository's attached, whose own
// ignores decide which of its files keep the type check, after its parent's.
func typesPhaseSettings(
	graph *program.Graph,
	location projectLocation,
	lintConfiguration *settings.Configuration,
) (*settings.Configuration, error) {
	if lintConfiguration != nil {
		return lintConfiguration, nil
	}
	loaded, loadError := loadLintConfiguration(graph, location)
	if loadError != nil {
		return nil, fmt.Errorf("loading the lint config: %w", loadError)
	}
	if _, attachNestedConfigurationsError := attachNestedConfigurations(
		graph,
		location,
		loaded,
	); attachNestedConfigurationsError != nil {
		return nil, attachNestedConfigurationsError
	}
	return loaded, nil
}

// typeCheckedFiles is files less those a plain ignore matched, the files the type check reports on, and how many
// of those kept an entry naming `"check": "Types"` matched (#cxeq6jw). A plain ignore means never checked at all,
// so the files it matched are left out here and finishTypeCheck drops their type errors as it drops a
// dependency's: the whole program is still checked, since our files' types depend on theirs, and nothing found in
// them is said. An entry keeping the type check keeps them, never linted or formatted, and counted apart.
// ignores is the run's settings, nil when there are none, which ignores nothing.
func typeCheckedFiles(files []*ast.SourceFile, ignores *settings.Configuration) ([]*ast.SourceFile, int) {
	if ignores == nil {
		return files, 0
	}
	checked := make([]*ast.SourceFile, 0, len(files))
	typesOnly := 0
	for _, sourceFile := range files {
		resolved := ignores.Resolve(sourceFile.FileName().AsString())
		if resolved.Ignored && !resolved.TypesOnly {
			continue
		}
		if resolved.TypesOnly {
			typesOnly++
		}
		checked = append(checked, sourceFile)
	}
	return checked, typesOnly
}
