package driver

import (
	"github.com/system-inc/cohere/internal/go_language/contract"
)

// runGaps is every way a run fell short of checking everything. Each is said in the footer even when
// the run is green.
type runGaps struct {
	// ProgramFiles is the program's size when the run was narrowed to fewer of its files, zero otherwise.
	ProgramFiles int `json:"programFiles"`
	CrashedFiles int `json:"crashedFiles"`
	// RuleCrashes is each rule that crashed on a file, leaving its verdict there missing, and each file the formatter
	// failed on, counted as the rule `format`. Like a crashed file it fails the run: see runCrash.
	RuleCrashes int `json:"ruleCrashes"`
	// Crashes is each crash the two counts above count, named: the file, the rule for a rule crash, and the
	// cause, a panic in a TypeScript run and the child's own sentence in a child's. A count with no reason
	// is a gap nobody can act on, so the list is always as long as the two counts together, and it is the
	// same record `--json` prints as a `crash` line.
	Crashes []runCrash `json:"crashes,omitempty"`
	// CacheCrashes is each rule that crashed while a run prepared its findings cache, with the cause. Counted apart
	// from Crashes, since the rule ran on every file and no verdict is missing: it fails no run, and the same code gets
	// the same verdict with `--no-cache`. It is cohere's bug all the same, so every view names it.
	CacheCrashes []cacheCrash `json:"cacheCrashes,omitempty"`
	// RulesSkippingEverything is the rules that declined every file they were offered.
	RulesSkippingEverything int  `json:"rulesSkippingEverything"`
	FormattingNotChecked    bool `json:"formattingNotChecked"`
	NothingToCheck          bool `json:"nothingToCheck"`
	// SourceFiles is how many files of its language the project held before anything kept one out of a check, set
	// only when NothingToCheck is: a TypeScript program's own files, or the files a child's project record counts
	// in its package. It is the fact a run that checked nothing fails on, and Excluded is only its explanation, so a
	// file kept out for a reason no path counted still fails the run, named as unrecorded (#08cv2mp).
	SourceFiles int `json:"sourceFiles,omitempty"`
	// Excluded is why each file of a run that checked nothing was left out, one entry per reason in the order first
	// met, filled only when NothingToCheck is set. A run whose language's files were all excluded fails, and its
	// footer names each reason and the rule that decided it: a run that checked nothing never reads as a pass
	// (#08cv2mp). A project with no file of its language at all has none, and keeps the warning alone.
	Excluded []excludedReason `json:"excluded,omitempty"`
	// CensusMissed is each file a child's load reached in its project that its census never counted, with its
	// package (#yyv7nr2, #hd5bsqh), as at a root or a go.work use reached through a symbolic link, where the census
	// once walked nothing. No count of the run accounts for such a file, SourceFiles included, so it fails the run,
	// and the footer says so in place of a project with no file to check.
	CensusMissed []censusMissedFile `json:"censusMissed,omitempty"`
	// FindingsUnaccounted is each rule and file of a Go run whose findings don't add up (#p34jyy2): made by the rule
	// and never written nor dropped for a reason the run gives, or, by a count below 0, written or dropped more often
	// than made. A finding nobody sees fails the run, and the footer names the first of them.
	FindingsUnaccounted []contract.UnaccountedFindings `json:"findingsUnaccounted,omitempty"`
	// NoFindingsAccount is a Go run that linted and whose child never said what became of its findings. It fails the
	// run, since nothing then says whether one was lost.
	NoFindingsAccount bool `json:"noFindingsAccount,omitempty"`
	// IndexFallback is why a format walk read no tracked path from its repository's index (#14skmqy): it decided by
	// the ignore files alone, so a file git tracks under a pattern that matches it went unformatted, counted ignored.
	// A gap, not a failure: which files those are is the index's to say, and it could not be read.
	IndexFallback string `json:"indexFallback,omitempty"`
	// EngineUnavailable is a language's files the run could not check because the engine that reads them does not
	// run here, as cohere-swift on a platform it does not ship for. The run fails, and this says what went
	// unchecked and why, so a root whose files nothing read never reads like a root with no file of its language.
	// Nil when every engine the run needed ran.
	EngineUnavailable *engineUnavailableGap `json:"engineUnavailable,omitempty"`
	// FolderCheckSkipped is why the folder check judged no folder on a run that named paths below its project's root
	// (#xd2q11d): it judges a whole project's folders, so a narrowed run skips it, and says so rather than pass
	// quietly. Empty on every other run, and on one whose project turns the check off.
	FolderCheckSkipped string `json:"folderCheckSkipped,omitempty"`
	// TestSupportFilesNotJudged is the sentence a library's run says when its project turns the test material rule
	// on: the rule judges a single file of test support only in an application, since a library's files are
	// imported by projects its program never holds, so a library's run leaves them to the cross-repository census.
	// Empty on every other run.
	TestSupportFilesNotJudged string `json:"testSupportFilesNotJudged,omitempty"`
	// UntracedWorkers is a line for each wrangler config whose `main` names a file the program doesn't hold, a
	// build's output such as `.svelte-kit/cloudflare/_worker.js` (settings_file.Workers.Gaps): nothing is judged as
	// that worker's code. A gap, not a failure, said on its own line in every view and counted on the footer. Next's
	// build as OpenNext writes it is no gap but a known build (runSummary.KnownBuilds).
	UntracedWorkers []string `json:"untracedWorkers,omitempty"`
	// RuntimesNotChecked is each runtime, by its label (`Node`, `Library: Node`), this run did not check
	// (checkRuntimeTypes): one that roots none of its files but some other file its settings govern, as a runtime the
	// root's settings write for a project below them, and one whose tsconfig type-checks none of the files it holds.
	// The files such a runtime would hold are the project's own program's to report. A gap, not a failure, said on its
	// own line in every view and counted on the footer.
	RuntimesNotChecked []string `json:"runtimesNotChecked,omitempty"`
	// RuntimeUnreadImports is each dynamic import in a file a runtime lints whose module that runtime's program
	// could not resolve, `import(variable)` among them (program.RunTimeReach): what it loads is unknown, so the
	// runtime was not read whole. A gap, not a failure, since everything readable was read: named on its own line under
	// `--verbose` and counted on the footer.
	RuntimeUnreadImports []runtimeUnreadImport `json:"runtimeUnreadImports,omitempty"`
	// ModifiedBuild is a binary built from a modified tree, which no commit reproduces.
	ModifiedBuild bool `json:"modifiedBuild"`
	// Unread is files the run could not check for any other reason, said as the run said it.
	Unread string `json:"unread,omitempty"`
	// NestedUnread is why the nested repositories could not be read for drift, when they could not. Their
	// files are never this run's to check, so the run goes on, and says so here (#71njcj8).
	NestedUnread string `json:"nestedUnread,omitempty"`
	// PhasesNotRun are the check's phases the run has no record of, so it stopped before them. A run that
	// formatted and never type-checked or linted says it here, rather than reading as 0 rules that found
	// nothing (#71njcj8). Set where a run stops: its failed summary, and a project's run that never finished.
	PhasesNotRun []string `json:"phasesNotRun,omitempty"`
	// AdamicIgnored is the Adamic `.a` files the program holds that git's ignore rules leave out of the
	// format walk: checked, and never formatted (#6mhafvb).
	AdamicIgnored int `json:"adamicIgnored,omitempty"`
	// NestedUnchecked is the files in the nested repositories the run reads that the formatter could not check,
	// each named in the account (#zmt3tv5). A gap and never the verdict: the nested repository is read-only here,
	// and its own run is the one that fails on them.
	NestedUnchecked int `json:"nestedUnchecked,omitempty"`
	// MissingGenerated is each generated file the program asks for that does not exist yet, relative to the
	// project root (#wxsqavy). It fails the run: what the missing file declares was never checked.
	MissingGenerated []string `json:"missingGenerated,omitempty"`
	// Held is a run that held its lint fixes, and lint when the type check stopped it, because an input the program
	// was told to load is missing (#46ern7e, #4jxsbzr): a generated file, or an import, reference or types entry
	// that resolves to nothing. It is one gap kind for every engine, which fails the run, and says how much it holds,
	// so the findings the run did count are never read as the project's whole count (#zhgt22a). Nil when nothing is
	// held.
	Held *heldGap `json:"held,omitempty"`
	// Unchecked is the files a child's run listed as not checked for a reason other than the ones its language
	// says nobody expects checked (contractLanguage.ExpectedExclusionReasons). In a Swift run that today means no
	// target of the package compiles them and they are no standalone script the run checks alone (#13nbb1s), less
	// those the runs of the Swift projects below it account for (#ybspptb). In a Go run it means a file only another
	// platform builds, or one that imports "C" while cgo is off, under `--host-build-only`, since the child then
	// checks the host's build alone; by default a file another build checked is expected, and only one no build the
	// run checked compiles stays (#72n9mq0, #qqyq61s). A gap, not a failure.
	// Each is named, never only counted: a gap nobody can find is half a gap.
	Unchecked []uncheckedContractFile `json:"unchecked,omitempty"`
	// NotJudged is the files a Swift run's typed rules did not judge where nothing of ours failed on them, each with
	// why (#qbwphz7): under `--lint`, code that does not type-check or uses code that doesn't, and whatever the run, a
	// check that never started and a module that may be the project's own. It fails the run, since a finding due in
	// one was never looked for. Every other rule judged each, so they are among the checked files, and never in
	// Crashes.
	NotJudged []uncheckedContractFile `json:"notJudged,omitempty"`
	// NotWritten is the files a child's fix phase would have written and did not, since each is reached through a
	// symbolic link to a real path outside the root (#hwz114g). Each was checked, its findings stand, and its fixes
	// were withheld, so a fix of this project never writes another's files. A gap that makes the run incomplete, named
	// with where each file really is.
	NotWritten []notWrittenFile `json:"notWritten,omitempty"`
	// ChangedDuringRun is the files whose text changed between the fix phase's walk and its fix, under another agent
	// or an editor's save (#bxmcf34). The walk's fixes for each were refused, since their offsets point into bytes the
	// file no longer holds, and asked for again against the text it holds; its findings describe the text the walk
	// read. A gap that makes the run incomplete, named by file.
	ChangedDuringRun []string `json:"changedDuringRun,omitempty"`
	// FixUnsettled is the files a run that writes was still changing in its last round of fixes (FixRoundLimit): two
	// rules undo each other there, or a chain of fixes is longer than the limit. What the run wrote stands, and what is
	// left is another run's. A gap that makes the run incomplete, named by file.
	FixUnsettled []string `json:"fixUnsettled,omitempty"`
	// PatternTimeouts is each regular expression a rule was handed, by its options or by the source under lint,
	// that ran past esregexp.MatchTimeout in a file (#s4dy4e0). The rule acted on a stand-in for the pattern's
	// answer there: an allow pattern's overrun allowed, a restricting pattern's reported nothing, so a finding may
	// be missing. A gap that makes the run incomplete, not a failure. Each is named, never only counted, sorted by
	// file, rule and pattern.
	PatternTimeouts []patternTimeout `json:"patternTimeouts,omitempty"`
	// RulesStopped is each rule cohere stopped on a file when its types ran out (rule.ErrorTypesRanOut), whose verdict
	// there is missing, sorted by file and rule. A gap that makes the run incomplete and doesn't fail it: whether
	// TypeScript's checker gives up on a type can rest on which checker is asked, and so on how many there are, until
	// a stopped rule is asked again on one that has checked the project in order (#yrws4jw).
	RulesStopped []stoppedRule `json:"rulesStopped,omitempty"`
	// TypesRanOut is each file, by its path from the root, that holds a type TypeScript's checker gave up on in a run
	// that linted (nameTypesThatRanOut): a rule that read the type was answered `any`, so a finding may be missing. A
	// gap that makes the run incomplete, not a failure, since the project may expect the error (#yt7tswg).
	TypesRanOut []string `json:"typesRanOut,omitempty"`
	// Unparsed is each file that doesn't parse and that the run reports nothing on, by its path from the root: one the
	// settings ignore, an installed package's, or one outside a named path. The type check went on without it, so what
	// it exports may read as `any`, or as missing in a file that imports it. A gap that makes the run incomplete, not a
	// failure: ignoring a file is the project's choice, and nobody can mend an installed one (#gxf5j6t).
	Unparsed []string `json:"unparsed,omitempty"`
	// CompilationUndecided is each site a rule judging React Compiler's output left unjudged because the port
	// could not decide whether the compiler compiles the function holding it (rule.Context.CompilationUndecided),
	// with the reason, sorted by file, position and rule (#7c2y6ad). Not a failure: the rule stayed silent there
	// rather than guess. Each is named, never only counted.
	CompilationUndecided []compilationUndecidedSite `json:"compilationUndecided,omitempty"`
	// WithheldInDependencyCgo is each file of a dependency with cgo files whose type errors a Go run withheld,
	// since no cgo tool ran and the faked package "C" is what they are about, sorted by file as the child sends
	// them. A gap, not a failure: they are a dependency's, not the project's to fix. Each is named, never only
	// counted, with its package and how many errors it held, so a reader can find what went unsaid.
	WithheldInDependencyCgo []withheldCgoFile `json:"withheldInDependencyCgo,omitempty"`
	// WithheldDependencyCgoDeclarations counts the declarations of dependencies with cgo files that every rule
	// was given without their bodies or initial values, since no cgo tool ran. A gap, not a failure, as the
	// files above are. Counted and not named because the child counts them and names none: they are spread
	// over whole packages, and the count is what says the rules saw less of those dependencies than all of it.
	WithheldDependencyCgoDeclarations int `json:"withheldDependencyCgoDeclarations,omitempty"`
	// UnguardedWorkspaceSums is each go.work.sum a Go run's go list ran beside with no side copy of its go.work
	// (#34r3v1y): in workspace mode go writes every sum it read that the file lacks, whatever -mod says, and where no
	// copy could answer exactly as the tree's go.work, as beside a vendor directory, go list ran in the tree, so go may
	// have rewritten it. A gap, not a failure: every file was checked. Each is named.
	UnguardedWorkspaceSums []string `json:"unguardedWorkspaceSums,omitempty"`
}

// engineUnavailableGap is the files of one root that no engine read: the reason as the refusal gave it, and how many
// files of the engine's language the root holds, by the census discovery keeps for it. Never zero for a root that
// holds any. UnderTestdata is how many more files of the language sit below testdata directories, which the census
// never enters, so Files is not the root's whole count of them; omitted when there are none. They are said rather
// than called unchecked: a package target that compiles one checks it where cohere-swift runs. CountError is why a
// count could not be taken, so the gap still says the root went unread and says its counts are not whole, rather
// than vanish; omitted when every count was taken.
type engineUnavailableGap struct {
	Reason        string `json:"reason"`
	Files         int    `json:"files"`
	UnderTestdata int    `json:"underTestdata,omitempty"`
	CountError    string `json:"countError,omitempty"`
}

// excludedReason is one reason a run that checked nothing left files out: the words the footer prints, how many
// files it left out, and the first rule that decided, as `path:line` relative to the project root, empty where no
// rule did, as for a narrowing.
type excludedReason struct {
	Reason string `json:"reason"`
	Count  int    `json:"count"`
	Source string `json:"source,omitempty"`
}

// patternTimeout is one regular expression that ran past esregexp.MatchTimeout in one file: the rule that was handed
// it, the pattern as JavaScript writes it, the file, and how many of the rule's questions there it left unanswered.
type patternTimeout struct {
	Rule    string `json:"rule"`
	Pattern string `json:"pattern"`
	Path    string `json:"path"`
	Count   int    `json:"count"`
}

// compilationUndecidedSite is one site a rule left unjudged because the port could not decide whether React
// Compiler compiles the function holding it: the rule, the file, the one-based line and column, and why.
type compilationUndecidedSite struct {
	Rule   string `json:"rule"`
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Reason string `json:"reason"`
}

// stoppedRule is a rule and the file it was stopped on, by its path from the project's root.
type stoppedRule struct {
	Rule string `json:"rule"`
	Path string `json:"path"`
}

// runtimeUnreadImport is one dynamic import a runtime could not read: the runtime, by its label (`Node`, `Library:
// Node`), the file and where in it, one-based, and its argument as written.
type runtimeUnreadImport struct {
	Runtime   string `json:"runtime"`
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	Specifier string `json:"specifier"`
}

// unrecordedReason is what a run that checked nothing says of the files no reason counted. Such a file was kept
// out by a path that never said why, so the words name it as cohere's bug to report rather than the project's.
const unrecordedReason = "for a reason cohere did not record, a cohere bug to report"

// nothingChecked is whether the run had files of its language and checked none of them, which fails it (#08cv2mp).
// It rests on the fact, SourceFiles, and never on a reason having been counted: a path that dropped every file
// without counting one would otherwise read as a project with no file at all, ✓ beside a warning. A reason counted
// of a file the fact leaves out, a Swift file no target compiles, fails it too, as it did before.
func (gaps runGaps) nothingChecked() bool {
	return gaps.NothingToCheck && (gaps.SourceFiles > 0 || len(gaps.Excluded) > 0)
}

// countUnrecorded names, under unrecordedReason, the files of a run that checked nothing that no reason counted:
// SourceFiles less every file Excluded counts. Called once the reasons are in.
func (gaps *runGaps) countUnrecorded() {
	if !gaps.NothingToCheck {
		return
	}
	counted := 0
	for _, excluded := range gaps.Excluded {
		counted += excluded.Count
	}
	if unrecorded := gaps.SourceFiles - counted; unrecorded > 0 {
		gaps.addExcluded(unrecordedReason, "", unrecorded)
	}
}

// addExcluded counts files left out for reason, decided by source, under its reason's entry, keeping the first
// source met for a reason.
func (gaps *runGaps) addExcluded(reason string, source string, files int) {
	for index := range gaps.Excluded {
		if gaps.Excluded[index].Reason == reason {
			gaps.Excluded[index].Count += files
			return
		}
	}
	gaps.Excluded = append(gaps.Excluded, excludedReason{Reason: reason, Count: files, Source: source})
}

// notJudgedSentence is the run's account when every phase ran and its typed rules left files unjudged.
const notJudgedSentence = "the notes above say what the typed rules did not judge"

// notWrittenSentence is the run's account when every phase ran and its only gap is files whose fixes were not written,
// each reached through a link outside the root. TypeScript's run and a child's say it in the same words.
const notWrittenSentence = "the notes above name the files whose fixes were not written, each reached through a link " +
	"outside the root"

// patternTimeoutsSentence is the run's account when every phase ran and a pattern ran out of time.
const patternTimeoutsSentence = "the notes above name the patterns that ran out of time, whose rules acted on a " +
	"stand-in for their answer"

// rulesStoppedSentence is the run's account when every phase ran and a rule was stopped when its types ran out.
const rulesStoppedSentence = "the notes above name the rules stopped on a file, whose verdict there is missing"

// typesRanOutSentence is the run's account when every phase ran and TypeScript's checker gave up on a type.
const typesRanOutSentence = "the notes above name the files whose types ran out, which rules may have read as `any`"

// unparsedSentence is the run's account when every phase ran and the type check went on without a file that doesn't
// parse.
const unparsedSentence = "the notes above name the files that don't parse, whose exports may read as " +
	"`any` or as missing"

// changedDuringRunSentence is the run's account when every phase ran and a file changed under it.
const changedDuringRunSentence = "the notes above name the files that changed during the run, whose findings " +
	"describe text they no longer hold"

// fixUnsettledSentence is the run's account when every phase ran and its last round of fixes still changed files.
const fixUnsettledSentence = "the notes above name the files its fixes were still changing when it stopped"
