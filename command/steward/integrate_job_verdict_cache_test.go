package main

import (
	"testing"

	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// The runner's verdict-cache program over the shared folder joins the shared road (#dbtrzt6, Verdicts' D1): its exact
// form, its `--owned` folder `GOCACHE` and runnerSharedCacheVariable all one path. Every other program, Linux's form,
// one owning another folder or a stranger's, stays the declared road it is today, and the shared road with no program
// is as it was.
//
// Not parallel: each row sets the job's Go cache variables, which the roads read from the process's environment.
func TestTheRunnersVerdictCacheProgramJoinsTheSharedRoad(test *testing.T) {
	const folder = "/var/lib/loom/jobs/integrate/home/caches/go/1"
	for _, row := range []struct {
		name, program, shared string
		verdict, declared     bool
		sharedRoad            string
	}{
		{name: "no program", shared: folder, sharedRoad: folder},
		{name: "the verdict-cache program over the folder",
			program: "/usr/local/sbin/loom-job-runner verdict-cache - --owned " + folder + " /notes", shared: folder,
			verdict: true, sharedRoad: folder},
		{name: "a snapshot behind it",
			program: "/usr/local/sbin/loom-job-runner verdict-cache /snapshots/main --owned " + folder + " /notes",
			shared:  folder, verdict: true, sharedRoad: folder},
		{name: "its owned folder another",
			program: "/usr/local/sbin/loom-job-runner verdict-cache - --owned /elsewhere /notes", shared: folder,
			declared: true},
		{name: "the shared name another",
			program: "/usr/local/sbin/loom-job-runner verdict-cache - --owned " + folder + " /notes",
			shared:  "/elsewhere", declared: true},
		{name: "Linux's form", program: "/usr/local/sbin/loom-job-runner verdict-cache - " + folder, shared: folder,
			declared: true},
		{name: "another path to the runner",
			program: "/tmp/loom-job-runner verdict-cache - --owned " + folder + " /notes", shared: folder,
			declared: true},
		{name: "a stranger's program", program: "loom-job-runner gocacheprog shared layer", shared: folder,
			declared: true},
	} {
		// Not parallel: each row sets the job's Go cache variables, which the roads read from the process's
		// environment.
		test.Run(row.name, func(test *testing.T) {
			// The folder named, then the row's program over it; no go command runs here.
			own_go_cache.Set(test, folder)
			test.Setenv("GOCACHEPROG", row.program)
			test.Setenv(runnerSharedCacheVariable, row.shared)
			if verdict := runnerVerdictCache(); verdict != row.verdict {
				test.Errorf("runnerVerdictCache reads %v, want %v", verdict, row.verdict)
			}
			if declared := runnerDeclaredCache(); declared != row.declared {
				test.Errorf("runnerDeclaredCache reads %v, want %v", declared, row.declared)
			}
			if shared := runnerSharedCache(); shared != row.sharedRoad {
				test.Errorf("runnerSharedCache reads %q, want %q", shared, row.sharedRoad)
			}
		})
	}
}
