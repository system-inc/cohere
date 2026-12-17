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

// shippedVocabularies are the vocabularies a consumer reads from the install, each by name, so a list
// dropped from ShippedPolicyFileNames fails here rather than in the consumer whose check reads it.
var shippedVocabularies = []string{"Shouting.json", "Abbreviations.json", "KeywordTerms.json"}

// TestDispatcherPackageShipsTheVocabularies builds the dispatcher package from this module and requires each
// shipped vocabulary in it, byte for byte the committed one, and named in the files npm publishes. A consumer
// that keeps a check of its own reads the list from the install (#158ma2r, #qmjvt3a), so a list left out of
// `files` would be staged here, dropped by `npm publish`, and missed only by that consumer.
func TestDispatcherPackageShipsTheVocabularies(test *testing.T) {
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
	// Only the named vocabularies: policy/ also holds Go sources and other lists that aren't shipped.
	if slices.Contains(manifest.Files, PolicyDirectoryName+"/") {
		test.Fatalf("the dispatcher's files are %v, which would ship all of policy/", manifest.Files)
	}

	for _, name := range shippedVocabularies {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			if !slices.Contains(ShippedPolicyFileNames, name) {
				test.Fatalf("the dispatcher ships the vocabularies %v, without %s", ShippedPolicyFileNames, name)
			}
			committed, readError := os.ReadFile(filepath.Join(module, PolicyDirectoryName, name))
			if readError != nil {
				test.Fatal(readError)
			}
			shipped, readError := os.ReadFile(filepath.Join(staged.Directory, PolicyDirectoryName, name))
			if readError != nil {
				test.Fatalf("the dispatcher package does not ship policy/%s: %v", name, readError)
			}
			if !bytes.Equal(shipped, committed) {
				test.Fatalf("the dispatcher ships a policy/%s that differs from the committed one", name)
			}
			if !slices.Contains(manifest.Files, PolicyDirectoryName+"/"+name) {
				test.Fatalf("the dispatcher's files are %v, so npm publish would leave %s out", manifest.Files, name)
			}
		})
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
			// Every other shipped vocabulary is written whole, so only Shouting.json's fault can refuse.
			for _, name := range ShippedPolicyFileNames {
				if name != "Shouting.json" {
					writeFile(test, filepath.Join(module, PolicyDirectoryName, name), "{\"about\": \"x\"}")
				}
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
