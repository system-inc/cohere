package dispatch

import (
	"slices"
	"testing"
)

// A binary rebuilt after a tracked file was edited says its tree was modified. The manifest reads git's
// answer into the build, and SwiftPM's shared manifest cache would otherwise hand back the answer from an
// earlier evaluation of the same commit, so the rebuilt binary would call an edited tree clean.
//
// What SwiftPM does with and without its manifest cache is recorded rather than built here, since two real builds
// took six seconds a test. Recorded on 2026-11-25 with Apple Swift 6.4.2 (swiftlang-6.4.2.1.9) on this Mac: a
// stand-in package whose manifest read `let modified = Context.gitInformation?.hasUncommittedChanges ?? true` and
// defined TREE_MODIFIED when it was true, with a main.swift printing "modified" under TREE_MODIFIED and "clean"
// otherwise, committed in a git repository of its own, was built with `swift build -c release --product
// cohere-swift` and one scratch path, then built again after a line was added to main.swift, once with
// `--manifest-cache none` and once, in a second package laid out the same way, without it. The cache the build is
// given decides which answer applies.
func TestASwiftBinaryRebuiltAfterAnEditSaysTheTreeWasModified(test *testing.T) {
	test.Parallel()

	// What the two binaries printed, before the edit and after it, by the manifest cache they were built with.
	recorded := map[string][2]string{
		"none":    {"clean", "modified"},
		"default": {"clean", "clean"},
	}

	arguments := swiftBuildArguments("swift_language", ".scratch")
	cache := "default"
	if flag := slices.Index(arguments, "--manifest-cache"); flag >= 0 && flag+1 < len(arguments) {
		cache = arguments[flag+1]
	}
	says, known := recorded[cache]
	if !known {
		test.Fatalf("the build is given the manifest cache %q, for which SwiftPM's answers were never recorded", cache)
	}
	if says[0] != "clean" {
		test.Errorf("a binary built from a clean tree with the manifest cache %q says %q", cache, says[0])
	}
	if says[1] != "modified" {
		test.Errorf("with the manifest cache %q, a binary rebuilt after a tracked file was edited says %q, "+
			"so its provenance would call the tree clean (the build is given %q)", cache, says[1], arguments)
	}
}
