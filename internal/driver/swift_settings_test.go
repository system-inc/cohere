package driver

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// cohereTsHolding is a Cohere.ts holding object as its settings.
func cohereTsHolding(object string) string {
	return "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default " + object + " satisfies CohereConfigurationInterface;\n"
}

// A Swift project's settings are read by the driver and handed over: the root's Cohere.ts as JSON, its source and
// each name the settings file may have, so cohere-swift neither finds nor parses the file itself.
func TestSwiftIsHandedItsProjectsSettings(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	cacheDirectory := filepath.Join(test.TempDir(), "cache")
	settingsPath := filepath.Join(root, "Cohere.ts")
	writeError := os.WriteFile(settingsPath, []byte(cohereTsHolding(
		"{ swift: { rules: { 'line-length': 'off' } } }")), 0o644)
	if writeError != nil {
		test.Fatal(writeError)
	}
	arguments, argumentsError := swiftSettingsArguments(cacheDirectory, projectLocation{
		Root:               root,
		LintConfigFileName: settingsPath,
	})
	if argumentsError != nil {
		test.Fatal(argumentsError)
	}
	jsonPath := filepath.Join(cacheDirectory, swiftSettingsFileName)
	want := []string{
		"--settings-candidate", filepath.Join(root, "Cohere.ts"),
		"--settings-candidate", filepath.Join(root, "Cohere.jsonc"),
		"--settings-source", settingsPath,
		"--settings-json", jsonPath,
	}
	if !slices.Equal(arguments, want) {
		test.Errorf("handed %q, want %q", arguments, want)
	}
	handed, readError := os.ReadFile(jsonPath)
	if readError != nil {
		test.Fatal(readError)
	}
	if want := `{"swift":{"rules":{"line-length":"off"}}}`; string(handed) != want {
		test.Errorf("handed the settings %s, want %s", handed, want)
	}

	// Handed again with nothing changed, the file is left as it was, so nothing walking the cache sees it move.
	past := time.Now().Add(-time.Hour)
	if timesError := os.Chtimes(jsonPath, past, past); timesError != nil {
		test.Fatal(timesError)
	}
	if _, againError := swiftSettingsArguments(cacheDirectory, projectLocation{
		Root:               root,
		LintConfigFileName: settingsPath,
	}); againError != nil {
		test.Fatal(againError)
	}
	information, statError := os.Stat(jsonPath)
	if statError != nil {
		test.Fatal(statError)
	}
	if !information.ModTime().Equal(past) {
		test.Errorf("the handed settings were rewritten with the same bytes")
	}
}

// A project with no settings file hands its candidates alone, so cohere-swift's note names the first, the file to
// write; one named by flag hands no candidates, and when it is missing the run is refused, since a file
// asked for by name is never replaced by the defaults.
func TestSwiftIsHandedNoSettingsWhereThereAreNone(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	cacheDirectory := test.TempDir()
	arguments, argumentsError := swiftSettingsArguments(cacheDirectory, projectLocation{
		Root:               root,
		LintConfigFileName: filepath.Join(root, "Cohere.ts"),
	})
	if argumentsError != nil {
		test.Fatal(argumentsError)
	}
	// No file, so no source: cohere-swift takes the source and its settings together or not at all.
	want := []string{
		"--settings-candidate", filepath.Join(root, "Cohere.ts"),
		"--settings-candidate", filepath.Join(root, "Cohere.jsonc"),
	}
	if !slices.Equal(arguments, want) {
		test.Errorf("handed %q, want %q", arguments, want)
	}

	named := filepath.Join(root, "elsewhere", "Local.jsonc")
	_, refusal := swiftSettingsArguments(cacheDirectory, projectLocation{
		Root:                    root,
		LintConfigFileName:      named,
		LintConfigFileNameGiven: true,
	})
	if refusal == nil ||
		!strings.Contains(refusal.Error(), "a config named by flag is never replaced by the defaults") {
		test.Errorf("a missing file named by flag gave %v, want a refusal", refusal)
	}
}

// A settings file that doesn't read refuses the run in the reader's words, naming the file, before cohere-swift
// starts: a Swift project is held to the settings file as every other language is.
func TestSwiftIsNeverHandedSettingsThatDoNotRead(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	settingsPath := filepath.Join(root, "Cohere.ts")
	if writeError := os.WriteFile(settingsPath, []byte(cohereTsHolding("{ swift: rules }")), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	_, refusal := swiftSettingsArguments(test.TempDir(), projectLocation{Root: root, LintConfigFileName: settingsPath})
	want := "reading lint config " + settingsPath + ": line 3, column 25: an identifier: cohere reads its settings " +
		"without running them, so write the value itself"
	if refusal == nil || refusal.Error() != want {
		test.Errorf("got %v, want %q", refusal, want)
	}
}

// A Swift package below its repository's root is handed the settings at the repository's root, the one file that
// governs it (#r1wsj43): their source, their JSON, and the names a settings file there may have, which its inputs
// record watches, never a file beside its Package.swift.
func TestASwiftPackageBelowItsRepositorysRootIsHandedTheRootsSettings(test *testing.T) {
	test.Parallel()
	repository := writeSettingsRepository(test, `{"swift":{"rules":{"line-length":"off"}}}`, map[string]string{
		"swift_language/Package.swift": discoveryPackage,
	})
	location, locateProjectError := locateProject(locationRequest{
		WorkingDirectory:      filepath.Join(repository, "swift_language"),
		ConfigurationFileName: projectMarker,
		LintConfigFileName:    "Cohere.ts",
	})
	if locateProjectError != nil {
		test.Fatal(locateProjectError)
	}
	cacheDirectory := test.TempDir()
	arguments, argumentsError := swiftSettingsArguments(cacheDirectory, location)
	if argumentsError != nil {
		test.Fatal(argumentsError)
	}
	want := []string{
		"--settings-candidate", filepath.Join(repository, "Cohere.ts"),
		"--settings-candidate", filepath.Join(repository, "Cohere.jsonc"),
		"--settings-source", filepath.Join(repository, "Cohere.ts"),
		"--settings-json", filepath.Join(cacheDirectory, swiftSettingsFileName),
	}
	if !slices.Equal(arguments, want) {
		test.Errorf("handed %q, want %q", arguments, want)
	}
}
