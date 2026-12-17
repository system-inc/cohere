package driver

import (
	"encoding/json"
	"reflect"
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

// A worker that runs Next's build as OpenNext writes it, with Node's globals, is a known build and never a gap: the
// default view says nothing of it and counts no untraced worker, --verbose names it once, and --json carries it in
// the summary's knownBuilds, with no untracedWorkers among the gaps.
func TestAWorkerRunningNextsBuildIsAKnownBuildAndNoGap(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("wrangler.toml", "name = \"site\"\nmain = \".open-next/worker.js\"\n"+
		"compatibility_date = \"2026-07-26\"\ncompatibility_flags = [\"nodejs_compat\"]\n")
	fixture.write("open-next.config.ts", "export default {};\n")
	fixture.commit()
	line := "worker site runs .open-next/worker.js, Next's build of the app, which no workerd rule judges"

	plain, plainExit := fixture.runAs(inProcessRun{}, fixture.root, nil, "--no-fix", "--no-format", "--no-cache")
	if plainExit != 0 || strings.Contains(plain, "worker site") || strings.Contains(plain, "not traced") {
		test.Errorf("the default run exited %d, want 0 saying nothing of the worker:\n%s", plainExit, plain)
	}
	verbose, _ := fixture.runAs(inProcessRun{}, fixture.root, nil, "--no-fix", "--no-format", "--no-cache",
		"--verbose")
	if strings.Count(verbose, line) != 1 || strings.Contains(verbose, "can't trace") {
		test.Errorf("--verbose said %q %d times, want once, and no gap:\n%s", line, strings.Count(verbose, line),
			verbose)
	}
	jsonOutput, _ := fixture.runAs(inProcessRun{}, fixture.root, nil, "--no-fix", "--no-format", "--no-cache",
		"--json")
	var summary struct {
		Kind        string   `json:"kind"`
		KnownBuilds []string `json:"knownBuilds"`
		Gaps        struct {
			UntracedWorkers []string `json:"untracedWorkers"`
		} `json:"gaps"`
	}
	for _, record := range strings.Split(strings.TrimSpace(jsonOutput), "\n") {
		if strings.Contains(record, `"kind":"summary"`) {
			if decodeError := json.Unmarshal([]byte(record), &summary); decodeError != nil {
				test.Fatalf("the summary is no JSON: %v\n%s", decodeError, record)
			}
		}
	}
	if summary.Kind != "summary" || !reflect.DeepEqual(summary.KnownBuilds, []string{line}) ||
		summary.Gaps.UntracedWorkers != nil {
		test.Errorf("the --json summary carries %+v, want the one known build and no untraced worker:\n%s", summary,
			jsonOutput)
	}
}

// A run where neither worker rule, nexus/correctness-no-node-global-on-workerd and
// nexus/boundary-no-worker-translations-import, is on for any file reads no wrangler config: one that can't be parsed
// passes there, and fails the same run with either rule on, so the pass is both rules' being off.
func TestARunWithTheWorkerRulesOffReadsNoWranglerConfiguration(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name         string
		globals      string
		translations string
		wantFailure  bool
	}{
		{name: "the globals rule on", globals: "error", translations: "off", wantFailure: true},
		{name: "the translations rule on", globals: "off", translations: "error", wantFailure: true},
		{name: "both rules off", globals: "off", translations: "off", wantFailure: false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{`+
				`"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off",`+
				`"no-debugger":"error","no-var":"error",`+
				`"nexus/correctness-no-node-global-on-workerd":"`+row.globals+`",`+
				`"nexus/boundary-no-worker-translations-import":"`+row.translations+`"}}`))
			fixture.write("source/worker/WorkerMain.ts", "export const worker = 1;\n")
			fixture.write("source/worker/wrangler.toml", "main = \"WorkerMain.ts\n")
			fixture.commit()
			output, exit := fixture.run(false, "--no-fix")
			failed := exit != 0 && strings.Contains(strings.ToLower(output), "finding which files run on workerd: ")
			if failed != row.wantFailure || (!row.wantFailure && (exit != 0 || strings.Contains(output, "workers:"))) {
				test.Errorf("%s, the run exited %d, want it to fail on the config %v:\n%s",
					row.name, exit, row.wantFailure, output)
			}
		})
	}
}

// A worker's main that loads a translations file is reported once a wrangler config names that main, and the same
// files with no wrangler config are no worker's and report nothing, since which files run on a worker is the configs'
// fact and never a folder's.
func TestAWorkerLoadingTranslationsIsReportedOnlyWhereAWranglerConfigNamesIt(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name       string
		wrangler   bool
		wantReport bool
	}{
		{name: "a wrangler config names the main", wrangler: true, wantReport: true},
		{name: "no wrangler config", wrangler: false, wantReport: false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{`+
				`"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off",`+
				`"nexus/boundary-no-worker-translations-import":"error"}}`))
			fixture.write("source/orders/translations/en.ts", "export const orderTitle = 'Orders';\n")
			fixture.write("source/worker/WorkerMain.ts",
				"import { orderTitle } from '../orders/translations/en';\nexport const worker = orderTitle;\n")
			if row.wrangler {
				fixture.write("source/worker/wrangler.toml", workerConfiguration("[]"))
			}
			fixture.commit()
			output, _ := fixture.run(false, "--no-fix")
			want := "This import loads source/orders/translations/en.ts, a translations file, and this file runs on " +
				"workerd from source/worker/WorkerMain.ts (source/worker/wrangler.toml)"
			if strings.Contains(output, want) != row.wantReport {
				test.Errorf("%s, the run reported %q %v, want %v:\n%s", row.name, want, strings.Contains(output, want),
					row.wantReport, output)
			}
		})
	}
}
