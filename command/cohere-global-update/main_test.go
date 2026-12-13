package main

import (
	"bytes"
	"strings"
	"testing"
)

// A call with no --prefix, a stray argument, or a flag it cannot read exits 2 before any tick, so a launchd agent
// written wrong fails where its owner looks rather than updating some other install.
func TestACallItCannotReadExits2BeforeAnyTick(test *testing.T) {
	test.Parallel()
	for _, arguments := range [][]string{
		nil,
		{"--prefix", ""},
		{"--prefix", "/fake/prefix", "stray"},
		{"--prefx", "/fake/prefix"},
	} {
		var standardError bytes.Buffer
		if code := exitCode(arguments, &standardError); code != 2 {
			test.Fatalf("cohere-global-update %q exited %d, want 2", arguments, code)
		}
		if !strings.Contains(standardError.String(), "usage: cohere-global-update --prefix") &&
			!strings.Contains(standardError.String(), "flag provided but not defined") {
			test.Fatalf("cohere-global-update %q said %q, want its usage", arguments, standardError.String())
		}
	}
}
