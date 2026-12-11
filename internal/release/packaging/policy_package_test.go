package release

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestDispatcherPackageShipsTheShoutingList builds the dispatcher package from this module and requires
// policy/Shouting.json in it, byte for byte the committed one, and named in the files npm publishes. A
// consumer that keeps a shouting check of its own reads the list from the install (#158ma2r), so a list
// left out of `files` would be staged here, dropped by `npm publish`, and missed only by that consumer.
func TestDispatcherPackageShipsTheShoutingList(test *testing.T) {
	test.Parallel()

	if !slices.Contains(ShippedPolicyFileNames, "Shouting.json") {
		test.Fatalf("the dispatcher ships the vocabularies %v, without Shouting.json", ShippedPolicyFileNames)
	}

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

	committed, readError := os.ReadFile(filepath.Join(module, PolicyDirectoryName, "Shouting.json"))
	if readError != nil {
		test.Fatal(readError)
	}
	shipped, readError := os.ReadFile(filepath.Join(staged.Directory, PolicyDirectoryName, "Shouting.json"))
	if readError != nil {
		test.Fatalf("the dispatcher package does not ship policy/Shouting.json: %v", readError)
	}
	if !bytes.Equal(shipped, committed) {
		test.Fatal("the dispatcher ships a policy/Shouting.json that differs from the committed one")
	}

	manifestBytes, readError := os.ReadFile(filepath.Join(staged.Directory, "package.json"))
	if readError != nil {
		test.Fatal(readError)
	}
	var manifest struct {
		Files []string `json:"files"`
	}
	if decodeError := json.Unmarshal(manifestBytes, &manifest); decodeError != nil {
		test.Fatal(decodeError)
	}
	if !slices.Contains(manifest.Files, PolicyDirectoryName+"/Shouting.json") {
		test.Fatalf("the dispatcher's files are %v, so npm publish would leave Shouting.json out", manifest.Files)
	}
	// Only the named vocabularies: policy/ also holds Go sources and other lists that aren't shipped.
	if slices.Contains(manifest.Files, PolicyDirectoryName+"/") {
		test.Fatalf("the dispatcher's files are %v, which would ship all of policy/", manifest.Files)
	}
}

// TestDispatcherPackageRefusesAShoutingListThatAllowsNothing holds each way the copy could ship a list a
// consumer would read as allowing nothing: the file absent, empty, or not JSON.
func TestDispatcherPackageRefusesAShoutingListThatAllowsNothing(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name     string
		contents *string
		says     string
	}{
		{"absent", nil, "reading the vocabulary"},
		{"an empty object", new("{}"), "is not a JSON object"},
		{"not JSON", new("{\"allowed\":"), "is not a JSON object"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			module := test.TempDir()
			for _, name := range SettingsSchemaFileNames {
				writeFile(test, filepath.Join(module, SchemaDirectoryName, name), `{"type":"object"}`)
			}
			if testCase.contents != nil {
				writeFile(test, filepath.Join(module, PolicyDirectoryName, "Shouting.json"), *testCase.contents)
			}

			_, buildDispatcherPackageError := buildDispatcherPackage(
				Options{ModuleDirectory: module, OutputDirectory: test.TempDir(), Version: "1.0.0"},
				placeholderChecksums,
			)
			if buildDispatcherPackageError == nil {
				test.Fatal("the dispatcher was staged with a shouting list that allows nothing")
			}
			if !strings.Contains(buildDispatcherPackageError.Error(), testCase.says) {
				test.Fatalf("refused, but without saying %q: %v", testCase.says, buildDispatcherPackageError)
			}
		})
	}
}
