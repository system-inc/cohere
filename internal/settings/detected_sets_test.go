package settings

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// Zero config applies the detected sets, each per-file set where the program shows it fits (#bfxz13m,
// #j6p9t1g). These use stand-in sets so each fact is about the loader, not about today's rulings.

func withDetectedSetsForTest(test *testing.T) {
	test.Helper()
	withSetFiles(test, map[string]string{
		"typescript": `{"rules": {"no-var": "error", "eqeqeq": ["error", "always"]}, "overrides": [{"files": ["**/*.generated.*"], "rules": {"no-var": "off"}}]}`,
		"react":      `{"extends": "cohere:typescript", "rules": {"react/no-danger": "error"}}`,
		"next":       `{"extends": "cohere:typescript", "rules": {"@next/next/no-img-element": "error"}, "ignorePatterns": [{"pattern": "**/.next/**", "reason": "Next's build output."}]}`,
		"tailwind":   `{"extends": "cohere:typescript", "rules": {"better-tailwindcss/no-unknown-classes": "error"}}`,
	})
}

// Not parallel: it swaps settings_file's set files for stand-in sets through withDetectedSetsForTest
// (withSetFiles), which every test that reads a set would see.
func TestZeroConfigurationAppliesEachPerFileSetOnlyWhereItFits(test *testing.T) {
	withDetectedSetsForTest(test)
	root := test.TempDir()
	component := filepath.Join(root, "source", "Button.tsx")
	route := filepath.Join(root, "app", "page.tsx")
	server := filepath.Join(root, "server", "index.ts")
	loaded, loadDetectedSetsError := LoadDetectedSets(filepath.Join(root, "Cohere.ts"), "", "", nil, DetectedSets{
		ReactFiles:      map[string]bool{component: true, route: true},
		NextFiles:       map[string]bool{route: true},
		TailwindSkipped: "no Tailwind stylesheet",
	})
	if loadDetectedSetsError != nil {
		test.Fatal(loadDetectedSetsError)
	}

	cases := []struct {
		file    string
		enabled []string
		off     []string
	}{
		{
			server,
			[]string{"no-var", "eqeqeq"},
			[]string{"react/no-danger", "@next/next/no-img-element", "better-tailwindcss/no-unknown-classes"},
		},
		{
			component,
			[]string{"no-var", "react/no-danger"},
			[]string{"@next/next/no-img-element", "better-tailwindcss/no-unknown-classes"},
		},
		{
			route,
			[]string{"no-var", "react/no-danger", "@next/next/no-img-element"},
			[]string{"better-tailwindcss/no-unknown-classes"},
		},
	}
	for _, testCase := range cases {
		resolved := loaded.Resolve(testCase.file)
		for _, name := range testCase.enabled {
			if !resolved.Enabled(name) {
				test.Errorf("%s: %s should run", testCase.file, name)
			}
		}
		// Off with a reason, not unconfigured: a set that does not fit says why its rules did not run.
		for _, name := range testCase.off {
			if status, _ := resolved.StatusOf(name); status != StatusScopedOff {
				test.Errorf("%s: %s is %v, want off", testCase.file, name, status)
			}
		}
	}

	// The whole stack is what the run asks for, and each gated rule's reason names its set.
	for name, want := range map[string]string{
		"react/no-danger":                       "cohere:react applies only to files that import react",
		"better-tailwindcss/no-unknown-classes": "cohere:tailwind is not applied: no Tailwind stylesheet",
	} {
		if loaded.Rules[name].Severity != SeverityError {
			test.Errorf("the whole stack does not ask for %s", name)
		}
		if reason, found := loaded.OffReasonFor(name); !found || !strings.Contains(reason.Reason, want) {
			test.Errorf("%s's reason is %+v, want one containing %q", name, reason, want)
		}
	}

	// A set's ignore pattern holds for every file, whichever set wrote it.
	if !loaded.Resolve(filepath.Join(root, ".next", "server", "chunk.ts")).Ignored {
		test.Error("cohere:next's ignore pattern must hold for a file no per-file set fits")
	}

	want := "sets: cohere:typescript on every file; cohere:react on 2 files that import react or contain JSX; " +
		"cohere:next on 1 file that imports next or is one of Next's own files; cohere:tailwind not applied, no Tailwind stylesheet"
	if line := loaded.SetsLine(); line != want {
		test.Errorf("first line\n  got:  %s\n  want: %s", line, want)
	}
}

// The control for the per-file evidence: with no file importing react, no file gets it, whatever else is
// true of the project, and the first line says so.
// Not parallel: it swaps settings_file's set files for stand-in sets through withDetectedSetsForTest
// (withSetFiles), which every test that reads a set would see.
func TestZeroConfigurationWithNoReactFileAppliesNoReactRule(test *testing.T) {
	withDetectedSetsForTest(test)
	root := test.TempDir()
	loaded, loadDetectedSetsError := LoadDetectedSets(
		filepath.Join(root, "Cohere.ts"), "", "",
		nil,
		DetectedSets{TailwindSkipped: "none"},
	)
	if loadDetectedSetsError != nil {
		test.Fatal(loadDetectedSetsError)
	}
	if loaded.Resolve(filepath.Join(root, "View.tsx")).Enabled("react/no-danger") {
		test.Error("react rules ran with no file importing react")
	}
	if !strings.Contains(loaded.SetsLine(), "cohere:react not applied, no file imports react or contains JSX") {
		test.Errorf("the first line must name react as not applied: %s", loaded.SetsLine())
	}
}

// Tailwind is project-wide: with the stylesheet found, every file gets it.
// Not parallel: it swaps settings_file's set files for stand-in sets through withDetectedSetsForTest
// (withSetFiles), which every test that reads a set would see.
func TestZeroConfigurationAppliesTailwindEverywhereWhenTheStylesheetIsTailwinds(test *testing.T) {
	withDetectedSetsForTest(test)
	root := test.TempDir()
	loaded, loadDetectedSetsError := LoadDetectedSets(
		filepath.Join(root, "Cohere.ts"), "", "",
		nil,
		DetectedSets{TailwindEntryPoint: filepath.Join(root, "app", "globals.css")},
	)
	if loadDetectedSetsError != nil {
		test.Fatal(loadDetectedSetsError)
	}
	if !loaded.Resolve(filepath.Join(root, "server", "index.ts")).Enabled("better-tailwindcss/no-unknown-classes") {
		test.Error("tailwind rules must run on every file once the stylesheet is Tailwind's")
	}
	if !strings.Contains(
		loaded.SetsLine(),
		"cohere:tailwind on every file, since app/globals.css is a Tailwind stylesheet",
	) {
		test.Errorf("first line: %s", loaded.SetsLine())
	}
}

// An outsider's own file goes on top of the detected sets: its off needs no reason, its options replace
// the set's, and a rule it writes that a set also writes is its choice rather than a collision.
// Not parallel: it swaps settings_file's set files for stand-in sets through withDetectedSetsForTest
// (withSetFiles), which every test that reads a set would see.
func TestZeroConfigurationPutsTheProjectsOwnFileOnTop(test *testing.T) {
	withDetectedSetsForTest(test)
	directory := writeConfigs(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules": {"no-var": "off", "eqeqeq": ["error", "smart"], "react/no-danger": "warn"}}`,
		),
	})
	path := filepath.Join(directory, "Cohere.ts")
	if zero, isZeroConfigurationError := IsZeroConfiguration(path, "", ""); isZeroConfigurationError != nil || !zero {
		test.Fatalf("a file that names no set is zero config: %v %v", zero, isZeroConfigurationError)
	}
	component := filepath.Join(directory, "View.tsx")
	loaded, loadDetectedSetsError := LoadDetectedSets(
		path,
		"",
		"",
		nil,
		DetectedSets{ReactFiles: map[string]bool{component: true}},
	)
	if loadDetectedSetsError != nil {
		test.Fatal(loadDetectedSetsError)
	}
	resolved := loaded.Resolve(component)
	if resolved.Enabled("no-var") {
		test.Error("the project's off did not apply")
	}
	if status, setting := resolved.StatusOf(
		"eqeqeq",
	); status != StatusEnabled || string(setting.Options[0]) != `"smart"` {
		test.Errorf("eqeqeq resolved %v %s, want the project's option", status, setting.Options)
	}
	if _, setting := resolved.StatusOf("react/no-danger"); setting.Severity != SeverityWarn {
		test.Errorf("the project's severity for a react rule did not apply: %v", setting.Severity)
	}
	if _, reasoned := loaded.OffReasonFor("no-var"); reasoned {
		test.Error("an outsider's unreasoned off must stay unreasoned, so coverage counts it")
	}
}

// A project under zero config chose none of the sets below its file, and one can stop fitting when a file changes, so a
// row that says what a detected set does stays when the departure beside it, which departs from nothing, goes. One that
// says what a file it extends does goes with its departure, there as anywhere (#mjh873q).
//
// Not parallel: it swaps settings_file's set files for stand-in sets through withDetectedSetsForTest
// (withSetFiles), which every test that reads a set would see.
func TestARowThatSaysWhatADetectedSetDoesStays(test *testing.T) {
	withDetectedSetsForTest(test)
	directory := writeConfigs(test, map[string]string{
		"base.json": `{"rules": {"no-debugger": "error"}}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "./base.json",
			"rules": {"no-var": "error", "eqeqeq": ["error", "always"], "no-debugger": "error"},
			"departures": {"eqeqeq": "left over", "no-debugger": "left over"}}`),
	})
	path := filepath.Join(directory, "Cohere.ts")
	loaded, loadDetectedSetsError := LoadDetectedSets(path, "", "", nil, DetectedSets{})
	if loadDetectedSetsError != nil {
		test.Fatal(loadDetectedSetsError)
	}
	want := []RestatedRule{
		{File: path, Name: "eqeqeq", SaidBy: TypeScriptSetName},
		{File: path, Name: "no-debugger", SaidBy: filepath.Join(directory, "base.json"), HasRow: true},
	}
	if !slices.Equal(loaded.Restated, want) {
		test.Errorf("restated %+v, want %+v", loaded.Restated, want)
	}
}

// Not parallel: it swaps settings_file's set files for stand-in sets through withDetectedSetsForTest
// (withSetFiles), which every test that reads a set would see.
func TestAChainThatNamesASetIsNotZeroConfiguration(test *testing.T) {
	withDetectedSetsForTest(test)
	directory := writeConfigs(test, map[string]string{
		"base.json": `{"extends": "cohere:react"}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "./base.json"}`),
	})
	if zero, isZeroConfigurationError := IsZeroConfiguration(
		filepath.Join(directory, "Cohere.ts"), "", "",
	); isZeroConfigurationError != nil || zero {
		test.Fatalf("a chain naming a set chose its sets: zero=%v err=%v", zero, isZeroConfigurationError)
	}
	if zero, isZeroConfigurationError := IsZeroConfiguration(
		filepath.Join(directory, "Missing.json"), "", "",
	); isZeroConfigurationError != nil || !zero {
		test.Fatalf("no settings file is zero config: zero=%v err=%v", zero, isZeroConfigurationError)
	}
}

// A set's override is a shape, not a path in this project, so a project with no generated file is not a
// broken config; the project's own override is still held to reaching a file.
// Not parallel: it swaps settings_file's set files for stand-in sets through withDetectedSetsForTest
// (withSetFiles), which every test that reads a set would see.
func TestSelectorValidationSkipsTheSetsOwnOverrides(test *testing.T) {
	withDetectedSetsForTest(test)
	directory := writeConfigs(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"overrides": [{"files": ["missing/**"], "rules": {"no-var": "warn"}}]}`,
		),
	})
	loaded, loadDetectedSetsError := LoadDetectedSets(
		filepath.Join(directory, "Cohere.ts"),
		"",
		"",
		nil,
		DetectedSets{},
	)
	if loadDetectedSetsError != nil {
		test.Fatal(loadDetectedSetsError)
	}
	validateSelectorsError := loaded.ValidateSelectors([]string{filepath.Join(directory, "index.ts")})
	if validateSelectorsError == nil ||
		strings.Contains(validateSelectorsError.Error(), "generated") ||
		!strings.Contains(validateSelectorsError.Error(), "missing/**") {
		test.Errorf("want only the project's own vacuous selector refused, got %v", validateSelectorsError)
	}
}
