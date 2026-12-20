//go:build cohere_rules

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// An options-only edit to the library's Cohere.ts, for a rule no other rule asks about, re-judges the library's two
// files alone, and the finding the new option gives shows: the fixture's own two files replay, since the settings
// that judge them did not move (#r1wsj43).
func TestAnOptionsOnlyEditToANestedCohereTsReJudgesOnlyItsFiles(test *testing.T) {
	test.Parallel()
	fixture := librarySettingsFixture(test, libraryMaximum("50"))
	fixture.write("source/library/Cohere.ts", settings_fixture.CohereTypeScript(libraryMaximum("1")))
	warm := requireJudged(fixture, "the library's max-lines option changed", "2", "2")
	if !strings.Contains(warm, `"rule":"max-lines"`) {
		test.Errorf("the library's new max-lines option gave no finding:\n%s", warm)
	}
}

// Adding a Cohere.ts where the library kept none re-judges the library's files and no others, and so does removing
// it: the settings that judge the library's files changed, from cohere's defaults to its own and back, and the
// settings that judge the fixture's own files did not (#r1wsj43).
func TestAddingOrRemovingANestedCohereTsReJudgesOnlyItsFiles(test *testing.T) {
	test.Parallel()
	fixture := librarySettingsFixture(test, "")
	fixture.write("source/library/Cohere.ts", settings_fixture.CohereTypeScript(libraryMaximum("1")))
	fixture.commit()
	requireJudged(fixture, "the library's Cohere.ts was added", "2", "2")
	ruleSettingsCacheRecord(fixture)

	fixture.remove("source/library/Cohere.ts")
	fixture.commit()
	requireJudged(fixture, "the library's Cohere.ts was removed", "2", "2")
}
