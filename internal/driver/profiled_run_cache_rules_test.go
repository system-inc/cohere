//go:build cohere_rules && unix

package driver

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A profiled run does the work the same run without `--profile` does (#nxxaehc): after one edit it replays the same
// files' findings and types, over an unchanged tree it replays every file and never the run whole, and what it checked
// is there for the next run. A profile of a warm run once walked every file through every rule and said nothing.
//
// The runs are in this process, which holds one CPU profile at a time. No other test profiles this process: theirs
// profile the built binary.
func TestAProfiledRunReplaysWhatTheSameRunWithoutTheProfileDoes(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	profile := filepath.Join(test.TempDir(), "run.pprof")
	durations := regexp.MustCompile(`\d+(\.\d+)?(ms|s|µs)\b`)
	// What a run replayed and checked: its lint line and its count of types replayed, with no time in either.
	work := func(output string) string {
		lines := []string{}
		for line := range strings.SplitSeq(output, "\n") {
			if strings.HasPrefix(line, "lint: ") || strings.Contains(line, "semantic diagnostics replayed") {
				lines = append(lines, durations.ReplaceAllString(line, "T"))
			}
		}
		return strings.Join(lines, "\n")
	}
	edit := func(value string) {
		fixture.write("source/nested/b.ts", "import { a } from \"../a\";\nexport const b = a + "+value+";\n")
	}

	fixture.establishHit("--no-fix")

	// Nothing changed: every file replays, never the run whole, and the run says why.
	unchanged, _ := fixture.run(true, "--no-fix", "--profile", profile)
	if isRunCacheReplay(unchanged) {
		test.Fatalf("a profiled run was replayed whole, so its profile shows nothing:\n%s", unchanged)
	}
	if !strings.Contains(unchanged, "2 of 2 files replayed from cache") {
		test.Errorf("a profiled run over an unchanged tree did not replay every file:\n%s", unchanged)
	}
	if !strings.Contains(unchanged, "no input has changed, and a run given --profile is never replayed whole") {
		test.Errorf("the profiled run doesn't say why it was not replayed whole:\n%s", unchanged)
	}
	if output, _ := fixture.run(true, "--no-fix"); !isRunCacheReplay(output) {
		test.Errorf("a profiled run took the recorded run away, so the run after it did not replay:\n%s", output)
	}

	// One edit, with the flag and then without it.
	edit("2")
	profiled, _ := fixture.run(true, "--no-fix", "--profile", profile)
	requireCpuProfile(test, profile)
	recorded, _ := fixture.run(true, "--no-fix")
	if isRunCacheReplay(recorded) {
		test.Errorf("a profiled run was recorded whole, and the run after it replayed it:\n%s", recorded)
	}
	if !strings.Contains(recorded, "2 of 2 files replayed from cache") {
		test.Errorf("the run after a profiled one checked again what the profiled run had checked:\n%s", recorded)
	}
	edit("3")
	plain, _ := fixture.run(true, "--no-fix")
	if !strings.Contains(work(plain), "1 of 2 files replayed from cache") {
		test.Fatalf("one edit without the flag didn't replay the other file, so this proves nothing:\n%s", plain)
	}
	if work(profiled) != work(plain) {
		test.Errorf("one edit does other work under --profile\n--- with it\n%s\n--- without it\n%s",
			work(profiled), work(plain))
	}

	// The verdict is the cold run's.
	fixture.write("source/nested/b.ts", "import { a } from \"../a\";\ndebugger;\nexport const b = a + 4;\n")
	warm, warmExit := fixture.run(true, "--no-fix", "--profile", profile)
	cold, coldExit := fixture.run(false, "--no-fix")
	if coldExit != 1 || !strings.Contains(cold, "no-debugger") {
		test.Fatalf("a cold run reports no debugger, so this proves nothing (exit %d):\n%s", coldExit, cold)
	}
	if warmExit != coldExit || !strings.Contains(warm, "no-debugger") {
		test.Errorf("the profiled run exits %d where a cold one exits %d:\n%s", warmExit, coldExit, warm)
	}
}
