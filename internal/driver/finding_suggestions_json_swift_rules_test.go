//go:build cohere_rules && darwin

// The real cohere-swift runs only on macOS, where it ships.

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/dispatch"
)

// The real cohere-swift, built from this checkout when its sources changed since the last build, which takes minutes,
// so -short leaves it out.
func TestASwiftSuggestionInJsonSplicesIntoTheFilesBytes(test *testing.T) {
	test.Parallel()
	if testing.Short() {
		test.Skip("runs the real cohere-swift, built from this checkout when its sources changed")
	}
	source := func(structure string) string {
		return "struct " + structure + " {\n    let name = \"café 👍\"\n\n" +
			"    func smallest(of values: [Int]) -> Int? {\n        values.sorted().first\n    }\n}\n"
	}
	repaired := func(structure string) string {
		return strings.Replace(source(structure), "values.sorted().first", "values.min()", 1)
	}
	root := resolvedTemporaryDirectory(test)
	writeTree(test, root, map[string]string{
		"Package.swift":            swiftNothingCheckedManifest,
		".gitignore":               ".cache/\n",
		"Sources/App/Marked.swift": byteOrderMark + source("Marked"),
		"Sources/App/Plain.swift":  source("Plain"),
	})
	fixture := &goReplayFixture{
		test: test, children: buildCohere(test), driverBinary: true, root: root,
		environment: []string{dispatch.SwiftBinaryOverrideVariable + "=" + builtSwiftBinary(test)},
	}
	requireSplicedAndReplayed(test, fixture, []splicedSuggestion{
		{file: "Marked.swift", rule: "cohere-swift/sorted-first-last", text: byteOrderMark + repaired("Marked")},
		{file: "Plain.swift", rule: "cohere-swift/sorted-first-last", text: repaired("Plain")},
	})
}
