package main

import (
	"os"
	"path/filepath"
)

// testsGoCache is the Go cache the integrate job's tests run on, as sharedBoxCacheBlock chooses it from the runner's
// variables, read here for the library's test run, which hands go its environment itself (testsPlan). The block and
// this read one choice from the same variables, through runnerDeclaredCache, runnerVerdictCache and
// runnerSharedCache, until the script's test run is deleted.
type testsGoCache struct {
	// cache is the tests' `GOCACHE`, and program their `GOCACHEPROG`, empty for none.
	cache   string
	program string
	// own says the cache is the job's own, made empty in the tests' temporary directory, which no runner kept, so
	// every go test runs with -count=1.
	own bool
	// testsCache is own_go_cache.TestsGoCacheVariable's value: the cache itself wherever no program serves it, and
	// else the kept folder macBoxTemporaryBlock names, in the runner's steward folder or the job's scratch.
	testsCache string
}

// readTestsGoCache is the tests' Go cache: the runner's declared one, its layer and program; the runner's shared
// folder, through its verdict-cache program when the runner serves it so; or the job's own, in temporary, the tests'
// temporary directory (testsTemporary). kept is the folder the tests' share of a served cache is kept in, the runner's
// steward folder or else the job's scratch, as macBoxTemporaryBlock reads them. Each value is the variable's own,
// untrimmed, as the block reads it.
func readTestsGoCache(kept string, temporary string) testsGoCache {
	served := testsGoCache{cache: os.Getenv("GOCACHE"), testsCache: filepath.Join(kept, macBoxTestsGoCache)}
	switch {
	case runnerDeclaredCache(), runnerVerdictCache():
		served.program = os.Getenv("GOCACHEPROG")
		return served
	case runnerSharedCache() != "":
		served.testsCache = served.cache
		return served
	}
	own := filepath.Join(temporary, testsGoCacheOwn)
	return testsGoCache{cache: own, own: true, testsCache: own}
}
