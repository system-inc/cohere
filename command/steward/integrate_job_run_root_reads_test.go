//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/steward-go/source/gotest"
)

// A test package that ran and whose log stats or opens the laid tree's root refuses the landing, naming the package,
// its read and the cure, since go's test cache would rerun it on every new top-level entry (#z15hs2d): a stat of the
// root, and `.` stat'd after a chdir to it. A declared whole tree reader's read of the root is its key's to hold, and
// a file at the root read by name, a directory below the root, or a chdir to the root alone, which go's key reads
// nothing of, read no entry of the root's, so none of them refuses.
func TestARootReadRefusesTheLanding(test *testing.T) {
	test.Parallel()
	root := resolvedTemporary(test)
	readers := []wholeTreeReader{{directory: "internal/reader", keyed: true, reason: "a fixture"}}
	directoryOf := func(importPath string) (string, bool) {
		return strings.CutPrefix(importPath, "example.com/")
	}
	for _, row := range []struct {
		name       string
		importPath string
		log        []string
		refused    string
	}{
		{"a stat of the root", "example.com/internal/ordinary", []string{gotest.LogHeaderLine, "stat " + root},
			"stat " + root},
		{"a stat of the root by a declared whole tree reader", "example.com/internal/reader",
			[]string{gotest.LogHeaderLine, "stat " + root}, ""},
		{"a stat of a file at the root by name", "example.com/internal/ordinary",
			[]string{gotest.LogHeaderLine, "stat " + filepath.Join(root, "go.mod")}, ""},
		{"a stat of a directory below the root", "example.com/internal/ordinary",
			[]string{gotest.LogHeaderLine, "stat " + filepath.Join(root, "internal")}, ""},
		{"a stat of . after a chdir to the root", "example.com/internal/ordinary",
			[]string{gotest.LogHeaderLine, "chdir " + root, "stat ."}, "stat " + root + ", the log's stat ."},
		{"a chdir to the root alone", "example.com/internal/ordinary",
			[]string{gotest.LogHeaderLine, "chdir " + root}, ""},
		{"a stat of . from the package's directory, after an earlier log's chdir to the root",
			"example.com/internal/ordinary",
			[]string{gotest.LogHeaderLine, "chdir " + root, gotest.LogHeaderLine, "stat ."}, ""},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			refusals, unjudged := rootReadsUndeclared(root, map[string][]string{row.importPath: row.log}, readers,
				directoryOf)
			if len(unjudged) > 0 {
				test.Errorf("said %q unjudged, want it judged", unjudged)
			}
			if row.refused == "" {
				if len(refusals) > 0 {
					test.Errorf("refused %q, want no refusal", refusals)
				}
				return
			}
			want := row.importPath + " reads `" + row.refused + "`: " + rootReadCure
			if len(refusals) != 1 || refusals[0] != want {
				test.Errorf("refused %q, want one refusal %q", refusals, want)
			}
		})
	}
}

// The root reached through a link is the root, as a tree laid under macOS's /var is reached through /private: a stat
// of its real path, or of the link it was laid by, refuses alike, as readsChanged names both from the root.
func TestARootReadThroughALinkRefusesTheLanding(test *testing.T) {
	test.Parallel()
	real := resolvedTemporary(test)
	root := filepath.Join(resolvedTemporary(test), "link")
	if linkError := os.Symlink(real, root); linkError != nil {
		test.Fatal(linkError)
	}
	directoryOf := func(importPath string) (string, bool) {
		return strings.CutPrefix(importPath, "example.com/")
	}
	for _, read := range []string{"stat " + real, "stat " + root, "open " + real} {
		refusals, _ := rootReadsUndeclared(root,
			map[string][]string{"example.com/ordinary": {gotest.LogHeaderLine, read}}, nil, directoryOf)
		if len(refusals) != 1 || !strings.Contains(refusals[0], "`"+read+"`") {
			test.Errorf("%s: refused %q, want one refusal naming it", read, refusals)
		}
	}
}

// A package of no module of ours has no directory its log's relative paths are read from, so it is said as unjudged
// and refuses nothing.
func TestARootReadOfAPackageOfAnotherModuleIsSaidUnjudged(test *testing.T) {
	test.Parallel()
	root := resolvedTemporary(test)
	refusals, unjudged := rootReadsUndeclared(root, map[string][]string{"golang.org/x/other": {"stat " + root}}, nil,
		func(importPath string) (string, bool) { return strings.CutPrefix(importPath, "example.com/") })
	if len(refusals) > 0 || len(unjudged) != 1 || !strings.HasPrefix(unjudged[0], "golang.org/x/other ") {
		test.Errorf("refused %q and said %q unjudged, want no refusal and it said", refusals, unjudged)
	}
}
