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

// typeCheck is TypeScript's own checking of a graph, under way or done.
//
// The program is checked as a whole and then filtered down, rather than asked file by file. That ordering is
// load-bearing for speed and not at all for correctness: see Graph.AllDiagnostics. It does mean the compiler also
// checks the 6,500 third-party declarations, which is unavoidable (they have to be checked for our files to mean
// anything), and their findings are dropped here because nobody working in this repo can act on them.
type typeCheck struct {
	graph   *program.Graph
	session *program.IncrementalSession
	checked []*ast.Diagnostic
	done    chan struct{}

	// globals is the check's errors that belong to no file, and globalsClean whether it found any anywhere, both of the
	// check itself: a checker read once rules have asked it something can hold an error of theirs (#cwa99jn).
	globals      []*ast.Diagnostic
	globalsClean bool

	// stoppedAtSyntax is whether some file didn't parse, so checked is the syntax errors alone and says nothing of any
	// file's types.
	stoppedAtSyntax bool

	// reuse is the types section of the run cache's table, nil when this run is not recorded. replayed is
	// how many files' semantic diagnostics the check took from it rather than checking.
	reuse    *program.TypeDiagnosticsReuse
	replayed int
	// isReplay is whether the check went through that section, and so asked the project's files alone, where any other
	// asks every file of the program.
	isReplay bool

	// elapsed is how long the checking itself took, and finished when it ended, both set as it finishes. The
	// phase reports these rather than its wait.
	elapsed  time.Duration
	finished time.Time
}

// startTypeCheck begins checking graph, and returns at once. finishTypeCheck waits for it.
//
// A graph whose walk did its checking (program.FusedCheck, the project's own program in a run that fixes) is only
// assembled here, from what each walk worker checked and captured before any rule of its ran, and through the types
// section where the check replayed: a rule's question can write a diagnostic into a checker, so nothing here reads
// a checker the walk's rules have asked (#hd4yar8). Any other graph is checked here, with nothing walking it: a
// rebuilt graph, a run that does not fix, a runtime's program.
//
// buildInformation is where a runtime's program keeps its incremental build info, its slot's own directory (see
// runtimeBuildInformationStore), and the zero store for the project's own program, whose warm runs replay through
// the types section. With a store, files whose contents have not changed since the last run are not re-checked:
// measured on the ahra tree, 1149ms cold against 380ms warm, with the finding set identical in both directions. A
// tsconfig without `incremental` falls back to the full pass, as does the first run, a toolchain version change, and
// any time the build info cannot be read. finishTypeCheck writes it, even when the run reports findings: it records
// which files were checked, not whether they passed, and discarding it on failure would make the slow path the one a
// person hits while iterating on an error. It is never the config's own build-info path, which is in the tree being
// judged (see program.Graph.NewIncrementalSession).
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
		start := time.Now()
		defer close(check.done)
		defer func() { check.elapsed, check.finished = time.Since(start), time.Now() }()
		if graph.FusedCheck != nil {
			parts := graph.FusedCheck.DiagnosticParts(checkContext, graph)
			check.take(parts)
			switch {
			case graph.FusedCheck.Reused():
				check.replayed, check.isReplay = check.reuse.Replayed(), true
			case check.reuse != nil:
				graph.RecordFull(checkContext, check.reuse, parts)
			}
			return
		}
		// Files whose shape fingerprint has not moved replay their semantic diagnostics, and only the rest are
		// checked. See program.TypeDiagnosticsReuse.
		if check.reuse != nil {
			if parts, reused := graph.CheckReusing(checkContext, check.reuse); reused {
				check.take(parts)
				check.replayed, check.isReplay = check.reuse.Replayed(), true
				return
			}
		}
		// Begun here rather than before, since reading the build info and snapshotting the program is work too.
		check.session = graph.NewIncrementalSession(buildInformation)
		var parts program.TypeDiagnosticParts
		if check.session != nil {
			parts = check.session.DiagnosticParts(checkContext)
		} else {
			parts = graph.AllDiagnosticParts(checkContext)
		}
		check.take(parts)
		if check.reuse != nil {
			graph.RecordFull(checkContext, check.reuse, parts)
		}
	}()
	return check
}

// take keeps what a check found.
func (check *typeCheck) take(parts program.TypeDiagnosticParts) {
	check.checked, check.globals, check.globalsClean = parts.All(), parts.Global, parts.GlobalsClean()
	check.stoppedAtSyntax = len(parts.Syntactic) > 0
}

// wait returns once the check is done.
func (check *typeCheck) wait() {
	<-check.done
}

// typesBuildInformationStore is where a runtime's program keeps its incremental build info for the project at root:
// the run's cache directory for it, under this binary's identity, or none under `--no-cache`, which reads and writes
// no cache. runtimeBuildInformationStore names each runtime's slot below it.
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

// finishTypeCheck waits for the check, writes the build info if asked, and returns the diagnostics that
// belong to files, plus the program's own. persist is false under `--no-fix`, which promises not to write a byte: the
// build info is still read, so the run is as warm as the last writing run left it, and only the write is withheld.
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
	diagnostics := append(check.graph.ConfigurationDiagnostics(), check.globals...)
	if check.reuse != nil {
		check.reuse.FinishGlobals(check.globalsClean)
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
