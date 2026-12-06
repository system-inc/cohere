package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A side is any commit a person measures, so its release driver is read from its own tree: cohere-release where the
// commit still has it, and steward's release verb after #dypwb4p folded it in.

func TestASideBeforeTheFoldStagesWithItsOwnCohereRelease(test *testing.T) {
	test.Parallel()

	source := test.TempDir()
	driver := filepath.Join(source, "command", "cohere-release")
	if makeDirectoryError := os.MkdirAll(driver, 0o755); makeDirectoryError != nil {
		test.Fatal(makeDirectoryError)
	}
	got := sideReleaseArguments(source, "0.2.0-measure.abc", "darwin/arm64", "/out")
	want := []string{"run", "./command/cohere-release", "--version", "0.2.0-measure.abc", "--only", "darwin/arm64",
		"--output", "/out"}
	if !slices.Equal(got, want) {
		test.Errorf("a side holding cohere-release is staged with %q, want %q", got, want)
	}
}

func TestASideAfterTheFoldStagesWithStewardsBuildStage(test *testing.T) {
	test.Parallel()

	got := sideReleaseArguments(test.TempDir(), "0.2.0-measure.abc", "linux/amd64", "/out")
	want := []string{"run", "./command/steward", "release", "--stage", "build", "--version", "0.2.0-measure.abc",
		"--only", "linux/amd64", "--output", "/out"}
	if !slices.Equal(got, want) {
		test.Errorf("a side without cohere-release is staged with %q, want %q", got, want)
	}
}

func TestASidesReleaseRunsWithoutTheRunnersStewardVariables(test *testing.T) {
	test.Parallel()

	got := sideBuildEnvironment([]string{"HOME=/home", "STEWARD_EVENT=Land", "STEWARD_BASE=abc", "GOFLAGS=-mod=mod",
		"PWD=/checkout"}, "/side")
	want := []string{"HOME=/home", "GOFLAGS=-buildvcs=false", "PWD=/side"}
	if !slices.Equal(got, want) {
		test.Errorf("a side's release runs with %q, want %q", got, want)
	}
}
