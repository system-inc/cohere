package dispatch

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Resolutions that find the working tree's cohere-swift missing at once build it one at a time into its one SwiftPM
// scratch, and those behind the first find what it built and build nothing: on Shackler a test binary's plain and
// -race runs resolved it beside each other, and one emptied the scratch while the other wrote (J-5gae2bg, #5etdsev).
// The fake build stands a fifth of a second, so builds that weren't held apart overlap.
//
// Not parallel: newSwiftFixture swaps buildSwiftProduct, which this test swaps again, and sets the engine folders'
// variables with test.Setenv.
func TestResolutionsAtOnceBuildOneAtATime(test *testing.T) {
	fixture := newSwiftFixture(test)
	var inFlight atomic.Int32
	var overlapped atomic.Int32
	var builds atomic.Int32
	held := buildSwiftProduct
	buildSwiftProduct = func(_ Run, _ string, _ string, binaryPath string, _ []string) error {
		builds.Add(1)
		if inFlight.Add(1) > 1 {
			overlapped.Add(1)
		}
		defer inFlight.Add(-1)
		time.Sleep(200 * time.Millisecond)
		if makeError := os.MkdirAll(filepath.Dir(binaryPath), 0o755); makeError != nil {
			return makeError
		}
		return os.WriteFile(binaryPath, []byte("#!/bin/sh\n"), 0o755)
	}
	test.Cleanup(func() { buildSwiftProduct = held })

	resolutions := 4
	resolved := make([]string, resolutions)
	resolveErrors := make([]error, resolutions)
	var group sync.WaitGroup
	for index := range resolutions {
		group.Add(1)
		go func() {
			defer group.Done()
			resolved[index], _, resolveErrors[index] = ResolveSwiftBinary(Run{Progress: Report}, fixture.paths, "", 2,
				testSwiftVersionOutput)
		}()
	}
	group.Wait()

	for index, resolveError := range resolveErrors {
		if resolveError != nil {
			test.Fatalf("resolution %d: %v", index, resolveError)
		}
		if resolved[index] != resolved[0] {
			test.Errorf("resolution %d found %s, and the first %s", index, resolved[index], resolved[0])
		}
	}
	if overlapped.Load() != 0 || builds.Load() != 1 {
		test.Errorf("%d resolutions at once built %d times, %d of them beside another, want one build alone",
			resolutions, builds.Load(), overlapped.Load())
	}
}
