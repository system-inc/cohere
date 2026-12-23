package recorded_reads

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// expectedDeclines are the packages a verdict holds to be different from themselves, by path, each with what it says.
// One is checked again in every build, which costs time and no finding.
var expectedDeclines = map[string]string{
	"differences": "T selection differences/embedder.Hidden.Time: the build finds it at [1], the host at [0 0]",
}

// requireHeld fails test with each read of heard's no verdict compares, each once however many packages make it, and
// when it judged no package or no read, since a judgment of nothing finds nothing.
func requireHeld(test *testing.T, heard report) {
	test.Helper()
	for _, failure := range heard.Failures {
		test.Errorf("not heard whole: %s", failure)
	}
	packagesOf := map[gap]int{}
	firstOf := map[gap]string{}
	for _, unheld := range heard.Judged.Unheld {
		in := unheld.Package
		unheld.Package = ""
		if packagesOf[unheld] == 0 || in < firstOf[unheld] {
			firstOf[unheld] = in
		}
		packagesOf[unheld]++
	}
	var lines []string
	for unheld, count := range packagesOf {
		lines = append(lines, fmt.Sprintf("%s reads the %s of %s %s at %s, which the recorder keeps nothing of, in %s "+
			"and %d more", unheld.By, unheld.Kind, unheld.Of, unheld.Name, unheld.Reader, firstOf[unheld], count-1))
	}
	slices.Sort(lines)
	for _, line := range lines {
		test.Error(line)
	}
	declinedFor := map[string]int{}
	for _, declined := range heard.Judged.Declined {
		reason := strings.SplitN(declined.Why, ":", 2)[0]
		declinedFor[reason]++
		isExpected := reason == "never" || declined.Why == declinedForErrors ||
			expectedDeclines[declined.Package] == declined.Why
		if !isExpected {
			test.Errorf("no verdict holds %s against itself: %s", declined.Package, declined.Why)
		}
	}
	if heard.Kept != 0 || len(heard.Unjudged) != 0 {
		test.Errorf("once every tree was judged, %d things heard of them were still held, and no tree judged the "+
			"reads of %v: each tree is let go as it ends, or a run holds them all at once", heard.Kept, heard.Unjudged)
	}
	if heard.Judged.Packages == 0 || heard.Judged.Held == 0 || heard.Judged.HeldOfChecker == 0 {
		test.Errorf("%d packages were judged, with %d reads of rules and %d of the type checker held: nothing was "+
			"asked", heard.Judged.Packages, heard.Judged.Held, heard.Judged.HeldOfChecker)
	}
	test.Logf("%d packages judged and %v declined: held %d reads by %d analyzers, %d the asking rule alone makes and "+
		"%d the type checker alone does; %d not held, and %d of nothing it can reach", heard.Judged.Packages,
		declinedFor, heard.Judged.Held,
		len(heard.Judged.Readers), heard.Judged.HeldOfAsking, heard.Judged.HeldOfChecker, len(heard.Judged.Unheld),
		heard.Judged.Unplaced)
}

// Every read a rule or the type checker makes of another package over the fixtures of the findings another platform's
// build once lost is one a verdict compares (#ecravkb, #jcmjt2a, #05dv761, #bsr23vm), whichever platform is the host.
// Each is red with the recorder those fixtures were written against.
func TestEveryReadOfTheLostFindingsFixturesIsHeld(test *testing.T) {
	test.Parallel()
	var trees []tree
	for _, fixture := range []string{"restore-recorded-types", "restore-recorded-compile-error",
		"restore-recorded-offset"} {
		root, rootError := filepath.Abs(filepath.Join("..", "..", "testdata", fixture))
		if rootError != nil {
			test.Fatal(rootError)
		}
		// The child reads the fixture and leaves no log of it, so go's cache is told of each file here.
		openEach(test, root)
		targets := []string{"amd64"}
		if fixture == "restore-recorded-offset" {
			// Its rule finds nothing where a word is 8 bytes.
			targets = []string{"386"}
		}
		for _, target := range targets {
			trees = append(trees, tree{Root: root, Patterns: []string{"./..."}, Environment: []string{"GOOS=linux",
				"GOARCH=" + target, "CGO_ENABLED=0", "GO111MODULE=on", "GOPROXY=off", "GOWORK=off"}})
		}
	}
	heard := hear(test, request{Trees: trees})
	// No build restores a package that dot-imports another, which is what finds these two's errors.
	requireDeclined(test, heard, "example.com/recordedcompileerror/dot_import_conflict/reader",
		"example.com/recordedcompileerror/dot_imports_collide/reader")
	requireHeld(test, heard)
}

// requireDeclined fails test unless the packages of heard no verdict judged are exactly declined, by path: nothing one
// of them reads is held, so a small tree names each it is written to have.
func requireDeclined(test *testing.T, heard report, declined ...string) {
	test.Helper()
	found := []string{}
	for _, each := range heard.Judged.Declined {
		found = append(found, each.Package)
		if !slices.Contains(declined, each.Package) {
			test.Errorf("%s isn't judged: %s", each.Package, each.Why)
		}
	}
	slices.Sort(found)
	if !slices.Equal(slices.Compact(found), declined) {
		test.Errorf("the packages no verdict judged are %v, want %v", found, declined)
	}
}
