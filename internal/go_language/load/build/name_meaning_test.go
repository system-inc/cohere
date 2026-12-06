package build

import (
	"go/build"
	"io"
	"strings"
	"testing"
)

// Each name means what go/build reads from it alone, and two names of one meaning are matched alike by go/build's own
// MatchFile under every target here, the ones its exceptions name among them, so a meaning holds all go/build reads
// from a name (#b5shc3f).
func TestANamesMeaningIsWhatGoBuildReadsFromIt(test *testing.T) {
	test.Parallel()
	want := map[string]string{
		"one.go":                   "extension .go",
		"one_adapter.go":           "extension .go",
		"linux.go":                 "extension .go",
		"one_test.go":              "extension .go, test",
		"one_linux.go":             "extension .go, tags linux",
		"one_linux_test.go":        "extension .go, test, tags linux",
		"one_amd64.go":             "extension .go, tags amd64",
		"one_linux_amd64.go":       "extension .go, tags amd64 linux",
		"one_darwin_arm64_test.go": "extension .go, test, tags arm64 darwin",
		"one_solaris.go":           "extension .go, tags solaris",
		"_one.go":                  "skipped",
		".one.go":                  "skipped",
		"one.s":                    "extension .s",
		"one_linux.s":              "extension .s, tags linux",
	}
	for name, meaning := range want {
		if got := NameMeaning(name); got != meaning {
			test.Errorf("NameMeaning(%q) = %q, want %q", name, got, meaning)
		}
	}
	targets := [][2]string{
		{"linux", "amd64"}, {"darwin", "arm64"}, {"android", "arm64"}, {"ios", "arm64"}, {"illumos", "amd64"},
		{"solaris", "amd64"}, {"windows", "386"},
	}
	for left := range want {
		for right := range want {
			if left >= right || NameMeaning(left) != NameMeaning(right) {
				continue
			}
			for _, target := range targets {
				context := build.Default
				context.GOOS, context.GOARCH = target[0], target[1]
				context.OpenFile = func(string) (io.ReadCloser, error) {
					return io.NopCloser(strings.NewReader("package one\n")), nil
				}
				leftMatched, leftError := context.MatchFile("/", left)
				rightMatched, rightError := context.MatchFile("/", right)
				if leftError != nil || rightError != nil || leftMatched != rightMatched {
					test.Errorf("%s and %s mean one thing, and go/build matches them %t and %t under %s/%s (%v, %v)",
						left, right, leftMatched, rightMatched, target[0], target[1], leftError, rightError)
				}
			}
		}
	}
}
