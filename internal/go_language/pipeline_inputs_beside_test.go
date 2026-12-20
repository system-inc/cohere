package go_language

import (
	"testing"

	"github.com/system-inc/cohere/internal/go_language/cache"
	"github.com/system-inc/cohere/internal/go_language/check"
	"github.com/system-inc/cohere/internal/go_language/load"
)

// Every cached load of a run collects its inputs at the load (#p8ngq83): a run whose findings cache reads a store
// beside it, and a run without one, under `--no-cache` or with a session that opened no store, inline (#ybjbqm2),
// since warm beside wins and cold inline does (load.Caching.InputsBeside).
func TestOnlyARunWithAFindingsStoreCollectsItsInputsBeside(test *testing.T) {
	test.Parallel()
	store := cache.Open(test.TempDir(), "go_language tests", nil)
	for _, each := range []struct {
		name    string
		session *check.CacheSession
		beside  bool
	}{
		{"with a store", check.NewCacheSession(&check.Caching{Store: store}, nil), true},
		{"with a session and no store", check.NewCacheSession(&check.Caching{}, nil), false},
		{"with no session", nil, false},
	} {
		pipeline := &pipeline{session: each.session, described: &describedProject{}}
		caching := pipeline.runCaching(load.Caching{})
		if caching.InputsBeside != each.beside {
			test.Errorf("a run %s collects its inputs beside its loads: %t, want %t", each.name, caching.InputsBeside,
				each.beside)
		}
		// Beside or inline, at the load: the run writes after its loads, and its record names what they read
		// (load.Caching.InputsAtLoad, #p8ngq83).
		if !caching.InputsAtLoad {
			test.Errorf("a run %s collects its loads' inputs on their first ask, want at each load", each.name)
		}
	}
}
