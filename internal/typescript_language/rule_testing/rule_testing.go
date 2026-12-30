// Package rule_testing runs a rule against source text and reports what it found.
//
// Every rule in cohere ships a fixture pair: source that must produce a finding, and source that
// must produce none. Both directions, always, in the same commit as the rule.
//
// That is not ceremony. During the migration this tool replaces, a class-name filter that measured
// fifteen times faster silently stopped reporting one real collapse, and a hand-written identifier
// splitter silently stopped reporting another. Both were caught by fixtures. Neither was caught by
// reading the diff. The inverse defect, a rule that fires on correct code, had no guard at all,
// because the corpus was violations only.
//
// A rule that has never been shown to fire has not been shown to work.
package rule_testing

import (
	"sort"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/documentation_data/capture"
	"github.com/system-inc/cohere/internal/testing/library_names"
	"github.com/system-inc/cohere/internal/typescript_language/comment_guard"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Run parses source text and walks it with one rule, with no type information.
//
// Rules that need a checker are exercised against a real program elsewhere; this path exists for
// the syntax-only majority, where a full program would cost seconds to prove something a parse can
// prove in microseconds.
//
// The rule runs unconfigured, as a config writing its bare severity runs it.
func Run[Options any](test *testing.T, subject rule.Rule[Options], fileName string, sourceText string) Result {
	test.Helper()
	return RunGiven(test, subject, fileName, sourceText, rule.Given[Options]{})
}

// RunWithOptions is Run for a rule that reads configuration, handed options as a config that wrote them
// would hand them.
func RunWithOptions[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	fileName string,
	sourceText string,
	options Options,
) Result {
	test.Helper()
	return RunGiven(test, subject, fileName, sourceText, rule.Configured(options))
}

// RunGiven is Run with the options exactly as the rule receives them, configured or not, for a table whose
// cases hold both.
//
// A configurable rule has a failure mode an unconfigured one does not: it can be registered without
// its required option and then guard either everything or nothing. Which of those it does is a real
// decision that belongs in fixtures, so the harness has to be able to hand a rule no options at all
// as deliberately as it hands it good ones.
func RunGiven[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	fileName string,
	sourceText string,
	options rule.Given[Options],
) Result {
	test.Helper()
	// Bound as the framework binds a rule, so the fixture runs the rule as the walk would.
	captured := newCapturedRun(subject.Name, fileName, 0, options)
	return runParsed(test, rule.Bind(subject, options), fileName, sourceText, captured, nil, nil)
}

// RunBound is Run for a rule already bound to its options, as a registration's Bind returns it, for a test
// that drives the registry's own decoders. No case it runs is captured for the docs, since its options are not
// known here to be shown.
func RunBound(test *testing.T, subject rule.Bound, fileName string, sourceText string) Result {
	test.Helper()
	return runParsed(test, subject, fileName, sourceText, nil, nil, nil)
}

// runParsed is the body Run's forms share: parse the file and walk it with the bound rule. ruleSettings is what the
// rule is told about other rules, nil for every rule off, as a Context built by hand reads (see Guards). program is
// the rule's ctx.Program, nil for none, as a syntax-only run has, or a rootedProgram (RunUnderRoot).
func runParsed(
	test *testing.T,
	subject rule.Bound,
	fileName string,
	sourceText string,
	captured *capturedRun,
	ruleSettings rule.RuleSettings,
	program rule.Program,
) Result {
	test.Helper()

	// A `.jsx` fixture has to parse as JSX too, and it did not until a fixture asked it to.
	//
	// Parsing `.jsx` as plain TypeScript does not fail: `return <div />;` is read as a type
	// assertion and the tree simply contains no JSX node. So a React-gated rule that correctly
	// declines to find a component in it reports nothing, the fixture reads as a rule that does not
	// fire, and the defect looks like it is in the rule. Measured directly: the same source parsed
	// as TS finds no JSX element, and as TSX or JSX finds one.
	//
	// Both extensions are real. `FileContextFor` treats `.jsx` as a React file, so any rule gated
	// on that predicate can be reached by one, and a fixture is the only place that gets checked.
	scriptKind := core.ScriptKindTS
	switch {
	case strings.HasSuffix(fileName, ".tsx"):
		scriptKind = core.ScriptKindTSX
	case strings.HasSuffix(fileName, ".jsx"):
		scriptKind = core.ScriptKindJSX
	case strings.HasSuffix(fileName, ".js"):
		scriptKind = core.ScriptKindJS
	}

	// typescript-go panics on a relative filename: the parser stores it as an identity and expects
	// it to be normalized and absolute. A fixture names a file for readability rather than for the
	// disk, so it is rooted here instead of at every call site.
	rootedFileName := fileName
	if !tspath.IsRootedDiskPath(fileName) {
		rootedFileName = "/" + strings.TrimPrefix(fileName, "/")
	}
	rootedFileName = tspath.NormalizePath(rootedFileName)

	// The compiler's reader hands a rule no byte order mark, so a fixture that opens with one is parsed without it.
	text, isMarked := rule.CutByteOrderMark(sourceText)
	byteOrderMark := rule.ByteOrderMarkNone
	if isMarked {
		byteOrderMark = rule.ByteOrderMarkUtf8
	}
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(rootedFileName),
		PathKey:  tspath.PathKey(rootedFileName),
	}, text, scriptKind)
	if sourceFile == nil {
		test.Fatalf("could not parse %s", rootedFileName)
	}

	var diagnostics []rule.Diagnostic
	notes := map[string]int{}
	fileCache := rule.NewFileCache()
	commentGuard := comment_guard.For(sourceFile, fileCache)
	// reported is each finding as its rule handed it over, before the guard judged it.
	var reported []rule.Diagnostic
	context := rule.Context{
		SourceFile:    sourceFile,
		ByteOrderMark: byteOrderMark,
		Program:       program,
		FileCache:     fileCache,
		Report: func(diagnostic rule.Diagnostic) {
			diagnostic.RuleName = subject.Name
			reported = append(reported, diagnostic)
			diagnostics = append(diagnostics, commentGuard.Judge(diagnostic))
		},
		RecordNote:   func(key string) { notes[key]++ },
		RuleSettings: ruleSettings,
		Asking:       &subject.Traits,
	}

	listeners := subject.Run(context)
	if listeners != nil {
		walk(sourceFile.AsNode(), listeners)
	}

	judged := Result{Diagnostics: diagnostics, SourceFile: sourceFile, Notes: notes, reported: reported}
	if isSwept(sourceText) {
		return judged
	}
	again := func(source string) Result {
		return runParsed(test, subject, fileName, source, nil, ruleSettings, program)
	}
	sweepComments(test, judged, again)
	sweepSilencedCode(test, judged, again)
	expectEachFixParses(test, sourceFile, diagnostics)
	expectTheGuardIsRight(test, sourceFile, reported, diagnostics)
	expectEachSuggestionHasAnEdit(test, diagnostics)
	expectMessagesInWholeCharacters(test, diagnostics)
	// A file with no program can import neither library.
	for _, complaint := range library_names.OutOfReach(nil, sourceFile, diagnostics) {
		test.Error(complaint)
	}
	return Result{
		Diagnostics:   diagnostics,
		SourceFile:    sourceFile,
		ByteOrderMark: byteOrderMark,
		Notes:         notes,
		capture:       captured,
	}
}

// walk visits every node, calling any listener registered for its kind.
//
// One traversal serves every rule in a real run. This is the single-rule form of that walk, kept
// deliberately simple so a fixture failure points at the rule rather than at the harness.
func walk(node *ast.Node, listeners rule.Listeners) {
	if node == nil {
		return
	}
	if listener, isListening := listeners[node.Kind]; isListening {
		listener(node)
	}
	node.ForEachChild(func(child *ast.Node) bool {
		walk(child, listeners)
		return false
	})
}

// ExpectFindings asserts that a rule reported exactly these message ids, in order.
//
// Order matters because a rule reporting the right findings in the wrong place is still wrong, and
// because two defects on one line must both be reported rather than one hiding the other.
//
// A table whose rows expect some findings and none runs every row through here. A row that expects none shows no rule
// firing, so the documentation is handed no record of it (internal/documentation_data). ExpectClean records a clean
// file.
func ExpectFindings(test *testing.T, result Result, wantIds ...string) {
	test.Helper()

	gotIds := result.MessageIds()
	if len(gotIds) != len(wantIds) {
		test.Fatalf("expected %d findings %v, got %d %v", len(wantIds), wantIds, len(gotIds), gotIds)
	}
	for index, want := range wantIds {
		if gotIds[index] != want {
			test.Fatalf("finding %d: expected %q, got %q (all: %v)", index, want, gotIds[index], gotIds)
		}
	}
	if len(wantIds) > 0 {
		recordCase(test, result, capture.OutcomeFindings, "")
	}
}

// ExpectClean asserts that a rule stayed silent.
//
// This is the half the old corpus never had, and the half that catches a rule which fires on
// correct code. A rule with no clean fixture has been shown to detect, never to discriminate.
func ExpectClean(test *testing.T, result Result) {
	test.Helper()

	if len(result.Diagnostics) != 0 {
		test.Fatalf("expected no findings, got %d: %v", len(result.Diagnostics), result.MessageIds())
	}
	recordCase(test, result, capture.OutcomeClean, "")
}

// ExpectSameFindings asserts that two runs of a rule reported the same findings: the same message
// ids, in the same order, over the same spans. It is how a fixture shows an Adamic `.a` file is
// linted exactly as the same source named `.ts` (#kwt1htp), so the control run must report at least
// one finding, or the comparison would pass with the rule silent on both.
func ExpectSameFindings(test *testing.T, control Result, treatment Result) {
	test.Helper()

	if len(control.Diagnostics) == 0 {
		test.Fatal("the control run reported nothing, so agreeing with it proves nothing")
	}
	if len(control.Diagnostics) != len(treatment.Diagnostics) {
		test.Fatalf("expected %d findings %v, got %d %v",
			len(control.Diagnostics), control.MessageIds(), len(treatment.Diagnostics), treatment.MessageIds())
	}
	for index, want := range control.Diagnostics {
		got := treatment.Diagnostics[index]
		if got.Message.Id != want.Message.Id || got.Range != want.Range {
			test.Fatalf("finding %d: expected %q at %v, got %q at %v",
				index, want.Message.Id, want.Range, got.Message.Id, got.Range)
		}
	}
}

// ExpectFixedSource applies every fix the rule proposed and asserts the resulting source text.
//
// A fix is the one part of a rule that rewrites source, and a fixture checking only message ids
// cannot see it. Measured on this repository: corrupting the replacement text in
// `import-require-node-namespace` so its fix writes `'CORRUPTED:fs'` instead of `'node:fs'` leaves
// the whole suite green. That rule shipped as the first rule ported, and the gap sat there for the
// entire migration, because until now the harness had no way to say what a fix should produce.
//
// Fixes are applied back to front so that an earlier fix's replacement cannot move the offsets a
// later one was computed against. That is the same ordering the fix pass uses, for the same
// reason, and doing it differently here would test a rewrite nobody performs.
//
// Overlapping fixes are refused rather than resolved. The fix pass has an overlap policy and this is
// not the place to reimplement it: a fixture that silently applied one of two conflicting fixes
// would assert a result the real pipeline never produces.
func ExpectFixedSource(test *testing.T, result Result, wantSource string) {
	test.Helper()

	type pending struct {
		start, end int
		text       string
	}
	fixes := []pending{}
	byteOrderMark := result.ByteOrderMark
	editsMark := false
	for _, diagnostic := range result.Diagnostics {
		for _, fix := range diagnostic.Fixes {
			switch fix.ByteOrderMark {
			case rule.ByteOrderMarkInserted:
				byteOrderMark, editsMark = rule.ByteOrderMarkUtf8, true
				continue
			case rule.ByteOrderMarkRemoved:
				byteOrderMark, editsMark = rule.ByteOrderMarkNone, true
				continue
			}
			fixes = append(fixes, pending{start: fix.Range.Pos(), end: fix.Range.End(), text: fix.Text})
		}
	}

	if len(fixes) == 0 && !editsMark {
		// A rule that proposed no fix cannot have its rewrite asserted, and passing here would make
		// this function agree with any expectation at all. That is the vacuous shape the fixture
		// pair exists to refuse, arriving through the assertion meant to close it.
		test.Fatalf("the rule proposed no fixes, so there is no rewrite to check against %q", wantSource)
	}

	sort.Slice(fixes, func(first, second int) bool {
		return fixes[first].start > fixes[second].start
	})

	source := result.SourceFile.Text()
	previousStart := len(source)
	for _, fix := range fixes {
		if fix.end > previousStart {
			test.Fatalf(
				"fixes overlap at [%d,%d): the fix pass resolves overlaps and a fixture must not guess which one wins",
				fix.start,
				fix.end,
			)
		}
		if fix.start < 0 || fix.end > len(source) || fix.start > fix.end {
			test.Fatalf(
				"fix range [%d,%d) is outside the source, which is a defect in the rule rather than in the test",
				fix.start,
				fix.end,
			)
		}
		source = source[:fix.start] + fix.text + source[fix.end:]
		previousStart = fix.start
	}

	if byteOrderMark == rule.ByteOrderMarkUtf8 {
		source = rule.ByteOrderMarkText + source
	}
	if source != wantSource {
		test.Errorf("the applied fixes produced:\n  %q\nwant:\n  %q", source, wantSource)
		return
	}
	recordCase(test, result, capture.OutcomeFixed, source)
}

// EntryOf is a rule as the registry would hold it, for a test that hands the framework a rule it wrote or
// picked rather than the registered catalog. It carries no decoder, so the rule runs as its Unconfigured unless
// the test's own RuleOptions binds options for it.
func EntryOf[Options any](test testing.TB, subject rule.Rule[Options]) rule.Entry {
	test.Helper()
	entry, entryError := rule.EntryOf(rule.Registration[Options]{Rule: subject})
	if entryError != nil {
		test.Fatalf("making the entry for %s: %v", subject.Name, entryError)
	}
	return entry
}

// EntriesOf is EntryOf for rules that take no options, in the order given.
func EntriesOf(test testing.TB, subjects ...rule.Rule[rule.NoOptions]) []rule.Entry {
	test.Helper()
	entries := make([]rule.Entry, 0, len(subjects))
	for _, subject := range subjects {
		entries = append(entries, EntryOf(test, subject))
	}
	return entries
}
