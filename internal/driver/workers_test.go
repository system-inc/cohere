package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// workerConfiguration is a wrangler.toml for the fixture's worker, whose main sits beside it, with flags as written.
func workerConfiguration(flags string) string {
	return "name = \"fixture\"\nmain = \"WorkerMain.ts\"\ncompatibility_date = \"2026-07-26\"\n" +
		"compatibility_flags = " + flags + "\n"
}

// A wrangler config decides what a run judges, so it is an input of the run cache (#4j38rwd): an edit adding
// nodejs_compat judges the files again, and so does a config created where the recorded run looked for one and found
// none. The run's account line says what it found, and the cold run says the same.
func TestAWranglerConfigEditedOrCreatedJudgesAgain(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		before string
		after  string
		want   string
	}{
		{
			name:   "nodejs_compat added",
			before: workerConfiguration("[]"),
			after:  workerConfiguration("[\"nodejs_compat\"]"),
			want:   "workers: source/worker/wrangler.toml runs source/worker/WorkerMain.ts with Node's globals",
		},
		{
			name:  "a config created",
			after: workerConfiguration("[]"),
			want:  "workers: source/worker/wrangler.toml runs source/worker/WorkerMain.ts\n",
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.write("source/worker/WorkerMain.ts", "export const worker = 1;\n")
			if row.before != "" {
				fixture.write("source/worker/wrangler.toml", row.before)
			}
			fixture.commit()

			// A run over files written this second is not recorded, so the second run records and the third replays.
			fixture.run(true, "--no-fix")
			fixture.establishHit("--no-fix")

			fixture.write("source/worker/wrangler.toml", row.after)
			warm, warmExit := fixture.run(true, "--no-fix")
			cold, coldExit := fixture.run(false, "--no-fix")
			if isRunCacheReplay(warm) {
				test.Fatalf("a run after the wrangler config changed replayed the run before it:\n%s", warm)
			}
			if !strings.Contains(cold, row.want) || !strings.Contains(warm, row.want) || warmExit != coldExit {
				test.Errorf("want %q said by both runs, with one exit:\n--- warm (exit %d)\n%s\n--- cold (exit %d)\n%s",
					row.want, warmExit, warm, coldExit, cold)
			}
		})
	}
}

// A wrangler config whose main names a build's output, a file no program holds, is a gap the run names and never a
// failure: the run passes, says the worker it can't trace on a line of its own in the default view, and counts it on
// the footer.
func TestAWorkerWhoseMainTheProgramDoesntHoldIsANamedGap(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("wrangler.toml",
		"name = \"site\"\nmain = \".open-next/worker.js\"\ncompatibility_date = \"2026-07-26\"\n")
	fixture.commit()
	output, exit := fixture.runAs(inProcessRun{}, fixture.root, nil, "--no-fix", "--no-format", "--no-cache")
	line := "worker site runs .open-next/worker.js, which cohere can't trace, so nothing is judged as its code\n"
	if exit != 0 || !strings.Contains(output, line) || !strings.Contains(output, "⚠ 1 worker not traced") {
		test.Errorf("the run exited %d, want 0 with the line %q and the footer's count:\n%s", exit, line, output)
	}
}

// A run where nexus/correctness-no-node-global-on-workerd is on for no file reads no wrangler config: one that can't
// be parsed passes there, and fails the same run with the rule on, so the pass is the rule's being off.
func TestARunWithTheWorkerdRuleOffReadsNoWranglerConfiguration(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name        string
		setting     string
		wantFailure bool
	}{
		{name: "the rule on", setting: "error", wantFailure: true},
		{name: "the rule off", setting: "off", wantFailure: false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{`+
				`"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off",`+
				`"no-debugger":"error","no-var":"error",`+
				`"nexus/correctness-no-node-global-on-workerd":"`+row.setting+`"}}`))
			fixture.write("source/worker/WorkerMain.ts", "export const worker = 1;\n")
			fixture.write("source/worker/wrangler.toml", "main = \"WorkerMain.ts\n")
			fixture.commit()
			output, exit := fixture.run(false, "--no-fix")
			failed := exit != 0 && strings.Contains(strings.ToLower(output), "finding which files run on workerd: ")
			if failed != row.wantFailure || (!row.wantFailure && (exit != 0 || strings.Contains(output, "workers:"))) {
				test.Errorf("with the rule %s the run exited %d, want it to fail on the config %v:\n%s",
					row.setting, exit, row.wantFailure, output)
			}
		})
	}
}
