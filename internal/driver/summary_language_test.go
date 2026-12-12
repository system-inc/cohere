//go:build unix

// It reuses the Go replay fixture (go_run_cache_end_to_end_test.go), which builds on Unix.

package driver

import (
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// summaryCounts is what a `--json` summary line says it checked and how: its language, the files in scope split into
// the checked and the cached, and the cache's own count of the files it answered for.
type summaryCounts struct {
	Label        string `json:"label"`
	Language     string `json:"language"`
	FilesInScope int    `json:"filesInScope"`
	Checked      int    `json:"checked"`
	Cached       int    `json:"cached"`
	Cache        struct {
		Replayed      bool `json:"replayed"`
		FilesReplayed int  `json:"filesReplayed"`
	} `json:"cache"`
}

// summaryCountsOf is every `--json` summary line of output, decoded, in the order printed.
func summaryCountsOf(test *testing.T, output string) []summaryCounts {
	test.Helper()
	var summaries []summaryCounts
	for line := range strings.Lines(output) {
		if !strings.Contains(line, `"kind":"summary"`) {
			continue
		}
		var summary summaryCounts
		if decodeError := json.Unmarshal([]byte(line), &summary); decodeError != nil {
			test.Fatalf("a summary line does not decode: %v\n%s", decodeError, line)
		}
		summaries = append(summaries, summary)
	}
	if len(summaries) == 0 {
		test.Fatalf("no summary line in:\n%s", output)
	}
	return summaries
}

// A Go run's summary says what cohere-go's findings cache answered for (#q5bqgkx): of the files it walked, those only
// restored packages hold are cached and the rest checked, as a TypeScript run's summary splits them, with the cache's
// own count beside them. The first run, over a fresh cache, writes 0 for each, which is a count and not a silence. The
// second follows an edit to sub/b.go, so the run cache replays nothing and cohere-go analyzes sub alone, restoring the
// module's root package, whose files are every walked file but sub/b.go.
func TestAGoRunsSummarySaysWhatItsFindingsCacheAnswered(test *testing.T) {
	test.Parallel()
	fixture := newGoReplayFixture(test)
	arguments := []string{"--no-fix", "--json", "--host-build-only"}
	first := summaryCountsOf(test, fixture.run(true, arguments...).stdout)
	fixture.write("sub/b.go", "package sub\n\n// Answer answers, edited.\nfunc Answer() int {\n\treturn 42\n}\n")
	second := summaryCountsOf(test, fixture.run(true, arguments...).stdout)
	if len(first) != 1 || len(second) != 1 {
		test.Fatalf("want one summary a run, the module's; got %+v then %+v", first, second)
	}
	cold, warm := first[0], second[0]
	if cold.Language != "Go" || warm.Language != "Go" {
		test.Errorf("the summaries name %q and %q, not Go", cold.Language, warm.Language)
	}
	if cold.FilesInScope < 2 || cold.Checked != cold.FilesInScope || cold.Cached != 0 || cold.Cache.FilesReplayed != 0 {
		test.Errorf("over a fresh cache every walked file is checked and none cached: %+v", cold)
	}
	if warm.Cache.Replayed {
		test.Fatalf("the run after an edit was replayed whole, so it read no findings cache: %+v", warm)
	}
	if warm.FilesInScope != cold.FilesInScope || warm.Checked != 1 || warm.Cached != warm.FilesInScope-1 ||
		warm.Cache.FilesReplayed != warm.Cached {
		test.Errorf("after an edit to sub/b.go alone, want it checked and the other %d of %d files cached: %+v",
			cold.FilesInScope-1, cold.FilesInScope, warm)
	}
}

// Every project's summary names what it checked (#q5bqgkx): TypeScript for a project the TypeScript pipeline checks,
// Go for a Go module, and Format for the format project beside a root no TypeScript project holds, so a reader of a
// summary's counts knows whose they are.
func TestEveryProjectsSummaryNamesItsLanguage(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	languages := func(root string) []string {
		test.Helper()
		command := exec.Command(binary, "--no-fix", "--json")
		command.Dir = root
		command.Env = append(withoutVariable(os.Environ(), goChildVariable), "COHERE_VERDICT_FD=", "CGO_ENABLED=0")
		// Ignored: a run with findings exits 1, and the summaries say what each project's run was either way.
		output, _ := command.Output()
		var named []string
		for _, summary := range summaryCountsOf(test, string(output)) {
			named = append(named, summary.Language)
		}
		slices.Sort(named)
		return named
	}
	if named := languages(fixtureProject(test)); !slices.Equal(named, []string{"TypeScript"}) {
		test.Errorf("a TypeScript project's summaries name %q", named)
	}
	goRoot := newRepository(test, map[string]string{
		".gitignore": ".cache/\n",
		"go.mod":     "module example.com/named\n\ngo 1.27\n",
		"go.sum":     "",
		"a.go":       goReplaySource("named", "Greet"),
		"Cohere.ts":  settings_fixture.CohereTypeScript("{ \"go\": { \"rules\": {} } }\n"),
		"README.md":  "# named\n",
	})
	if named := languages(goRoot); !slices.Equal(named, []string{"Format", "Go"}) {
		test.Errorf("a Go module and its format project's summaries name %q", named)
	}
}
