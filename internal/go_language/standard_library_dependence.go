package go_language

import (
	"go/token"
	"maps"
	"slices"
	"time"

	"github.com/system-inc/cohere/internal/go_language/build_dependence"
)

// standardLibraryDependence is the standard library's own graph (#ss4t5g6): the host restores the standard library
// from the system cache's table, with no syntax, so its graph holds none of it, and each build's standard library is
// judged on a graph of its own, loaded from source beside the host's lint, whose judgment answers for the objects the
// host's units read of it (build_dependence.Counterparts). done is closed once the side load and the graph have ended;
// graph is then nil when the load failed, which problem says, files are each side-loaded package's files as written, by
// package ID, which each build's are compared with, and fileSet is the side load's, where its objects' positions are,
// by which the facts census keys the host's facts of a restored package (indexHostFacts). Its packages are counted
// among the dependencies.
//
// fromRecords counts the packages its graph took from the records the findings store keeps of them (#6a3kjvz), which
// the side load skipped, and sideLoaded those it loaded, by ID in loaded, whose records the host's session writes once
// it has ended (awaitStandardLibrary), writeFailed counting the writes that failed and firstWriteFailure the first's
// reason.
type standardLibraryDependence struct {
	done         chan struct{}
	graph        *build_dependence.Graph
	files        map[string][]string
	fileSet      *token.FileSet
	packages     int
	problem      error
	loadElapsed  time.Duration
	graphElapsed time.Duration
	fromRecords  int
	sideLoaded   int
	loaded       map[string]bool

	writeFailed       int
	firstWriteFailure error
}

// holds waits for the graph and reports whether it holds every standard-library package a later load of the run
// restored, restored and recorded by path. One the first load checked from source, for want of an entry in the system
// cache, was in the host's graph then and never in this one. Under `--no-cache`, which keeps no record of it, the load
// after the rename restores it from the entry that check wrote, so a graph that lacks it would answer for none of its
// objects and call every unit that reads one dependent. A side load that failed holds nothing, and would fail again, so
// it is as good as another. A nil side holds nothing.
func (side *standardLibraryDependence) holds(
	restored []string,
	recorded map[string]*build_dependence.Record,
) bool {
	if side == nil {
		return false
	}
	<-side.done
	if side.problem != nil {
		return true
	}
	for _, path := range slices.Concat(restored, slices.Collect(maps.Keys(recorded))) {
		if _, isHeld := side.files[path]; !isHeld {
			return false
		}
	}
	return true
}
