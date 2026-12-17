package driver

import (
	"crypto/sha256"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// settingsFingerprintTsconfig is the run cache fixture's tsconfig with every settings file left out of the program,
// so adding or removing one changes which settings judge the files and never which files there are.
const settingsFingerprintTsconfig = `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",` +
	`"module":"esnext","moduleResolution":"bundler","incremental":true,` +
	`"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo"},"include":["source"],"exclude":["**/Cohere.ts"]}`

// librarySettingsFixture is the run cache fixture holding the submodule source/library with two files of its own,
// beside the fixture's two, and the library's Cohere.ts when settings is not empty. It is committed and on record.
func librarySettingsFixture(test *testing.T, settings string) *runCacheFixture {
	test.Helper()
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", settingsFingerprintTsconfig)
	fixture.write(".gitmodules", "[submodule \"source/library\"]\n\tpath = source/library\n\turl = ../library\n")
	fixture.write("source/library/.git", "gitdir: ../../.git/modules/library\n")
	if settings != "" {
		fixture.write("source/library/Cohere.ts", settings_fixture.CohereTypeScript(settings))
	}
	fixture.write("source/library/Long.ts", "export const first = 1;\nexport const second = 2;\n")
	fixture.write("source/library/Other.ts", "export const other = 1;\n")
	fixture.commit()
	ruleSettingsCacheRecord(fixture)
	return fixture
}

// libraryMaximum is the library's settings with max-lines at maximum, a rule no other rule asks about.
func libraryMaximum(maximum string) string {
	return `{"rules":{"no-debugger":"error","max-lines":["error",{"max":` + maximum + `}]}}`
}

// requireJudged runs warm and cold, holds the warm run's findings and exit to the cold run's, and requires the warm
// run's footer to say it checked checked files and replayed cached.
func requireJudged(fixture *runCacheFixture, change string, checked string, cached string) string {
	fixture.test.Helper()
	warm, warmExit := fixture.run(true, "--no-fix", "--json")
	cold, coldExit := fixture.run(false, "--no-fix", "--json")
	if ruleSettingsCacheFindings(warm) != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
		fixture.test.Errorf("after %s the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n"+
			"--- cold\n%s", change, warmExit, coldExit, warm, cold)
	}
	if want := `"checked":` + checked + `,"cached":` + cached + `,`; !strings.Contains(warm, want) {
		fixture.test.Errorf("after %s the warm run did not check %s files and replay %s (%s):\n%s", change, checked,
			cached, want, warm)
	}
	return warm
}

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

// Turning a guard off in the library re-judges every file of the program: whether a rule is on for every linted file
// is one answer for the whole program (RuleOnEverywhere), so the findings key moves (#r1wsj43).
func TestAGuardTurnedOffInANestedRepositoryReJudgesEveryFile(test *testing.T) {
	test.Parallel()
	fixture := librarySettingsFixture(test, libraryMaximum("50"))
	fixture.write("source/library/Cohere.ts", settings_fixture.CohereTypeScript(
		`{"rules":{"no-debugger":"off","max-lines":["error",{"max":50}]}}`,
	))
	warm := requireJudged(fixture, "the library turned no-debugger off", "4", "0")
	if want := `"findingsMissReason":"the findings on record were taken under another key: the configuration`; !strings.
		Contains(warm, want) {
		test.Errorf("the findings key did not move (%s):\n%s", want, warm)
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

// A nested repository's settings edit still misses the run cache, which replays nothing it cannot prove unchanged:
// every nested Cohere.ts is among a run's inputs since each governs its own files (#r1wsj43). The findings cache then
// decides which files it re-judges.
func TestANestedSettingsEditMissesTheRunCache(test *testing.T) {
	test.Parallel()
	fixture := librarySettingsFixture(test, libraryMaximum("50"))
	fixture.write("source/library/Cohere.ts", settings_fixture.CohereTypeScript(libraryMaximum("1")))
	if output, _ := fixture.run(true, "--no-fix"); isRunCacheReplay(output) {
		test.Errorf("a nested settings edit replayed the run on record:\n%s", output)
	}
}

// Moving where the library turns a guard off, from its top level to an override, for the same first file, moves the
// findings key and re-judges every file: no file's own settings outside the library changed, but a withdrawn trust's
// finding anywhere names where the guard is off (rule.RuleOff.Where), so those words are in the key (#r1wsj43).
func TestMovingWhereANestedRepositoryTurnsAGuardOffMovesTheFindingsKey(test *testing.T) {
	test.Parallel()
	fixture := librarySettingsFixture(test, `{"rules":{"no-debugger":"off"}}`)
	fixture.write("source/library/Cohere.ts", settings_fixture.CohereTypeScript(
		`{"rules":{"no-debugger":"error"},"overrides":[{"files":["Long.ts","Other.ts"],"rules":{"no-debugger":"off"}}]}`,
	))
	requireJudged(fixture, "the library's off moved into an override", "4", "0")
}

// Each line of a settings fingerprint is a fact the fingerprint moves on alone (#r1wsj43): two configurations alike in
// all but which per-file house sets their files get, and two settings files alike in all but where they sit, give
// different fingerprints. Each pair would share one without its line, `house-sets=` and `settings-file`, and a cached
// finding would replay under settings that judge its file otherwise.
func TestEachLineOfASettingsFingerprintMovesItAlone(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	anchor := program.NewPathAnchor(root)
	fingerprint := func(settingsFile string, detection settings.HouseDetection) [sha256.Size]byte {
		test.Helper()
		location := projectLocation{Root: root, LintConfigFileName: filepath.Join(root, settingsFile)}
		configuration, loadError := settings.LoadHouse(location.LintConfigFileName, root, "", nil, detection)
		if loadError != nil {
			test.Fatal(loadError)
		}
		digest, settingsFingerprintOfError := settingsFingerprintOf(location, configuration, anchor)
		if settingsFingerprintOfError != nil {
			test.Fatal(settingsFingerprintOfError)
		}
		return digest
	}
	none := settings.HouseDetection{}
	react := settings.HouseDetection{ReactFiles: map[string]bool{filepath.Join(root, "Component.tsx"): true}}
	if fingerprint("Cohere.ts", none) == fingerprint("Cohere.ts", react) {
		test.Error("two configurations differing only in which files get cohere:react share a fingerprint")
	}
	if fingerprint(
		filepath.Join("first", "Cohere.ts"),
		none,
	) == fingerprint(
		filepath.Join("second", "Cohere.ts"),
		none,
	) {
		test.Error("two settings files differing only in where they sit share a fingerprint")
	}
}
