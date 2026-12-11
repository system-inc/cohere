package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDispatcherPackageRefusesAConfigurationTypeThatIsntThere holds each way the copy could ship a type every
// consumer's import would miss: the file absent, or declaring no CohereConfigurationInterface.
func TestDispatcherPackageRefusesAConfigurationTypeThatIsntThere(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name     string
		contents *string
		says     string
	}{
		{"absent", nil, "reading the configuration type"},
		{"empty", new(""), "declares no CohereConfigurationInterface"},
		{"another type", new("export interface SomethingElse {}\n"), "declares no CohereConfigurationInterface"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			module := test.TempDir()
			for _, name := range SettingsSchemaFileNames {
				writeFile(test, filepath.Join(module, SchemaDirectoryName, name), `{"type":"object"}`)
			}
			for _, name := range ShippedPolicyFileNames {
				writeFile(test, filepath.Join(module, PolicyDirectoryName, name), `{"allowed":{}}`)
			}
			if testCase.contents != nil {
				writeFile(test, filepath.Join(module, SchemaDirectoryName, CohereConfigurationTypesFileName),
					*testCase.contents)
			}

			_, buildDispatcherPackageError := buildDispatcherPackage(
				Options{ModuleDirectory: module, OutputDirectory: test.TempDir(), Version: "1.0.0"},
				placeholderChecksums,
			)
			if buildDispatcherPackageError == nil {
				test.Fatal("the dispatcher was staged with no configuration type for Cohere.ts to import")
			}
			if !strings.Contains(buildDispatcherPackageError.Error(), testCase.says) {
				test.Fatalf("refused, but without saying %q: %v", testCase.says, buildDispatcherPackageError)
			}
		})
	}
}

// TestDispatcherPackageShipsTheConfigurationTypeAsCommitted requires the staged declaration file byte for
// byte the committed one, and named in the files npm publishes.
func TestDispatcherPackageShipsTheConfigurationTypeAsCommitted(test *testing.T) {
	test.Parallel()

	module, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	staged, buildDispatcherPackageError := buildDispatcherPackage(
		Options{ModuleDirectory: module, OutputDirectory: test.TempDir(), Version: "1.0.0"},
		placeholderChecksums,
	)
	if buildDispatcherPackageError != nil {
		test.Fatal(buildDispatcherPackageError)
	}
	committed, readError := os.ReadFile(filepath.Join(module, SchemaDirectoryName, CohereConfigurationTypesFileName))
	if readError != nil {
		test.Fatal(readError)
	}
	shipped, readError := os.ReadFile(filepath.Join(staged.Directory, CohereConfigurationTypesFileName))
	if readError != nil {
		test.Fatalf("the dispatcher package does not ship %s: %v", CohereConfigurationTypesFileName, readError)
	}
	if string(shipped) != string(committed) {
		test.Fatalf("the dispatcher ships a %s that differs from the committed one", CohereConfigurationTypesFileName)
	}
	manifest, readError := os.ReadFile(filepath.Join(staged.Directory, "package.json"))
	if readError != nil {
		test.Fatal(readError)
	}
	if !strings.Contains(string(manifest), `"`+CohereConfigurationTypesFileName+`"`) {
		test.Fatalf("the dispatcher's manifest names no %s, so npm publish would leave it out:\n%s",
			CohereConfigurationTypesFileName, manifest)
	}
}
