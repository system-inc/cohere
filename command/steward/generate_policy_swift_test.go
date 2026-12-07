package main

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/policy"
)

// TestThePolicySwiftGeneratorOwnsWhatSwiftFilesMakes holds the generator's Owns to the files policy.SwiftFiles makes,
// which its program writes, so a source SwiftFiles starts making is owned, and so checked, rather than written unseen.
func TestThePolicySwiftGeneratorOwnsWhatSwiftFilesMakes(test *testing.T) {
	test.Parallel()
	files, swiftFilesError := policy.SwiftFiles()
	if swiftFilesError != nil {
		test.Fatal(swiftFilesError)
	}
	made := make([]string, len(files))
	for index, file := range files {
		made[index] = file.Path
	}
	slices.Sort(made)
	if owned := slices.Sorted(slices.Values(policySwiftGenerator.Owns)); !slices.Equal(owned, made) {
		test.Errorf("policy_swift owns %q, and its program writes %q", owned, made)
	}
}
