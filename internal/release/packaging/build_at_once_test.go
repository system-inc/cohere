package release

import (
	"errors"
	"testing"
	"time"
)

// buildAtOnce is what lets a Mac release stage in about the longer of its Go and Swift builds rather than their
// sum. A version that ran them one after the other would still stage every package correctly, only slower, so
// nothing else in a release would notice it coming back.

func TestBuildAtOnceRunsTheGoAndSwiftBuildsTogether(test *testing.T) {
	test.Parallel()

	// Each build waits until the other has started. Run one after the other, the first waits forever for a
	// second that has not begun, so the deadline below is what fails rather than the test hanging.
	goStarted := make(chan struct{})
	swiftStarted := make(chan struct{})
	waitFor := func(other chan struct{}, name string) error {
		select {
		case <-other:
			return nil
		case <-time.After(30 * time.Second):
			return errors.New(name + " never started while the other build was running")
		}
	}
	buildGo := func() error {
		close(goStarted)
		return waitFor(swiftStarted, "the Swift build")
	}
	buildSwift := func() error {
		close(swiftStarted)
		return waitFor(goStarted, "the Go build")
	}

	if buildAtOnceError := buildAtOnce(buildGo, buildSwift); buildAtOnceError != nil {
		test.Fatalf("the Go and Swift builds did not run at the same time: %v", buildAtOnceError)
	}
}

func TestBuildAtOnceWaitsForBothAndReportsEachFailure(test *testing.T) {
	test.Parallel()

	goFailure := errors.New("go build: exit status 1")
	swiftFailure := errors.New("building cohere-swift: exit status 1")
	swiftEnded := false
	buildSwift := func() error {
		time.Sleep(50 * time.Millisecond)
		swiftEnded = true
		return swiftFailure
	}

	buildAtOnceError := buildAtOnce(func() error { return goFailure }, buildSwift)
	if !swiftEnded {
		test.Errorf("buildAtOnce returned while the Swift build was still running")
	}
	if !errors.Is(buildAtOnceError, goFailure) || !errors.Is(buildAtOnceError, swiftFailure) {
		test.Errorf("buildAtOnce returned %v, which should name both the Go and the Swift failure", buildAtOnceError)
	}

	if onlySwiftError := buildAtOnce(func() error { return nil }, func() error {
		return swiftFailure
	}); !errors.Is(onlySwiftError, swiftFailure) {
		test.Errorf("a failed Swift build beside a clean Go build returned %v", onlySwiftError)
	}
}
