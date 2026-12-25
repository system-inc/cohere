package program

import (
	"context"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
)

// FusedCheck is a run's type check done inside the walk: each worker checks, on its own checker, every file that
// checker will report, before any rule of its walks there (#679s763, #hd4yar8).
//
// # Why the check comes before every rule
//
// A rule's question can write a diagnostic. The checker keeps an error raised by any query in the same per-file
// list a check reads, and reads that list live: `GetTypeFromTypeNode` on an instantiation expression such as
// `Field<FieldNameType>`, which is a value, records TS2749 against its file, and that file's check then reports
// it, after the query or long after (#hd4yar8). Dropping errors raised outside a check would lose real ones, since
// a query can cache the link a later check then reads without raising again, and TypeScript's own answer, a second
// checker for diagnostics, doubles the type graph's memory and work. So the order is the invariant: on each checker,
// every file whose diagnostics this run reads is checked, and its diagnostics captured, before any rule asks that
// checker anything. What a rule asks afterwards changes nothing the check reported, since every read is the
// captured list.
//
// A worker's checker is used by that worker's rules alone: a thief walks a stolen file on its own checker, never
// the owner's. So each worker checks its whole group first, and the files of its checkers the walk never visits
// (a declaration file, a file the config ignores), and only then walks. A stolen file is never checked by its
// thief: its owner checks it in its first pass, whether or not it is stolen before then, while the thief's
// queries land on the thief's checker, which reports nothing for it.
//
// # Why the run checks here and not beside the walk
//
// The whole-program check and the walk want the same checkers. Run beside each other, they took turns at
// every checker's lock and doubled the goroutines asking for cores: measured on a large project, the check slowed from
// 1.6s alone to 2.0 to 2.2s beside the walk and format, and became the run's critical path. And which reached a
// checker first decided whether a rule's query reached the verdict, so the verdict was a race.
//
// # Why the diagnostics are the same
//
// The compiler's whole-program check is itself a goroutine per checker, checking that checker's files one at
// a time and collecting each file's diagnostics as it finishes it (checkerPool.forEachCheckerGroupDo). A
// file checked alone, on the checker that owns it, is the same call on the same checker. What can differ is
// the order a checker sees its files in, and TestEveryFileWalkedOnAForeignCheckerFindsTheSame and
// CheckReusing's own per-file assembly already hold the diagnostics to not depending on it. A type in a generic
// cycle is computed from a canonical root rather than from whatever the checker met first (#rt071h3), so a file
// checked on a foreign checker, as WalkOnForeignCheckers does for every file, reports the same.
//
// # With types reuse
//
// A fused check made with NewFusedCheckReusing checks only the project files whose shape fingerprint moved, the
// plan CheckReusing would make, and its parts replay the rest. Without a usable section it checks every file.
//
// The parts are assembled as AllDiagnosticParts returns them: syntactic diagnostics alone if there are any,
// else bind diagnostics, then every file's semantic diagnostics sorted and deduplicated together, as the
// compiler's whole-program call does.
//
// The errors that belong to no file are each checker's own, and are captured the same way: a worker reads its checker's
// at the end of its first pass, and a checker no worker walks on is read with its files, after the walk (#cwa99jn).
type FusedCheck struct {
	mutex   sync.Mutex
	checked map[*ast.SourceFile][]*ast.Diagnostic
	globals map[*checker.Checker][]*ast.Diagnostic

	// reuse and plan are the types reuse a check made with NewFusedCheckReusing replays through, both nil for a check
	// of every file. planned holds the plan's files, so wants can answer without a scan.
	reuse   *TypeDiagnosticsReuse
	plan    *typesPlan
	planned map[*ast.SourceFile]struct{}
}

// NewFusedCheck is an empty check of every file, for a graph whose walk will do its checking.
func NewFusedCheck() *FusedCheck {
	return &FusedCheck{
		checked: map[*ast.SourceFile][]*ast.Diagnostic{},
		globals: map[*checker.Checker][]*ast.Diagnostic{},
	}
}

// NewFusedCheckReusing is a check that replays through reuse: one that checks only the project files whose shape
// fingerprint moved, where the section allows it, and otherwise every file, as NewFusedCheck does. Reused says which.
func NewFusedCheckReusing(graph *Graph, reuse *TypeDiagnosticsReuse) *FusedCheck {
	check := NewFusedCheck()
	if reuse == nil {
		return check
	}
	plan, planned := graph.planTypesReuse(reuse)
	if !planned {
		return check
	}
	check.reuse, check.plan = reuse, plan
	check.planned = make(map[*ast.SourceFile]struct{}, len(plan.toCheck))
	for _, sourceFile := range plan.toCheck {
		check.planned[sourceFile] = struct{}{}
	}
	return check
}

// Reused reports whether the check replays through types reuse, so its parts record the section themselves rather
// than through RecordFull.
func (check *FusedCheck) Reused() bool {
	return check.plan != nil
}

// wants reports whether this run reads sourceFile's semantic diagnostics: every file for a check of every file, the
// plan's files for a reusing one.
func (check *FusedCheck) wants(sourceFile *ast.SourceFile) bool {
	if check.plan == nil {
		return true
	}
	_, planned := check.planned[sourceFile]
	return planned
}

// replays reports whether this run takes sourceFile's type errors from the last, which gave up on no type in it, or it
// would have kept none. No check replays nothing.
func (check *FusedCheck) replays(sourceFile *ast.SourceFile) bool {
	if check == nil || check.plan == nil {
		return false
	}
	_, isReplayed := check.plan.replayedFiles[sourceFile.FileName().AsString()]
	return isReplayed
}

// isWorkedOut reports whether an earlier run worked out the types of sourceFile, one the compiler skips, and this run
// takes its word: the file and all it can see are as they were (TypesEntry.IsWorkedOut).
func (check *FusedCheck) isWorkedOut(sourceFile *ast.SourceFile) bool {
	return check.replays(sourceFile) && check.plan.entries[sourceFile.FileName().AsString()].IsWorkedOut
}

// checkFile checks one file, unless it was already checked, on the checker that owns checkerFile: the file
// itself, or under WalkOnForeignCheckers, a file of the worker's own group. The checker's lock is taken and released
// inside the call, so it must not be held: the walk calls this in each worker's first pass, before any rule runs.
func (check *FusedCheck) checkFile(
	callerContext context.Context,
	graph *Graph,
	sourceFile *ast.SourceFile,
	checkerFile *ast.SourceFile,
) {
	check.mutex.Lock()
	_, done := check.checked[sourceFile]
	check.mutex.Unlock()
	if done {
		return
	}
	var diagnostics []*ast.Diagnostic
	if checkerFile == sourceFile {
		diagnostics = graph.Program.GetSemanticDiagnostics(callerContext, sourceFile)
	} else {
		diagnostics = semanticDiagnosticsOn(callerContext, graph.Program, sourceFile, checkerFile)
	}
	check.mutex.Lock()
	check.checked[sourceFile] = diagnostics
	check.mutex.Unlock()
}

// captureGlobals keeps the errors that belong to no file on the checker that owns checkerFile, unless it already has
// them. A worker calls it once its first pass is over and before any rule of its asks that checker anything. The
// checker's lock is taken and released inside the call, as checkFile's is.
func (check *FusedCheck) captureGlobals(callerContext context.Context, graph *Graph, checkerFile *ast.SourceFile) {
	fileChecker, release := graph.CheckerForFile(callerContext, checkerFile)
	defer release()
	check.mutex.Lock()
	_, captured := check.globals[fileChecker]
	check.mutex.Unlock()
	if captured {
		return
	}
	globals := fileChecker.GetGlobalDiagnostics()
	check.mutex.Lock()
	check.globals[fileChecker] = globals
	check.mutex.Unlock()
}

// globalDiagnostics is every checker's captured errors that belong to no file, as the compiler's own read of them all
// returns them, reading here each checker no worker walked on, which no rule has asked anything.
func (check *FusedCheck) globalDiagnostics(callerContext context.Context, graph *Graph) []*ast.Diagnostic {
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		owner, release := graph.Program.GetTypeCheckerForFile(callerContext, sourceFile)
		release()
		if _, captured := check.globals[owner]; !captured {
			check.captureGlobals(callerContext, graph, sourceFile)
		}
	}
	var globals []*ast.Diagnostic
	for _, each := range check.globals {
		globals = append(globals, each...)
	}
	return compiler.SortAndDeduplicateDiagnostics(globals)
}

// checkPass is one file a worker checks before it walks, on the checker that owns checkerFile.
type checkPass struct {
	sourceFile  *ast.SourceFile
	checkerFile *ast.SourceFile
}

// firstPasses is what each worker checks before any rule of its runs: every file of its group the run reads, and
// every program file the walk never visits that sits on a checker the worker walks on. A file on a checker no
// worker walks on is left to DiagnosticParts, after the walk, which no rule's question can reach.
//
// Under WalkOnForeignCheckers a worker walks another worker's group on its own checker, so it checks that group
// there, as the instrument means every file to be checked and walked on a checker that does not own it.
func (check *FusedCheck) firstPasses(
	callerContext context.Context,
	graph *Graph,
	files []*ast.SourceFile,
	assignments [][]int,
	queues []*walkQueue,
	homeFiles []*ast.SourceFile,
) [][]checkPass {
	passes := make([][]checkPass, len(assignments))
	walked := make(map[*ast.SourceFile]struct{}, len(files))
	walkingWorker := map[*checker.Checker]int{}
	for worker, indices := range assignments {
		for _, index := range indices {
			walked[files[index]] = struct{}{}
			owner, release := graph.Program.GetTypeCheckerForFile(callerContext, files[index])
			release()
			walkingWorker[owner] = worker
		}
	}
	for worker, indices := range assignments {
		checkerOf := func(sourceFile *ast.SourceFile) *ast.SourceFile { return sourceFile }
		if graph.WalkOnForeignCheckers {
			if homeFiles[worker] == nil {
				continue
			}
			indices = foreignQueue(queues, homeFiles, worker).indices
			checkerOf = func(*ast.SourceFile) *ast.SourceFile { return homeFiles[worker] }
		}
		for _, index := range indices {
			if check.wants(files[index]) {
				passes[worker] = append(passes[worker], checkPass{files[index], checkerOf(files[index])})
			}
		}
	}
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		if _, isWalked := walked[sourceFile]; isWalked || !check.wants(sourceFile) {
			continue
		}
		owner, release := graph.Program.GetTypeCheckerForFile(callerContext, sourceFile)
		release()
		if worker, walksThere := walkingWorker[owner]; walksThere {
			passes[worker] = append(passes[worker], checkPass{sourceFile, sourceFile})
		}
	}
	return passes
}

// semanticDiagnosticsOn is GetSemanticDiagnostics with the checker that owns checkerFile instead of the one
// that owns sourceFile: the same skip, the same call on the checker, the same filter and sort.
func semanticDiagnosticsOn(
	callerContext context.Context,
	program *compiler.Program,
	sourceFile *ast.SourceFile,
	checkerFile *ast.SourceFile,
) []*ast.Diagnostic {
	if program.SkipTypeChecking(sourceFile, false) {
		return nil
	}
	fileChecker, release := program.GetTypeCheckerForFileExclusive(callerContext, checkerFile)
	diagnostics := compiler.ProgramGetSemanticDiagnosticsWithChecker(program, callerContext, fileChecker, sourceFile)
	release()
	return compiler.FilterAndSortDiagnostics(diagnostics)
}

// Checked is how many files have been checked so far.
func (check *FusedCheck) Checked() int {
	check.mutex.Lock()
	defer check.mutex.Unlock()
	return len(check.checked)
}

// DiagnosticParts is the check's parts, as AllDiagnosticParts would have returned them, or for a reusing check as
// CheckReusing would have, its section recorded. A file the run reads that the walk did not check (one on a
// checker no worker walked on, any file when no walk ran) is checked here, on its own checker, a goroutine per
// checker: no rule has asked that checker anything. A reusing check's reuse records what was replayed and the section
// to save, as CheckReusing does.
func (check *FusedCheck) DiagnosticParts(callerContext context.Context, graph *Graph) TypeDiagnosticParts {
	syntactic := graph.Program.GetSyntacticDiagnostics(callerContext, nil)
	if len(syntactic) > 0 {
		return TypeDiagnosticParts{Syntactic: syntactic, Global: check.globalDiagnostics(callerContext, graph)}
	}
	return check.partsPastSyntax(callerContext, graph)
}

// partsPastSyntax is DiagnosticParts whether or not every file parses, with no word of one that doesn't. The walk's
// workers check each file all the same.
func (check *FusedCheck) partsPastSyntax(callerContext context.Context, graph *Graph) TypeDiagnosticParts {
	programFiles := graph.Program.GetSourceFiles()
	if check.plan != nil {
		programFiles = check.plan.toCheck
	}
	var unchecked []*ast.SourceFile
	check.mutex.Lock()
	for _, sourceFile := range programFiles {
		if _, done := check.checked[sourceFile]; !done {
			unchecked = append(unchecked, sourceFile)
		}
	}
	check.mutex.Unlock()
	for index, diagnostics := range graph.semanticDiagnosticsOf(callerContext, unchecked) {
		check.checked[unchecked[index]] = diagnostics
	}
	if check.plan != nil {
		checked := make([][]*ast.Diagnostic, len(check.plan.toCheck))
		for index, sourceFile := range check.plan.toCheck {
			checked[index] = check.checked[sourceFile]
		}
		parts := graph.finishTypesReuse(callerContext, check.reuse, check.plan, checked)
		parts.Global = check.globalDiagnostics(callerContext, graph)
		return parts
	}
	bind := graph.Program.GetBindDiagnostics(callerContext, nil)

	var semantic []*ast.Diagnostic
	for _, sourceFile := range programFiles {
		semantic = append(semantic, check.checked[sourceFile]...)
	}
	return TypeDiagnosticParts{
		Bind:     bind,
		Semantic: compiler.SortAndDeduplicateDiagnostics(semantic),
		Global:   check.globalDiagnostics(callerContext, graph),
	}
}
