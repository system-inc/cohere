package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// TestVersionRangeAdmitsExactlyWhatNpmWould pins each form against the versions on either side of its
// edges. Every row names a version that a nearby wrong reading would decide the other way.
func TestVersionRangeAdmitsExactlyWhatNpmWould(test *testing.T) {
	test.Parallel()
	cases := []struct {
		versionRange string
		admitted     []string
		refused      []string
	}{
		{"^1.0.0", []string{"1.0.0", "1.9.3", "1.0.1"}, []string{"0.9.9", "2.0.0", "2.0.0-beta.1", "1.1.0-beta.1"}},
		// Below 1.0.0 a caret holds the leftmost nonzero part, so it stops at the next minor or patch.
		{"^0.3.1", []string{"0.3.1", "0.3.9"}, []string{"0.4.0", "0.3.0", "1.0.0"}},
		{"^0.0.3", []string{"0.0.3"}, []string{"0.0.4", "0.1.0"}},
		{"~1.4.2", []string{"1.4.2", "1.4.9"}, []string{"1.4.1", "1.5.0"}},
		{">=1.2.0 <2.0.0", []string{"1.2.0", "1.99.0"}, []string{"1.1.9", "2.0.0"}},
		{">1.2.0 <=1.3.0", []string{"1.2.1", "1.3.0"}, []string{"1.2.0", "1.3.1"}},
		{"1.3.0 || 1.4.0", []string{"1.3.0", "1.4.0"}, []string{"1.3.1", "1.5.0"}},
		{"=1.3.0", []string{"1.3.0", "1.3.0+build.7"}, []string{"1.3.1"}},
		// A prerelease is admitted only where a comparator names its own major, minor and patch.
		{
			">=1.1.0-beta.0 <2.0.0",
			[]string{"1.1.0-beta.1", "1.1.0", "1.5.0"},
			[]string{"1.2.0-beta.1", "1.1.0-alpha.9"},
		},
		{"1.0.0-rc.1", []string{"1.0.0-rc.1"}, []string{"1.0.0-rc.2", "1.0.0"}},
	}
	for _, testCase := range cases {
		parsed, parseVersionRangeError := ParseVersionRange(testCase.versionRange)
		if parseVersionRangeError != nil {
			test.Fatalf("%q: %v", testCase.versionRange, parseVersionRangeError)
		}
		for _, version := range testCase.admitted {
			if admitted, admitsError := parsed.Admits(version); admitsError != nil || !admitted {
				test.Errorf("%q should admit %s (got %v, %v)", testCase.versionRange, version, admitted, admitsError)
			}
		}
		for _, version := range testCase.refused {
			if admitted, admitsError := parsed.Admits(version); admitsError != nil || admitted {
				test.Errorf("%q should refuse %s (got %v, %v)", testCase.versionRange, version, admitted, admitsError)
			}
		}
	}
}

// TestVersionPrecedenceIsSemverOrder holds the comparison to semver.org's own example list, in both
// directions, so a comparison that only ever answered "less" or "equal" fails.
func TestVersionPrecedenceIsSemverOrder(test *testing.T) {
	test.Parallel()
	ordered := []string{
		"1.0.0-alpha",
		"1.0.0-alpha.1",
		"1.0.0-alpha.beta",
		"1.0.0-beta",
		"1.0.0-beta.2",
		"1.0.0-beta.11",
		"1.0.0-rc.1",
		"1.0.0",
		"1.0.1",
		"1.1.0",
		"2.0.0",
	}
	for index := 0; index+1 < len(ordered); index++ {
		lower, lowerError := parseSemanticVersion(ordered[index])
		if lowerError != nil {
			test.Fatalf("%s does not parse: %v", ordered[index], lowerError)
		}
		higher, higherError := parseSemanticVersion(ordered[index+1])
		if higherError != nil {
			test.Fatalf("%s does not parse: %v", ordered[index+1], higherError)
		}
		if compareVersions(lower, higher) != -1 || compareVersions(higher, lower) != 1 {
			test.Errorf("%s should sort below %s", ordered[index], ordered[index+1])
		}
		if compareVersions(lower, lower) != 0 {
			test.Errorf("%s should equal itself", ordered[index])
		}
	}
}

func TestVersionRangeRefusesWhatItCannotReadExactly(test *testing.T) {
	test.Parallel()
	for _, text := range []string{
		"",
		"  ",
		"1.x",
		"*",
		"1.0",
		"1.0.0 - 2.0.0",
		"01.0.0",
		"^1.0",
		"||",
		"^1.0.0 ||",
		"1.0.0-",
		"latest",
	} {
		if _, parseVersionRangeError := ParseVersionRange(text); parseVersionRangeError == nil {
			test.Errorf("%q should be refused", text)
		}
	}
}

func writeSettingsFiles(test *testing.T, files map[string]string) string {
	test.Helper()
	directory := test.TempDir()
	for name, contents := range files {
		if writeError := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return filepath.Join(directory, "Cohere.ts")
}

func TestOnlyTheProjectsOwnFilePinsCohere(test *testing.T) {
	test.Parallel()
	// The baseline: the project's own pin is read.
	loaded, loadError := Load(
		writeSettingsFiles(test, map[string]string{
			"Cohere.ts": settings_fixture.CohereTypeScript(`{"cohere": "^1.0.0"}`),
		}),
	)
	if loadError != nil {
		test.Fatal(loadError)
	}
	if loaded.CohereVersion == nil || loaded.CohereVersion.Text != "^1.0.0" {
		test.Fatalf("the project's pin was not read: %+v", loaded.CohereVersion)
	}

	unpinned, loadError := Load(writeSettingsFiles(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules": {}}`),
	}))
	if loadError != nil {
		test.Fatal(loadError)
	}
	if unpinned.CohereVersion != nil {
		test.Fatalf("a file with no pin read as pinned: %+v", unpinned.CohereVersion)
	}

	_, loadError = Load(writeSettingsFiles(test, map[string]string{
		"Base.json": `{"cohere": "^1.0.0"}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "./Base.json"}`),
	}))
	if loadError == nil || !strings.Contains(loadError.Error(), "only the project's own file may pin") {
		test.Fatalf("a pin in an extended file should be refused, got %v", loadError)
	}

	_, loadError = Load(writeSettingsFiles(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"cohere": "1.x"}`),
	}))
	if loadError == nil || !strings.Contains(loadError.Error(), "Cohere.ts") {
		test.Fatalf("a malformed pin should be refused naming the file, got %v", loadError)
	}
}

// Not parallel: it swaps the package's releaseVersion function to stand in for published releases, which
// every test loading a config that pins cohere would see.
func TestAPublishedReleaseOutsideThePinRefusesNamingBothVersions(test *testing.T) {
	original := releaseVersion
	test.Cleanup(func() { releaseVersion = original })
	path := writeSettingsFiles(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"cohere": "^1.0.0"}`),
	})

	// The baseline: a release inside the range loads.
	releaseVersion = func() string { return "1.4.0" }
	if _, loadError := Load(path); loadError != nil {
		test.Fatalf("1.4.0 is inside ^1.0.0 and should load: %v", loadError)
	}

	releaseVersion = func() string { return "2.0.0" }
	_, loadError := Load(path)
	if loadError == nil ||
		!strings.Contains(loadError.Error(), "^1.0.0") ||
		!strings.Contains(loadError.Error(), "cohere 2.0.0") {
		test.Fatalf("2.0.0 is outside ^1.0.0 and should refuse naming both, got %v", loadError)
	}

	// A local build names no release, so the pin cannot judge it.
	releaseVersion = func() string { return "dev" }
	if _, loadError := Load(path); loadError != nil {
		test.Fatalf("a dev build should not be held to the pin: %v", loadError)
	}
}

// A nested repository's own pin never refuses its load, where the run's own does (#r1wsj43, S6): a root run judges
// every repository of its program with one binary, so LoadNestedFor and LoadNestedDetectedSets keep the pin on the
// configuration for the footer to name, while LoadFor and LoadDetectedSets, which load the run's own file, refuse it as
// they always did.
//
// Not parallel: it swaps releaseVersion, as the test above does, which every test loading a pinning config would see.
func TestANestedRepositorysUnmetPinLoadsWhereTheRunsOwnRefuses(test *testing.T) {
	original := releaseVersion
	test.Cleanup(func() { releaseVersion = original })
	releaseVersion = func() string { return "2.0.0" }
	path := writeSettingsFiles(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"cohere": "^1.0.0"}`),
	})

	if _, loadError := LoadFor(
		path,
		"",
		"",
		nil,
	); loadError == nil || !strings.Contains(loadError.Error(), "cohere 2.0.0") {
		test.Errorf("LoadFor of the run's own file loaded under a pin 2.0.0 does not meet: %v", loadError)
	}
	if _, loadError := LoadDetectedSets(path, "", "", nil, DetectedSets{}); loadError == nil {
		test.Error("LoadDetectedSets of the run's own file loaded under a pin 2.0.0 does not meet")
	}
	nested, nestedError := LoadNestedFor(path, "", "", nil)
	if nestedError != nil || nested.CohereVersion == nil || nested.CohereVersion.Text != "^1.0.0" {
		test.Errorf("LoadNestedFor gave %+v (%v), want the configuration with its pin ^1.0.0 kept", nested, nestedError)
	}
	nestedDetected, nestedDetectedError := LoadNestedDetectedSets(path, "", "", nil, DetectedSets{})
	if nestedDetectedError != nil ||
		nestedDetected.CohereVersion == nil ||
		nestedDetected.CohereVersion.Text != "^1.0.0" {
		test.Errorf(
			"LoadNestedDetectedSets gave %v, want the configuration with its pin ^1.0.0 kept",
			nestedDetectedError,
		)
	}
}
