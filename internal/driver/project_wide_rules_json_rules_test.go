//go:build cohere_rules

package driver

import (
	"errors"
	"regexp"
	"strconv"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// `--json` says how many rules that read other files replayed and how many ran again, so a reader can tell an edit that
// moved one rule's data from one that moved every rule's (#rdw1zfm). nexus/consistency-require-constant-casing reads
// what every file imports, and adamic/no-unchecked-cast which files declare a brand: an import added to one file moves
// the first alone. A run that reads no cache says neither.
func TestTheSummaryCountsProjectWideRulesReplayedAndRunAgain(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"extends": ["cohere:typescript"], "rules": `+
		`{"nexus/consistency-require-constant-casing": "error", "adamic/no-unchecked-cast": "error"}}`))
	fixture.write("source/first.ts", "export const first = 1;\n")
	fixture.write("source/second.ts", "export const second = 2;\n")
	fixture.commit()
	counted := regexp.MustCompile(`"projectWideRules":\{"replayed":(\d+),"ranAgain":(\d+)\}`)
	countsOf := func(output string) (int, int) {
		test.Helper()
		found := counted.FindStringSubmatch(output)
		if found == nil {
			test.Fatalf("the summary counts no project-wide rules:\n%s", output)
		}
		replayed, replayedError := strconv.Atoi(found[1])
		ranAgain, ranAgainError := strconv.Atoi(found[2])
		if parseError := errors.Join(replayedError, ranAgainError); parseError != nil {
			test.Fatal(parseError)
		}
		return replayed, ranAgain
	}

	cold, _ := fixture.run(false, "--no-fix", "--json")
	if counted.MatchString(cold) {
		test.Errorf("a run that reads no cache counts rules it replayed:\n%s", cold)
	}
	ruleSettingsCacheRecord(fixture)

	fixture.write("source/first.ts", "import { second } from './second';\nexport const first = second;\n")
	warm, _ := fixture.run(true, "--no-fix", "--json")
	replayed, ranAgain := countsOf(warm)
	if replayed == 0 || ranAgain == 0 {
		test.Errorf("an edit to one rule's data counted %d replayed and %d run again, want some of each:\n%s",
			replayed, ranAgain, warm)
	}
}
