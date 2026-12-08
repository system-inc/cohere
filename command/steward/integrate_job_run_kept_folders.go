package main

import (
	"os"
	"regexp"
	"strings"
)

// runnerStewardCacheVariable is Loom's runner's name for the folder it keeps the integrate job's own kept folders in
// across jobs on Shackler (#8tpwy4t): the kept tree, the rerun record, the gate's passed skips and the replay store.
// It is the runner's `LOOM_CACHE_<NAME>_SHARED` for the cache it names `steward`, on the jobs volume beside the job's
// own places, so the kept tree moves to and from it by rename. They stay out of go's cache folder, where a tree moved
// mid-job made the runner's trim lose a name and give up (Machines, #9h31n31), and out of the cohere cache's folder,
// which the self-check links into the tree as `<tree>/.cache/cohere`.
const runnerStewardCacheVariable = "LOOM_CACHE_STEWARD_SHARED"

// replayDirectory is where the integrate job keeps what it keeps between jobs, never in the copied tree: the replay
// store's passes, the kept tree, the rerun record and the gate's passed skips. It is the runner's steward folder
// (runnerStewardCacheVariable), or else the runner's shared Go cache folder, which on Shackler is the one folder every
// integrate job reads and writes in place (#ntrewm3), so a pass recorded there replays in the next job. Empty when
// neither is set, and every step runs.
func (job *integrateJobRun) replayDirectory() string {
	if job.steward != "" {
		return job.steward
	}
	return runnerSharedCache()
}

// runnerVerdictCacheProgram is the form of the program a Mac's runner serves the shared Go cache folder through,
// recording the job's verdicts and replaying main's snapshot behind the folder (#dbtrzt6, Verdicts' D1 on loom-node's
// job_wrapper, whose runner lives at its fixed path): the snapshot, a path or `-` for none, then `--owned` and the
// folder it reads and writes in Go's own layout, then the notes folder the runner makes fresh for the job. Linux's
// form, a scratch layer with no `--owned`, is the declared road's and never this one. runnerVerdictCacheForm is it as
// the gate's script matches it too, with bash's `=~`, its `--owned` folder the second group in both.
const runnerVerdictCacheForm = `^/usr/local/sbin/loom-job-runner verdict-cache (-|/[^ ]+) --owned (/[^ ]+) (/[^ ]+)$`

var runnerVerdictCacheProgram = regexp.MustCompile(runnerVerdictCacheForm)

// runnerVerdictCache reports whether `GOCACHEPROG` is the runner's verdict-cache program (runnerVerdictCacheProgram)
// over the shared folder: `GOCACHE`, runnerSharedCacheVariable and the program's `--owned` folder all one path. The
// path is the program's identity, the runner's binary being root's and installed by the signed release.
func runnerVerdictCache() bool {
	cache := strings.TrimSpace(os.Getenv("GOCACHE"))
	match := runnerVerdictCacheProgram.FindStringSubmatch(strings.TrimSpace(os.Getenv("GOCACHEPROG")))
	return cache != "" && match != nil && match[2] == cache &&
		strings.TrimSpace(os.Getenv(runnerSharedCacheVariable)) == cache
}

// runnerVerdictCacheFolder is the shared Go cache folder the runner's verdict-cache program serves, its `--owned`
// folder, which the tests read, when `GOCACHEPROG` is that program over the shared folder (runnerVerdictCache), and
// empty when it isn't.
func runnerVerdictCacheFolder() string {
	match := runnerVerdictCacheProgram.FindStringSubmatch(strings.TrimSpace(os.Getenv("GOCACHEPROG")))
	if match == nil || !runnerVerdictCache() {
		return ""
	}
	return match[2]
}

// runnerDeclaredCache reports whether the job's runner declared a Go cache, its layer and its program, which
// sharedBoxCacheBlock then runs the tests on (#e94a6r4): any program but the verdict-cache program over the shared
// folder, which is the shared road's.
func runnerDeclaredCache() bool {
	return strings.TrimSpace(os.Getenv("GOCACHEPROG")) != "" && strings.TrimSpace(os.Getenv("GOCACHE")) != "" &&
		!runnerVerdictCache()
}

// runnerSharedCache is the one Go cache folder the runner shares across every integrate job (#ntrewm3), empty when it
// shares none: `GOCACHE`, runnerSharedCacheVariable naming the same path, and no `GOCACHEPROG` or the runner's
// verdict-cache program over that folder (runnerVerdictCache), as sharedBoxCacheBlock reads them.
func runnerSharedCache() string {
	cache := strings.TrimSpace(os.Getenv("GOCACHE"))
	if cache == "" || strings.TrimSpace(os.Getenv(runnerSharedCacheVariable)) != cache {
		return ""
	}
	if strings.TrimSpace(os.Getenv("GOCACHEPROG")) != "" && !runnerVerdictCache() {
		return ""
	}
	return cache
}

// cacheSaid is how the integrate job's lines name the Go cache its tests ran on.
func (job *integrateJobRun) cacheSaid() string {
	switch {
	case runnerDeclaredCache():
		return "the runner's declared Go cache"
	case runnerVerdictCache():
		return "the runner's shared Go cache through its verdict-cache program"
	case runnerSharedCache() != "":
		return "the runner's shared Go cache"
	}
	return "an empty Go cache with -count=1"
}
