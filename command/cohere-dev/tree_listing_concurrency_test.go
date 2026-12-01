//go:build unix

package main

import (
	"sync"
	"testing"
)

// listingReadersAtOnce is how many readers ask one listing at once, enough that a memo written while another reads
// is a race the detector sees on every run, whichever reader comes first.
const listingReadersAtOnce = 8

// A listing answers readers at once (#d3d3d8v): holdsBelow and readObjects each write a memo the first time they are
// asked, and the integrate job's readers and the whole tree tests' parallel subtests ask one listing together, so a
// memo written unguarded raced under -race on main. Each reader here asks a fresh listing at the same moment, released
// together, and every answer must be the one a lone reader gets.
func TestAListingAnswersItsReadersAtOnce(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, keyedTree)
	start := make(chan struct{})
	var group sync.WaitGroup
	answers := make([]bool, listingReadersAtOnce)
	contents := make([]map[string][]byte, listingReadersAtOnce)
	failures := make([]error, listingReadersAtOnce)
	object := listing.objects["top.go"]
	for index := range listingReadersAtOnce {
		group.Go(func() {
			<-start
			answers[index] = listing.holdsBelow("internal/reader")
			contents[index], failures[index] = listing.readObjects(root, []string{object})
		})
	}
	close(start)
	group.Wait()
	for index := range listingReadersAtOnce {
		if !answers[index] {
			test.Errorf("reader %d: internal/reader holds nothing below it", index)
		}
		if failures[index] != nil {
			test.Fatalf("reader %d: %v", index, failures[index])
		}
		if got := string(contents[index][object]); got != keyedTree["top.go"] {
			test.Errorf("reader %d read top.go as %q", index, got)
		}
	}
}
