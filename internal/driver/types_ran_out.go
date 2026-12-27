package driver

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// testCheckerCrashVariable names a file for a checker to panic on, in a test (program.Graph.CheckerCrashesOn).
const testCheckerCrashVariable = "COHERE_TEST_CHECKER_CRASH"

// isStopped is whether crash is a rule the walk stopped when its types ran out, not one that crashed.
func isStopped(crash program.RuleCrash) bool {
	return crash.Cause.Error() == rule.ErrorTypesRanOut.Error()
}

// didTypesRunOut is whether the walk coverage describes stopped a rule on a file when its types ran out.
func didTypesRunOut(coverage program.Coverage) bool {
	return slices.ContainsFunc(coverage.RulesCrashed, isStopped)
}

// rulesThatCrashed is the crashes of the walk coverage describes, less the rules it stopped when their types ran out.
func rulesThatCrashed(coverage program.Coverage) []program.RuleCrash {
	return slices.DeleteFunc(slices.Clone(coverage.RulesCrashed), isStopped)
}

// stoppedAdvice is what a reader can do about a rule that was stopped.
const stoppedAdvice = "A type that multiplies out is the usual cause, such as a long chain of calls on a schema: " +
	"give a step of it a type of its own. A very long function can be too: split it"

// nameStoppedRules names on out each rule the walk coverage describes stopped when its types ran out, with what to do,
// since each fails the run: one a line under `--verbose`, together in the human view, and under `--json` in the
// summary's gaps alone. A later call says it of a later walk, in place of what an earlier one said.
//
// Mutates: invocation the rules are its summary's, for the footer and `--json`
func nameStoppedRules(invocation *cohereInvocation, out *bufio.Writer, coverage program.Coverage) {
	var stopped []stoppedRule
	for _, crash := range coverage.RulesCrashed {
		if isStopped(crash) {
			stopped = append(stopped, stoppedRule{Rule: crash.RuleName, Path: filepath.ToSlash(crash.FileName)})
		}
	}
	slices.SortFunc(stopped, func(left, right stoppedRule) int {
		return cmp.Or(cmp.Compare(left.Path, right.Path), cmp.Compare(left.Rule, right.Rule))
	})
	isNew := !slices.Equal(stopped, invocation.summary.Gaps.RulesStopped)
	invocation.summary.Gaps.RulesStopped = stopped
	if !isNew || len(stopped) == 0 || invocation.output.Mode == outputJson {
		return
	}
	if invocation.output.Mode == outputVerbose {
		for _, each := range stopped {
			fmt.Fprintf(out, "  rule stopped: %s: %s, since %s, and what it answers past that can't be trusted. The "+
				"rule's verdict on this file is missing, and the file's other rules ran. %s\n",
				each.Path, each.Rule, rule.ErrorTypesRanOut, stoppedAdvice)
		}
		return
	}
	fmt.Fprintf(out, "  %s, since %s. The verdict is missing there. %s\n",
		counted(len(stopped), "rule stopped on a file", "rules stopped on a file"), rule.ErrorTypesRanOut,
		stoppedAdvice)
	for _, each := range stopped[:min(len(stopped), crashedNamedLimit)] {
		fmt.Fprintf(out, "    %s: %s\n", each.Path, each.Rule)
	}
	if rest := len(stopped) - crashedNamedLimit; rest > 0 {
		fmt.Fprintf(out, "    and %d more; cohere --verbose names them all\n", rest)
	}
}

// declineRunCacheOnTypesThatRanOut keeps a run that stopped a rule when its types ran out from the run cache, as a
// pattern's timeout does: which question the checker gives up on rests on what it had worked out before, so it is one
// run's accident too, and the next may judge the file whole. A run whose checker crashed is kept from it the same way.
func declineRunCacheOnTypesThatRanOut(invocation *cohereInvocation, coverage program.Coverage) {
	if didTypesRunOut(coverage) {
		declineRunCache(invocation, "a rule's types ran out")
	}
	if slices.ContainsFunc(coverage.FilesCrashed, func(crash program.FileCrash) bool { return crash.InChecker }) {
		declineRunCache(invocation, "TypeScript's checker crashed")
	}
	if slices.ContainsFunc(coverage.FilesCrashed, func(crash program.FileCrash) bool { return crash.IsHidden }) {
		declineRunCache(invocation, "its saved types hid an error")
	}
}

// whereTypesRanOut says where TypeScript's checker gave up: a type in the first of files, named from root, and how many
// other files hold one, or a rule's own question where the error it raised has no place.
func whereTypesRanOut(files []string, root string) string {
	if len(files) == 0 {
		return "TypeScript's checker gave up on a rule's question"
	}
	where := "TypeScript's checker gave up on a type in " + namedFrom(root, files[0])
	if others := len(files) - 1; others > 0 {
		where += " and " + counted(others, "other file", "other files")
	}
	return where
}

// namedFrom is fileName as a reader at root names it.
func namedFrom(root string, fileName string) string {
	relative, relativeError := filepath.Rel(root, filepath.FromSlash(fileName))
	if relativeError != nil {
		return fileName
	}
	return filepath.ToSlash(relative)
}

// whyTypesAreUntrusted says what makes the answers of graph's checkers no proof, once a walk or a check of it is done:
// one crashed or gave up, and where, named from root. Empty when none did.
func whyTypesAreUntrusted(callerContext context.Context, graph *program.Graph, root string) string {
	if fileName := graph.CheckerCrashedOn(); fileName != "" {
		return "TypeScript's checker crashed on " + namedFrom(root, fileName)
	}
	if graph.GaveUp(callerContext) {
		return whereTypesRanOut(graph.GaveUpIn(callerContext), root)
	}
	return ""
}

// repairsOnMadeUpTypes is why a repair that rests on types is held over graph, once a walk of it is done: its checker
// gave up on a type, which the project may expect, and hands every rule after the answer it made up with no word. The
// zero value where it gave up on none. A repair of syntax alone goes on, or a project that expects such an error would
// never be fixed.
func repairsOnMadeUpTypes(callerContext context.Context, graph *program.Graph) fixHeld {
	why := whyTypesAreUntrusted(callerContext, graph.Judge(), graph.Anchor.Root())
	if why == "" {
		return fixHeld{}
	}
	return fixHeld{Reason: why + ", so the types this repair rests on may be made up"}
}

// restsOnTypes is whether a repair of ruleName's may rest on what the checker answered: a rule that reads types, by
// typedRules, or a directive found unused, which is unused where such a rule found nothing.
func restsOnTypes(ruleName string, typed map[string]bool) bool {
	return typed[ruleName] || ruleName == settings.UnusedDisable
}

// sayNothingIsKept has the run's cache line say that nothing of its files is kept, and where the checker gave up,
// unless its caches are off or it built no program, as one that only formats. root is the project's, which the file is
// named from.
func sayNothingIsKept(
	invocation *cohereInvocation,
	callerContext context.Context,
	report *pipelineReport,
	graph *program.Graph,
	root string,
) {
	if report.cacheOff || graph == nil || graph.IsLetGo() {
		return
	}
	why := whyTypesAreUntrusted(callerContext, graph, root)
	if why == "" {
		return
	}
	// Said of the runs to come too, since a project that expects the error is judged whole after each edit.
	invocation.summary.Cache.NotKeptReason = why +
		", and while it does, a run after any edit judges every file again"
}

// nameTypesThatRanOut names each file whose types ran out in a program lint walked, the project's own and each
// runtime's, once: a rule that read them there may have been answered `any`, so a run with no finding is no proof there
// is none. A project that expects the error is told so on every run, and a rule that was stopped is named by itself.
//
// Mutates: invocation the files are among the summary's gaps
func nameTypesThatRanOut(
	invocation *cohereInvocation,
	callerContext context.Context,
	graph *program.Graph,
	lints []runtimeLint,
	root string,
) {
	var files []string
	if graph != nil && !graph.IsLetGo() {
		files = graph.Judge().GaveUpIn(callerContext)
	}
	var judgedInOrderFor time.Duration
	if graph != nil {
		judgedInOrderFor = graph.JudgedInOrderFor()
	}
	for _, walked := range lints {
		files = append(files, walked.typesRanOut...)
		judgedInOrderFor += walked.judgedInOrderFor
	}
	for index := range files {
		files[index] = namedFrom(root, files[index])
	}
	slices.Sort(files)
	files = slices.Compact(files)
	account := accountOutput(invocation, invocation.streams.output)
	if judgedInOrderFor > 0 {
		fmt.Fprintf(account, "  judged in order: types ran out for a rule on one of several checkers, so the project "+
			"was checked again on one, in order, for the rules to ask, in %s\n", round(judgedInOrderFor))
	}
	for _, file := range files {
		fmt.Fprintf(account, "  types ran out: %s holds a type TypeScript's checker gave up on and answers with "+
			"`any`, so a rule that read it may have missed something\n", file)
	}
	invocation.summary.Gaps.TypesRanOut = files
}
