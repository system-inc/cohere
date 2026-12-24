package rule

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

// Context is what a rule is handed for one file.
//
// TypeChecker is present for every rule rather than gated behind a separate tier, and that is the
// point of building in the checker's own language: asking a type question is a function call rather
// than a subprocess. The tool this replaces spent 2.09 seconds per run rebuilding a 9,530-file
// program in a separate process to answer four such questions.
//
// TypeChecker is nil only when the program could not be built, which the caller reports as a
// type-phase failure before any rule runs.
type Context struct {
	SourceFile  *ast.SourceFile
	Program     Program
	TypeChecker *checker.Checker

	// Report emits a finding. Prefer the helpers below, which spare a rule from restating how to
	// turn a node into a range.
	//
	// Report and RecordNote are good only during Run and the listeners Run returns, for this file. The
	// walk makes each rule's pair once per worker and points it at whichever file it is dispatching,
	// so a rule that keeps them past its file reports into another file, or panics between files.
	Report func(Diagnostic)

	// FileCache holds work that is expensive per file and identical for every rule that wants it.
	//
	// One walk serves every rule, which is the whole architecture, but that only covers work the
	// walk itself does. A rule that derives something from the file outside the walk pays for it
	// alone, and three rules deriving the same thing pay three times. That is not hypothetical:
	// `cohere --timing` measured three comment rules at 1,777ms combined, each visiting exactly one
	// node per file, because each rescanned the same comment trivia independently. Flat node counts
	// with unequal times is the signature.
	//
	// Nil is legal and means no caching, so a harness that builds a Context by hand keeps working
	// and simply recomputes.
	FileCache *FileCache

	// RecordNote counts one note under a key. Rules call Note, which tolerates a nil RecordNote, so a
	// harness that builds a Context by hand needs none.
	RecordNote func(key string)

	// RuleSettings answers what this rule may ask of the configuration about other rules. Rules call RuleOnFor,
	// RuleAsSevereFor, RuleAsSevereEverywhere and RuleLessSevereSomewhere, never this itself, which read nil as every
	// rule off, so a harness that builds a Context by hand needs none, and a rule whose trust hangs on a guard being
	// on falls back to reporting there. Good only during Run and the listeners Run returns, as Report is: it answers
	// for this file.
	RuleSettings RuleSettings

	// Asking is what the rule handed this Context declares of itself: its name, which RuleAsSevereEverywhere compares
	// a guard with, and its Guards, the only rules it may ask about (asksAbout). Nil in a Context built by hand, where
	// no rule is held to its Guards.
	Asking *Traits

	// ReadFiles has the walk's workers read files, each on the checker that owns it. Rules call ReadEachFile, which
	// reads them all through TypeChecker when this is nil, so a harness that builds a Context by hand needs none. The
	// walk leaves it nil for a rule that has no checker because it declares none.
	ReadFiles func(reads *FileReads)

	// KeptParts is what the rule kept of each file, for a rule that declares AnswerKept on a run with a findings cache.
	// Nil otherwise, and then the rule reads every file itself and keeps nothing.
	KeptParts KeptParts

	// ComponentFingerprint is a hash of everything the types of a file can depend on: its own shape, that of each file
	// it reaches, and what is global. A file outside the project has the one hash of everything outside. A rule that
	// keeps a type's answer past the run keeps this beside it, for the file the type is declared in, and the answer
	// holds while it does. It says nothing of the file's plain comments, spacing or positions, so an answer that read
	// those is not held by it. Nil in a harness that builds a Context by hand.
	ComponentFingerprint func(sourceFile *ast.SourceFile) [sha256.Size]byte
}

// RuleSettings is the configuration's answer about other rules, for one file: whether another rule is on for it, or
// on and as severe as a rule it stands in for, and whether another rule is that severe in every file the program lints,
// or else where it isn't.
//
// It exists for a rule whose verdict is only sound while another rule guards what it trusts: a spread of an exact
// const is safe only where the rule that keeps the const exact is on (#m9vy9pw). The answers come from the resolved
// settings, overrides included, and never from which files a run walked, so a run scoped to one file answers as a
// whole run does.
//
// The findings cache holds the answers, so a verdict that asks never replays under settings that would answer
// otherwise. RuleOnFor and RuleAsSevereFor read the file's own resolution, which the fingerprint of its own
// repository's settings fixes, each severity among them, and every cached entry holds that fingerprint
// (program.LintCacheEntry.Settings). RuleLessSevereSomewhere compares two things. The asking rule's severity in its own
// file is in that fingerprint too. The other rule's weakest severity over every linted file, in every repository of the
// program, is in the findings key: each rule some rule names among its Guards that is off or only warns for some linted
// file, the first such file, and the override or nested settings file that says so, since adding a file or turning a
// guard down in any repository can change it while the asking file's own settings stay the same (findingsCacheKey in
// internal/driver/run_cache.go, #r1wsj43, #pkjhz78).
type RuleSettings interface {
	// RuleOnFor reports whether the configuration turns ruleName on for this file.
	RuleOnFor(ruleName string) bool

	// RuleAsSevereFor reports whether the configuration turns ruleName on for this file and gives it a severity here
	// no lower than thanRuleName's.
	RuleAsSevereFor(ruleName string, thanRuleName string) bool

	// RuleLessSevereSomewhere is where the configuration gives ruleName its weakest severity over every file the
	// program lints, the first such file in path order, when that is off or lower than thanRuleName's in this file. It
	// is false when ruleName is on for every one and never less severe than thanRuleName is here.
	RuleLessSevereSomewhere(ruleName string, thanRuleName string) (RuleWeakened, bool)
}

// RuleOnFor reports whether the configuration turns another rule on for this file, its overrides included.
//
// It fails closed. A rule the registry does not hold reads as off, and panics under a test binary, so a misspelled
// guard is caught by the rule's fixtures instead of reading as a guard that is never on. A context with no
// RuleSettings reads every rule as off. A rule run only to measure Adamic readiness is off here, since that is what
// the configuration says of it.
func (ruleContext Context) RuleOnFor(ruleName string) bool {
	if !ruleContext.asksAbout(ruleName) || ruleContext.RuleSettings == nil {
		return false
	}
	return ruleContext.RuleSettings.RuleOnFor(ruleName)
}

// RuleAsSevereFor reports whether another rule is on for this file and at least as severe here as thanRuleName, the
// asking rule by its own name. It is what a rule asks before it leaves a finding to another: one that is on but only
// warns would turn this rule's error into a warning, and a gate that was red would pass. A rule that leaves a finding
// to a second rule may name that one instead, to ask what it leaves to a third in turn. It fails closed as RuleOnFor
// does.
func (ruleContext Context) RuleAsSevereFor(ruleName string, thanRuleName string) bool {
	ownName := ruleContext.Asking != nil && thanRuleName == ruleContext.Asking.Name
	if !ruleContext.asksAbout(ruleName) || !ownName && !ruleContext.asksAbout(thanRuleName) ||
		ruleContext.RuleSettings == nil {
		return false
	}
	return ruleContext.RuleSettings.RuleAsSevereFor(ruleName, thanRuleName)
}

// RuleAsSevereEverywhere reports whether another rule is on for every file the program lints, and nowhere less severe
// than the asking rule is in this one. The files are the project's that no ignore pattern excludes, whichever of them
// this run walks. It is what a rule asks before it trusts a guard whose finding may land in another file. The guard's
// weakest severity is compared with this rule's here, never file by file: where both only warn in another file, the
// guard's warning there would still stand in for this rule's error here (#pkjhz78). It fails closed as RuleOnFor does.
func (ruleContext Context) RuleAsSevereEverywhere(ruleName string) bool {
	_, less := ruleContext.RuleLessSevereSomewhere(ruleName)
	return !less
}

// RuleLessSevereSomewhere is where the configuration gives another rule its weakest severity, the first such file in
// path order, and false when RuleAsSevereEverywhere holds. It fails closed as RuleOnFor does: a context with no
// RuleSettings reads every rule as off, and says no settings were loaded.
func (ruleContext Context) RuleLessSevereSomewhere(ruleName string) (RuleWeakened, bool) {
	if !ruleContext.asksAbout(ruleName) || ruleContext.RuleSettings == nil || ruleContext.Asking == nil {
		return RuleWeakened{}, true
	}
	return ruleContext.RuleSettings.RuleLessSevereSomewhere(ruleName, ruleContext.Asking.Name)
}

// asksAbout is whether the asking rule may ask about ruleName: it names it among its Guards. The findings cache's key
// holds a guard's weakest severity and no other rule's, so an answer about any other could replay stale (#pkjhz78).
// Such a name reads as off, and panics under a test binary, so it fails the rule's own fixtures, guarded or not.
func (ruleContext Context) asksAbout(ruleName string) bool {
	if ruleContext.Asking == nil || slices.Contains(ruleContext.Asking.Guards, ruleName) {
		return true
	}
	if testing.Testing() {
		// Invariant: a rule declares every rule it asks about, so the findings key holds each answer and `--verbose`
		// names each trust it withdraws, and the panic fails the fixture of a rule that asks about one it left out.
		panic(fmt.Sprintf("%s asked about %q, which it doesn't declare among its Guards", ruleContext.Asking.Name,
			ruleName))
	}
	return false
}

// ReportNode is the common case: this node is wrong, here is why.
//
// The finding is anchored on the node's own text rather than on node.Loc, and that is the whole
// difference between a usable finding and an unsuppressable one.
//
// Loc.Pos() sits before leading trivia, so a node preceded by a comment reports at the comment. A
// real case from the tree this gates: in modules/mcp/McpApi.ts the binding `params` is on line 242
// with its `eslint-disable-next-line` on 241, correctly covering it. Anchored on Loc the rule
// reported 240, swallowing both the comment and the indentation. **A `-next-line` directive only
// matches the line after itself, so that finding could not be suppressed by anything the author was
// able to write.**
//
// It is worse than a cosmetic offset because it is invisible in every count. A finding at the wrong
// line still reads as a real finding, costs nothing observable, and surfaces only as a suppression
// that mysteriously does not work. This root cause produced five distinct symptoms in one night: a
// fix that ate whitespace, an exemption that failed to fire, a line span measured from the wrong
// end, three findings reported at the wrong node, and this.
//
// So it is fixed here rather than at 30 call sites across 16 rule files. Same argument as the fix
// builders taking a Context: a rule should not be able to get this wrong by writing the obvious
// thing.
//
// A rule that genuinely wants the trivia included says so with ReportRange.
// Note records one occurrence of a fact the rule wants counted rather than reported: an exemption it
// applied, say, so that a tag silencing writes shows up as a number someone reads instead of as nothing.
// A note is not a finding and fails nothing. The walk counts notes per file, per rule and per key.
func (ruleContext Context) Note(key string) {
	if ruleContext.RecordNote != nil {
		ruleContext.RecordNote(key)
	}
}

// Skip records that the rule declined this file because a compiler option or a missing precondition left
// it unable to judge, and says which. Call it once, then return no listeners. A rule that declines this
// way otherwise reads exactly like a rule that looked and found nothing: no-useless-default-assignment
// declined every file in ahra and www while every run read green (#6ar414z, #pa7k7zv). It is not for a
// file the rule is simply not about, a `.d.ts` or a file outside its directory, which is its scope.
func (ruleContext Context) Skip(reason string) {
	ruleContext.Note(SkippedNotePrefix + reason)
}

// SkipCovered records that the rule declined this file because another check reports the same thing, and
// names that check. A skip whose cover ran this run left nothing unchecked, so the footer does not mark it;
// one whose cover did not run (`--lint`, or a types phase that bailed) is a gap like any other skip. A rule
// declining for any other reason calls Skip: choosing between the two is how a skip says which it is.
func (ruleContext Context) SkipCovered(cover Cover, reason string) {
	ruleContext.Note(CoveredSkipNotePrefix + string(cover) + ": " + reason)
}

// PatternTimedOut records that a regular expression the rule was handed, by its options or by the source under
// lint, ran past esregexp.MatchTimeout on this file, so the answer the rule acted on there was the stand-in the
// caller chose and not the pattern's. It is esregexp.Overrun's shape, so a rule passes it to Test or TestOrTimeout
// as it is. The run names each as a gap, the rule, the pattern and the file, in the footer and in --json: a
// restricting pattern that ran out of time may have missed a finding, and that must never read as clean (#s4dy4e0).
func (ruleContext Context) PatternTimedOut(pattern string) {
	ruleContext.Note(PatternTimedOutNotePrefix + pattern)
}

// BrandMinted records that the rule admitted a cast that mints brand at node, so the run's account names each mint,
// its file, line and column, and a reader can count them: a mint is the one claim about a branded value no check
// holds, so a program that means to mint a brand once proves it by the account (#gvecn08).
func (ruleContext Context) BrandMinted(node *ast.Node, brand string) {
	line, column := scanner.GetLineAndCharacterOfPosition(ruleContext.SourceFile,
		TokenRange(ruleContext.SourceFile, node).Pos())
	ruleContext.Note(BrandMintedNotePrefix + brand + BrandMintedPositionSeparator +
		strconv.Itoa(line+1) + ":" + strconv.Itoa(column+1))
}

// CompilationUndecided records that the rule left the site at node unjudged because hir.Compilation could not
// decide whether React Compiler compiles the function holding it, with the verdict's reason, so the run names each
// such site, its file, line, column and reason, in the account and in --json, and none passes silently. A rule
// judging compiled code calls it where it would have judged and the verdict was Undecided (#7c2y6ad).
func (ruleContext Context) CompilationUndecided(node *ast.Node, reason string) {
	line, column := scanner.GetLineAndCharacterOfPosition(ruleContext.SourceFile,
		TokenRange(ruleContext.SourceFile, node).Pos())
	ruleContext.Note(CompilationUndecidedNotePrefix + strconv.Itoa(line+1) + ":" + strconv.Itoa(column+1) + " " +
		reason)
}

func (ruleContext Context) ReportNode(node *ast.Node, message Message) {
	ruleContext.Report(Diagnostic{
		Range:      TokenRange(ruleContext.SourceFile, node),
		Message:    message,
		SourceFile: ruleContext.SourceFile,
	})
}

// ReportNodeWithFixes reports a node and proposes repairs the fix pass may apply unattended.
//
// Anchored on the node's own text, for the reason spelled out on ReportNode. This one matters twice
// over: a finding reported at the wrong line while carrying a fix means the fix is applied at a
// location the reader was never shown.
func (ruleContext Context) ReportNodeWithFixes(node *ast.Node, message Message, fixes ...Fix) {
	ruleContext.Report(Diagnostic{
		Range:      TokenRange(ruleContext.SourceFile, node),
		Message:    message,
		SourceFile: ruleContext.SourceFile,
		Fixes:      fixes,
	})
}

// ReportNodeWithSuggestions reports a node and offers repairs that need a human to choose them.
func (ruleContext Context) ReportNodeWithSuggestions(node *ast.Node, message Message, suggestions ...Suggestion) {
	ruleContext.Report(Diagnostic{
		Range:       TokenRange(ruleContext.SourceFile, node),
		Message:     message,
		SourceFile:  ruleContext.SourceFile,
		Suggestions: suggestions,
	})
}

// ReportRange reports a span that is not exactly one node: a portion of a string literal, or the
// gap between two tokens.
func (ruleContext Context) ReportRange(textRange core.TextRange, message Message) {
	ruleContext.Report(Diagnostic{
		Range:      textRange,
		Message:    message,
		SourceFile: ruleContext.SourceFile,
	})
}

// ReportRangeWithSuggestions reports a span that is not one node and offers repairs a human chooses.
//
// The node helpers came in three shapes and the range helpers in one, so a rule reporting a sub-range
// of a string literal with suggestions had no helper and had to hand-build a Diagnostic. That works
// and it is the wrong thing to make a rule author do: `Report` exists for the cases the helpers do not
// cover, and every hand-rolled Diagnostic is a place the Range can be built from `Loc` instead of
// `TokenRange` without anything downstream noticing.
//
// The shape was already settled elsewhere. The tsgolint adapter has exactly this method, because an
// adapted rule needed it first. Native rules simply did not have it, which is the kind of asymmetry
// that is invisible until someone writes the rule that falls in the gap.
func (ruleContext Context) ReportRangeWithSuggestions(
	textRange core.TextRange,
	message Message,
	suggestions ...Suggestion,
) {
	ruleContext.Report(Diagnostic{
		Range:       textRange,
		Message:     message,
		SourceFile:  ruleContext.SourceFile,
		Suggestions: suggestions,
	})
}

// ReportRangeWithFixes reports a span that is not one node and proposes repairs the fix pass applies
// unattended.
//
// The last corner of the same asymmetry ReportRangeWithSuggestions describes. The node helpers came
// in three shapes and the range helpers had reached two, so a rule whose finding is a computed span
// and whose repair is safe to apply had no helper and would have hand-built a Diagnostic.
//
// No trimming happens here, and that is the point rather than an omission. A range helper exists
// precisely because the caller computed a span the AST does not name, so a helper that adjusted it
// would be second-guessing the only party that knows what it means.
//
// The fixture harness has looked for this method name since before it existed: fixture_pair_test
// matches on `ReportRangeWithFixes` alongside `ReportNodeWithFixes` when deciding whether a rule
// proposes a fix. A rule reporting a computed span with a fix through a hand-built Diagnostic would
// have read to that guard as proposing nothing.
func (ruleContext Context) ReportRangeWithFixes(textRange core.TextRange, message Message, fixes ...Fix) {
	ruleContext.Report(Diagnostic{
		Range:      textRange,
		Message:    message,
		SourceFile: ruleContext.SourceFile,
		Fixes:      fixes,
	})
}

// NodeText is a node's own source text, from its first token to its end, without the leading trivia
// node.Pos() includes: what a reader sees as the node, and what a message or a fix quotes.
//
// One home for the slice of TokenRange that three rules each wrote privately (no-implicit-coercion,
// prefer-exponentiation-operator, valid-typeof), so the next rule reaches for this instead of a fourth copy.
//
// A method on the context, reading the context's own file, rather than a function taking a file: the
// type-reach guard counts text read out of any other file as descending into an imported body, so the
// only spelling offered is the one that cannot (internal/testing/guard/type_reach_test.go).
func (ruleContext Context) NodeText(node *ast.Node) string {
	span := TokenRange(ruleContext.SourceFile, node)
	return ruleContext.SourceFile.Text()[span.Pos():span.End()]
}

// ReplaceNode proposes replacing a node's own text, leaving the trivia before it untouched.
func (ruleContext Context) ReplaceNode(node *ast.Node, text string) Fix {
	return Fix{Range: TokenRange(ruleContext.SourceFile, node), Text: text}
}

// RemoveNode proposes deleting a node's own text.
//
// Leading trivia is deliberately left behind rather than swept up with the node. Removing a node
// and removing the blank line above it are different intentions, and a helper that guessed would
// be wrong half the time. A rule wanting the surrounding whitespace gone should say so with
// ReplaceRange over a range it computed itself.
func (ruleContext Context) RemoveNode(node *ast.Node) Fix {
	return Fix{Range: TokenRange(ruleContext.SourceFile, node), Text: ""}
}

// InsertBefore proposes inserting text immediately before a node's own text.
//
// Before the token rather than before its trivia, which is almost always what a rule means: adding
// a modifier to a declaration should land next to the declaration, not above the comment that
// documents it.
func (ruleContext Context) InsertBefore(node *ast.Node, text string) Fix {
	tokenRange := TokenRange(ruleContext.SourceFile, node)
	return Fix{Range: tokenRange.WithEnd(tokenRange.Pos()), Text: text}
}

// InsertAfter proposes inserting text immediately after a node, touching no existing bytes.
//
// No trimming needed: a node's End is already past its own text, and trailing trivia belongs to
// whatever comes next.
func (ruleContext Context) InsertAfter(node *ast.Node, text string) Fix {
	return Fix{Range: node.Loc.WithPos(node.End()), Text: text}
}
