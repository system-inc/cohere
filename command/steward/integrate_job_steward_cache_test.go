//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// With the runner's steward folder declared (runnerStewardCacheVariable) beside its shared Go cache, everything the
// integrate job keeps between jobs, the kept tree and the rerun record among them, is kept in the steward folder and
// none of it in go's folder (#8tpwy4t), and the account names the folder. A relative path there is refused before
// anything is laid.
func TestAnIntegrateJobKeepsItsFoldersInTheRunnersStewardFolder(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	shared := test.TempDir()
	steward := test.TempDir()
	environment := append(own_go_cache.Environment(nil, shared), runnerSharedCacheVariable+"="+shared,
		runnerStewardCacheVariable+"="+steward)
	merge := fixture.merged()
	ran := fixture.integrateJob(merge, environment...)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	want := integrateJobMarker + "kept folders in the runner's steward folder, " + steward +
		", out of go's cache folder\n"
	if !strings.Contains(ran.errors, want) {
		test.Errorf("the account doesn't say %q:\n%s", want, ran.errors)
	}
	for _, name := range []string{keptTreeName, rerunRecordName} {
		if _, statError := os.Stat(filepath.Join(steward, name)); statError != nil {
			test.Errorf("the steward folder %s holds no %s: %v", steward, name, statError)
		}
		if _, statError := os.Stat(filepath.Join(shared, name)); statError == nil {
			test.Errorf("go's cache folder %s holds %s, which belongs in the steward folder", shared, name)
		}
	}

	refused := fixture.integrateJob(merge, runnerStewardCacheVariable+"=relative/steward")
	if refused.exit != 2 || !strings.Contains(refused.errors, runnerStewardCacheVariable+`="relative/steward" is no `+
		"directory's whole path") {
		test.Errorf("a relative steward folder exited %d, want 2 naming it:\n%s", refused.exit, refused.errors)
	}
}

// The tests' script names the runner's steward folder as the home of the tests' Go cache (macBoxTestsGoCacheHomeLine)
// when the integrate job keeps no cache of its own, so what one job's tests compiled the next job's read: the runner
// empties the script's base before every job, and a tests' cache there built steward from nothing in every job
// (#stewtest). A job with a kept cache, or no steward folder, leaves the line as the script has it.
func TestTheTestsGoCacheIsKeptInTheRunnersStewardFolder(test *testing.T) {
	test.Parallel()
	steward := filepath.Join(test.TempDir(), "steward folder")
	for _, row := range []struct {
		cache, steward, want string
	}{
		{"", steward, "testsGoCacheHome=" + shellQuoted(steward)},
		{"/the/kept/cache", steward, macBoxTestsGoCacheHomeLine},
		{"", "", macBoxTestsGoCacheHomeLine},
	} {
		job := &integrateJobRun{tree: "/the/tree", scratch: "/the/scratch", git: "/the/git/bin/git", cache: row.cache,
			steward: row.steward}
		for name, script := range map[string]func() (string, error){"tests": job.gateScript, "build": job.buildScript} {
			written, scriptError := script()
			if scriptError != nil {
				test.Fatalf("the %s script with cache %q and steward folder %q: %v", name, row.cache, row.steward,
					scriptError)
			}
			if !strings.Contains(written, "\n"+row.want+"\n") {
				test.Errorf("the %s script with cache %q and steward folder %q doesn't hold %q", name, row.cache,
					row.steward, row.want)
			}
		}
	}
}
