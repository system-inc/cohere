package driver

import (
	"fmt"
)

// settleRequest decides what the run does from the flags given, which phases run and whether it writes, and refuses
// flags that contradict each other.
//
// Mutates: options its choices are set here, and a flag another one implies
//
// Mutates: invocation the language its summary names is set here
func settleRequest(
	invocation *cohereInvocation,
	options *runOptions,
	flagValue func(name string) string,
	location projectLocation,
	locateError error,
) error {
	// The format project at a root no TypeScript project holds is formatting and nothing else: there is no
	// program to type-check or lint, so whatever its parent was given, a bare run, `--fix` or `--no-fix`, it
	// formats alone, writing or not as the parent's run does. Discovery adds it only to a run that formats.
	options.duplicatesRequested = flagValue("duplicates") == "true"
	// The run in this process is the TypeScript pipeline's, or the format project's, which formats alone (#q5bqgkx).
	invocation.summary.Language = typeScriptSummaryLanguage
	if locateError == nil && location.Kind == projectKindFolder {
		options.fixOnly = false
		options.formatOnly = true
		options.unusedReport, options.unusedAll, options.unusedDeep = false, false, false
		options.duplicatesRequested = false
		invocation.summary.FormatProject = true
		invocation.summary.Language = formatSummaryLanguage
	}

	// A bare `cohere` runs the whole pipeline. The phase flags isolate one phase for someone
	// debugging it; they are not the default path, and nothing about running the tool with no
	// arguments should be a partial check.
	anyPhaseNamed := options.typesOnly || options.lintOnly || options.fixOnly || options.formatOnly
	options.runFix = options.fixOnly || options.formatOnly || !anyPhaseNamed
	options.runTypes = options.typesOnly || !anyPhaseNamed
	options.runLint = options.lintOnly || !anyPhaseNamed

	// `--unused` is the one phase a bare `cohere` does not run, and it is deliberately absent from
	// `anyPhaseNamed` above rather than folded into it.
	//
	// Two separate things follow from that, and both are the point. It does not run unless named, so
	// the gate people run constantly stays the correctness gate and nothing else. And naming it does
	// not narrow the run the way `--lint` does: `cohere --unused` still fixes, type-checks, and
	// lints, because unused leans on the type graph being sound and a narrowing flag would encourage
	// running it against a tree whose symbols do not resolve.
	//
	// The reason it is opt-in rather than merely quiet: this is a report someone asks for, not part
	// of the correctness gate. An export kept for an external consumer is unused and correct, so
	// there is no answer here a build can enforce, and a phase that cannot fail honestly should not
	// be in the path of a phase that can.
	options.runUnused = options.unusedReport || options.unusedAll || options.unusedDeep

	// Carried to every bail site so an opt-in phase that was genuinely cut off reads differently
	// from one nobody asked for. Without it a bail prints "unused did not run (types bailed)" on
	// every ordinary run, which manufactures a gap out of a run where nothing was withheld.
	options.unusedRequest = requestedPhases{phaseUnused: options.runUnused}

	// `--explain` explains the file as it stands, so it writes nothing: it is a `--no-fix` run with an
	// explanation after it. It used to run the writing fix phase, so `cohere --explain OrderRow.tsx`
	// rewrote other files, rebuilt the graph, and explained a tree that was no longer the one asked
	// about (#sm79kfv). Naming it with `--fix`, which only writes, is refused by name.
	if options.explainFile != "" {
		if options.fixOnly {
			return fmt.Errorf(
				"--explain and --fix contradict each other: --explain reads the file as it stands and writes nothing, --fix only writes",
			)
		}
		options.noFix = true
	}

	// `--no-format` leaves formatting out, so a flag that asks for formatting beside it is a contradiction.
	if options.noFormat {
		for _, other := range []struct {
			named bool
			flag  string
		}{{options.format, "--format"}, {options.formatAll, "--format-all"}, {options.formatOnly, "--format-only"}} {
			if other.named {
				return fmt.Errorf(
					"--no-format and %s contradict each other: --no-format leaves formatting out, and %s asks for it",
					other.flag,
					other.flag,
				)
			}
		}
	}

	// `--format-only` is formatting and nothing else, so naming it beside a flag that asks for other work
	// is a contradiction, refused by name like `--fix --no-fix` rather than resolved one way silently.
	if options.formatOnly {
		for _, other := range []struct {
			named bool
			flag  string
			asks  string
		}{
			{options.fixOnly, "--fix", "applies lint fixes"},
			{options.typesOnly, "--types", "runs the type check"},
			{options.lintOnly, "--lint", "runs the lint rules"},
			{options.runUnused, "--unused", "runs the unused-code report"},
			{options.explainFile != "", "--explain", "explains what the rules did"},
		} {
			if other.named {
				return fmt.Errorf(
					"--format-only and %s contradict each other: --format-only runs formatting alone, and %s %s",
					other.flag,
					other.flag,
					other.asks,
				)
			}
		}
	}

	// `--no-fix` mutates nothing, which is what continuous integration needs and what anyone asking
	// "what would this change" needs. The fix phase still runs under it, in memory: every file a
	// writing run would rewrite is reported as a finding, so an unformatted file cannot pass a clean
	// run. Naming it with `--fix` is refused below.
	options.mutate = options.runFix && !options.noFix
	if options.noFix && options.fixOnly {
		// Naming both is a contradiction the user should hear about rather than have silently
		// resolved, since one of the two was certainly not what they meant.
		return fmt.Errorf(
			"--fix and --no-fix contradict each other: --fix runs only the mutating phase, --no-fix mutates nothing",
		)
	}
	return nil
}
