package main

import (
	"os"
	"strings"
)

// runnerStewardCacheVariable is Loom's runner's name for the folder it keeps the integrate job's own kept folders in
// across jobs on Shackler (#8tpwy4t): the kept tree, the rerun record, the gate's passed skips and the replay store.
// It is the runner's `LOOM_CACHE_<NAME>_SHARED` for the cache it names `steward`, on the jobs volume beside the job's
// own places, so the kept tree moves to and from it by rename. They stay out of go's cache folder, where a tree moved
// mid-job made the runner's trim lose a name and give up (Machines, #9h31n31), and out of the cohere cache's folder,
// which the self-check links into the tree as `<tree>/.cache/cohere`.
const runnerStewardCacheVariable = "LOOM_CACHE_STEWARD_SHARED"

// replayDirectory is where the integrate job keeps what it keeps between jobs, never in the laid tree: the replay
// store's passes, the kept tree, the rerun record and the gate's passed skips. It is the integrate job's kept cache,
// or else the runner's steward folder (runnerStewardCacheVariable), or else the runner's shared Go cache folder, which
// on Shackler is the one folder every integrate job reads and writes in place (#ntrewm3), so a pass recorded there
// replays in the next job. Empty when none is set, and every step runs.
func (job *integrateJobRun) replayDirectory() string {
	if job.cache != "" {
		return job.cache
	}
	if job.steward != "" {
		return job.steward
	}
	return runnerSharedCache()
}

// runnerDeclaredCache reports whether the job's runner declared a Go cache, its layer and its program, which
// sharedBoxCacheBlock then runs the tests on when no kept cache is named (#e94a6r4).
func runnerDeclaredCache() bool {
	return strings.TrimSpace(os.Getenv("GOCACHEPROG")) != "" && strings.TrimSpace(os.Getenv("GOCACHE")) != ""
}

// runnerSharedCache is the one Go cache folder the runner shares across every integrate job (#ntrewm3), empty when it
// shares none: `GOCACHE` with no `GOCACHEPROG`, and runnerSharedCacheVariable naming the same path, as
// sharedBoxCacheBlock reads them.
func runnerSharedCache() string {
	cache := strings.TrimSpace(os.Getenv("GOCACHE"))
	if cache == "" || strings.TrimSpace(os.Getenv("GOCACHEPROG")) != "" ||
		strings.TrimSpace(os.Getenv(runnerSharedCacheVariable)) != cache {
		return ""
	}
	return cache
}

// cacheSaid is how the integrate job's lines name the Go cache its tests ran on.
func (job *integrateJobRun) cacheSaid() string {
	switch {
	case job.cache != "":
		return "the integrate job's kept Go cache"
	case runnerDeclaredCache():
		return "the runner's declared Go cache"
	case runnerSharedCache() != "":
		return "the runner's shared Go cache"
	}
	return "an empty Go cache with -count=1"
}
