package dispatch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// recordedSwiftVersionOutput is what `swift --version` printed on standard output, recorded by running it once on an
// arm64 Mac with Swift 6.4.2, Nov 29 2026. The driver's own line, `swift-driver version: 1.168.6`, went to standard
// error, which SwiftVersionOutput does not read. That run left a TemporaryDirectory.XXXXXX holding a
// `.keep-directory` in the `TMPDIR` it was handed, which the stand-in below does as well.
const recordedSwiftVersionOutput = "Apple Swift version 6.4.2 (swiftlang-6.4.2.1.9 clang-2100.4.1.1)\n" +
	"Target: arm64-apple-macosx27.2.0\n"

// playSwiftVersion is the stand-in swift's whole life: asked its version, it leaves a folder in its `TMPDIR` the way
// the driver does, prints the recorded answer, and returns code.
func playSwiftVersion(arguments []string, code int) int {
	if len(arguments) != 1 || arguments[0] != "--version" {
		// Ignored: standard error is the last place left to say it, and the exit code says it again.
		fmt.Fprintf(os.Stderr, "the stand-in swift answers only --version, and was asked %q\n", arguments)
		return 2
	}
	left := filepath.Join(os.Getenv("TMPDIR"), "TemporaryDirectory.probe")
	if createError := os.MkdirAll(left, 0o700); createError != nil {
		// Ignored: standard error is the last place left to say it, and the exit code says it again.
		fmt.Fprintln(os.Stderr, createError)
		return 2
	}
	if writeError := os.WriteFile(filepath.Join(left, ".keep-directory"), nil, 0o644); writeError != nil {
		// Ignored: standard error is the last place left to say it, and the exit code says it again.
		fmt.Fprintln(os.Stderr, writeError)
		return 2
	}
	if _, writeError := os.Stdout.WriteString(recordedSwiftVersionOutput); writeError != nil {
		return 2
	}
	return code
}

// Asking Swift its version leaves nothing in the caller's `TMPDIR`, whether swift answers or fails, though the swift
// it runs leaves a folder in whatever `TMPDIR` it is handed (#w2j5hag). The swift is this test binary, reached through
// a link named swift on a `PATH` holding nothing else, so no real toolchain is run. The `TMPDIR` SwiftVersionOutput
// makes for swift is made inside the caller's, so the same empty folder also shows it was removed.
//
// Not parallel: it puts the stand-in swift on `PATH`, sets this process's `TMPDIR` and names the child's role, with
// test.Setenv.
func TestAskingSwiftItsVersionLeavesNothingInTheCallersTemporaryDirectory(test *testing.T) {
	for _, row := range []struct {
		name   string
		role   string
		failed bool
	}{
		{name: "swift answers", role: "swift"},
		{name: "swift fails", role: "failing-swift", failed: true},
	} {
		// Not parallel: it sets this process's `PATH`, `TMPDIR` and the child's role, with test.Setenv.
		test.Run(row.name, func(test *testing.T) {
			executable, executableError := os.Executable()
			if executableError != nil {
				test.Fatal(executableError)
			}
			// Both made before `TMPDIR` is set below, so neither lands in the folder the test holds empty.
			tools := test.TempDir()
			caller := test.TempDir()
			swift := filepath.Join(tools, "swift"+executableSuffix)
			if symlinkError := os.Symlink(executable, swift); symlinkError != nil {
				test.Fatal(symlinkError)
			}
			test.Setenv("PATH", tools)
			test.Setenv("TMPDIR", caller)
			test.Setenv(testChildVariable, row.role)

			output, swiftVersionOutputError := SwiftVersionOutput(Run{})

			if row.failed {
				if swiftVersionOutputError == nil {
					test.Fatalf("a swift that exited 1 was read as an answer: %q", output)
				}
			} else {
				if swiftVersionOutputError != nil {
					test.Fatal(swiftVersionOutputError)
				}
				if output != recordedSwiftVersionOutput {
					test.Errorf("SwiftVersionOutput returned %q, and swift printed %q", output,
						recordedSwiftVersionOutput)
				}
			}
			entries, readDirectoryError := os.ReadDir(caller)
			if readDirectoryError != nil {
				test.Fatal(readDirectoryError)
			}
			left := []string{}
			for _, entry := range entries {
				left = append(left, entry.Name())
			}
			if len(left) != 0 {
				test.Errorf("`swift --version` left %s in the caller's TMPDIR %s", strings.Join(left, ", "), caller)
			}
		})
	}
}

// Asking Swift its version asks the swift the run's own environment names, with the run's own environment: the run's
// `PATH` holds a swift that answers and the process's holds one that fails, each told its role by the variable of the
// environment it is started with, so a swift looked up or started on the process's fails the test.
//
// Not parallel: it sets this process's `PATH` and the child's role, with test.Setenv.
func TestAskingSwiftItsVersionAsksTheSwiftTheRunsEnvironmentNames(test *testing.T) {
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	runTools, processTools := test.TempDir(), test.TempDir()
	for _, tools := range []string{runTools, processTools} {
		if symlinkError := os.Symlink(executable, filepath.Join(tools, "swift"+executableSuffix)); symlinkError != nil {
			test.Fatal(symlinkError)
		}
	}
	test.Setenv("PATH", processTools)
	test.Setenv(testChildVariable, "failing-swift")
	run := Run{Environment: []string{"PATH=" + runTools, testChildVariable + "=swift"}}

	output, swiftVersionOutputError := SwiftVersionOutput(run)

	if swiftVersionOutputError != nil {
		test.Fatalf("the run's swift was not the one asked: %v", swiftVersionOutputError)
	}
	if output != recordedSwiftVersionOutput {
		test.Errorf(
			"SwiftVersionOutput returned %q, and the run's swift printed %q",
			output,
			recordedSwiftVersionOutput,
		)
	}
}
