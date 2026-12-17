package settings

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// An ignorePatterns entry says why (#cxeq6jw): a glob, or an object with the glob, its reason, its kind and the
// check that still reads it. The object is read key by key, and inside our tiers, and in every set cohere carries,
// an entry with no reason is refused, as an off with none is.

func TestAnIgnoreEntryReadsAsAGlobOrAnObject(test *testing.T) {
	test.Parallel()
	directory := writeConfigs(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"ignorePatterns": ["dist/**", {"pattern": "data/**", "reason": "  exports, kept as ` +
				`given  ", "kind": "Input", "check": "Types"}, {"pattern": "vendor/**", "kind": "ThirdParty"}]}`,
		),
	})
	settings := filepath.Join(directory, "Cohere.ts")
	loaded := loadOrFail(test, settings)
	if want := []string{"dist/**", "data/**", "vendor/**"}; !reflect.DeepEqual(loaded.IgnorePatterns, want) {
		test.Errorf("IgnorePatterns are %v, want each entry's glob, in order: %v", loaded.IgnorePatterns, want)
	}
	want := []settings_file.IgnoreEntry{
		{Pattern: "dist/**", File: settings},
		{
			Pattern: "data/**",
			Reason:  "exports, kept as given",
			Kind:    settings_file.IgnoreKindInput,
			Check:   settings_file.IgnoreCheckTypes,
			File:    settings,
		},
		{Pattern: "vendor/**", Kind: settings_file.IgnoreKindThirdParty, File: settings},
	}
	if !reflect.DeepEqual(loaded.IgnoreEntries, want) {
		test.Errorf("IgnoreEntries are\n  %+v\nwant\n  %+v", loaded.IgnoreEntries, want)
	}
	entries, ignoreEntriesOfError := settings_chain.IgnoreEntriesOf(settings, "")
	if ignoreEntriesOfError != nil || !reflect.DeepEqual(entries, want) {
		test.Errorf("IgnoreEntriesOf = %+v (%v), want Load's", entries, ignoreEntriesOfError)
	}
	if patterns, ignorePatternsOfError := settings_chain.IgnorePatternsOf(
		settings,
	); ignorePatternsOfError != nil || !reflect.DeepEqual(patterns, loaded.IgnorePatterns) {
		test.Errorf("IgnorePatternsOf = %v (%v), want Load's %v",
			patterns, ignorePatternsOfError, loaded.IgnorePatterns)
	}
}

func TestAMalformedIgnoreEntryIsRefused(test *testing.T) {
	test.Parallel()
	cases := map[string]struct {
		entry string
		want  string
	}{
		"an unknown key": {
			entry: `{"pattern": "dist/**", "reason": "build output", "excludedFiles": ["dist/keep"]}`,
			want:  `declares "excludedFiles", which this loader does not read`,
		},
		"an unknown kind": {
			entry: `{"pattern": "dist/**", "reason": "build output", "kind": "vendored"}`,
			want:  `names the kind "vendored": a kind is one of "Input", "Generated", "ThirdParty"`,
		},
		"no pattern": {
			entry: `{"reason": "build output"}`,
			want:  `names no "pattern"`,
		},
		"an empty pattern": {
			entry: `{"pattern": "", "reason": "build output"}`,
			want:  `names no "pattern"`,
		},
		"an empty reason": {
			entry: `{"pattern": "dist/**", "reason": "   "}`,
			want:  `the "ignorePatterns" entry for "dist/**" gives an empty "reason"`,
		},
		"an unknown check": {
			entry: `{"pattern": "dist/**", "reason": "build output", "check": "lint"}`,
			want:  `names the check "lint"`,
		},
		"neither a glob nor an object": {
			entry: `["dist/**"]`,
			want:  `an "ignorePatterns" entry is a glob, or an object with "pattern" and "reason"`,
		},
	}
	for name, check := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			directory := writeConfigs(test, map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"ignorePatterns": [` + check.entry + `]}`),
			})
			settings := filepath.Join(directory, "Cohere.ts")
			refusedWith(test, settings, check.want)
			// Discovery and the format walk read the list without Load, and are refused alike.
			if _, ignorePatternsOfError := settings_chain.IgnorePatternsOf(settings); ignorePatternsOfError == nil ||
				!strings.Contains(ignorePatternsOfError.Error(), check.want) {
				test.Errorf("IgnorePatternsOf did not refuse it saying %q: %v", check.want, ignorePatternsOfError)
			}
		})
	}
}

// Cohere's own values in its settings are PascalCase, as its keys are camelCase. A lower-case kind or check is
// refused by name, the message giving the spelling that replaced it, so the fix is in the refusal.
func TestALowerCaseKindOrCheckIsRefusedWithItsNewSpelling(test *testing.T) {
	test.Parallel()
	cases := map[string]string{
		`"kind": "input"`:      `the "ignorePatterns" entry for "data/**": "kind": "input" is now "Input"`,
		`"kind": "generated"`:  `the "ignorePatterns" entry for "data/**": "kind": "generated" is now "Generated"`,
		`"kind": "thirdParty"`: `the "ignorePatterns" entry for "data/**": "kind": "thirdParty" is now "ThirdParty"`,
		`"check": "types"`:     `the "ignorePatterns" entry for "data/**": "check": "types" is now "Types"`,
	}
	for written, want := range cases {
		test.Run(written, func(test *testing.T) {
			test.Parallel()
			directory := writeConfigs(test, map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(
					`{"ignorePatterns": [{"pattern": "data/**", "reason": "Exports.", ` + written + `}]}`,
				),
			})
			settings := filepath.Join(directory, "Cohere.ts")
			refusedWith(test, settings, want)
			if _, ignorePatternsOfError := settings_chain.IgnorePatternsOf(settings); ignorePatternsOfError == nil ||
				!strings.Contains(ignorePatternsOfError.Error(), want) {
				test.Errorf("IgnorePatternsOf did not refuse it saying %q: %v", want, ignorePatternsOfError)
			}
		})
	}

	for _, kind := range settings_file.IgnoreKinds {
		test.Run(string(kind)+" loads", func(test *testing.T) {
			test.Parallel()
			directory := writeConfigs(test, map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(
					`{"ignorePatterns": [{"pattern": "data/**", "reason": "Exports.", "kind": "` +
						string(kind) + `", "check": "Types"}]}`,
				),
			})
			loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
			if len(loaded.IgnoreEntries) != 1 || loaded.IgnoreEntries[0].Kind != kind ||
				loaded.IgnoreEntries[0].Check != settings_file.IgnoreCheckTypes {
				test.Errorf("the entry loaded as %+v, want kind %q and check %q", loaded.IgnoreEntries, kind,
					settings_file.IgnoreCheckTypes)
			}
		})
	}
}

// A set cohere carries is ours wherever it is read, so an ignore written in one says why, as an off does there.
// Not parallel: it swaps settings_file's set files for stand-in sets through withSetFiles, which every test that
// reads a set would see.
func TestASetsIgnoreGivesAReason(test *testing.T) {
	withSetFiles(test, map[string]string{
		"bare":     `{"ignorePatterns": ["dist/**"]}`,
		"reasoned": `{"ignorePatterns": [{"pattern": "dist/**", "reason": "Build output.", "kind": "Generated"}]}`,
	})
	want := `lint config cohere:bare ignores "dist/**" and gives no reason: an ignore that says nothing reads as ` +
		`an allowance`
	directory := writeConfigs(test, map[string]string{
		"bare/Cohere.ts":     settings_fixture.CohereTypeScript(`{"extends": "cohere:bare"}`),
		"reasoned/Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:reasoned"}`),
	})
	bare := filepath.Join(directory, "bare", "Cohere.ts")
	refusedWith(test, bare, want)
	if _, ignorePatternsOfError := settings_chain.IgnorePatternsOf(bare); ignorePatternsOfError == nil ||
		!strings.Contains(ignorePatternsOfError.Error(), want) {
		test.Errorf("IgnorePatternsOf did not refuse it saying %q: %v", want, ignorePatternsOfError)
	}
	loaded := loadOrFail(test, filepath.Join(directory, "reasoned", "Cohere.ts"))
	if len(loaded.IgnoreEntries) != 1 || loaded.IgnoreEntries[0].Reason != "Build output." {
		test.Errorf("the reasoned set's entry loaded as %+v", loaded.IgnoreEntries)
	}
}

// The real tier set, so the chain is one of ours exactly as a repository's is, and the set's own entries, which
// load first, are held to the same rule.
func TestInOurTiersAnIgnoreGivesAReason(test *testing.T) {
	test.Parallel()
	want := `ignores "dist/**" and gives no reason: an ignore that says nothing reads as an allowance`
	for name, entry := range map[string]string{
		"a glob alone":             `"dist/**"`,
		"an object with no reason": `{"pattern": "dist/**", "kind": "Generated"}`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			directory := writeConfigs(test, map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(
					`{"extends": "cohere:system-inc/base", "ignorePatterns": [` + entry + `]}`,
				),
			})
			settings := filepath.Join(directory, "Cohere.ts")
			refusedWith(test, settings, want)
			if _, ignorePatternsOfError := settings_chain.IgnorePatternsOf(settings); ignorePatternsOfError == nil ||
				!strings.Contains(ignorePatternsOfError.Error(), want) {
				test.Errorf("IgnorePatternsOf did not refuse it saying %q: %v", want, ignorePatternsOfError)
			}
		})
	}

	directory := writeConfigs(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends": "cohere:system-inc/base", "ignorePatterns": [{"pattern": "dist/**", ` +
				`"reason": "Build output, written from sources that are checked.", "kind": "Generated"}]}`,
		),
	})
	loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
	own := loaded.IgnoreEntries[len(loaded.IgnoreEntries)-1]
	if own.Pattern != "dist/**" || own.Kind != settings_file.IgnoreKindGenerated || own.Reason == "" {
		test.Errorf("the project's own entry loaded as %+v", own)
	}
	for _, entry := range loaded.IgnoreEntries {
		if entry.Reason == "" {
			test.Errorf("%s ignores %q with no reason", entry.File, entry.Pattern)
		}
	}
}

// Outside our tiers a glob alone is the project's own business, as an off is (#bfxz13m). The sets it extends are
// still cohere's, and every entry they carry says why.
func TestOutsideOurTiersAGlobAloneLoads(test *testing.T) {
	test.Parallel()
	directory := writeConfigs(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends": ["cohere:react", "cohere:next"], "ignorePatterns": ["dist/**"]}`,
		),
	})
	loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
	if last := loaded.IgnoreEntries[len(loaded.IgnoreEntries)-1]; last.Pattern != "dist/**" || last.Reason != "" {
		test.Errorf("the project's own glob loaded as %+v", last)
	}
	fromSets := 0
	for _, entry := range loaded.IgnoreEntries {
		if !settings_file.IsSet(entry.File) {
			continue
		}
		fromSets++
		if entry.Reason == "" || entry.Kind == "" {
			test.Errorf("%s ignores %q with no reason or kind", entry.File, entry.Pattern)
		}
	}
	if fromSets == 0 {
		test.Error("cohere:next's ignores did not load")
	}
}

// A glob's literal prefix is the path every match lies at or below, which a count may look under when a walk
// skipped it.
func TestALiteralPrefixStopsAtTheFirstGlobSyntax(test *testing.T) {
	test.Parallel()
	for pattern, want := range map[string]string{
		"internal/load/testdata/0.1/refuse/**":           "internal/load/testdata/0.1/refuse",
		"internal/lower/testdata/input-spread/*_array.a": "internal/lower/testdata/input-spread",
		"base.js":            "base.js",
		"**/hooks/**":        "",
		"{a,b}/generated/**": "",
		"modules/?/data/**":  "modules",
	} {
		if got := settings_file.LiteralPrefix(pattern); got != want {
			test.Errorf("LiteralPrefix(%q) = %q, want %q", pattern, got, want)
		}
	}
}

// A walk counts every path it considers against each pattern, and a directory only by a pattern that takes it
// whole, as the format walk prunes one.
func TestAnIgnoreTallyCountsEachPatternsPaths(test *testing.T) {
	test.Parallel()
	tally := settings_file.NewIgnoreTally([]string{"dist/**", "**/*.code.js", "missing/**"})
	for _, considered := range []struct {
		path      string
		directory bool
	}{
		{"dist", true},
		{"dist/index.js", false},
		{"source/worker.code.js", false},
		{"source/odd.code.js", true},
		{"source/index.ts", false},
	} {
		tally.Count(considered.path, considered.directory)
	}
	if want := []int{2, 1, 0}; !reflect.DeepEqual(tally.Matched, want) {
		test.Errorf("matched %v, want %v", tally.Matched, want)
	}
}
