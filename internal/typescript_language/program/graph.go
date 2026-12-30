package program

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/microsoft/TypeScript/tsc/shim/tsoptions"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/cpu_clock"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Graph is a built type graph: the program, and the checkers that answer questions about it.
//
// A Graph is never returned half-built. Build either hands back a Graph whose program resolved, or
// an error. There is no state in between, because the failure this package exists to make
// impossible is a program that silently contains nothing. An empty file list is indistinguishable
// from a clean tree, and that exact confusion let the gate this tool replaces print green over zero
// files for days.
type Graph struct {
	// Program is the compiler's own program handle. Exposed because a rule context carries it and
	// some type questions are asked of the program rather than of a checker.
	Program *compiler.Program

	// Configuration is the resolved tsconfig this graph was built from, kept so a later snapshot can hash
	// what it was built against rather than guess.
	Configuration *tsoptions.ParsedCommandLine

	// ConfigurationFileName is the absolute path of the tsconfig that produced this graph.
	ConfigurationFileName string

	// Anchor is the directory the graph was built in, which every fingerprint names paths relative to, so
	// that two spellings of one directory fingerprint every file alike (#547dhjz). See PathAnchor.
	Anchor PathAnchor

	// contentPack is the pack the program read its files through, and readIdentities the stats it read them
	// under when there was none. See ReadUnchanged.
	contentPack    *ContentPack
	readIdentities *readIdentities

	// byteOrderMarks is the mark each file was read with, and overlaidMarks that of each file the build was given in
	// place of the disk's, by normalized path. See ByteOrderMarkOf.
	byteOrderMarks *byteOrderMarks
	overlaidMarks  map[string]rule.ByteOrderMark

	// configurationReads is what the build read of the configs its options came from. See ConfigurationDigest.
	configurationReads *configurationReads

	// namedRoots are the files the tsconfig named, without the declarations an embedder handed the program
	// (Options.ExtraRoots), which the program's roots hold too. The guard and ProjectFiles read these.
	namedRoots []tspath.RootedFilePath
	// emptyProject is a config whose include matched no file, the compiler's TS18003 its only diagnostic: a project
	// with no file of its language, whose graph holds no file and says nothing of that as a diagnostic.
	emptyProject bool

	// LintConfiguration decides which rules apply to which files, and which files are not linted at all.
	//
	// Nil means every rule applies to every file, which is what the tests and any caller predating
	// this layer expect. The command always loads a real one and fails loudly if it cannot, so the
	// permissive default is reachable only from a caller that chose it deliberately.
	LintConfiguration *settings.Configuration

	// RuleOptions says how to decode each rule's configuration, and which rules cannot run without
	// it. Empty means no rule takes options, which is what a test that did not set one expects.
	RuleOptions settings.OptionsRegistry

	// NestedRuleOptions is the registry each nested repository's settings decode options through, keyed by its
	// settings file (settings.Resolved.SettingsFile), so a relative path option anchors at that repository and reads
	// its own `settings` (#r1wsj43). A file resolved by the run's own settings decodes through RuleOptions, as every
	// file does when this is nil.
	NestedRuleOptions map[string]settings.OptionsRegistry

	// RegisteredRuleNames is every rule the registry holds, whether or not this run selected it.
	//
	// The walk reads it to tell a suppression naming an unknown rule from one naming a real rule that
	// is merely not running here. Nil turns that check off, which is what a test that did not set it
	// expects: without a registry every name would read as unknown.
	RegisteredRuleNames []string

	// RegisteredGuards is the rules each registered rule names among its Guards, by the asking rule's name, for the
	// rules that name any. RulesOffSomewhere reads which rules another may ask about from it. Nil says nothing of who
	// asks, as in a test that did not set it, so any rule may be asked about.
	RegisteredGuards map[string][]string

	// RuleAliases maps each alias a registered rule declares to that rule's name: the other spellings a
	// directive may name it by, such as `nexus/require-await` for `require-await`. Nil declares none, so a
	// directive names a rule only by its registered name or a key the configuration resolves onto it.
	RuleAliases map[string]string

	// CollectTimings turns on per-rule cost measurement for the next Walk.
	//
	// Off by default and guarded at every timing site, so an ordinary run reads no clocks and
	// allocates no accumulators. The instrument should cost nothing when nobody asked for it.
	CollectTimings bool

	// DirectiveVerdictsElsewhere, when set, says for a file whether another walk, over another program that runs
	// the rules this graph's walk leaves out, holds the file's verdicts that depend on every rule: a blanket
	// directive, a name the config turns off, a name no rule answers to, a range written as a line comment. This
	// walk then reports only the names of rules it ran and found dead. Nil, or false, leaves every verdict to this
	// walk, as a file the other walk never dispatches (no rule of its applies) needs.
	DirectiveVerdictsElsewhere func(sourceFile *ast.SourceFile) bool

	// FindingsReuse, when set, lets Walk serve unchanged files' cacheable findings from the last run
	// and records this run's for the next. Nil walks everything, exactly as before it existed.
	FindingsReuse *FindingsReuse

	// keptParts is what rules kept of each file, for the walk under way, nil when nothing is kept (walkKeptParts).
	keptParts *walkKeptParts

	// Readiness, when set, measures every walked file against cohere:adamic for the run's readiness, whatever
	// the project's chain enables. Nil measures nothing and the walk is exactly as before. See Readiness.
	Readiness *Readiness

	// Shapes is every project file's shape for this run (Graph.FileShapes), when the caller computed them.
	// Walk keys shape-keyed rules on them; without them it keys those rules on the type fingerprint.
	Shapes map[string]FileShape

	// projectFiles is the program's files that the tsconfig named, matched once by Build and verified
	// complete there, then widened to the project's files the program holds for a program built from roots
	// and handed them (Options.ProjectFileNames). ProjectFiles returns it rather than recomputing, so the check
	// that every named file made it into the program happens where a failure can be returned instead of panicked.
	projectFiles []*ast.SourceFile

	// importedFiles is what ImportedFiles returns, found once by Build.
	importedFiles []*ast.SourceFile

	// YieldedFiles is how many files the tsconfig named that a nearer one owns, left out of ProjectFiles.
	// See Options.Yielded.
	YieldedFiles int

	// typeGraphOnce and typeGraphParts hold typeGraph's answer, computed once: the type and the shape
	// fingerprints both read it, and the program it describes never changes after Build.
	typeGraphOnce  sync.Once
	typeGraphParts typeGraphParts

	// shapeFingerprints is OwnShapeFingerprints' answer, made on the first ask with shapeComponents, which it adds each
	// file's text to.
	shapeFingerprintsOnce sync.Once
	shapeFingerprints     map[tspath.PathKey][sha256.Size]byte
	shapeComponents       ComponentFingerprints
	// textComponents stands in for shapeComponents in a graph with no Shapes. See ComponentFingerprints.
	textComponentsOnce sync.Once
	textComponents     ComponentFingerprints

	// programFingerprintMemo is programFingerprintsMade's answer.
	programFingerprintsOnce sync.Once
	programFingerprintMemo  *programFingerprintMemo
	// fingerprintsBegun is the goroutines making some of them, which LetGo waits for.
	fingerprintsBegun sync.WaitGroup

	// WalkOnForeignCheckers walks every file on a checker other than its own: a test instrument, for holding a
	// stolen file's findings and type diagnostics to its home checker's. See walkQueue.
	WalkOnForeignCheckers bool

	// CheckerCrashesOn is the name of a file whose type errors nobody hears that a checker panics on: a test
	// instrument, for what a run says of a crash of the compiler's own. See unheardFiles.
	CheckerCrashesOn string

	// FusedCheck, when set, has the next Walk type-check each file it visits, just before the file's rules run,
	// and the types phase read the result rather than check the program itself. Nil walks without checking.
	FusedCheck *FusedCheck

	// ruleSettings is what the answers RuleSettingsFor hands a rule read once per graph. See ruleSettingsMemo.
	ruleSettings ruleSettingsMemo

	// RuleSettingsFrom, when set, is the graph whose files RuleOffSomewhere and RuleOnEverywhere answer from, in
	// place of this one's own: a runtime's program (#zbed9xx) holds only the files its roots reach, and a guard off
	// in a file it doesn't hold is still off somewhere in the project. Its answers, its memo, RulesOffSomewhere and
	// WithdrawnTrusts are then that graph's, which must have the same LintConfiguration and RegisteredRuleNames.
	// Nil answers from this graph's own ProjectFiles.
	RuleSettingsFrom *Graph

	// askedLast, when set, says for a file whether it may be asked about before it replays (askBeforeWalk). Walk
	// leaves every such file for last. See walkRounds.
	askedLast func(sourceFile *ast.SourceFile) bool

	// ReportsTypes is whether the run also checks the program's types and says what it finds, so a type of the
	// project's own that the checker gives up on is the type check's to say and not a rule's. See checkInOrder.
	ReportsTypes bool

	// JudgesOnce has a rule stopped when its types ran out stay stopped, with no judgment in order (checkInOrder): an
	// editor's save, whose answer can't wait for a check of the whole project.
	JudgesOnce bool

	// inOrder is the graph every walk is judged on once one of this graph's stopped a rule, nil before then and where
	// a judgment in order would clear none, which isTriedInOrder tells apart. orderedFor is what it cost.
	inOrder        *Graph
	isTriedInOrder bool
	orderedFor     time.Duration
	// isInOrder is whether this is such a graph, whose program has one checker.
	isInOrder bool

	// typesRanOut is each rule a walk of the graph ended on a file when its types ran out. See rememberTypesThatRanOut.
	typesRanOut []RuleCrash

	// retired is set when the graph describes bytes the run has replaced, by Retire. See there.
	retired atomic.Bool

	// walked is set when Walk begins, from when a rule may have asked any checker of this graph anything. See
	// requireUnaskedCheckers.
	walked atomic.Bool

	// raised is what is known of each checker's errors (raisedErrorsOf), and raisedMutex guards the map, not what it
	// holds.
	raisedMutex sync.Mutex
	raised      map[*checker.Checker]*raisedErrors

	// expected is the files that expect an error, nil before a walk that reads types.
	expected *expectedErrors
	// unheard is the files whose type errors the project asks not to hear, nil before a walk that reads types.
	unheard *unheardFiles

	// checkedFiles are the files whose types were checked, but for those a walk checks itself, and isAllChecked whether
	// every file's were. See groundOf.
	checkedMutex sync.Mutex
	checkedFiles map[*ast.SourceFile]struct{}
	isAllChecked bool

	// typesPlan is what the run replays of the last one's type check, and typesReplayed what it replays through, both
	// nil where it replays none.
	typesPlan     *typesPlan
	typesReplayed *TypeDiagnosticsReuse
}

// Retire marks a graph out of date: the fix phase rewrote files, so a new graph is built from the new bytes.
//
// What a check of this graph found is never recorded into the run cache's types section, since it describes bytes
// that no longer exist. A check still running on it is left to finish rather than cancelled, because the compiler's
// whole-program check cannot be: a checker that sees its context end marks itself cancelled, the compiler then hands
// it the next file in its group, and GetGlobalDiagnostics panics on a compiler goroutine nothing here can recover.
// The gate itself died that way, a bare `cohere` in 5 of 6 runs, when a check ran beside the fix phase's walk and
// the walk's fixes rewrote a file before it finished (#sm79kfv).
func (graph *Graph) Retire() {
	graph.retired.Store(true)
}

// Retired reports whether Retire was called.
func (graph *Graph) Retired() bool {
	return graph.retired.Load()
}

// LetGo drops the program, its checkers and its type check, and everything the rules' caches keep of them, so the
// next collection frees them. They are nearly all of what a run holds once it has walked: 4.1 of a large project's 4.9
// GiB (#a29cv84), which a graph built from the fixed text would otherwise be held beside.
//
// What the graph found stays: its project files, shapes, findings cache and settings, which a rebuilt graph is handed
// (carryCaches). Nothing may ask the graph about its program afterwards, and no rule may still be running over it.
func (graph *Graph) LetGo() {
	if graph.Program == nil {
		return
	}
	// Program fingerprints begun on goroutines of their own read the program and the type graph, and nobody may have
	// waited for some of those begun ahead of the walk (BeginProgramFingerprints).
	graph.fingerprintsBegun.Wait()
	// A type graph begun ahead (StartTypeGraph) reads the program on a goroutine of its own, where a panic ends the
	// process: one being made is waited for, and one that hasn't started never will.
	graph.typeGraphOnce.Do(func() {
		// Nothing is made: nobody may ask for a fingerprint once the program is gone.
	})
	rule.LetGoOf(graph.Program)
	graph.Program, graph.FusedCheck = nil, nil
	if graph.inOrder != nil {
		graph.inOrder.LetGo()
		graph.inOrder = nil
	}
	// What its walks learned of each checker and file holds the program as surely as it does.
	graph.raised, graph.expected, graph.unheard, graph.typesPlan = nil, nil, nil, nil
}

// IsLetGo reports whether the graph let go of its program (LetGo). A nil graph never held one.
func (graph *Graph) IsLetGo() bool {
	return graph != nil && graph.Program == nil
}

// yield takes the files a nearer tsconfig owns out of ProjectFiles, and counts them.
func (graph *Graph) yield(yielded map[string]struct{}) {
	if len(yielded) == 0 {
		return
	}
	kept := graph.projectFiles[:0:0]
	for _, sourceFile := range graph.projectFiles {
		if _, isYielded := yielded[filepath.Clean(filepath.FromSlash(sourceFile.FileName().AsString()))]; isYielded {
			graph.YieldedFiles++
			continue
		}
		kept = append(kept, sourceFile)
	}
	graph.projectFiles = kept
}

// widenProjectFiles makes ProjectFiles every file of the program among names, the roots first and the rest in the
// program's order, and refuses a root not among them. Matched by path key, as verifyProjectFiles matches the roots,
// since a case-insensitive disk can spell one file two ways. See Options.ProjectFileNames.
func (graph *Graph) widenProjectFiles(names []string) error {
	owned := make(map[tspath.PathKey]struct{}, len(names))
	for _, name := range names {
		owned[toPath(name, graph.Anchor.Root(), graph.Configuration.CaseSensitivity())] = struct{}{}
	}
	widened := slices.Clone(graph.projectFiles)
	roots := make(map[tspath.PathKey]struct{}, len(widened))
	for _, root := range widened {
		if _, isOwned := owned[root.PathKey()]; !isOwned {
			return fmt.Errorf("program: the root %s of a program from %s is not among the project's files it was "+
				"given, so the program would report on a file the project does not hold", root.FileName(),
				graph.ConfigurationFileName)
		}
		roots[root.PathKey()] = struct{}{}
	}
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		if _, isRoot := roots[sourceFile.PathKey()]; isRoot {
			continue
		}
		if _, isOwned := owned[sourceFile.PathKey()]; isOwned {
			widened = append(widened, sourceFile)
		}
	}
	graph.projectFiles = widened
	return nil
}

// timedVerify is verifyProjectFiles against the disk, timed when the build is. A build over another
// filesystem asks that one, since the real disk knows nothing of its files.
func (graph *Graph) timedVerify(options Options) (rootsVerdict, []string) {
	inspect := inspectRootOnDisk
	if options.FileSystem != nil {
		inspect = func(fileName string) rootState {
			if options.FileSystem.FileExists(tspath.RootedFilePath(fileName)) {
				return rootReadable
			}
			return rootAbsent
		}
	}
	timing := options.Timing
	if timing == nil {
		return graph.verifyProjectFiles(inspect)
	}
	started := time.Now()
	verdict, missing := graph.verifyProjectFiles(inspect)
	timing.Verify += time.Since(started)
	return verdict, missing
}

// verifyProjectFiles matches the config's files to the program's, keeps the matches for ProjectFiles,
// and says what any missing ones mean.
func (graph *Graph) verifyProjectFiles(inspect func(string) rootState) (rootsVerdict, []string) {
	rootPaths := make(map[tspath.PathKey]string, len(graph.namedRoots))
	for _, fileName := range graph.namedRoots {
		rootPaths[toPath(
			fileName.AsString(),
			graph.Anchor.Root(),
			graph.Configuration.CaseSensitivity(),
		)] = fileName.AsString()
	}

	files := make([]*ast.SourceFile, 0, len(rootPaths))
	loaded := make(map[tspath.PathKey]struct{}, len(rootPaths))
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		if _, isRoot := rootPaths[sourceFile.PathKey()]; isRoot {
			files = append(files, sourceFile)
			loaded[sourceFile.PathKey()] = struct{}{}
		}
	}
	graph.projectFiles = files

	missing := []string{}
	for path, fileName := range rootPaths {
		if _, isLoaded := loaded[path]; !isLoaded {
			missing = append(missing, fileName)
		}
	}
	sort.Strings(missing)
	// The compiler's own extensions, the tsconfig's sourceExtensions with them, so a root the program left out
	// for its extension is told apart from one it loaded under another spelling.
	supported := slices.Concat(tsoptions.GetSupportedExtensions(
		graph.Configuration.CompilerOptions(),
		graph.Configuration.ExtraExtensions(),
	)...)
	return classifyMissingRoots(missing, func(fileName string) rootState {
		state := inspect(fileName)
		if state == rootReadable && !hasExtensionIn(fileName, supported) {
			return rootUnsupported
		}
		return state
	}), missing
}

// hasExtensionIn reports whether a file name ends in one of extensions, compared without case, since a
// case-insensitive disk takes `.TS` as `.ts` and the guard must never call a file unsupported that the
// program would load.
func hasExtensionIn(fileName string, extensions []string) bool {
	lowered := strings.ToLower(fileName)
	return slices.ContainsFunc(extensions, func(extension string) bool {
		return strings.HasSuffix(lowered, strings.ToLower(extension))
	})
}

/*
 * ReadUnchanged reports whether text, the program's copy of a file, is the file's bytes now, so a reader can
 * use it instead of reading the file again (#q6dey77). Exact, by three checks:
 *   - the program read the file under a stat, its content pack's or its own, and a stat taken now matches it,
 *     so the file holds the bytes the program read;
 *   - those bytes were the program's copy exactly. The program reads through typescript-go's decodeBytes,
 *     which drops a UTF-8 byte order mark and decodes UTF-16 behind its mark, and returns every other file
 *     byte for byte. So the file must not start with a mark (#hkv1hgp). The recorded size must also be the
 *     copy's length, which no dropped mark leaves true and which costs no read, so a marked file is turned
 *     away before it is opened. The length alone isn't enough: UTF-16 heavy in characters that take three
 *     bytes in UTF-8 can decode to exactly its own size.
 * False on any doubt, so the reader reads the disk, as it would have.
 */
func (graph *Graph) ReadUnchanged(path string, text string) bool {
	if graph == nil {
		return false
	}
	var identity fileIdentity
	var known bool
	if graph.contentPack != nil {
		identity, known = graph.contentPack.readIdentity(path)
	} else {
		identity, known = graph.readIdentities.identity(path)
	}
	if !known || identity.size != int64(len(text)) {
		return false
	}
	if current, statted := statIdentity(path); !statted || current != identity {
		return false
	}
	return !StartsWithByteOrderMark(path)
}

// ByteOrderMarkOf is the mark sourceFile opens with, from the bytes the build read it from. The file's text never holds
// it.
func (graph *Graph) ByteOrderMarkOf(sourceFile *ast.SourceFile) rule.ByteOrderMark {
	path := sourceFile.FileName().AsString()
	if len(graph.overlaidMarks) > 0 {
		if mark, isOverlaid := graph.overlaidMarks[tspath.NormalizePath(path)]; isOverlaid {
			return mark
		}
	}
	return graph.byteOrderMarks.of(path)
}

// SourceFiles is every file in the program, third-party declarations included.
//
// This is the program's population, not the set a phase should lint. Use ProjectFiles for that.
func (graph *Graph) SourceFiles() []*ast.SourceFile {
	return graph.Program.GetSourceFiles()
}

// ProjectFiles is the subset of the program that the tsconfig actually named: our code, without
// the declarations it pulled in.
//
// On a large project that is roughly 3,400 files out of 9,530. The other 6,100 are `node_modules`
// `.d.ts` that the checker needs in order to answer questions and that no rule should visit: a rule
// walking them would cost most of the run to report findings against code nobody here can edit.
func (graph *Graph) ProjectFiles() []*ast.SourceFile {
	// Matched and verified once, by Build. A lookup that misses reports the same empty result as a
	// config that named nothing, and this one has missed twice: the compiler lowercases Path() on a
	// case-insensitive filesystem while the config keeps its casing (matched zero of 3,407), and a file
	// can be deleted between the config's glob and the program's read (matched 3,789 of 3,790, with many
	// writers sharing the tree). Build tells the two apart and fails on the first, so nothing here can
	// return a silently partial list.
	return graph.projectFiles
}

// CheckerForFile returns the checker that owns a file, and a function to release it.
//
// There are several checkers, one per worker, and a file belongs to exactly one of them. That
// ownership is not an optimization detail a caller may ignore: types obtained from two different
// checkers cannot be compared or mixed, so a rule must ask the checker that owns the file it is
// looking at. Asking for the wrong one produces answers that are individually plausible and jointly
// meaningless, which is the worst failure shape available here.
//
// The release function must be called, conventionally by defer.
func (graph *Graph) CheckerForFile(
	callerContext context.Context,
	sourceFile *ast.SourceFile,
) (*checker.Checker, func()) {
	return graph.Program.GetTypeCheckerForFileExclusive(callerContext, sourceFile)
}

// Diagnostics returns TypeScript's own findings for one file: syntax, then binding, then semantics.
//
// The order is the one `tsc` reports in and it matters. A file that does not parse produces
// cascading nonsense from the later phases, so when syntax fails we stop rather than bury the real
// error under fifty invented ones.
//
// Prefer AllDiagnostics for a whole-program check. Calling this in a loop over every file is more
// than three times slower for a reason that is invisible at the call site. See the note there.
func (graph *Graph) Diagnostics(callerContext context.Context, sourceFile *ast.SourceFile) []*ast.Diagnostic {
	syntactic := graph.Program.GetSyntacticDiagnostics(callerContext, sourceFile)
	if len(syntactic) > 0 {
		return syntactic
	}

	graph.requireUnaskedCheckers()
	diagnostics := graph.Program.GetBindDiagnostics(callerContext, sourceFile)
	graph.noteChecked(false, sourceFile)
	return append(diagnostics, graph.Program.GetSemanticDiagnostics(callerContext, sourceFile)...)
}

// AllDiagnostics returns TypeScript's findings for the whole program.
//
// This is not a convenience wrapper around Diagnostics in a loop, and the difference is a measured
// 3.7s versus 1.1s on a 3,408-file tree. The compiler's diagnostic entry points branch on whether a
// file was named: pass one and it checks that file lazily, on whichever single checker owns it; pass
// nil and it first runs CheckSourceFiles, which fans every checker out across all four workers at
// once. So a loop that asks file by file quietly serializes the most expensive phase in the tool
// onto one core, and it does it without any call looking wrong.
//
// The findings are identical either way. Only the wall clock differs, which is exactly what makes
// this the kind of mistake that survives review.
func (graph *Graph) AllDiagnostics(callerContext context.Context) []*ast.Diagnostic {
	return graph.AllDiagnosticParts(callerContext).All()
}

// AllDiagnosticParts is AllDiagnostics with its parts kept apart. See TypeDiagnosticParts.
func (graph *Graph) AllDiagnosticParts(callerContext context.Context) TypeDiagnosticParts {
	graph.requireUnaskedCheckers()
	syntactic := graph.Program.GetSyntacticDiagnostics(callerContext, nil)
	if len(syntactic) > 0 {
		return TypeDiagnosticParts{Syntactic: syntactic, Global: graph.Program.GetGlobalDiagnostics(callerContext)}
	}
	return graph.allPartsPastSyntax(callerContext)
}

// allPartsPastSyntax is AllDiagnosticParts whether or not every file parses, with no word of one that doesn't.
func (graph *Graph) allPartsPastSyntax(callerContext context.Context) TypeDiagnosticParts {
	parts := TypeDiagnosticParts{
		Bind:     graph.Program.GetBindDiagnostics(callerContext, nil),
		Semantic: graph.Program.GetSemanticDiagnostics(callerContext, nil),
	}
	parts.Global = graph.Program.GetGlobalDiagnostics(callerContext)
	graph.noteChecked(true)
	return parts
}

// PartsPastSyntax is what a check that stopped at a file that doesn't parse would have said of the types, which are
// worked out from what the parser made of that file. A walk that checked has them already. Any other check makes them
// now, through reuse where it holds the files' errors, nil for none, so nothing may have asked the graph's checkers
// anything since it stopped. What it finds is recorded in reuse as a whole check's is, and it says whether some was
// replayed.
//
// Mutates: reuse records what was replayed and the section to save for the next run, unless the graph was retired
func (graph *Graph) PartsPastSyntax(
	callerContext context.Context,
	reuse *TypeDiagnosticsReuse,
) (parts TypeDiagnosticParts, isReplay bool) {
	if graph.FusedCheck != nil {
		parts = graph.FusedCheck.partsPastSyntax(callerContext, graph)
		if graph.FusedCheck.Reused() {
			return parts, true
		}
	} else {
		graph.requireUnaskedCheckers()
		if reuse != nil {
			if plan, planned := graph.planTypesReuse(reuse); planned {
				return graph.partsOfPlan(callerContext, reuse, plan), true
			}
		}
		parts = graph.allPartsPastSyntax(callerContext)
	}
	if reuse != nil {
		graph.RecordFull(callerContext, reuse, parts)
	}
	return parts, false
}

// requireUnaskedCheckers holds that no rule has asked this graph's checkers anything: a rule's question can raise an
// error, and a check made after it would report that error as the project's (#hd4yar8, #cwa99jn). A graph whose walk
// checks its own files is read through FusedCheck instead. Held under a test binary, where a phase put in the wrong
// order shows on its first run.
func (graph *Graph) requireUnaskedCheckers() {
	if testing.Testing() && graph.walked.Load() {
		// Invariant: every check of a graph comes before its rules, or is made by its walk (FusedCheck).
		panic("a graph was type-checked after its rules ran, so a rule's question can be in the verdict; check it " +
			"before Walk, or give it a FusedCheck")
	}
}

// EmptyProject is whether the config matched no file at all, a project with no file of its language. See emptyProject.
func (graph *Graph) EmptyProject() bool {
	return graph.emptyProject
}

// ConfigurationDiagnostics returns findings about the configuration itself rather than about any file:
// contradictory options, an unreachable lib, a target that does not exist. It asks no checker, so it is the same
// before the rules and after. The checkers' own errors that belong to no file are the check's
// (TypeDiagnosticParts.Global).
func (graph *Graph) ConfigurationDiagnostics() []*ast.Diagnostic {
	// GetOptionsDiagnostics was folded into GetProgramDiagnostics upstream: an option that contradicts
	// another is now reported with the rest of the program's own findings rather than through its own
	// accessor. The set is the same; only the method that returns it changed.
	diagnostics := graph.Program.GetConfigFileParsingDiagnostics()
	if graph.emptyProject {
		diagnostics, _ = withoutNoInputs(diagnostics)
	}
	return append(diagnostics, graph.Program.GetProgramDiagnostics()...)
}

// Workers is how many files can be checked at once.
//
// It matches the checker count the program built, because a file must be visited by the checker that
// owns it and there is no benefit to more goroutines than there are checkers to serve them.
//
// This asks the program rather than remembering what we requested. Until the move to
// `microsoft/TypeScript`, `Program.SingleThreaded()` was unexported and the checker count was a
// private constant, so this had to mirror the compiler's own arithmetic and hope the two stayed in
// step. Both are reachable now, so the mirror is gone: a count that disagreed with the compiler's
// would hand files to a worker whose checker does not own them, and types from two checkers cannot
// be mixed.
func (graph *Graph) Workers() int {
	if graph.isInOrder || graph.Program.SingleThreaded() {
		return 1
	}

	// The clamp is upstream's, reproduced rather than approximated, because agreeing with the
	// compiler is the entire point of this function. It caps at the file count for the obvious reason
	// that a fifth checker on a four-file program has nothing to check, and at 256 as a ceiling.
	//
	// Without it a config asking for 100 checkers on a 64-file program gets 64 checkers upstream and
	// 100 workers here, and the 36 extra stride over files whose owning checker is a different
	// instance than the one they would be handed. Types from two checkers cannot be mixed, so that is
	// wrong answers rather than wasted goroutines. Measured: Workers() returned 100 against
	// upstream's 64 before this.
	return max(min(graph.CheckersAsked(), len(graph.Program.GetSourceFiles()), 256), 1)
}

// CheckersAsked is how many checkers the program was built to have, whatever its files. A few types read otherwise on
// another number of them (defaultCheckerCount), so an answer kept by a run on one is no answer for a run on twelve.
func (graph *Graph) CheckersAsked() int {
	if graph.Program.SingleThreaded() {
		return 1
	}
	if requested := graph.Program.Options().Checkers; requested != nil {
		return *requested
	}
	return defaultCheckerCount
}

// IsOptionsDiagnostic reports whether a diagnostic is about the compiler options rather than about
// source: a code from either list, located in no file or in one outside this program.
func (graph *Graph) IsOptionsDiagnostic(diagnostic *ast.Diagnostic) bool {
	_, raisedByProgram := optionsDiagnosticCodes[diagnostic.Code()]
	_, raisedByConfiguration := configurationParsingOptionCodes[diagnostic.Code()]
	if !raisedByProgram && !raisedByConfiguration {
		return false
	}
	sourceFile := diagnostic.File()
	return sourceFile == nil || graph.Program.GetSourceFile(sourceFile.FileName()) != sourceFile
}

// CheckReusing checks the files of CheckedFiles whose shape fingerprint moved since the section was recorded and
// replays the rest. It reports false when it cannot, and the caller runs the full check and hands its parts
// to RecordFull: no section, a section under other compiler options or from a run that saw global
// diagnostics, no shapes this run, or so
// much changed that the full check, which spreads every checker over every file, is the faster way.
//
// Mutates: reuse records what was replayed and the section to save for the next run, unless the graph was retired
func (graph *Graph) CheckReusing(
	callerContext context.Context,
	reuse *TypeDiagnosticsReuse,
) (TypeDiagnosticParts, bool) {
	stored := reuse.stored
	if stored == nil ||
		stored.Version != typesSectionVersion ||
		stored.Key != reuse.key ||
		!stored.GlobalsClean ||
		graph.Shapes == nil {
		return TypeDiagnosticParts{}, false
	}
	graph.requireUnaskedCheckers()
	syntactic := graph.Program.GetSyntacticDiagnostics(callerContext, nil)
	if len(syntactic) > 0 {
		return TypeDiagnosticParts{
			Syntactic: syntactic,
			Global:    graph.Program.GetGlobalDiagnostics(callerContext),
		}, true
	}
	plan, planned := graph.planTypesReuse(reuse)
	if !planned {
		return TypeDiagnosticParts{}, false
	}
	return graph.partsOfPlan(callerContext, reuse, plan), true
}

// partsOfPlan checks plan's files and replays the rest.
//
// Mutates: reuse records what was replayed and the section to save for the next run, unless the graph was retired
func (graph *Graph) partsOfPlan(
	callerContext context.Context,
	reuse *TypeDiagnosticsReuse,
	plan *typesPlan,
) TypeDiagnosticParts {
	checked := graph.semanticDiagnosticsOf(callerContext, plan.toCheck)
	parts := graph.finishTypesReuse(callerContext, reuse, plan, checked)
	parts.Global = graph.Program.GetGlobalDiagnostics(callerContext)
	return parts
}

// typesPlan is what types reuse decides before anything is checked: the files of CheckedFiles whose shape fingerprint
// moved, to check, and the replayed diagnostics and entries of the rest.
type typesPlan struct {
	fingerprints  map[tspath.PathKey][sha256.Size]byte
	toCheck       []*ast.SourceFile
	replayed      []*ast.Diagnostic
	entries       map[string]TypesEntry
	replayedFiles map[string]struct{}
}

// planTypesReuse decides which files of CheckedFiles a reusing check checks, and reports false where it cannot reuse:
// no section, a section under other compiler options or from a run that saw global diagnostics, no shapes this run, or
// so much changed that the full check, which spreads every checker over every file, is the faster way. It checks
// nothing, so the walk can check the planned files itself before its rules ask a checker anything. See FusedCheck.
func (graph *Graph) planTypesReuse(reuse *TypeDiagnosticsReuse) (*typesPlan, bool) {
	stored := reuse.stored
	if stored == nil ||
		stored.Version != typesSectionVersion ||
		stored.Key != reuse.key ||
		!stored.GlobalsClean ||
		graph.Shapes == nil {
		return nil, false
	}
	files := graph.CheckedFiles()
	plan := &typesPlan{
		fingerprints:  graph.OwnShapeFingerprints(),
		entries:       make(map[string]TypesEntry, len(files)),
		replayedFiles: map[string]struct{}{},
	}
	for _, sourceFile := range files {
		entry, found := stored.Entries[sourceFile.FileName().AsString()]
		if found && entry.Fingerprint == plan.fingerprints[sourceFile.PathKey()] {
			for _, diagnostic := range entry.Diagnostics {
				plan.replayed = append(plan.replayed, diagnostic.diagnostic(sourceFile))
			}
			plan.entries[sourceFile.FileName().AsString()] = entry
			plan.replayedFiles[sourceFile.FileName().AsString()] = struct{}{}
			continue
		}
		plan.toCheck = append(plan.toCheck, sourceFile)
	}
	if len(plan.toCheck) > len(files)/2 {
		return nil, false
	}
	graph.typesPlan, graph.typesReplayed = plan, reuse
	return plan, true
}

// finishTypesReuse assembles a reusing check's parts from its plan and the planned files' semantic diagnostics,
// checked[index] being plan.toCheck[index]'s, and records the section for the next run.
//
// Mutates: reuse records what was replayed and the section to save for the next run, unless the graph was retired
func (graph *Graph) finishTypesReuse(
	callerContext context.Context,
	reuse *TypeDiagnosticsReuse,
	plan *typesPlan,
	checked [][]*ast.Diagnostic,
) TypeDiagnosticParts {
	bind := graph.Program.GetBindDiagnostics(callerContext, nil)
	entries := make(map[string]TypesEntry, len(plan.entries)+len(plan.toCheck))
	for name, entry := range plan.entries {
		entries[name] = entry
	}
	semantic := slices.Clone(plan.replayed)
	for index, sourceFile := range plan.toCheck {
		semantic = append(semantic, checked[index]...)
		if entry, keepable := typesEntryFor(
			sourceFile,
			plan.fingerprints[sourceFile.PathKey()],
			checked[index],
			graph.Anchor,
		); keepable {
			entries[sourceFile.FileName().AsString()] = entry
		}
	}
	graph.unheard.noteWorkedOut(entries)
	replayedFiles := plan.replayedFiles

	// A check cancelled part way can hand back a partial list, which recorded as a file's whole verdict would
	// replay a file as clean. Whatever finished before the cancel is still exactly the list for its key. A
	// retired graph's check describes bytes the fixer replaced, and its graph's successor records instead;
	// asked under the mutex, so a retired check finishing late can never overwrite what the successor
	// recorded.
	//
	// The replayed files too: a retired check finishing after its successor would otherwise leave the old
	// graph's count on the types line.
	//
	// Nothing is recorded where a checker gave up, for the reason GaveUp gives: a file's clean list may rest on the
	// error another was told of.
	keepsNothing := graph.keepsNothing(callerContext)
	reuse.mutex.Lock()
	if !graph.Retired() {
		reuse.replayed, reuse.replayedFiles = len(replayedFiles), replayedFiles
	}
	if callerContext.Err() == nil && !graph.Retired() && !keepsNothing {
		reuse.recorded = &TypesSection{Version: typesSectionVersion, Key: reuse.key, Entries: entries}
	}
	reuse.mutex.Unlock()
	return TypeDiagnosticParts{Bind: bind, Semantic: compiler.SortAndDeduplicateDiagnostics(semantic)}
}

// RecordFull records a full check's semantic diagnostics per file of CheckedFiles, for the next run to replay.
//
// Mutates: reuse records the section to save for the next run, unless the graph was retired
func (graph *Graph) RecordFull(callerContext context.Context, reuse *TypeDiagnosticsReuse, parts TypeDiagnosticParts) {
	if len(parts.Syntactic) > 0 || graph.Shapes == nil || callerContext.Err() != nil ||
		graph.keepsNothing(callerContext) {
		return
	}
	fingerprints := graph.OwnShapeFingerprints()
	byFile := map[*ast.SourceFile][]*ast.Diagnostic{}
	for _, diagnostic := range parts.Semantic {
		byFile[diagnostic.File()] = append(byFile[diagnostic.File()], diagnostic)
	}
	files := graph.CheckedFiles()
	entries := make(map[string]TypesEntry, len(files))
	for _, sourceFile := range files {
		if entry, keepable := typesEntryFor(
			sourceFile,
			fingerprints[sourceFile.PathKey()],
			byFile[sourceFile],
			graph.Anchor,
		); keepable {
			entries[sourceFile.FileName().AsString()] = entry
		}
	}
	graph.unheard.noteWorkedOut(entries)
	reuse.mutex.Lock()
	// Asked here, under the mutex, for the reason CheckReusing gives: a retired graph never records.
	if !graph.Retired() {
		reuse.recorded = &TypesSection{Version: typesSectionVersion, Key: reuse.key, Entries: entries}
	}
	reuse.mutex.Unlock()
}

// semanticDiagnosticsOf checks each file on the checker that owns it, a goroutine per checker, so a handful
// of files costs a handful of checks and many files still spread across every checker.
func (graph *Graph) semanticDiagnosticsOf(callerContext context.Context, files []*ast.SourceFile) [][]*ast.Diagnostic {
	results := make([][]*ast.Diagnostic, len(files))
	groups := map[*checker.Checker][]int{}
	for index, sourceFile := range files {
		owner, release := graph.Program.GetTypeCheckerForFile(callerContext, sourceFile)
		release()
		groups[owner] = append(groups[owner], index)
	}
	var waitGroup sync.WaitGroup
	for _, indices := range groups {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			for _, index := range indices {
				results[index] = graph.Program.GetSemanticDiagnostics(callerContext, files[index])
			}
		}()
	}
	waitGroup.Wait()
	graph.noteChecked(false, files...)
	return results
}

// walkOnce visits every file in the given set once, dispatching every rule's listeners as it goes.
//
// One traversal serves every rule. This is the arrangement the whole tool exists to make possible:
// a rule that wanted its own pass would multiply the only unavoidable cost in the system by the
// number of rules, which is exactly how 53 rules of ordinary shape came to cost 1.81s. Here the
// five-hundredth rule costs a function call per node it asked about, and nothing at all for the nodes
// it did not.
//
// Files are walked in parallel, one goroutine per checker, because a file must be visited by the
// checker that owns it and there is no use in more workers than there are checkers.
func (graph *Graph) walkOnce(
	callerContext context.Context,
	files []*ast.SourceFile,
	rules []rule.Entry,
) (Result, error) {
	if len(files) == 0 {
		return Result{}, fmt.Errorf(
			"nothing to walk: the file set is empty (the program holds %d files)",
			len(graph.Program.GetSourceFiles()),
		)
	}
	if len(rules) == 0 {
		return Result{}, fmt.Errorf("nothing to run: no rules were given for %d files", len(files))
	}

	graph.walked.Store(true)
	workers := min(graph.Workers(), len(files))

	// Built once per walk, read by every worker. Nil when no registry was supplied.
	catalog := newRuleNameCatalog(graph.RegisteredRuleNames, graph.LintConfiguration.RuleKeys(), graph.RuleAliases)

	var mutex sync.Mutex
	diagnostics := []rule.Diagnostic{}
	typeAwareRerun, shapeKeyedRerun, designSystemRerun, derivedRerun := 0, 0, 0, 0
	derivedRules := RuleReplays{}
	filesOnForeignCheckers := 0
	replayedFiles, keptFiles := map[string]bool{}, map[string]bool{}

	// Computed once per walk, before any worker runs, and only when the findings cache is in use: about
	// 47ms on a large project, the one cost type-aware caching adds over the walk. Shape fingerprints need this run's
	// shapes, which the caller computes; without them the shape-keyed rules are keyed on the type
	// fingerprint instead, which can only re-run them more often.
	//
	// The derived rules' program fingerprints depend on each rule's options, so they are made on first ask, once
	// per rule and options for the graph, and every worker shares them. A run that began them ahead of the walk
	// (BeginProgramFingerprints) has them under way. See programFingerprintMemo.
	programFingerprints := graph.programFingerprintsMade()
	selections := newWalkSelections()
	var fingerprints map[tspath.PathKey][sha256.Size]byte
	var shapeFingerprints map[tspath.PathKey][sha256.Size]byte
	if graph.FindingsReuse != nil && !graph.CollectTimings {
		fingerprints = graph.TypeFingerprints()
		shapeFingerprints = fingerprints
		if graph.Shapes != nil {
			shapeFingerprints = graph.OwnShapeFingerprints()
		}
	}
	// Nil when no findings cache keeps parts, and then a rule that does reads every file itself.
	graph.keptParts = nil
	if fingerprints != nil {
		graph.keptParts = graph.FindingsReuse.keptPartsFor(graph)
		if askedLast := graph.FindingsReuse.askedLast(); askedLast != nil {
			graph.askedLast = askedLast
		}
	}
	listeningCounts := make(map[string]int, len(rules))
	reportingCounts := make(map[string]int, len(rules))
	offeredCounts := make(map[string]int, len(rules))
	nodesVisited, nodesReplayed := 0, 0
	suppressed := suppressionTally{}
	filesIgnored, filesTypesOnly := 0, 0
	filesNarrowed := map[string]int{}
	scopedOff := map[string]int{}
	unconfigured := map[string]int{}
	unrunRuleReferences := map[string]int{}
	configurationFailures := []error{}
	fileCrashes := []FileCrash{}
	ruleCrashesAll := []RuleCrash{}
	notes := map[string]RuleNotes{}
	silencedCode := map[string]SilencedCode{}
	var adamic map[string]*AdamicRecord
	if graph.Readiness != nil {
		adamic = map[string]*AdamicRecord{}
	}

	// Nil unless asked for, and every timing call below is guarded on it, so a run without --timing
	// does not pay for the instrument at all.
	var timings *Timings
	if graph.CollectTimings {
		ruleNames := make([]string, 0, len(rules))
		for _, subject := range rules {
			ruleNames = append(ruleNames, subject.Name)
		}
		timings = NewTimings(ruleNames)
	}

	// Each worker walks the files of one checker, and then helps finish the others. See assignFilesToWorkers
	// and walkQueue.
	// A fused check needs each worker on one checker's files whether or not a rule reads one.
	needsCheckers := anyRuleNeedsTypeChecker(rules) || graph.FusedCheck != nil
	assignments := graph.assignFilesToWorkers(callerContext, files, workers, needsCheckers)
	queues := make([]*walkQueue, workers)
	homeFiles := make([]*ast.SourceFile, workers)
	for worker, indices := range assignments {
		queues[worker] = &walkQueue{indices: indices, back: len(indices)}
		if len(indices) > 0 {
			homeFiles[worker] = files[indices[0]]
		}
	}
	var firstPasses [][]checkPass
	if graph.FusedCheck != nil {
		firstPasses = graph.FusedCheck.firstPasses(callerContext, graph, files, assignments, queues, homeFiles)
	}
	// The reads of every file rules ask for while they walk, shared out to the workers whose checkers own the files.
	reading := newFileReading(callerContext, graph, workers, queues, homeFiles, needsCheckers)
	first := newCheckedFirst(callerContext, graph)
	reading.first = first
	var expected *expectedErrors
	unheard := &unheardSearch{}
	if needsCheckers {
		found, expectedError := expectedErrorsOf(graph)
		if expectedError != nil {
			return Result{}, expectedError
		}
		expected = found
		if firstPasses == nil {
			firstPasses = expected.passes(reading, homeFiles)
		}
		// Beside the program fingerprints, which every worker waits for too: made first, it held them all up on one
		// core for as long as replaying a project's files takes (#t6fjv4v).
		unheard = unheardFilesOf(graph).searchFor(files)
		if workers > 1 {
			go unheard.find()
		}
	}
	rounds := graph.walkRounds(files, queues)
	// The process's CPU when the walk began, so the timing table can say what the rest of the process
	// spent while the workers walked. Read only under --timing.
	var processStart time.Duration
	var processKnown bool
	if timings != nil {
		processStart, processKnown = cpu_clock.Process()
	}

	var waitGroup sync.WaitGroup
	for worker := range workers {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()

			localDiagnostics := []rule.Diagnostic{}
			var localReplayedFiles []string
			var localKeptFiles []string
			localTypeAwareRerun := 0
			localShapeKeyedRerun := 0
			localDesignSystemRerun := 0
			localDerivedRerun := 0
			localDerivedRules := RuleReplays{}
			localListening := make(map[string]int, len(rules))
			localReporting := make(map[string]int, len(rules))
			localOffered := make(map[string]int, len(rules))
			localNodes, localNodesReplayed := 0, 0
			localSuppressed := suppressionTally{}
			localIgnored, localTypesOnly := 0, 0
			localNarrowed := map[string]int{}
			localScopedOff := map[string]int{}
			localUnconfigured := map[string]int{}
			// The rule selection for each distinct resolution this worker has met. See rulesFor.
			localSelections := newWorkerSelections(selections)
			localFailures := []error{}
			localCrashes := []FileCrash{}
			localRuleCrashes := []RuleCrash{}
			localNotes := map[string]RuleNotes{}
			localSilenced := map[string]SilencedCode{}
			localAdamic := map[string]*AdamicRecord{}
			localForeign := 0

			// Each worker accumulates locally and merges once under the mutex. Timing through a
			// shared lock would measure contention rather than rule cost.
			var localTimings *Timings
			if timings != nil {
				localTimings = NewTimings(nil)
			}
			// Under --timing, this worker's thread CPU clock, read around every call into a rule. See
			// Timings. Nil otherwise.
			meter := startWorkerMeter(localTimings)

			// Made once for the worker rather than once per file, like everything the dispatcher holds.
			report := func(diagnostic rule.Diagnostic) {
				localDiagnostics = append(localDiagnostics, diagnostic)
				localReporting[diagnostic.RuleName]++
			}
			dispatcher := newFileDispatcher(graph, localTimings, catalog)
			dispatcher.reads, dispatcher.first = reading.worker(worker, localTimings), first
			// Where the findings of the file being walked begin among the worker's.
			fileFindings := 0
			dispatcher.found = func() []rule.Diagnostic { return localDiagnostics[fileFindings:] }

			// walkFile walks one file on the checker that owns checkerFile.
			walkFile := func(index int, checkerFile *ast.SourceFile) {
				dispatcher.reads.serve()
				if checkerFile != files[index] {
					localForeign++
				}
				sourceFile := files[index]
				fileFindings = len(localDiagnostics)

				// Configuration is consulted before a checker is acquired, because an ignored file
				// should cost nothing at all rather than cost a checker and then be discarded.
				selection, resolution := graph.rulesFor(
					sourceFile.FileName().AsString(),
					rules,
					localSelections,
					localScopedOff,
					localUnconfigured,
				)
				if resolution.Ignored {
					localIgnored++
					if resolution.TypesOnly {
						localTypesOnly++
					}
					return
				}
				// Counted before anything below can return, so a narrowed file is counted however its rules went.
				if resolution.NarrowedBy != nil {
					localNarrowed[strings.Join(resolution.NarrowedBy, ", ")]++
				}
				if selection.decodeError != nil {
					// A rule that requires an option and did not get one is a hard failure, never a
					// quiet decline. Declining is indistinguishable from finding nothing, and that
					// ambiguity kept a dead rule alive for months.
					localFailures = append(localFailures, selection.decodeError)
					return
				}
				if len(selection.applicable) == 0 {
					return
				}

				// The findings cache. A file whose bytes, key and applied cacheable rules all match the
				// last run's entry is walked with only its uncacheable rules, and the cacheable rules'
				// findings and coverage are replayed. Every other file is walked in full and, if it is
				// eligible, recorded. Off under --timing, since per-rule cost comes from the walk and a
				// replayed rule would time as free. See FindingsReuse.
				reuse := graph.FindingsReuse
				if graph.CollectTimings {
					reuse = nil
				}
				//
				// Type-aware rules replay only while their fingerprint is unchanged too, so an importer of an
				// edited file replays its pure rules and runs its type-aware ones again. Shape-keyed rules are
				// keyed on the shape fingerprint, which a plain comment in an imported file does not move.
				//
				// Design-system rules replay while every path the design system read last time still holds and the
				// entry was produced under that design system, and, when they read types, while the fingerprint those
				// rest on is unchanged too. See DesignSystemKey and derivedTypesOfClass.
				walkRules, walkSlots := selection.applicable, dispatcher.slotsFor(selection)
				var replayed *LintCacheEntry
				var replayedNotes RuleNotes
				var replayedRecord *AdamicRecord
				var hits classHits
				var keys cacheKeys
				var replays map[string]bool
				if reuse != nil {
					classes := selection.classNames()
					fileName := sourceFile.FileName().AsString()
					keys = cacheKeys{
						contentHash:      parsedContentHash(sourceFile, graph.ByteOrderMarkOf(sourceFile)),
						settings:         graph.LintConfiguration.SettingsFingerprintFor(fileName),
						pure:             classes.pure,
						typed:            classes.typed,
						typeFingerprint:  fingerprints[sourceFile.PathKey()],
						shaped:           classes.shaped,
						shapeFingerprint: shapeFingerprints[sourceFile.PathKey()],
						design:           classes.design,
						designTypes:      classes.designTypes,
						derived:          classes.derived,

						derivedTypes: classes.derivedTypes,

						ground: graph.groundOf(sourceFile),
					}
					keys.derivedFingerprints = derivedKeys(
						classes,
						graph.programFingerprints(selection, programFingerprints),
					)
					keys.keptParts, keys.keepsParts = graph.keptParts.ofRules(
						selection,
						classes.derivedRules,
						keys.derivedFingerprints,
					)
					keys.ask = func(ruleName string, answer func(ruleContext rule.Context)) bool {
						subject := classes.derivedRules[slices.Index(classes.derived, ruleName)]
						return dispatcher.askBeforeWalk(sourceFile, subject, resolution, answer) != nil
					}
					if entry, found := reuse.lookup(
						sourceFile.FileName().AsString(),
						keys,
						sourceFile,
						RuleSpelling(graph.RuleAliases, resolution),
					); found.pure {
						replayed = &entry
						hits = found
						replays = make(map[string]bool, len(selection.applicable))
						for _, names := range [][]string{
							keys.pure,
							classIf(hits.typed, keys.typed),
							classIf(hits.shaped, keys.shaped),
							classIf(hits.design, keys.design),
							hits.derivedReplays,
						} {
							for _, name := range names {
								replays[name] = true
							}
						}
						// The rules still to walk, in the order they were configured: the order rules run in
						// can decide which findings exist (HashRuleSet).
						walkRules, walkSlots = nil, nil
						for index, subject := range selection.applicable {
							if replays[subject.Name] {
								continue
							}
							// Counted as offered, as a rule that declines a file is. Readiness records what each
							// rule measured of a file, so there every rule is handed it.
							if subject.FindsNothingIn != nil && graph.Readiness == nil &&
								subject.FindsNothingIn(sourceFile) {
								localOffered[subject.Name]++
								continue
							}
							walkRules = append(walkRules, subject)
							walkSlots = append(walkSlots, selection.slots[index])
						}
						if hits.isThisRuns {
							localKeptFiles = append(localKeptFiles, sourceFile.FileName().AsString())
						} else {
							localReplayedFiles = append(localReplayedFiles, sourceFile.FileName().AsString())
						}
						if !hits.typed && len(keys.typed) > 0 {
							localTypeAwareRerun++
						}
						if !hits.shaped && len(keys.shaped) > 0 {
							localShapeKeyedRerun++
						}
						if !hits.design && len(keys.design) > 0 {
							localDesignSystemRerun++
						}
						if !hits.derived && len(keys.derived) > 0 {
							localDerivedRerun++
						}
						localDerivedRules = localDerivedRules.Plus(RuleReplays{
							Replayed: len(hits.derivedReplays),
							RanAgain: len(keys.derived) - len(hits.derivedReplays),
						})
						replayedNotes = replayEntry(
							entry,
							hits,
							sourceFile,
							&localDiagnostics,
							localReporting,
							localOffered,
							localListening,
						)
						if graph.Readiness != nil {
							replayedRecord = replayedAdamic(entry, hits)
						}
						// A file with directives is dispatched even with nothing to walk, so its directives are read,
						// marked with what the replayed rules withheld, and tallied, as a walk of every rule does.
						if len(walkRules) == 0 && !entry.Directives {
							localNodesReplayed += entry.VisitedNodes
							if len(replayedNotes) > 0 {
								localNotes[sourceFile.FileName().AsString()] = replayedNotes
							}
							if graph.Readiness != nil {
								localAdamic[sourceFile.FileName().AsString()] = replayedRecord
							}
							return
						}
					}
				}

				// The checker is acquired only when an applicable rule declares it reads one. It is the checker that
				// owns checkerFile: the file itself, or for a file taken from another worker's group, a file of this
				// worker's own, so a stolen file is walked on this worker's checker. See walkQueue.
				//
				// CheckerForFile hands out an exclusive lock held until release, across the whole dispatch below
				// and not around a single query. It costs little: each worker walks the files of one checker
				// (assignFilesToWorkers), so no other worker wants the checker it holds.
				//
				// Declared rather than lazy on purpose. A getter that acquired on first use would work
				// until two rules on one file both asked, and the second acquisition would happen inside
				// the first's window: a deadlock whose shape is invisible at both call sites. The
				// declaration is legible at both ends and cannot deadlock by being used twice.
				var fileChecker *checker.Checker
				release := func() {
					// Nothing to release: no rule here asked for a checker, so none was acquired.
				}
				if anyRuleNeedsTypeChecker(walkRules) {
					fileChecker, release = graph.CheckerForFile(callerContext, checkerFile)
				}

				// A rule's Report closure belongs to the rule's slot, so a rule cannot report under another
				// rule's name even by accident. See fileDispatcher.
				//
				// A file being recorded counts its listening and offered rules into maps of its own, so
				// the entry can say which cacheable rules listened on this file; they are merged into the
				// worker's totals at once, before the crash check, exactly as passing the totals in did.
				recording := reuse != nil &&
					(replayed == nil || !hits.typed || !hits.shaped || !hits.design || !hits.derived)
				listeningTarget, offeredTarget := localListening, localOffered
				var fileListening map[string]int
				var fileOffered map[string]int
				if recording {
					fileListening = make(map[string]int, len(walkRules))
					fileOffered = make(map[string]int, len(walkRules))
					listeningTarget, offeredTarget = fileListening, fileOffered
				}
				diagnosticsBefore := len(localDiagnostics)
				if replayed != nil {
					dispatcher.replayed = &directiveReplay{
						withheld: withheldBy(replayed.Withheld, replays),
						rules:    selection.applicable,
					}
				}
				visited, silenced, fileNotes, ruleCrashes, fileAdamic, crashed := dispatcher.dispatchFileSafely(
					sourceFile,
					report,
					walkRules,
					walkSlots,
					fileChecker,
					listeningTarget,
					offeredTarget,
					selection.options,
					selection.measureOnly,
					resolution,
				)

				release()

				if recording {
					for name, count := range fileListening {
						localListening[name] += count
					}
					for name, count := range fileOffered {
						localOffered[name] += count
					}
				}

				if crashed != nil {
					// One file is lost rather than the run. Without this, a panic in any rule on any
					// node kills the process: files are walked in goroutines, a panic in a goroutine
					// cannot be recovered by its parent, and nothing else in this codebase recovers.
					// Measured before this existed: one panic on the branch producing a tree's
					// findings ended the run at exit 2 with no lint line and no phases line, losing a
					// completed types phase along with it.
					//
					// Named rather than counted, and never swallowed. A file the linter could not
					// process is not a file with nothing to report, and the whole coverage line exists
					// to keep those two apart.
					localCrashes = append(
						localCrashes,
						FileCrash{FileName: sourceFile.FileName().AsString(), Cause: crashed},
					)
					return
				}

				// A rule that crashed lost its verdict on this file and the rest of the file stands. The file
				// is not recorded in the findings cache, so the next run walks it again and names the crash
				// again rather than replaying a verdict with a hole in it.
				if recording && len(ruleCrashes) == 0 {
					ruleCrashes = takeQuestions(keys.keptParts, sourceFile.FileName().AsString())
				}
				localRuleCrashes = append(localRuleCrashes, ruleCrashes...)
				if len(ruleCrashes) > 0 {
					recording = false
				}

				// The walk counts nodes only when some rule listens, so a replayed file whose walked rules listened
				// to nothing visited none, and its recorded walk's count stands, as replayed. One that was walked
				// visited every node, which is the same count, walked.
				if replayed != nil && visited == 0 {
					localNodesReplayed += replayed.VisitedNodes
				} else {
					localNodes += visited
				}
				localSuppressed.add(silenced)
				if len(silenced.onOneLine) > 0 {
					localSilenced[sourceFile.FileName().AsString()] = SilencedCode{
						Text: sourceFile.Text(), Findings: silenced.onOneLine,
					}
				}
				// What the walk measured, and for a replayed file what the cache replayed for the rest. A replayed
				// part that is nil leaves the whole unmeasured.
				walkedRecord := fileAdamic.record()
				if graph.Readiness != nil {
					localAdamic[sourceFile.FileName().AsString()] = walkedRecord
					if replayed != nil {
						localAdamic[sourceFile.FileName().AsString()] = mergeAdamic(replayedRecord, walkedRecord)
					}
				}
				// The walked rules' notes beside the replayed rules' notes: the two are disjoint by rule.
				if allNotes := mergeNotes(replayedNotes, fileNotes); len(allNotes) > 0 {
					localNotes[sourceFile.FileName().AsString()] = allNotes
				}

				if recording && replayed == nil {
					if entry, eligible := recordableEntry(
						sourceFile,
						keys,
						localDiagnostics[diagnosticsBefore:],
						fileListening,
						fileNotes,
						walkedRecord,
						visited,
						silenced,
					); eligible {
						reuse.keep(entry, keys.ground)
					}
				}
				if recording && replayed != nil {
					if entry, eligible := refreshClasses(
						*replayed,
						keys,
						hits,
						localDiagnostics[diagnosticsBefore:],
						fileListening,
						fileNotes,
						walkedRecord,
						silenced,
					); eligible {
						reuse.keep(entry, keys.ground)
					}
				}

				// Held only now, so the cache keeps each finding as its rule judged it: whether a comment that names
				// no rule holds one depends on what every other rule finds, and the next run may replay some of them
				// and walk others.
				silenced.parted.Hold(dispatcher.found())
				HoldFixesThatMoveSilencedCode(sourceFile, silenced.parted.index, silenced.onOneLine, dispatcher.found())
			}

			// The type check before any rule of this worker's runs, so no rule's question can reach what the check
			// reports: every file this worker's checkers will report is checked and captured first. See FusedCheck.
			// A walk with no check of its own still checks the files that expect an error, and reports nothing of them.
			if firstPasses != nil {
				for _, pass := range firstPasses[worker] {
					expected.during(callerContext, pass, func() {
						if graph.FusedCheck != nil {
							graph.FusedCheck.checkFile(callerContext, graph, pass.sourceFile, pass.checkerFile)
						} else {
							semanticDiagnosticsOn(callerContext, graph.Program, pass.sourceFile, pass.checkerFile)
						}
					})
				}
				if graph.FusedCheck != nil && homeFiles[worker] != nil {
					graph.FusedCheck.captureGlobals(callerContext, graph, homeFiles[worker])
				}
			}

			// And before any rule asks this worker's checker anything, it is told what the project answers for.
			if expected != nil && homeFiles[worker] != nil {
				homeChecker, release := graph.CheckerForFile(callerContext, homeFiles[worker])
				expected.tell(callerContext, homeChecker)
				unheard.find()
				unheard.files.tell(callerContext, homeChecker, unheard.within)
				release()
			}

			// This worker's own group first, then files from the end of whichever group has the most left, walked
			// on this worker's own checker. Without the second loop the walk ends when its heaviest group does:
			// measured quiet on a large project (#zqsdzbq), workers ended between 0.89s and 1.59s, the last waiting
			// 0.79s on a checker lock its own group's type check also wanted.
			for _, round := range rounds {
				own := round[worker]
				if graph.WalkOnForeignCheckers {
					own = foreignQueue(round, homeFiles, worker)
				}
				for index, ok := own.next(); ok; index, ok = own.next() {
					if graph.WalkOnForeignCheckers {
						walkFile(index, homeFiles[worker])
					} else {
						walkFile(index, files[index])
					}
				}
				// Off when every file is already on a foreign checker: stealing could hand a worker its own group.
				if homeFiles[worker] == nil || graph.WalkOnForeignCheckers {
					continue
				}
				for victim := busiestQueue(round); victim != nil; victim = busiestQueue(round) {
					if index, ok := victim.steal(); ok {
						walkFile(index, homeFiles[worker])
					}
				}
			}

			// This worker's checker is the only one that reads its files, so it stays until no worker can ask.
			dispatcher.reads.finish()

			// Stopped before the lock, so waiting for it is not counted as the walk's.
			meter.finish()

			// Appended in whichever order the workers finish. The order is fixed once, after the wait
			// below, rather than here, where it would still depend on who took the lock first.
			mutex.Lock()
			diagnostics = append(diagnostics, localDiagnostics...)
			for name, count := range localOffered {
				offeredCounts[name] += count
			}
			for name, count := range localListening {
				listeningCounts[name] += count
			}
			for name, count := range localReporting {
				reportingCounts[name] += count
			}
			nodesVisited += localNodes
			nodesReplayed += localNodesReplayed
			suppressed.add(localSuppressed)
			filesIgnored += localIgnored
			filesTypesOnly += localTypesOnly
			for sets, count := range localNarrowed {
				filesNarrowed[sets] += count
			}
			for name, count := range localScopedOff {
				scopedOff[name] += count
			}
			for name, count := range localUnconfigured {
				unconfigured[name] += count
			}
			configurationFailures = append(configurationFailures, localFailures...)
			fileCrashes = append(fileCrashes, localCrashes...)
			ruleCrashesAll = append(ruleCrashesAll, localRuleCrashes...)
			maps.Copy(silencedCode, localSilenced)
			for fileName, fileNotes := range localNotes {
				notes[fileName] = fileNotes
			}
			for fileName, record := range localAdamic {
				adamic[fileName] = record
			}
			timings.merge(localTimings)
			for _, fileName := range localReplayedFiles {
				replayedFiles[fileName] = true
			}
			for _, fileName := range localKeptFiles {
				keptFiles[fileName] = true
			}
			typeAwareRerun += localTypeAwareRerun
			shapeKeyedRerun += localShapeKeyedRerun
			designSystemRerun += localDesignSystemRerun
			derivedRerun += localDerivedRerun
			derivedRules = derivedRules.Plus(localDerivedRules)
			filesOnForeignCheckers += localForeign
			for name, count := range dispatcher.unrunRuleReferences {
				unrunRuleReferences[name] += count
			}
			mutex.Unlock()
		}()
	}
	waitGroup.Wait()
	unheard.find()
	if unheard.reachError != nil {
		return Result{}, fmt.Errorf("finding the files the walk reaches: %w", unheard.reachError)
	}
	graph.keptParts.settle()
	fileCrashes = append(fileCrashes, unheard.files.crashed()...)
	hidden, settleError := first.settle()
	if settleError != nil {
		return Result{}, settleError
	}
	fileCrashes = append(fileCrashes, hidden...)
	if graph.FindingsReuse != nil && needsCheckers && (len(hidden) > 0 || graph.keepsNothing(callerContext)) {
		graph.FindingsReuse.refuse()
	}
	timings.closeAccount(processStart, processKnown)

	// What the design system read, if any rule loaded it, so the cache can key this walk's design-system
	// findings on it. Asked of the program after the walk rather than of the rules during it: the design system
	// is built once per program, whichever file asked first.
	if graph.FindingsReuse != nil && !graph.CollectTimings {
		graph.FindingsReuse.NoteDesignSystem(rule.DesignSystemReads(graph.Program))
	}

	sortDiagnostics(diagnostics)

	if len(configurationFailures) > 0 {
		// One error is enough to stop the run: they are all the same misconfiguration seen once per
		// file, so reporting the first names the problem without printing it 3,408 times.
		return Result{}, fmt.Errorf("rule configuration: %w", configurationFailures[0])
	}

	return Result{
		Diagnostics:       diagnostics,
		Timings:           timings,
		FilesReplayed:     len(replayedFiles),
		ReplayedFiles:     replayedFiles,
		KeptFiles:         keptFiles,
		TypeAwareRerun:    typeAwareRerun,
		ShapeKeyedRerun:   shapeKeyedRerun,
		DesignSystemRerun: designSystemRerun,
		DerivedRerun:      derivedRerun,
		DerivedRules:      derivedRules,

		FilesOnForeignCheckers: filesOnForeignCheckers,
		FilesCheckedFirst:      int(first.checked.Load()),
		Notes:                  notes,
		Silenced:               silencedCode,
		Adamic:                 adamic,
		Coverage: Coverage{
			FilesInProgram: len(graph.Program.GetSourceFiles()),
			FilesWalked:    len(files),
			NodesVisited:   nodesVisited,
			NodesReplayed:  nodesReplayed,
			RulesRun:       rulesOffered(offeredCounts),
			RulesOffered:   offeredCounts,
			RulesListening: listeningCounts,
			RulesReporting: reportingCounts,

			Suppressed:                      suppressed.applied,
			SuppressedWithoutReason:         suppressed.appliedNoReason,
			UnusedSuppressions:              suppressed.unusedDirectives,
			UnusedSuppressionsForUnrunRules: suppressed.unusedForUnrunRule,
			DeadSuppressions:                suppressed.dead,
			UnrunSuppressions:               suppressed.unrun,

			FilesCrashed:        fileCrashes,
			RulesCrashed:        graph.rememberTypesThatRanOut(ruleCrashesAll),
			FingerprintsCrashed: programFingerprints.crashes(graph),
			FilesIgnored:        filesIgnored,
			FilesTypesOnly:      filesTypesOnly,
			FilesNarrowed:       filesNarrowed,
			RulesScopedOff:      scopedOff,
			RulesUnconfigured:   unconfigured,

			UnrunRuleReferences: unrunRuleReferences,
		},
	}, nil
}

// rulesFor narrows the rule set to those the configuration enables for one file, and decodes each
// one's options into the type that rule declares.
//
// The error return is the point. A rule that requires an option and does not receive one is a hard
// failure here rather than a rule that quietly declines every file. Declining is correct behavior
// for a misconfigured guard and completely indistinguishable from a rule with nothing to report,
// which is how boundary-no-project-import stayed enabled and inert for months under the previous
// gate.
//
// When no configuration is loaded every rule applies with nil options, which keeps existing callers
// and tests working unchanged. The command always loads a real config and fails loudly if it
// cannot, so that permissive path is reachable only from a caller that chose it.
//
// A selection depends on the file's resolution alone, so it is made once per distinct resolution and
// shared by every file that resolved the same way (see configuration.Resolved.Identity), whichever worker
// walks it (see walkSelections). Made per file, the applicable slice, the decoded options and the cache
// classes were about 1 GB of the allocation of a cold run of a large project, for a few dozen distinct answers
// (#9jpmqm9). The scoped-off and unconfigured counts are still counted per file, from the selection's names.
//
// Mutates: selections keeps each selection made here by its resolution, for later files that resolve the same way
// Mutates: scopedOff counts each rule the configuration scoped off for this file, for the caller's totals
// Mutates: unconfigured counts each rule left unconfigured for this file, for the caller's totals
func (graph *Graph) rulesFor(
	fileName string,
	rules []rule.Entry,
	selections *workerSelections,
	scopedOff map[string]int,
	unconfigured map[string]int,
) (*ruleSelection, settings.Resolved) {
	if graph.LintConfiguration == nil {
		return selections.selectionOf(noConfiguration, func() *ruleSelection {
			return &ruleSelection{applicable: rules}
		}), settings.Resolved{}
	}

	resolution := graph.LintConfiguration.Resolve(fileName)
	if resolution.Ignored {
		return nil, resolution
	}

	selection := selections.selectionOf(resolution.Identity(), func() *ruleSelection {
		return graph.selectRules(rules, resolution)
	})
	if selection.decodeError != nil {
		return selection, resolution
	}

	for _, name := range selection.scopedOff {
		scopedOff[name]++
	}
	for _, name := range selection.unconfigured {
		unconfigured[name]++
	}
	return selection, resolution
}

// selectRules makes the selection for one resolution.
func (graph *Graph) selectRules(rules []rule.Entry, resolution settings.Resolved) *ruleSelection {
	selection := &ruleSelection{
		applicable:      make([]rule.Entry, 0, len(rules)),
		options:         map[string]rule.Bound{},
		optionsKeys:     map[string]string{},
		optionsRegistry: graph.optionsRegistryFor(resolution),
	}
	for _, subject := range rules {
		status, _ := resolution.StatusOf(subject.Name)
		if graph.Readiness.Measures(subject.Name) {
			if status == settings.StatusScopedOff || status == settings.StatusUnconfigured {
				// Off for the chain and run for readiness: still counted as off below, since that is what
				// the chain says, and run at the set's own options.
				bound, decodeError := graph.Bind(subject, resolution, graph.Readiness.Options[subject.Name])
				if decodeError != nil {
					selection.decodeError = decodeError
					return selection
				}
				selection.options[subject.Name] = bound
				selection.optionsKeys[subject.Name] = optionsKey(graph.Readiness.Options[subject.Name])
				if selection.measureOnly == nil {
					selection.measureOnly = map[string]bool{}
				}
				selection.measureOnly[subject.Name] = true
				selection.applicable = append(selection.applicable, subject)
			}
		}
		switch status {
		case settings.StatusScopedOff:
			// Someone configured this rule off, here or tree-wide. Counted rather than dropped
			// silently, because a rule absent across a directory is otherwise indistinguishable
			// from a rule with nothing to report.
			selection.scopedOff = append(selection.scopedOff, subject.Name)
			continue
		case settings.StatusUnconfigured:
			// Nobody has said whether this rule should run. That is a different fact from a
			// deliberate exclusion and it is counted separately, or a rule waiting on a decision
			// reads as one somebody already made.
			selection.unconfigured = append(selection.unconfigured, subject.Name)
			continue
		}

		raw := resolution.RawOptionsFor(subject.Name)
		bound, decodeError := graph.Bind(subject, resolution, raw)
		if decodeError != nil {
			selection.decodeError = decodeError
			return selection
		}
		selection.options[subject.Name] = bound
		selection.optionsKeys[subject.Name] = optionsKey(raw)
		selection.applicable = append(selection.applicable, subject)
	}
	return selection
}

// Bind decodes subject's option elements through the registry of the settings that resolved the file as resolution
// (Graph.NestedRuleOptions, else the run's) and returns the rule bound to them. A rule the registry holds no entry
// for runs as its Unconfigured, as it ran with no options before: an empty registry is a walk where no rule takes
// options (Graph.RuleOptions), and Decode still refuses any element written for such a rule.
func (graph *Graph) Bind(
	subject rule.Entry,
	resolution settings.Resolved,
	elements []json.RawMessage,
) (rule.Bound, error) {
	registry := graph.ruleOptionsOf(resolution)
	bound, decodeError := registry.Decode(subject.Name, elements)
	if decodeError != nil {
		return rule.Bound{}, decodeError
	}
	if _, declared := registry[subject.Name]; !declared {
		return subject.Unconfigured, nil
	}
	return bound, nil
}

// ruleOptionsOf is the registry that decodes the options of a file resolved as resolution (optionsRegistryFor).
func (graph *Graph) ruleOptionsOf(resolution settings.Resolved) settings.OptionsRegistry {
	if governing := graph.optionsRegistryFor(resolution); governing != "" {
		return graph.NestedRuleOptions[governing]
	}
	return graph.RuleOptions
}

// optionsRegistryFor is the settings file whose registry decodes the options of a file resolved as resolution: a
// nested repository's own, which reads its `settings` and resolves relative options against its folder (#r1wsj43),
// and empty for the run's own, RuleOptions.
func (graph *Graph) optionsRegistryFor(resolution settings.Resolved) string {
	if _, governs := graph.NestedRuleOptions[resolution.SettingsFile]; governs {
		return resolution.SettingsFile
	}
	return ""
}

// assignFilesToWorkers gives each worker the files of one checker, so no two workers ever want the same
// checker and the exclusive lock each file is walked under is never contended.
//
// Files used to be handed out by index stride, on the belief that the compiler assigns a file to a checker
// by its position in the file list, which would keep each worker mostly on one checker. It does not: the
// checker pool partitions files by import affinity, a balanced graph partition, so a stride sent every
// worker across every checker. Traced on a cold run of a large project, 2026-10-03 (#zqsdzbq): workers spent 34.4s,
// summed, blocked acquiring a checker, about half of all their time in a walk of about 4.4s. Interleaved
// against the stride on the same tree, three rounds, the walk ran about 25% faster in wall time on the same
// CPU, with identical findings.
//
// Groups are as balanced as the compiler made them for type checking, by files and imports rather than by
// what the rules cost, so the slowest group sets the walk's end.
//
// A walk with no rule that reads a checker strides instead: asking which checker owns a file creates every
// checker, which such a walk never needs.
func (graph *Graph) assignFilesToWorkers(
	callerContext context.Context,
	files []*ast.SourceFile,
	workers int,
	needsCheckers bool,
) [][]int {
	assignments := make([][]int, workers)
	if !needsCheckers {
		for index := range files {
			assignments[index%workers] = append(assignments[index%workers], index)
		}
		return assignments
	}
	slots := map[*checker.Checker]int{}
	for index, sourceFile := range files {
		owner, release := graph.Program.GetTypeCheckerForFile(callerContext, sourceFile)
		release()
		slot, seen := slots[owner]
		if !seen {
			slot = len(slots) % workers
			slots[owner] = slot
		}
		assignments[slot] = append(assignments[slot], index)
	}
	return assignments
}

// programFingerprints is the selection's derived rules' program fingerprints, by name, each the walk's one
// fingerprint for that rule under the options the selection gives it (rule.ProgramFingerprint). An option can
// choose what a rule reads, so two selections giving one rule different options can fingerprint it
// differently (#s9k38p3). Gathered once per selection from the walk's memo, which computes each rule and
// options pair once, whatever the number of selections or workers. A fingerprint that panics is left out,
// which keys no file the selection serves: the rule's findings there neither replay nor record this run, and the walk
// names it (Coverage.FingerprintsCrashed).
//
// Mutates: selection keeps the fingerprints gathered here, so its later files reuse them
func (graph *Graph) programFingerprints(
	selection *ruleSelection,
	memo *programFingerprintMemo,
) map[string][sha256.Size]byte {
	if selection.programFingerprints != nil {
		return selection.programFingerprints
	}
	derived := selection.classNames().derivedRules
	fingerprints := make(map[string][sha256.Size]byte, len(derived))
	graph.beginProgramFingerprints(selection, memo)
	for _, subject := range derived {
		if fingerprint, usable := memo.fingerprint(
			graph,
			boundIn(selection.options, subject),
			selection.optionsKeys[subject.Name],
			selection.optionsRegistry,
		); usable {
			fingerprints[subject.Name] = fingerprint
		}
	}
	selection.programFingerprints = fingerprints
	return fingerprints
}

// RulesApplyTo is a function that says whether a walk of rules over a file by its name would dispatch the file, which
// Walk does only when the configuration leaves the file in lint and some rule applies to it (rulesFor). A selection
// is made once per distinct resolution and the function is safe for concurrent use. A configuration that fails to
// decode a rule's options answers true, since Walk then fails for the run and the file is not skipped.
func (graph *Graph) RulesApplyTo(rules []rule.Entry) func(fileName string) bool {
	selections := newWalkSelections()
	return func(fileName string) bool {
		if len(rules) == 0 {
			return false
		}
		if graph.LintConfiguration == nil {
			return true
		}
		resolution := graph.LintConfiguration.Resolve(fileName)
		if resolution.Ignored {
			return false
		}
		selection := selections.selectionOf(resolution.Identity(), func() *ruleSelection {
			return graph.selectRules(rules, resolution)
		})
		return selection.decodeError != nil || len(selection.applicable) > 0
	}
}
