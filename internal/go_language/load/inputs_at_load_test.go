package load

import (
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

// A load told to collect its inputs at the load, as the run's loads are (Caching.InputsAtLoad), collects them with
// nobody asking: inline, before it returns, and beside it under InputsBeside, where the collection starts on its own
// while nothing calls Loaded.Inputs, since a fixing run writes after its loads and its record names what they read.
func TestALoadToldToCollectAtTheLoadCollectsWithNobodyAsking(test *testing.T) {
	test.Parallel()

	loadedInputsFixture(test)
	var inlineCollections atomic.Int64
	_, inlineError := PackagesCached(inputsFixture.module, []string{"./..."}, inputsFixtureEnvironment(),
		inputsFixtureCensus(), Caching{InputsAtLoad: true, beforeInputs: func() { inlineCollections.Add(1) }})
	if inlineError != nil {
		test.Fatal(inlineError)
	}
	// Read before anything asks for the inputs, so only a collection the load made itself is counted.
	if collected := inlineCollections.Load(); collected != 1 {
		test.Errorf("a load collecting inline returned having collected its inputs %d times, want once", collected)
	}

	besideStarted := make(chan struct{})
	_, besideError := PackagesCached(inputsFixture.module, []string{"./..."}, inputsFixtureEnvironment(),
		inputsFixtureCensus(), Caching{InputsAtLoad: true, InputsBeside: true, beforeInputs: func() {
			close(besideStarted)
		}})
	if besideError != nil {
		test.Fatal(besideError)
	}
	// Nothing calls Inputs on this load, so only a collection started at the load ever closes the channel.
	select {
	case <-besideStarted:
	case <-time.After(inputsHoldLimit):
		test.Errorf("a load collecting beside it had not started collecting %s after it returned, with nobody asking",
			inputsHoldLimit)
	}
}

// A load not told to collect its inputs at the load walks nothing for them until they are asked for (#p8ngq83): over
// a module whose replacement lies in the directory above it, a root the collection walks, the collection is never
// entered and no root is walked, beside or not, until Loaded.Inputs is called; then it is collected once, and what it
// returns, and what load.Packages's returns, is what a load collecting at the load returned.
func TestALoadNotToldToCollectAtTheLoadWalksNothingUntilAsked(test *testing.T) {
	test.Parallel()

	loadedInputsFixture(test)
	atLoad, atLoadError := PackagesCached(inputsFixture.module, []string{"./..."}, inputsFixtureEnvironment(),
		inputsFixtureCensus(), Caching{InputsAtLoad: true})
	if atLoadError != nil {
		test.Fatal(atLoadError)
	}
	want := atLoad.Inputs()
	for _, beside := range []bool{false, true} {
		var collections atomic.Int64
		walks := NewModuleRootWalks()
		loaded, loadError := PackagesCached(inputsFixture.module, []string{"./..."}, inputsFixtureEnvironment(),
			inputsFixtureCensus(), Caching{ModuleRootWalks: walks, InputsBeside: beside, beforeInputs: func() {
				collections.Add(1)
			}})
		if loadError != nil {
			test.Fatal(loadError)
		}
		if collected, walked := collections.Load(), walks.walked.Load(); collected != 0 || walked != 0 {
			test.Errorf("beside %t: the load returned having collected its inputs %d times and walked %d roots, "+
				"with nobody asking, want neither", beside, collected, walked)
		}
		first := loaded.Inputs()
		// Asked again, the first collection's answer is returned, and nothing is collected or walked again.
		second := loaded.Inputs()
		if collected, walked := collections.Load(), walks.walked.Load(); collected != 1 || walked != 3 {
			test.Errorf("beside %t: asked twice, the load collected its inputs %d times and walked %d roots, want "+
				"once and each of the 3 roots once", beside, collected, walked)
		}
		if !reflect.DeepEqual(first, want) || !reflect.DeepEqual(second, want) {
			test.Errorf("beside %t: the inputs collected on the first ask\n%+v\ndiffer from those collected at the "+
				"load\n%+v", beside, first, want)
		}
	}
	// load.Packages sets no option, so its inputs too are collected on the first ask, the same as at the load.
	if plain := inputsFixture.loaded.Inputs(); !reflect.DeepEqual(plain, want) {
		test.Errorf("load.Packages's inputs\n%+v\ndiffer from those collected at the load\n%+v", plain, want)
	}
}
