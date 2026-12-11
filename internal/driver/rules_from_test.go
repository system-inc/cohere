package driver

import (
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// An override's `rulesFrom` end to end (#xm60qr6), on Adamic's shape: a project extending cohere:typescript whose
// fixed measurement set, bench/holdout's `.a` files, is linted by cohere:adamic's rules alone. A file there reports
// the language's own violation and not the house's; the same text outside the narrowing reports both, which is
// what shows the house rule is on; and the run counts the narrowed files as checked by the rules that ran, in the
// footer and in `--json`, never as fully linted and never as a gap.

// rulesFromWidening holds a violation of adamic/no-void-widening on line 3 and one of no-var, a cohere:style rule
// cohere:typescript turns on, on line 4. It type-checks, so lint runs.
const rulesFromWidening = "const named = (): string => \"x\";\n" +
	"export const make: () => void = named;\n" +
	"export const wider: () => number | void = make;\n" +
	"export var legacy = 1;\n"

// rulesFromSettings narrows bench/holdout to cohere:adamic under a project that extends cohere:typescript, as
// adamic's own settings do.
func rulesFromSettings(rulesFrom string) string {
	return `{"extends": ["cohere:typescript"], "overrides": [{"files": ["bench/holdout/**/*.a"], ` +
		`"reason": "A fixed measurement set: the type check and format run, and of lint only the language's ` +
		`own rules.", "rulesFrom": ` + rulesFrom + `}]}`
}

// rulesFromFindings is each finding line of output whose file is name under root.
func rulesFromFindings(output string, root string, name string) []string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, filepath.Join(root, name)+":") {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestRulesFromLintsTheNarrowedFilesByTheNamedSetsAlone(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{
    "sourceExtensions": [".a"],
    "compilerOptions": {"target": "ES2022", "module": "esnext", "moduleResolution": "bundler", "strict": true,
        "noEmit": true},
    "include": ["bench"]
}
`,
		"Cohere.ts":               settings_fixture.CohereTypeScript(rulesFromSettings(`["cohere:adamic"]`)),
		"bench/holdout/widen.a":   rulesFromWidening,
		"bench/holdout/measure.a": "export const measured: number = 1;\n",
		"bench/widen.a":           rulesFromWidening,
	})

	output, code := runCohereInProcess(test, root, "--no-fix", "--no-format", "--no-cache")
	if code == 0 {
		test.Errorf("exit 0 over two adamic/no-void-widening violations:\n%s", output)
	}
	narrowed := rulesFromFindings(output, root, "bench/holdout/widen.a")
	if !strings.Contains(strings.Join(narrowed, "\n"), "widen.a:3:") ||
		!strings.Contains(strings.Join(narrowed, "\n"), "[adamic/no-void-widening/") {
		test.Errorf("the narrowed file did not report adamic/no-void-widening on line 3:\n%s", output)
	}
	for _, line := range narrowed {
		if !strings.Contains(line, "[adamic/") {
			test.Errorf("the narrowed file reported a rule cohere:adamic does not configure: %s", line)
		}
	}
	outside := strings.Join(rulesFromFindings(output, root, "bench/widen.a"), "\n")
	if !strings.Contains(outside, "widen.a:4:") || !strings.Contains(outside, "[no-var/") ||
		!strings.Contains(outside, "[adamic/no-void-widening/") {
		test.Errorf("the same text outside the narrowing did not report both no-var on line 4 and "+
			"adamic/no-void-widening, so the narrowed file's silence proves nothing:\n%s", output)
	}
	if !strings.Contains(output, "3 checked") ||
		!strings.Contains(output, " • 2 files linted by cohere:adamic alone (overrides rulesFrom)") {
		test.Errorf("the footer does not count 3 checked, 2 of them linted by cohere:adamic alone:\n%s", output)
	}

	output, _ = runCohereInProcess(test, root, "--no-fix", "--no-format", "--no-cache", "--json")
	summary := checkIgnoreSummary(test, output)
	want := []rulesFromFiles{{RulesFrom: []string{"cohere:adamic"}, Files: 2}}
	if !reflect.DeepEqual(summary.LintedByRulesFrom, want) || summary.Checked != 3 || summary.FilesInScope != 3 {
		test.Errorf("the summary reads %+v linted by rulesFrom, %d checked of %d in scope, want %+v, 3 of 3:\n%s",
			summary.LintedByRulesFrom, summary.Checked, summary.FilesInScope, want, output)
	}

	output, _ = runCohereInProcess(test, root, "--no-fix", "--no-format", "--no-cache", "--verbose")
	for _, want := range []string{
		"override: bench/holdout/**/*.a in Cohere.ts narrows lint to cohere:adamic alone: A fixed measurement set",
		" · 2 files linted by cohere:adamic alone (overrides rulesFrom)",
	} {
		if !strings.Contains(output, want) {
			test.Errorf("--verbose does not say %q:\n%s", want, output)
		}
	}
}

// The findings cache keys on what a narrowing names: a run after `rulesFrom` alone changed says the findings on
// record were taken under another key, and reports what a run with no cache reports, never the narrowed file's
// findings under the sets it named before.
func TestRulesFromMovesTheFindingsCacheKey(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(
		`{"extends": ["cohere:typescript"], "overrides": [{"files": ["source/holdout/**"], `+
			`"reason": "Measured as written.", "rulesFrom": ["cohere:adamic"]}]}`,
	))
	fixture.write("source/holdout/widen.ts", rulesFromWidening)
	fixture.commit()

	// A run over files written this second is not recorded, so the second run records and the third replays.
	fixture.run(true, "--no-fix")
	fixture.run(true, "--no-fix")
	before, _ := fixture.run(true, "--no-fix")
	if !isRunCacheReplay(before) {
		test.Fatalf("an unchanged tree did not replay, so the findings may never have been recorded:\n%s", before)
	}
	if !strings.Contains(before, "[adamic/no-void-widening/") || strings.Contains(before, "[no-var/") {
		test.Fatalf("narrowed to cohere:adamic, the file did not report its rule alone:\n%s", before)
	}

	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(
		`{"extends": ["cohere:typescript"], "overrides": [{"files": ["source/holdout/**"], `+
			`"reason": "Measured as written.", "rulesFrom": ["cohere:style"]}]}`,
	))
	warm, warmExit := fixture.run(true, "--no-fix", "--json")
	cold, coldExit := fixture.run(false, "--no-fix", "--json")
	if want := `"findingsMissReason":"the findings on record were taken under another key: the configuration`; !strings.
		Contains(warm, want) {
		test.Errorf("a run after rulesFrom changed does not say the findings key moved (%s):\n%s", want, warm)
	}
	finding := regexp.MustCompile(`"path":"[^"]*","line":\d+,"column":\d+,"severity":"\w+","rule":"[^"]+"`)
	findings := func(output string) string { return strings.Join(finding.FindAllString(output, -1), "\n") }
	if !strings.Contains(findings(cold), `"rule":"no-var"`) ||
		strings.Contains(findings(cold), `"rule":"adamic/no-void-widening"`) {
		test.Fatalf("narrowed to cohere:style, the file did not report no-var alone, so this proves nothing:\n%s",
			cold)
	}
	if findings(warm) != findings(cold) || warmExit != coldExit {
		test.Errorf("after rulesFrom changed the cached run reported other findings than a run with no cache:\n"+
			"--- warm\n%s\n--- cold\n%s", warm, cold)
	}
}

// A narrowed file is no gap: the footer says the narrowing beside the counts, no marker of what went unchecked
// names it, and a summary with nothing else to say passes.
func TestRulesFromIsNeverAGap(test *testing.T) {
	test.Parallel()
	summary := runSummary{
		Rules:             12,
		FilesInScope:      3,
		FilesChecked:      3,
		LintedByRulesFrom: []rulesFromFiles{{RulesFrom: []string{"cohere:adamic", "cohere:style"}, Files: 1}},
	}
	line := footer(summary, textStyle{}, footerOptions{})
	if !strings.HasSuffix(line, "(12 rules • 3 checked) • 1 file linted by cohere:adamic, cohere:style alone "+
		"(overrides rulesFrom)") {
		test.Errorf("the footer reads %q", line)
	}
	if markers := uncheckedMarkers(summary); len(markers) > 0 || summary.failed() {
		test.Errorf("a narrowing read as a gap: markers %v, failed %v", markers, summary.failed())
	}
}
