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

		zero, isZeroConfigurationError := IsZeroConfiguration(settingsPath, "", "")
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
			test.Errorf("settings file %v: the detected sets were applied as well", withSettingsFile)
		}
	}
}

// writeProject writes each file below root, by its slash path.
func writeProject(test *testing.T, root string, files map[string]string) {
	test.Helper()
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// cohereTs is a Cohere.ts holding object as its settings.
func cohereTs(object string) string {
	return "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default " + object + " satisfies CohereConfigurationInterface;\n"
}

// A project whose own file's `extends` names only files, as api's would with its sets left out, and whose tsconfig
// reaches nexus is not zero config: it loads exactly as the same file with Base's set written before the file would,
// so the file's override turning a rule off for Base's own paths wins over the set's ruling. With the tsconfig
// reaching nothing, the same file keeps the detected sets.
func TestAnExtendsNamingOnlyFilesTakesTheLibrarysSetsBeneathThem(test *testing.T) {
	test.Parallel()
	for _, reachesNexus := range []bool{true, false} {
		root := test.TempDir()
		paths := `{}`
		if reachesNexus {
			paths = `{"@nexus/*": ["./libraries/nexus/*"]}`
		}
		capabilityPath := "libraries/nexus/source/capabilities/Capability.ts"
		writeProject(test, root, map[string]string{
			"tsconfig.json":        `{"compilerOptions": {"paths": ` + paths + `}}`,
			capabilityPath:         "export function defineCapability(): void {}\n",
			settings_file.FileName: cohereTs("{ extends: ['./libraries/base/Cohere.ts'] }"),
			"Written.ts": cohereTs(
				"{ extends: ['cohere:system-inc/base', './libraries/base/Cohere.ts'] }",
			),
			"libraries/base/Cohere.ts": cohereTs("{ overrides: [{ files: ['libraries/base/**'], reason: 'Base " +
				"is stepped through with the debugger.', rules: { 'no-debugger': 'off' } }] }"),
		})
		settingsPath := filepath.Join(root, settings_file.FileName)

		zero, isZeroConfigurationError := IsZeroConfiguration(settingsPath, "", "")
		if isZeroConfigurationError != nil {
			test.Fatalf("reaches nexus %v: %v", reachesNexus, isZeroConfigurationError)
		}
		if zero == reachesNexus {
			test.Fatalf("reaches nexus %v: zero config reads %v", reachesNexus, zero)
		}
		if !reachesNexus {
			continue
		}
		loaded, loadError := Load(settingsPath)
		if loadError != nil {
			test.Fatal(loadError)
		}
		written, writtenLoadError := Load(filepath.Join(root, "Written.ts"))
		if writtenLoadError != nil {
			test.Fatal(writtenLoadError)
		}
		if !loaded.InOurTiers() {
			test.Error("a project on nexus extending only files is not in our tiers")
		}
		for _, file := range []string{"libraries/base/source/Base.ts", "source/Project.ts"} {
			path := filepath.Join(root, filepath.FromSlash(file))
			enabled := loaded.Resolve(path).Enabled("no-debugger")
			if enabled != written.Resolve(path).Enabled("no-debugger") {
				test.Errorf("%s: no-debugger reads %v, not as the written sets and file give it", file, enabled)
			}
			if wantEnabled := file == "source/Project.ts"; enabled != wantEnabled {
				test.Errorf("%s: no-debugger enabled %v, want %v: Base's set is on, the file's override is off",
					file, enabled, wantEnabled)
			}
		}
		if loadedKeys, writtenKeys := slices.Sorted(slices.Values(loaded.RuleKeys())),
			slices.Sorted(slices.Values(written.RuleKeys())); !slices.Equal(loadedKeys, writtenKeys) {
			test.Errorf("the rules read %v, want those of the written sets and file, %v", loadedKeys, writtenKeys)
		}
		line := loaded.SetsLine()
		want := "sets: extends cohere:system-inc/base, ./libraries/base/Cohere.ts, since @nexus resolves " +
			"defineCapability (" + capabilityPath + ") and Cohere.ts names only files"
		if line != want {
			test.Errorf("the sets line reads %q, want %q", line, want)
		}
	}
}

// Base's own repository, whose Cohere.ts holds only overrides and keeps no tsconfig, loads as the same file with Base's
// set written in `extends` would (#c8hbhd2): it is not zero config, it is in our tiers, and its override turning a rule
// off for the api layer applies over the set, which keeps the rule on everywhere else.
func TestBasesOverridesOnlyCohereTsLoadsOverBasesSet(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	overrides := "overrides: [{ files: ['source/api/**'], reason: 'The api layer is stepped through with the " +
		"debugger.', rules: { 'no-debugger': 'off' } }]"
	writeProject(test, root, map[string]string{
		"source/foundation/module/BaseModule.ts": "export class BaseModule {}\n",
		"source/api/Api.ts":                      "export const api = 1;\n",
		"source/modules/Modules.ts":              "export const modules = 1;\n",
		settings_file.FileName:                   cohereTs("{ " + overrides + " }"),
		"Written.ts": cohereTs(
			"{ extends: ['cohere:system-inc/base-library'], " + overrides + " }",
		),
	})
	settingsPath := filepath.Join(root, settings_file.FileName)
	zero, isZeroConfigurationError := IsZeroConfiguration(settingsPath, "", "")
	if isZeroConfigurationError != nil || zero {
		test.Fatalf("zero config reads %v, %v, want false: Base's tree gave the set", zero, isZeroConfigurationError)
	}
	loaded, loadError := Load(settingsPath)
	if loadError != nil {
		test.Fatal(loadError)
	}
	written, writtenLoadError := Load(filepath.Join(root, "Written.ts"))
	if writtenLoadError != nil {
		test.Fatal(writtenLoadError)
	}
	if !loaded.InOurTiers() {
		test.Error("Base's own repository is not in our tiers")
	}
	for _, file := range []string{"source/api/Api.ts", "source/modules/Modules.ts"} {
		path := filepath.Join(root, filepath.FromSlash(file))
		enabled := loaded.Resolve(path).Enabled("no-debugger")
		if enabled != written.Resolve(path).Enabled("no-debugger") {
			test.Errorf("%s: no-debugger reads %v, not as the written set and overrides give it", file, enabled)
		}
		if wantEnabled := file != "source/api/Api.ts"; enabled != wantEnabled {
			test.Errorf("%s: no-debugger enabled %v, want %v: the set has it on, the override off", file, enabled,
				wantEnabled)
		}
	}
	want := "sets: extends cohere:system-inc/base-library, since source/foundation/module/BaseModule.ts exports " +
		"BaseModule and source/api and source/modules are directories, and Cohere.ts names none"
	if line := loaded.SetsLine(); line != want {
		test.Errorf("the sets line reads %q, want %q", line, want)
	}
}
