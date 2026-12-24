package driver

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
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
	checked []*ast.Diagnostic
	done    chan struct{}

	// globals is the check's errors that belong to no file, and globalsClean whether it found any anywhere, both of the
	// check itself: a checker read once rules have asked it something can hold an error of theirs (#cwa99jn).
	globals      []*ast.Diagnostic
	globalsClean bool

	// stoppedAtSyntax is whether some file didn't parse, so checked is the syntax errors alone and says nothing of any
	// file's types.
	stoppedAtSyntax bool
	// past is what the check says of the types once it is asked to go on past the files that don't parse
	// (goPastSyntax), and isPast whether it was.
	past   []*ast.Diagnostic
	isPast bool

	// reuse is the types section of the run cache's table, nil when this run is not recorded. replayed is
	// how many files' semantic diagnostics the check took from it rather than checking.
	reuse    *program.TypeDiagnosticsReuse
	replayed int
	// isReplay is whether the check went through that section, and so asked the files it reports on alone
	// (program.Graph.CheckedFiles), where any other asks every file of the program.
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
// A warm check replays through the types section alone, never through the compiler's own incremental build info,
// whatever the tsconfig's `incremental` says. That build info knows less than the section's key does: it takes no
// notice of a referenced project's options, so a runtime reported a clean check that a cold one contradicts (#4xc7d6v).
//
// Nothing ever cancels it. The compiler's whole-program check is not cancellable part way: a checker that
// sees its context end marks itself cancelled and the compiler hands it the next file anyway, where it
// panics on a goroutine nothing here can recover. A check whose graph is replaced is retired instead (see
// program.Graph.Retire), left to finish, and its result dropped.
func startTypeCheck(callerContext context.Context, graph *program.Graph, caches *programCaches) *typeCheck {
	checkContext := callerContext
	check := &typeCheck{graph: graph, done: make(chan struct{})}
	if caches != nil {
		check.reuse = caches.types
	}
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
		parts := graph.AllDiagnosticParts(checkContext)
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

// goPastSyntax is what a check that stopped at a file that doesn't parse says of the types of the others, made once.
// The first to ask has to ask before any rule asks the graph's checkers anything, or be a check its walk made
// (program.Graph.PartsPastSyntax).
func (check *typeCheck) goPastSyntax(callerContext context.Context) []*ast.Diagnostic {
	if !check.isPast {
		started := time.Now()
		parts, isReplay := check.graph.PartsPastSyntax(callerContext, check.reuse)
		check.past, check.isPast, check.isReplay = parts.All(), true, isReplay
		check.globals, check.globalsClean = parts.Global, parts.GlobalsClean()
		if isReplay {
			check.replayed = check.reuse.Replayed()
		}
		check.elapsed += time.Since(started)
	}
	return check.past
}

// unparsedBeside is the files a check stopped at, by name, when none is among judged, the files the run answers for,
// and nil when one is or the check stopped at none. tsc stops at a syntax error anywhere, and so does a run at one it
// reports. One in a file it says nothing of, which the settings ignore or an installed package holds say, would end the
// check with nobody told, so there the check goes on (#gxf5j6t).
func (check *typeCheck) unparsedBeside(judged []*ast.SourceFile) []string {
	if !check.stoppedAtSyntax {
		return nil
	}
	isJudged := make(map[*ast.SourceFile]bool, len(judged))
	for _, sourceFile := range judged {
		isJudged[sourceFile] = true
	}
	var unparsed []string
	for _, diagnostic := range check.checked {
		if diagnostic.File() == nil || isJudged[diagnostic.File()] {
			return nil
		}
		unparsed = append(unparsed, diagnostic.File().FileName().AsString())
	}
	slices.Sort(unparsed)
	return slices.Compact(unparsed)
}

// finishTypeCheck waits for the check and returns the diagnostics that belong to files, plus the program's own, and the
// names of the files that don't parse where the check went on past them (unparsedBeside). judged is the files the run
// answers for, files among them.
func finishTypeCheck(
	callerContext context.Context,
	check *typeCheck,
	files []*ast.SourceFile,
	judged []*ast.SourceFile,
) ([]*ast.Diagnostic, []string) {
	check.wait()
	checked := check.checked
	unparsed := check.unparsedBeside(judged)
	if len(unparsed) > 0 {
		checked = check.goPastSyntax(callerContext)
	}

	ours := make(map[*ast.SourceFile]struct{}, len(files))
	for _, sourceFile := range files {
		ours[sourceFile] = struct{}{}
	}
	diagnostics := append(check.graph.ConfigurationDiagnostics(), check.globals...)
	if check.reuse != nil {
		check.reuse.FinishGlobals(check.globalsClean)
	}
	for _, diagnostic := range checked {
		// A diagnostic with no file is about the program rather than about any one file, so it is ours
		// by default: dropping it would hide exactly the configuration errors that matter most.
		if sourceFile := diagnostic.File(); sourceFile != nil {
			if _, isOurs := ours[sourceFile]; !isOurs {
				continue
			}
		}
		diagnostics = append(diagnostics, diagnostic)
	}
	return diagnostics, unparsed
}

// finishScopedTypeCheck finishes the check over the files the settings leave type-checked, and returns them with
// the diagnostics of those no runtime holds (#cxeq6jw). The settings say which files a plain ignore keeps out of every
// check: the caller loads them when lint did not, since `--types` once reported the type errors of files the settings
// never check. Until lint counts its own, the summary counts here as in a run lint reaches: a file a plain ignore
// matched is not checked, and one an entry keeping the type check matched is types-only. Every file lint checks the
// type check reports on, so with none to report on the run checked nothing, and what kept each file out is counted
// here, where the settings are (#08cv2mp).
//
// imported is the files in scope that the project imports and its tsconfig doesn't name
// (program.Graph.ImportedFiles). They are reported on as the project's own are, ignores and runtimes and all, and
// counted apart, since nothing else reads them (runSummary.FilesImported).
//
// heldByRuntimes is every such file and every project file that some runtime's program holds (checkRuntimes), whose
// type errors that runtime reports, so the base program reports the rest; nil when the project names no runtime. The
// counts are over the whole scoped list either way: every file a runtime reports on is in it, and a file two runtimes
// hold is still one file.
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
	imported []*ast.SourceFile,
	heldByRuntimes map[tspath.PathKey]struct{},
) ([]*ast.SourceFile, []*ast.Diagnostic) {
	typeChecked, typesOnly := typeCheckedFiles(projectFiles, projectSettings)
	invocation.summary.FilesInScope = len(typeChecked) - typesOnly
	invocation.summary.FilesChecked, invocation.summary.FilesTypesOnly = invocation.summary.FilesInScope, typesOnly
	if len(typeChecked) == 0 {
		addTypeScriptExcluded(invocation, graph, projectFiles, projectSettings, location.Root)
	}
	importedChecked, _ := typeCheckedFiles(imported, projectSettings)
	invocation.summary.FilesImported = len(importedChecked)
	typeChecked = slices.Concat(typeChecked, importedChecked)
	reported := typeChecked
	if heldByRuntimes != nil {
		reported = make([]*ast.SourceFile, 0, len(typeChecked))
		for _, sourceFile := range typeChecked {
			if _, held := heldByRuntimes[sourceFile.PathKey()]; !held {
				reported = append(reported, sourceFile)
			}
		}
	}
	diagnostics, unparsed := finishTypeCheck(callerContext, check, reported, typeChecked)
	noteUnparsed(invocation, unparsed, location.Root)
	return typeChecked, diagnostics
}

// noteUnparsed names each of files, ones that don't parse and that the run says nothing else of, once in the run
// however many programs hold it. What a rule or the check was told of a type from one is what the parser could make of
// it.
//
// Mutates: invocation the files are among its summary's gaps
func noteUnparsed(invocation *cohereInvocation, files []string, root string) {
	gaps := &invocation.summary.Gaps
	for _, fileName := range files {
		named := namedFrom(root, fileName)
		if slices.Contains(gaps.Unparsed, named) {
			continue
		}
		gaps.Unparsed = append(gaps.Unparsed, named)
		fmt.Fprintf(accountOutput(invocation, invocation.streams.output),
			"  checked without %s, which doesn't parse, so what it exports may read as `any` or as missing\n", named)
	}
	slices.Sort(gaps.Unparsed)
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
		nil,
		nil,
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
