//go:build cohere_rules && unix

// The Go fixture is go_run_cache_end_to_end_test.go's, which builds on Unix alone.

package driver

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// What a rule offers and no run applies, held through the shipped binary: said under its finding in both text views,
// said once for a rule repeating itself, never without the words that it was not applied, and the same from a replay.

// suggestionTypeScriptSource holds five findings: two of eqeqeq that offer the same words, one of eqeqeq that offers
// its own, one of no-var, which offers nothing, and one of no-implicit-coercion, which offers its edit in the
// finding's own words.
const suggestionTypeScriptSource = `declare const left: unknown;
declare const right: unknown;
export const first = left == right;
export const second = right == left;
export const third = left != right;
export var fourth = 4;
declare const digits: string;
export const fifth = +digits;
`

// suggestionGoSource is a self-assignment, which cohere-go's assign rule reports and offers to remove.
const suggestionGoSource = "package replay\n\n// Same returns text.\nfunc Same(text string) string {\n" +
	"\ttext = text\n\treturn text\n}\n"

const (
	offersStrictEquality = "  · suggestion, not applied: Use `===` instead of `==`. This changes what the comparison " +
		"answers wherever the operands can differ in type."
	offersStrictInequality = "  · suggestion, not applied: Use `!==` instead of `!=`. This changes what the " +
		"comparison answers wherever the operands can differ in type."
	offersRemoval = "  · suggestion, not applied: Remove self-assignment"
)

// newSuggestionProject is a project of suggestionTypeScriptSource with the three rules it breaks on.
func newSuggestionProject(test *testing.T) string {
	test.Helper()
	root := resolvedTemporaryDirectory(test)
	writeTree(test, root, map[string]string{
		"tsconfig.json": incrementalFixtureConfiguration,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules":{"eqeqeq":"error","no-var":"error","no-implicit-coercion":"error"},"ignorePatterns":["Cohere.ts"]}`),
		"Source.ts": suggestionTypeScriptSource,
	})
	return root
}

// linesNaming is the lines of output that hold any of marks, in order, each cut to the mark it holds, so a test reads
// which findings and suggestions a run printed and in what order without the rules' whole messages.
func linesNaming(output string, marks ...string) []string {
	named := []string{}
	for _, line := range strings.Split(output, "\n") {
		if at := slices.IndexFunc(marks, func(mark string) bool { return strings.Contains(line, mark) }); at >= 0 {
			named = append(named, marks[at])
		} else if strings.Contains(line, "suggestion") {
			named = append(named, line)
		}
	}
	return named
}

func TestASuggestionIsSaidUnderItsFindingAndNeverAsAFix(test *testing.T) {
	test.Parallel()
	root := newSuggestionProject(test)
	binary := buildCohere(test)
	want := []string{
		"Source.ts:3:", offersStrictEquality,
		// The same words again, so only the finding.
		"Source.ts:4:",
		"Source.ts:5:", offersStrictInequality,
		// A rule that offers nothing.
		"Source.ts:6:",
		// The finding's own words, which its line already says.
		"Source.ts:8:",
	}
	marks := []string{"Source.ts:3:", "Source.ts:4:", "Source.ts:5:", "Source.ts:6:", "Source.ts:8:"}

	// The default view, which runCohere would make `--verbose`, is asked for as the replay fixture asks for it.
	views := map[string]func(cached bool) goReplayRun{}
	fixture := &goReplayFixture{test: test, children: binary, driverBinary: true, root: root}
	views["default"] = func(cached bool) goReplayRun { return fixture.run(cached, "--no-fix", "--lint") }
	views["verbose"] = func(cached bool) goReplayRun { return fixture.run(cached, "--no-fix", "--lint", "--verbose") }
	for name, run := range views {
		computed := run(false)
		if computed.exitCode != 1 {
			test.Fatalf("%s: exit %d, want 1:\n%s%s", name, computed.exitCode, computed.stdout, computed.stderr)
		}
		if got := linesNaming(computed.stdout, marks...); !slices.Equal(got, want) {
			test.Errorf("%s: got\n%s\nwant\n%s\nin\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"),
				computed.stdout)
		}
	}
}

func TestAReplaySaysTheSuggestionsItsRunSaid(test *testing.T) {
	test.Parallel()
	fixture := &goReplayFixture{
		test: test, children: buildCohere(test), driverBinary: true, root: newSuggestionProject(test),
	}
	requireReplayedSuggestions(test, fixture, []string{offersStrictEquality, offersStrictInequality})
}

func TestAGoSuggestionIsSaidUnderItsFindingAndReplayed(test *testing.T) {
	test.Parallel()
	fixture := newGoReplayFixture(test)
	fixture.driverBinary = true
	fixture.write("same.go", suggestionGoSource)
	// The fixture's own is in the host's build on Linux, with a finding this test doesn't ask about.
	fixture.write("only_linux.go", "package replay\n")

	computed := fixture.run(false, "--no-fix", "--host-build-only")
	want := []string{"cohere-go/printf ", "cohere-go/assign ", offersRemoval}
	if got := linesNaming(computed.stdout, "cohere-go/printf ", "cohere-go/assign "); !slices.Equal(got, want) {
		test.Errorf("got\n%s\nwant\n%s\nin\n%s%s", strings.Join(got, "\n"), strings.Join(want, "\n"),
			computed.stdout, computed.stderr)
	}
	requireReplayedSuggestions(test, fixture, []string{offersRemoval}, "--host-build-only")
}

// requireReplayedSuggestions runs fixture's tree twice under `--verbose`, where a replay says it is one, and requires
// both to say want, so a recorded run gives back what it said the first time.
func requireReplayedSuggestions(test *testing.T, fixture *goReplayFixture, want []string, arguments ...string) {
	test.Helper()
	commandLine := append([]string{"--no-fix", "--verbose"}, arguments...)
	recorded := fixture.run(true, commandLine...)
	replayed := fixture.run(true, commandLine...)
	if isGoReplay(recorded) || !isGoReplay(replayed) {
		test.Fatalf("the second run was not a replay of the first:\n--- first\n%s%s\n--- second\n%s%s",
			recorded.stdout, recorded.stderr, replayed.stdout, replayed.stderr)
	}
	for name, run := range map[string]goReplayRun{"recorded": recorded, "replayed": replayed} {
		if got := linesNaming(run.stdout); !slices.Equal(got, want) {
			test.Errorf("%s: got\n%s\nwant\n%s\nin\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"),
				run.stdout)
		}
	}
}
