package main

import (
	"sync"
	"testing"
)

// A listing is asked from goroutines at once, as the whole tree check's parallel subtests ask one, and its lazy
// maps, made on first asking, are made once and safely: under -race, the first asks of holdsBelow beside each other
// raced on the map they made (J-2tz87fa). It proves nothing without -race, which the integrate job runs this package
// under.
func TestAListingIsAskedFromGoroutinesAtOnce(test *testing.T) {
	test.Parallel()
	listing := &treeListing{objects: map[string]string{"a/b/c.go": "1", "a/d.go": "2", "e.go": "3"}}
	asks := 8
	held := make([]bool, asks)
	var group sync.WaitGroup
	for index := range asks {
		group.Add(1)
		go func() {
			defer group.Done()
			held[index] = listing.holdsBelow("a/b") && listing.holdsBelow("a") && !listing.holdsBelow("e.go")
		}()
	}
	group.Wait()
	for index, answered := range held {
		if !answered {
			test.Errorf("ask %d read the listing's directories wrong", index)
		}
	}
}
