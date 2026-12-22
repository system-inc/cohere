package main

import (
	"runtime/debug"
	"strings"
	"testing"
)

// A steward built without -trimpath says so and how to start it, and one built with it, or one whose binary holds no
// build information, says nothing.
func TestAnUntrimmedStewardSaysHowToStartIt(test *testing.T) {
	test.Parallel()
	other := debug.BuildSetting{Key: "-buildmode", Value: "exe"}
	untrimmed := untrimmedStewardSaid(&debug.BuildInfo{Settings: []debug.BuildSetting{other}})
	if !strings.Contains(untrimmed, "without -trimpath") || !strings.Contains(untrimmed, "`go run ./command/steward`") {
		test.Errorf("a steward built without -trimpath says %q, want that and how to start it", untrimmed)
	}
	trimmed := &debug.BuildInfo{Settings: []debug.BuildSetting{other, {Key: "-trimpath", Value: "true"}}}
	for name, built := range map[string]*debug.BuildInfo{"with -trimpath": trimmed, "with no build information": nil} {
		if said := untrimmedStewardSaid(built); said != "" {
			test.Errorf("a steward built %s says %q, want nothing", name, said)
		}
	}
}
