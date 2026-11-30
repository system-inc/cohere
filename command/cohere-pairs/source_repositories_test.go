package main

import (
	"strings"
	"testing"
)

// Where the command runs in no checkout, as on a rented machine, every source the checkout would have given must be
// named, and the refusal names each flag at once.
func TestResolveSourcesNamesEveryFlagWithNoCheckout(test *testing.T) {
	test.Parallel()
	_, resolveError := resolveSources(commandLine{}, "")
	if resolveError == nil {
		test.Fatal("sources resolved with no checkout and no flags")
	}
	for _, flag := range []string{"--cohere-repository", "--typescript-repository", "--adamic-repository",
		"--loom-repository", "--corpora"} {
		if !strings.Contains(resolveError.Error(), flag) {
			test.Errorf("the refusal does not name %s: %v", flag, resolveError)
		}
	}
	resolved, flaggedError := resolveSources(commandLine{
		cohereRepository:     "/mirrors/cohere.git",
		typeScriptRepository: "/mirrors/typescript.git",
		corpora:              "/corpora",
	}, "")
	if flaggedError != nil {
		test.Fatal(flaggedError)
	}
	if want := (sourceRepositories{cohere: "/mirrors/cohere.git", typeScript: "/mirrors/typescript.git",
		adamic: "/corpora/adamic", loom: "/corpora/loom"}); resolved != want {
		test.Errorf("resolved %+v, want %+v", resolved, want)
	}
}

// With no checkout there is no `HEAD`, so the preflight refuses a measurement without --branch, naming the flag, and
// takes the one given as it is.
func TestBranchToMeasureIsRequiredWithNoCheckout(test *testing.T) {
	test.Parallel()
	if _, branchError := branchToMeasure(commandLine{}, ""); branchError == nil ||
		!strings.Contains(branchError.Error(), "--branch is required") {
		test.Errorf("no checkout and no --branch refused with %v, want one naming --branch", branchError)
	}
	if branch, branchError := branchToMeasure(commandLine{branch: "abc123"}, ""); branchError != nil ||
		branch != "abc123" {
		test.Errorf("--branch abc123 resolved to %q, %v", branch, branchError)
	}
}
