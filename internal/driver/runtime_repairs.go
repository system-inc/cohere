package driver

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// A repair the project's own program proposes from a rule that reads the program, in a file a runtime type-checks, is
// that program's verdict alone, and a runtime's globals, lib or resolution may judge the code otherwise (#zbed9xx). So
// before it lands, the fix phase asks every runtime that type-checks the file, one at a time, each program built and
// dropped before the next: the runtime walks the file with the rule, and the repair is held unless it reports the
// same finding with the same edits; then the repairs it agrees to are applied to an overlay and the file type-checked
// under it, and a repair is held when the check finds a diagnostic the file did not have before. The removal of a dead
// directive in a file a runtime lints is asked of every runtime that lints the file the same way, each walking every
// rule a runtime runs, and lands when each finds the directive dead alike. A runtime never runs a rule that reads other
// files (rule.Traits.ReadsOtherFiles), so a repair from such a rule, and the removal of a directive naming only such
// rules, is the project's own program's alone to judge, and a blanket directive, or one naming both kinds of rule, is
// held, since no runtime can say whether the rules it didn't run use it. A held repair's finding says so (fixHeld),
// and the footer counts them. Asked alike when writing and when checking, so `--no-fix` names a file as changing
// exactly when `--fix` writes it.

// repairCandidate is one finding whose repair the runtimes are asked about: the base walk's diagnostic, and its file
// by cleaned name, the form runtimeFixHold keys files by.
type repairCandidate struct {
	fileName   string
	diagnostic rule.Diagnostic
}

// fixHeld is why a finding's repair was not made: the runtimes that refused it and what each found, or, with no
// runtimes, the type error it would have left (typeGuard) or the comment it would have deleted (heldForComments). Held
// as text so a runFinding stays comparable (runtimeNames). The zero value is a repair nobody held.
type fixHeld struct {
	Runtimes runtimeNames `json:"runtimes,omitempty"`
	Reason   string       `json:"reason"`
}

// fixHeldClause is how a finding's line ends when the fix phase held its repair, empty when it held none.
func fixHeldClause(held fixHeld) string {
	if held == (fixHeld{}) {
		return ""
	}
	return " · not fixed: " + held.Reason
}

// heldRepair is a finding whose repair the fix phase held, by what survives the other repairs and formatting the fix
// phase makes in its file: the file, the rule, and the text the finding spans with its whitespace removed.
type heldRepair struct {
	fileName string
	ruleName string
	spanned  string
	held     fixHeld
	// diagnostic is the finding as the walk reported it, for a run whose lint phase won't report it again.
	diagnostic rule.Diagnostic
}

// heldRepairOf is candidate as a held repair, refused for held.
func heldRepairOf(candidate repairCandidate, held fixHeld) heldRepair {
	return heldRepair{
		fileName: candidate.fileName,
		ruleName: candidate.diagnostic.RuleName,
		spanned:  spannedText(candidate.diagnostic),
		held:     held,

		diagnostic: candidate.diagnostic,
	}
}

// spannedText is the text diagnostic spans with every whitespace character removed, which a repair elsewhere in the
// file and the formatter leave as it was, so a later walk's finding is matched to the one the fix phase held.
func spannedText(diagnostic rule.Diagnostic) string {
	if diagnostic.SourceFile == nil {
		return ""
	}
	text := diagnostic.SourceFile.Text()
	start, end := diagnostic.Range.Pos(), diagnostic.Range.End()
	if start < 0 || end > len(text) || end < start {
		return ""
	}
	return strings.Join(strings.Fields(text[start:end]), "")
}

// heldRepairs finds what the fix phase held for a finding a later walk reports: by file, rule and spanned text, in
// the order the fix phase held them, so two findings of one rule over the same text in one file take their own.
type heldRepairs struct {
	byFinding map[heldRepairKey][]fixHeld
}

// heldRepairKey is how heldRepairs knows a finding.
type heldRepairKey struct {
	fileName string
	ruleName string
	spanned  string
}

// heldRepairsOf is held, ready to be matched to the lint phase's findings in order. One held for its comments is left
// out, since its finding says that itself, and here it could be taken by another finding over the same text.
func heldRepairsOf(held []heldRepair) heldRepairs {
	repairs := heldRepairs{byFinding: map[heldRepairKey][]fixHeld{}}
	for _, repair := range held {
		if len(repair.diagnostic.WouldDelete) > 0 {
			continue
		}
		key := heldRepairKey{fileName: repair.fileName, ruleName: repair.ruleName, spanned: repair.spanned}
		repairs.byFinding[key] = append(repairs.byFinding[key], repair.held)
	}
	return repairs
}

// fixHeldFor is what the fix phase held for diagnostic, the zero fixHeld when it held nothing, taking that hold so the
// next finding over the same text takes the next. diagnostics come in file order, as the fix phase held them.
//
// Mutates: repairs the hold it returns is taken
func fixHeldFor(repairs heldRepairs, diagnostic rule.Diagnostic) fixHeld {
	if len(repairs.byFinding) == 0 || diagnostic.SourceFile == nil {
		return fixHeld{}
	}
	key := heldRepairKey{
		fileName: filepath.Clean(diagnostic.SourceFile.FileName().AsString()),
		ruleName: diagnostic.RuleName,
		spanned:  spannedText(diagnostic),
	}
	waiting := repairs.byFinding[key]
	if len(waiting) == 0 {
		return fixHeld{}
	}
	repairs.byFinding[key] = waiting[1:]
	return waiting[0]
}

// runtimeRefusals gathers, for each candidate, the runtimes that refused its repair and why.
type runtimeRefusals struct {
	runtimes [][]string
	reasons  [][]string
}

// refuse records that runtime refused candidate index's repair for reason.
//
// Mutates: refusals the refusal is recorded
func refuse(refusals runtimeRefusals, index int, runtime string, reason string) {
	if !slices.Contains(refusals.runtimes[index], runtime) {
		refusals.runtimes[index] = append(refusals.runtimes[index], runtime)
	}
	refusals.reasons[index] = append(refusals.reasons[index], reason)
}

// directiveShares is which rules a dead-directive candidate's directive names: those a runtime runs (or none that any
// rule answers to), those that read other files, or both, or neither because it names none, a blanket.
type directiveShares string

const (
	directiveSharesRuntime directiveShares = "Runtime"
	directiveSharesBase    directiveShares = "Base"
	directiveSharesBoth    directiveShares = "Both"
)

// directiveSharesOf is which of the rules candidate's directive names read other files (readsOtherFiles, by rule
// name), read from the directive at the finding's range with the file's own spellings. A blanket directive is
// directiveSharesBoth, since any rule may be the one it silences; a finding that sits on no directive is a runtime's,
// as any other finding about the file's text is.
func directiveSharesOf(
	hold runtimeFixHold,
	candidate repairCandidate,
	readsOtherFiles map[string]bool,
	baseShareDispatches func(fileName string) bool,
) directiveShares {
	sourceFile := candidate.diagnostic.SourceFile
	// A file the project's own program never walks for the rules that read other files is judged whole by the
	// runtimes (Graph.DirectiveVerdictsElsewhere), whatever its directive names.
	if !baseShareDispatches(sourceFile.FileName().AsString()) {
		return directiveSharesRuntime
	}
	index := suppression.Build(sourceFile)
	index.SetSpelling(program.RuleSpelling(hold.graph.RuleAliases, hold.configuration.Resolve(candidate.fileName)))
	for _, directive := range index.Directives() {
		if directive.Position != candidate.diagnostic.Range.Pos() {
			continue
		}
		if len(directive.Rules) == 0 {
			return directiveSharesBoth
		}
		base, runtime := false, false
		for _, named := range directive.Rules {
			namesBase := false
			for ruleName := range readsOtherFiles {
				if directive.Spells(named, ruleName) {
					namesBase = true
					break
				}
			}
			base, runtime = base || namesBase, runtime || !namesBase
		}
		switch {
		case base && runtime:
			return directiveSharesBoth
		case base:
			return directiveSharesBase
		}
	}
	return directiveSharesRuntime
}

// askRuntimes asks every runtime that type-checks a candidate's file about its repair, one runtime at a time, and is
// beside each candidate what held its repair, the zero fixHeld for one every runtime let land. rules are the run's;
// each runtime walks only the candidates' rules over only the candidates' files. See the top of this file.
func askRuntimes(
	callerContext context.Context,
	hold runtimeFixHold,
	candidates []repairCandidate,
	rules []rule.Entry,
) ([]fixHeld, error) {
	verdicts := make([]fixHeld, len(candidates))
	if len(candidates) == 0 {
		return verdicts, nil
	}
	asking := time.Now()
	refusals := runtimeRefusals{runtimes: make([][]string, len(candidates)), reasons: make([][]string, len(candidates))}
	ruleNames := map[string]bool{}
	for _, candidate := range candidates {
		ruleNames[candidate.diagnostic.RuleName] = true
	}
	readsOtherFiles := map[string]bool{}
	for _, entry := range rules {
		if entry.ReadsOtherFiles() {
			readsOtherFiles[entry.Name] = true
		}
	}
	// What each runtime's program can say of a candidate is decided once, before any is built. A dead-directive
	// candidate is held where no runtime can judge all of it, and left to the project's own program where none can
	// judge any.
	var baseShare []rule.Entry
	for _, entry := range rules {
		if entry.ReadsOtherFiles() {
			baseShare = append(baseShare, entry)
		}
	}
	baseShareDispatches := hold.graph.RulesApplyTo(baseShare)
	judgeable := make([]bool, len(candidates))
	for index, candidate := range candidates {
		switch {
		case readsOtherFiles[candidate.diagnostic.RuleName]:
			// A runtime never runs this rule, so the project's own program's verdict is the only one.
		case candidate.diagnostic.RuleName != settings.UnusedDisable:
			judgeable[index] = true
		default:
			switch directiveSharesOf(hold, candidate, readsOtherFiles, baseShareDispatches) {
			case directiveSharesRuntime:
				judgeable[index] = true
			case directiveSharesBoth:
				for _, runtimeIndex := range hold.lintedBy[candidate.fileName] {
					refuse(refusals, index, hold.runtimes[runtimeIndex].runtime.label(),
						"the project's own program alone judges the rules of this directive that read other "+
							"files, and no runtime can say whether they use it")
				}
			}
		}
	}
	var candidateRules []rule.Entry
	for _, entry := range rules {
		if ruleNames[entry.Name] && !entry.ReadsOtherFiles() {
			candidateRules = append(candidateRules, entry)
		}
	}
	// A directive is dead only against the rules that ran, so a runtime asked of one runs every rule it runs.
	var runtimeRules []rule.Entry
	for _, entry := range rules {
		if !entry.ReadsOtherFiles() {
			runtimeRules = append(runtimeRules, entry)
		}
	}
	asked := 0
	for runtimeIndex, runtime := range hold.runtimes {
		var indexes []int
		walkRules := candidateRules
		for index, candidate := range candidates {
			if !judgeable[index] {
				continue
			}
			// A directive is the business of the programs that lint its file; a repair that reads the program, of
			// those that type-check it.
			judges := hold.checkedBy[candidate.fileName]
			if candidate.diagnostic.RuleName == settings.UnusedDisable {
				judges = hold.lintedBy[candidate.fileName]
				walkRules = runtimeRules
			}
			if slices.Contains(judges, runtimeIndex) {
				indexes = append(indexes, index)
			}
		}
		if len(indexes) == 0 {
			continue
		}
		asked++
		askError := askRuntime(callerContext, hold, runtime, candidates, indexes, walkRules, refusals)
		if askError != nil {
			return nil, askError
		}
	}
	held := 0
	for index := range candidates {
		if len(refusals.runtimes[index]) == 0 {
			continue
		}
		held++
		runtimes := slices.Clone(refusals.runtimes[index])
		sort.Strings(runtimes)
		verdicts[index] = fixHeld{
			Runtimes: runtimeNamesOf(runtimes),
			Reason:   strings.Join(refusals.reasons[index], "; "),
		}
	}
	printInvocation(hold.invocation, accountOutput(hold.invocation, hold.invocation.streams.errors),
		"fix: asked %s about %s, %d held, in %s\n", counted(asked, "runtime", "runtimes"),
		counted(len(candidates), "repair", "repairs"), held, time.Since(asking).Round(time.Millisecond))
	return verdicts, nil
}

// askRuntime asks one runtime about the candidates at indexes, each in a file its program type-checks, recording in
// refusals each it refuses: its program is built before the fix, walked over those files with rules, and type-checked
// there; the repairs it reports alike are applied to an overlay, a second program built over it, and those files
// type-checked again. Each program is dropped when it has answered.
//
// Mutates: refusals each repair this runtime refuses is recorded
func askRuntime(
	callerContext context.Context,
	hold runtimeFixHold,
	runtime heldRuntime,
	candidates []repairCandidate,
	indexes []int,
	rules []rule.Entry,
	refusals runtimeRefusals,
) error {
	label := runtime.runtime.label()
	options := program.Options{
		ConfigurationFileName: runtime.runtime.runtime.Configuration,
		FallbackModules:       cohereFallbackModules(),
		CurrentDirectory:      hold.location.Root,
		SingleThreaded:        true,
		Roots:                 runtime.programRoots,
		ProjectFileNames:      projectFileNamesOf(hold.graph),
		ContentPack:           openContentPack(hold.invocation, hold.location.Root),
		LibraryParses:         hold.invocation.libraryParses,
	}
	built, buildError := program.Build(options)
	if buildError != nil {
		return fmt.Errorf("building the %s runtime's type graph to ask about a repair: %w", label, buildError)
	}
	// Let go however this ends, since the rules' caches keep what they derived from the program they last walked.
	letGoOfBuilt := func() { letGoOf(hold.invocation, built, label+" runtime's") }
	defer letGoOfBuilt()
	configureLintFrom(built, hold.configuration, hold.location.Root, hold.invocation)
	built.RuleSettingsFrom, built.ReportsTypes = hold.graph, hold.graph.ReportsTypes
	ownFiles := map[tspath.PathKey]*ast.SourceFile{}
	for _, sourceFile := range built.ProjectFiles() {
		ownFiles[sourceFile.PathKey()] = sourceFile
	}
	var files []*ast.SourceFile
	var askedIndexes []int
	for _, index := range indexes {
		sourceFile := ownFiles[candidates[index].diagnostic.SourceFile.PathKey()]
		if sourceFile == nil {
			refuse(refusals, index, label, label+" does not hold the file to judge it")
			continue
		}
		if !slices.Contains(files, sourceFile) {
			files = append(files, sourceFile)
		}
		askedIndexes = append(askedIndexes, index)
	}
	if len(files) == 0 {
		return nil
	}
	// Before the walk: an error a rule's question raises would count as there before the repair, and hide the same one
	// the repair makes (#cwa99jn).
	diagnosticsBefore := map[tspath.PathKey]map[string]int{}
	for _, sourceFile := range files {
		diagnosticsBefore[sourceFile.PathKey()] = diagnosticCounts(built.Diagnostics(callerContext, sourceFile))
	}
	walked, walkError := built.Walk(callerContext, files, rules)
	if walkError != nil {
		return fmt.Errorf("running rules under the %s runtime to ask about a repair: %w", label, walkError)
	}
	madeUp := repairsOnMadeUpTypes(callerContext, built)
	typed := typedRules(rules)
	reported := map[findingPlace][]rule.Fix{}
	for _, diagnostic := range walked.Diagnostics {
		if diagnostic.SourceFile != nil {
			reported[findingPlaceOf(diagnostic)] = diagnostic.Fixes
		}
	}
	agreed := map[tspath.PathKey][]int{}
	for _, index := range askedIndexes {
		fixes, found := reported[findingPlaceOf(candidates[index].diagnostic)]
		switch {
		case madeUp != (fixHeld{}) && restsOnTypes(candidates[index].diagnostic.RuleName, typed):
			// Its checker agrees, or finds nothing, by an answer it made up.
			refuse(refusals, index, label, "under "+label+" "+madeUp.Reason)
		case !found:
			refuse(refusals, index, label, label+" does not report it")
		case !slices.Equal(fixes, candidates[index].diagnostic.Fixes):
			refuse(refusals, index, label, label+" repairs it differently")
		case candidates[index].diagnostic.RuleName == settings.UnusedDisable:
			// Removing a dead directive changes no type, so it is not checked again.
		default:
			pathKey := candidates[index].diagnostic.SourceFile.PathKey()
			agreed[pathKey] = append(agreed[pathKey], index)
		}
	}
	if len(agreed) == 0 {
		return nil
	}
	overlay := map[string]string{}
	spans := map[tspath.PathKey][]repairSpan{}
	for _, sourceFile := range files {
		indexesHere := agreed[sourceFile.PathKey()]
		if len(indexesHere) == 0 {
			continue
		}
		text, fileSpans := repairedText(sourceFile.Text(), candidates, indexesHere)
		for _, index := range indexesHere {
			if !slices.ContainsFunc(fileSpans, func(span repairSpan) bool { return span.index == index }) {
				refuse(refusals, index, label, label+" could not check it beside another repair it overlaps")
			}
		}
		overlay[sourceFile.FileName().AsString()] = text
		spans[sourceFile.PathKey()] = fileSpans
	}
	// The unrepaired program is not read past here, so the repaired one is built in its place, not beside it.
	letGoOfBuilt()
	options.Overlay = overlay
	repaired, repairedError := program.Build(options)
	if repairedError != nil {
		return fmt.Errorf("building the %s runtime's type graph over a repair: %w", label, repairedError)
	}
	for _, sourceFile := range repaired.ProjectFiles() {
		fileSpans, asked := spans[sourceFile.PathKey()]
		if !asked {
			continue
		}
		before := diagnosticsBefore[sourceFile.PathKey()]
		for _, diagnostic := range repaired.Diagnostics(callerContext, sourceFile) {
			signature := diagnosticSignature(diagnostic)
			if before[signature] > 0 {
				before[signature]--
				continue
			}
			reason := fmt.Sprintf("under %s it makes %s", label, signature)
			blamed := false
			for _, span := range fileSpans {
				if span.start <= diagnostic.Loc().End() && diagnostic.Loc().Pos() <= span.end {
					refuse(refusals, span.index, label, reason)
					blamed = true
				}
			}
			// A diagnostic away from every repair is laid on each repair in the file, since any of them may have
			// made it.
			if !blamed {
				for _, span := range fileSpans {
					refuse(refusals, span.index, label, reason)
				}
			}
		}
	}
	return nil
}

// findingPlace is a finding as two programs over the same bytes both name it: its file, its rule and its range.
type findingPlace struct {
	pathKey  tspath.PathKey
	ruleName string
	start    int
	end      int
}

// findingPlaceOf is where diagnostic is, which has a file.
func findingPlaceOf(diagnostic rule.Diagnostic) findingPlace {
	return findingPlace{
		pathKey:  diagnostic.SourceFile.PathKey(),
		ruleName: diagnostic.RuleName,
		start:    diagnostic.Range.Pos(),
		end:      diagnostic.Range.End(),
	}
}

// repairSpan is where a candidate's repair landed in the repaired text: the candidate, by its index, and the span its
// edit wrote.
type repairSpan struct {
	index int
	start int
	end   int
}

// repairedText is text with the repairs of the candidates at indexes applied as the fix phase applies one pass
// (edit.Apply), and where each landed edit sits in the result. A candidate an overlap refused has no span.
func repairedText(text string, candidates []repairCandidate, indexes []int) (string, []repairSpan) {
	// A repair is known by its rule and every edit of it, in order, since two of one rule can open with the same edit
	// and only one of them land. Of two alike in all of it only the first given can land.
	keyOf := func(proposal edit.Proposal) string {
		edits := slices.SortedStableFunc(slices.Values(proposal.Fixes), func(left rule.Fix, right rule.Fix) int {
			return cmp.Or(
				cmp.Compare(left.Range.Pos(), right.Range.Pos()),
				cmp.Compare(left.Range.End(), right.Range.End()),
			)
		})
		return fmt.Sprintf("%s %q", proposal.RuleName, fmt.Sprint(edits))
	}
	var proposals []edit.Proposal
	owner := map[string]int{}
	for _, index := range indexes {
		diagnostic := candidates[index].diagnostic
		proposal := edit.Proposal{RuleName: diagnostic.RuleName, Fixes: diagnostic.Fixes}
		proposals = append(proposals, proposal)
		if _, owned := owner[keyOf(proposal)]; !owned {
			owner[keyOf(proposal)] = index
		}
	}
	repaired, plan := edit.Apply(text, proposals)
	type landedEdit struct {
		index int
		fix   rule.Fix
	}
	var landed []landedEdit
	for _, proposal := range plan.Applied {
		for _, fix := range proposal.Fixes {
			landed = append(landed, landedEdit{index: owner[keyOf(proposal)], fix: fix})
		}
	}
	slices.SortStableFunc(landed, func(left landedEdit, right landedEdit) int {
		return left.fix.Range.Pos() - right.fix.Range.Pos()
	})
	var spans []repairSpan
	shift := 0
	for _, landedHere := range landed {
		fix := landedHere.fix
		start := fix.Range.Pos() + shift
		spans = append(spans, repairSpan{index: landedHere.index, start: start, end: start + len(fix.Text)})
		shift += len(fix.Text) - (fix.Range.End() - fix.Range.Pos())
	}
	return repaired, spans
}

// diagnosticSignature is a type error as two checks of one file compare it whatever moved around it: its code and its
// message.
func diagnosticSignature(diagnostic *ast.Diagnostic) string {
	return fmt.Sprintf("TS%d: %s", diagnostic.Code(), singleLineDescription(diagnosticMessage(diagnostic)))
}

// diagnosticCounts is how many of diagnostics carry each signature.
func diagnosticCounts(diagnostics []*ast.Diagnostic) map[string]int {
	counts := map[string]int{}
	for _, diagnostic := range diagnostics {
		counts[diagnosticSignature(diagnostic)]++
	}
	return counts
}
