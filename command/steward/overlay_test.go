package main

import (
	"slices"
	"testing"
)

// An -overlay on a test run's command line, in every spelling, reaches go test as `GOFLAGS=-overlay=<absolute
// path>` joined to the caller's `GOFLAGS`, and never as a flag, which builds the test binary and stops there, and its
// absolute path is returned for guard_overlay.Variable, or the one the caller's `GOFLAGS` names, or "". What would drop
// one of two overlays, or carry a path `GOFLAGS` cannot, is refused.
func TestAnOverlayOnTheCommandLineIsCarriedInGoFlags(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		arguments     []string
		goFlags       string
		wantArguments []string
		wantGoFlags   string
		wantOverlay   string
	}{
		{[]string{"-overlay", "/tmp/x.json", "./internal/testing/guard"}, "", []string{"./internal/testing/guard"},
			"-overlay=/tmp/x.json", "/tmp/x.json"},
		{[]string{"-overlay=/tmp/x.json", "./internal/testing/guard"}, "", []string{"./internal/testing/guard"},
			"-overlay=/tmp/x.json", "/tmp/x.json"},
		{[]string{"--overlay", "/tmp/x.json", "./internal/testing/guard"}, "", []string{"./internal/testing/guard"},
			"-overlay=/tmp/x.json", "/tmp/x.json"},
		{[]string{"-v", "--overlay=/tmp/x.json", "./internal/testing/guard"}, "", []string{
			"-v",
			"./internal/testing/guard",
		}, "-overlay=/tmp/x.json", "/tmp/x.json"},
		// The caller's own flags are kept, the overlay joined after them.
		{[]string{"-overlay=/tmp/x.json", "./a"}, "-trimpath -buildvcs=false", []string{"./a"},
			"-trimpath -buildvcs=false -overlay=/tmp/x.json", "/tmp/x.json"},
		// Relative is read against the run's directory, as go reads it.
		{[]string{"-overlay", "plant/x.json", "./a"}, "", []string{"./a"}, "-overlay=/work/tree/plant/x.json",
			"/work/tree/plant/x.json"},
		// No overlay on the command line: nothing moves, and an overlay `GOFLAGS` already names stays.
		{[]string{"./internal/testing/guard"}, "", []string{"./internal/testing/guard"}, "", ""},
		// The overlay the caller's `GOFLAGS` names is the one the guards are told of.
		{[]string{"./a"}, "-overlay=/tmp/x.json", []string{"./a"}, "-overlay=/tmp/x.json", "/tmp/x.json"},
		// After -args the flags are the test binary's.
		{[]string{"./a", "-args", "-overlay=/tmp/x.json"}, "", []string{"./a", "-args", "-overlay=/tmp/x.json"}, "",
			""},
	} {
		arguments, goFlags, overlay, overlayError := overlayIntoGoFlags(testCase.arguments, testCase.goFlags,
			"/work/tree")
		if overlayError != nil {
			test.Errorf("%q with GOFLAGS %q: refused: %v", testCase.arguments, testCase.goFlags, overlayError)
			continue
		}
		if overlay != testCase.wantOverlay {
			test.Errorf("%q with GOFLAGS %q: names the overlay %q for the guards, want %q", testCase.arguments,
				testCase.goFlags, overlay, testCase.wantOverlay)
		}
		if !slices.Equal(arguments, testCase.wantArguments) || goFlags != testCase.wantGoFlags {
			test.Errorf(
				"%q with GOFLAGS %q: go test gets %q with GOFLAGS %q, want %q with GOFLAGS %q",
				testCase.arguments,
				testCase.goFlags,
				arguments,
				goFlags,
				testCase.wantArguments,
				testCase.wantGoFlags,
			)
		}
	}

	for _, testCase := range []struct {
		arguments        []string
		goFlags          string
		workingDirectory string
	}{
		{[]string{"-overlay=/tmp/x.json", "./a"}, "-overlay=/tmp/y.json", "/work/tree"},
		{[]string{"--overlay", "/tmp/x.json", "./a"}, "--overlay=/tmp/x.json", "/work/tree"},
		{[]string{"-overlay=/tmp/x.json", "-overlay=/tmp/y.json", "./a"}, "", "/work/tree"},
		{[]string{"./a", "-overlay"}, "", "/work/tree"},
		{[]string{"-overlay=x.json", "./a"}, "", ""},
		{[]string{"-overlay=/tmp/a b.json", "./a"}, "", "/work/tree"},
	} {
		if arguments, goFlags, _, overlayError := overlayIntoGoFlags(
			testCase.arguments,
			testCase.goFlags,
			testCase.workingDirectory,
		); overlayError == nil {
			test.Errorf(
				"%q with GOFLAGS %q in %q: not refused, go test would get %q with GOFLAGS %q",
				testCase.arguments,
				testCase.goFlags,
				testCase.workingDirectory,
				arguments,
				goFlags,
			)
		}
	}
}
