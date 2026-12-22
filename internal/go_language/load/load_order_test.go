package load

import (
	"fmt"
	"go/types"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/bounded"

	"golang.org/x/tools/go/packages"
)

// A package's priority is its cost plus the largest priority among its importers: on a chain of three, c2 importing
// c1 importing c0, c2 also importing two leaves and c0 a package the cache restores, every package counts the files it
// parses and the restored one 1, and each adds the longest path of what imports it.
func TestPrioritiesAddTheLongestPathOfTheImporters(test *testing.T) {
	test.Parallel()
	built := &graph{nodes: map[string]*node{}}
	add := func(identifier string, files int, imports ...string) *node {
		added := &node{loaded: &packages.Package{ID: identifier, Imports: map[string]*packages.Package{}}}
		for index := range files {
			added.loaded.CompiledGoFiles = append(added.loaded.CompiledGoFiles, fmt.Sprintf("%s/%d.go", identifier,
				index))
		}
		for _, imported := range imports {
			added.loaded.Imports[imported] = built.nodes[imported].loaded
		}
		built.nodes[identifier] = added
		return added
	}
	// In connect's postorder, every importer after what it imports.
	reachable := []*node{
		add("restored", 9),
		add("c0", 1, "restored"),
		add("c1", 2, "c0"),
		add("wide", 4),
		add("narrow", 1),
		add("c2", 3, "c1", "wide", "narrow"),
	}
	typeChecker := &loader{
		graph:    built,
		restored: map[*packages.Package]*Restored{built.nodes["restored"].loaded: {}},
	}
	priorities := typeChecker.prioritize(reachable)
	want := map[string]int{"c2": 3, "c1": 5, "c0": 6, "wide": 7, "narrow": 4, "restored": 7}
	for _, current := range reachable {
		if priorities[current] != want[current.loaded.ID] {
			test.Errorf("%s has priority %d, want %d", current.loaded.ID, priorities[current],
				want[current.loaded.ID])
		}
	}
}

// orderLeaves is how many leaf packages the order fixture has beside its chain, and orderChain how long the chain is.
const (
	orderLeaves = 12
	orderChain  = 4
)

// orderFixture is a module of many leaf packages that import nothing and a chain beside them, each link importing the
// one before it, so link0 is the root every other link waits on. The leaves sort first, so the listing, and the load,
// start them first.
func orderFixture() map[string]string {
	files := map[string]string{"order/go.mod": "module example.com/order\n\ngo 1.21\n"}
	for index := range orderLeaves {
		name := fmt.Sprintf("leaf%02d", index)
		files["order/"+name+"/"+name+".go"] = fmt.Sprintf("package %s\n\nconst Name = %q\n", name, name)
	}
	files["order/link0/link0.go"] = "package link0\n\nconst Name = \"link0\"\n"
	for index := 1; index < orderChain; index++ {
		files[fmt.Sprintf("order/link%d/link%d.go", index, index)] = fmt.Sprintf(
			"package link%d\n\nimport \"example.com/order/link%d\"\n\nconst Name = link%d.Name\n", index,
			index-1, index-1)
	}
	return files
}

// Every package's read, and then every package's parse, asks for its slot at its package's priority: with every read
// waiting before the one slot the load may use is given back, the chain's three heaviest links are read first and in
// order, and with every parse waiting so, they are parsed first and in order, though every leaf started before them.
// link3 ties the leaves at a priority of 1. Each kind has a load of its own, whose slots are kept until all of that
// kind wait, so what is granted first is the pool's to say and never the scheduler's (#rp09s5m).
func TestTheLoadParsesTheLongestPathFirst(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, orderFixture())
	workspace := directory + "/order"
	chainFirst := []string{"link0", "link1", "link2"}
	for name, work := range map[string]slotWork{"read": slotWorkRead, "parse": slotWorkParse} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			granted := grantedOnceAllWait(test, workspace, work)
			if len(granted) != orderLeaves+orderChain || !slices.Equal(granted[:len(chainFirst)], chainFirst) {
				test.Fatalf("the slots for each %s were granted to %v, want all %d packages, %v first", name, granted,
					orderLeaves+orderChain, chainFirst)
			}
		})
	}
}

// grantedOnceAllWait loads the order fixture at workspace on one slot, given to the load only once every package waits
// for one to do work, a read or a parse, and returns the packages in the order they were granted it for that work.
//
// The pool has a slot for every package, and the test keeps all but one of them until the load ends. For the reads it
// takes them before the load starts. For the parses the reads have them first, each kept until every read has its own
// and the test waits for all of them at a priority above any of the load's, so each slot a read gives back goes to the
// test and no parse has one until every parse waits.
func grantedOnceAllWait(test *testing.T, workspace string, work slotWork) []string {
	test.Helper()
	goEnvironment := goEnvironmentOf(test, workspace, []string{"GOWORK=off"})
	listed, listError := list(goEnvironment, []string{"./..."}, nil, nil, nil, nil, nil)
	if listError != nil {
		test.Fatal(listError)
	}
	sizes := types.SizesFor("gc", runtime.GOARCH)
	if sizes == nil {
		test.Fatalf("go/types knows no sizes for %s", runtime.GOARCH)
	}
	typeChecker := newLoader(newGraph(listed, workspace, nil), sizes, newWithheldErrors(), nil, nil, nil)
	reachable := typeChecker.connect()
	if len(reachable) != orderLeaves+orderChain {
		test.Fatalf("want %d packages reachable, got %d", orderLeaves+orderChain, len(reachable))
	}
	slots := bounded.NewPool(len(reachable))
	typeChecker.slots = slots

	// Each slot the test keeps is taken and given back by one goroutine: the first once giveOne closes, the rest once
	// the load has ended.
	giveOne := make(chan struct{})
	loaded := make(chan struct{})
	var taken sync.WaitGroup
	var kept sync.WaitGroup
	keepEverySlot := func() {
		for index := range len(reachable) {
			taken.Add(1)
			kept.Go(func() {
				slots.Acquire(bounded.PriorityScale + 1)
				defer slots.Release()
				taken.Done()
				if index == 0 {
					<-giveOne
				} else {
					<-loaded
				}
			})
		}
	}

	var grantedLock sync.Mutex
	var granted []string
	var reads sync.WaitGroup
	readsMayEnd := make(chan struct{})
	typeChecker.observeGrant = func(identifier string, grantedWork slotWork) {
		if grantedWork == work {
			grantedLock.Lock()
			granted = append(granted, strings.TrimPrefix(identifier, "example.com/order/"))
			grantedLock.Unlock()
		}
		if work == slotWorkParse && grantedWork == slotWorkRead {
			reads.Done()
			<-readsMayEnd
		}
	}
	load := func() {
		defer close(loaded)
		typeChecker.load(reachable)
	}
	if work == slotWorkParse {
		// Every package has one file, so one read, and a slot for it.
		reads.Add(len(reachable))
		go load()
		reads.Wait()
		keepEverySlot()
		waitForWaiters(slots, len(reachable))
		close(readsMayEnd)
		taken.Wait()
	} else {
		keepEverySlot()
		taken.Wait()
		go load()
	}
	waitForWaiters(slots, len(reachable))
	close(giveOne)
	<-loaded
	kept.Wait()
	for _, current := range reachable {
		if len(current.loaded.Errors) > 0 {
			test.Fatalf("%s: %v", current.loaded.ID, current.loaded.Errors)
		}
	}
	return granted
}

// waitForWaiters returns once count askers wait for one of slots.
func waitForWaiters(slots *bounded.Pool, count int) {
	for slots.Waiters() < count {
		runtime.Gosched()
	}
}
