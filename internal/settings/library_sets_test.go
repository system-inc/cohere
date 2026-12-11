package settings

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// A project whose settings name no `extends` and whose tsconfig reaches Structure loads as if it had written
// Structure's sets (#v0bpjbt): it is not zero config, its run says where the sets came from, and its sources carry
// the tsconfig the library was found through. With no settings file at all it is the same.
func TestARecognizedLibraryGivesAProjectItsSetsAsAWrittenExtendsWould(test *testing.T) {
	test.Parallel()
	for _, withSettingsFile := range []bool{true, false} {
		root := test.TempDir()
		files := map[string]string{
			"tsconfig.json": `{"compilerOptions": {"paths": {"@structure/*": ["./libraries/structure/*"]}}}`,
			"libraries/structure/source/services/network/NetworkService.ts": "export class NetworkService {}\n",
		}
		if withSettingsFile {
			// A departure from Structure's ruling, held to a reason as it would be under a written extends.
			files[settings_file.FileName] = "import type { CohereConfigurationInterface } from " +
				"'@system-inc/cohere/CohereConfiguration';\n\nexport default { departures: { 'no-debugger': " +
				"'The debugger is how this project is stepped through.' }, rules: { 'no-debugger': 'off' } } " +
				"satisfies CohereConfigurationInterface;\n"
		}
		for name, contents := range files {
			path := filepath.Join(root, filepath.FromSlash(name))
			if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
				test.Fatal(createDirectoryError)
			}
			if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
		settingsPath := filepath.Join(root, settings_file.FileName)

		zero, isZeroConfigurationError := IsZeroConfiguration(settingsPath)
		if isZeroConfigurationError != nil || zero {
			test.Fatalf("settings file %v: zero config reads %v, %v, want false: the library gave the sets",
				withSettingsFile, zero, isZeroConfigurationError)
		}
		loaded, loadError := Load(settingsPath)
		if loadError != nil {
			test.Fatalf("settings file %v: %v", withSettingsFile, loadError)
		}
		if !loaded.InOurTiers() {
			test.Errorf("settings file %v: a project on Structure is not in our tiers", withSettingsFile)
		}
		if !slices.Contains(loaded.Sources, filepath.Join(root, "tsconfig.json")) {
			test.Errorf("settings file %v: the tsconfig is not a source: %v", withSettingsFile, loaded.Sources)
		}
		line := loaded.SetsLine()
		want := "sets: extends cohere:react, cohere:next, cohere:tailwind, cohere:system-inc/structure, since "
		if !strings.HasPrefix(line, want) {
			test.Errorf("settings file %v: the sets line reads %q", withSettingsFile, line)
		}
		if withSettingsFile && loaded.Rules["no-debugger"].Severity != SeverityOff {
			test.Error("the project's own rules do not apply over the library's sets")
		}
		if loaded.Applied() != nil {
			test.Errorf("settings file %v: the house stack was applied as well", withSettingsFile)
		}
	}
}
