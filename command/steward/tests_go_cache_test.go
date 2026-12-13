package main

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// The tests' Go cache the library's plan reads is the cache block's choice from the runner's variables: a cache and
// program the runner declared, kept as they are, the tests keeping the folder kept names; the runner's shared folder
// through its verdict-cache program, the same; the shared folder with no program, the tests sharing it; and with
// none of them, the job's own in its temporary directory, which runs every go test with -count=1.
//
// Not parallel: each row sets the job's Go cache variables, which the read takes from the process's environment.
func TestTheTestsGoCacheIsTheCacheBlocksChoice(test *testing.T) {
	const folder = "/var/lib/loom/jobs/integrate/home/caches/go/1"
	verdictProgram := "/usr/local/sbin/loom-job-runner verdict-cache - --owned " + folder + " /notes"
	kept, temporary := "/runner/steward", "/scratch/temporary"
	for _, row := range []struct {
		name, cache, program, shared string
		want                         testsGoCache
	}{
		{name: "a declared cache and program", cache: folder, program: "loom-job-runner gocacheprog shared layer",
			want: testsGoCache{cache: folder, program: "loom-job-runner gocacheprog shared layer",
				testsCache: filepath.Join(kept, macBoxTestsGoCache)}},
		{name: "the shared folder through the verdict-cache program", cache: folder, program: verdictProgram,
			shared: folder, want: testsGoCache{cache: folder, program: verdictProgram,
				testsCache: filepath.Join(kept, macBoxTestsGoCache)}},
		{name: "the shared folder with no program", cache: folder, shared: folder,
			want: testsGoCache{cache: folder, testsCache: folder}},
		{name: "a cache the runner shares under no name of its own", cache: folder,
			want: testsGoCache{cache: filepath.Join(temporary, testsGoCacheOwn), own: true,
				testsCache: filepath.Join(temporary, testsGoCacheOwn)}},
		{name: "none", want: testsGoCache{cache: filepath.Join(temporary, testsGoCacheOwn), own: true,
			testsCache: filepath.Join(temporary, testsGoCacheOwn)}},
	} {
		// Not parallel: each row sets the job's Go cache variables, which the read takes from the process's
		// environment.
		test.Run(row.name, func(test *testing.T) {
			// The row's folder, then its program over it; no go command runs here.
			own_go_cache.Set(test, row.cache)
			test.Setenv("GOCACHEPROG", row.program)
			test.Setenv(runnerSharedCacheVariable, row.shared)
			if cache := readTestsGoCache(kept, temporary); cache != row.want {
				test.Errorf("the tests' Go cache reads %+v, want %+v", cache, row.want)
			}
		})
	}
}
