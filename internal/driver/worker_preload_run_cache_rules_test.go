//go:build cohere_rules

package driver

import (
	"strings"
	"testing"
)

// nexus/correctness-require-environment-entered-first judges a Worker's main by what the module it imports first does,
// so an edit to that module alone moves the main's verdict: a run over the cache an earlier tree left must say what a
// run with none says (#30a0wca).
func TestAWorkersMainIsJudgedAgainWhenItsPreloadMoves(test *testing.T) {
	test.Parallel()
	const ruleName = "nexus/correctness-require-environment-entered-first"
	const main = "source/worker/WorkerMain.ts"
	const preload = "source/worker/Preload.ts"
	const enter = "import '@nexus/source/environment/EnterCloudflareWorkerEnvironment';\n"
	const clock = "import { Clock } from '@nexus/source/time/Clock';\n"
	const prepared = "\nexport const Prepared = Clock;\n"
	for _, row := range []struct {
		name string
		// before is the preload's text, and after what the edit writes.
		before string
		after  string
		// first and second say whether the main is reported, before the edit and after it.
		first  bool
		second bool
	}{
		{name: "the preload enters no more", before: enter + clock + prepared, after: clock + prepared, second: true},
		{name: "the preload enters below another import", before: enter + clock + prepared,
			after: clock + enter + prepared, second: true},
		{name: "an older preload comes to enter", before: clock + prepared, after: enter + clock + prepared,
			first: true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.remove("source")
			for name, text := range map[string]string{
				"tsconfig.json":               settingsKeyTypeScript(settingsKeyNexus, `"libraries","source"`),
				"Cohere.ts":                   settingsKeyRules(map[string]string{ruleName: `"error"`}, ""),
				"source/worker/wrangler.toml": workerConfiguration("[]"),
				main:                          "import './Preload';\n\nexport const worker = 1;\n",
				preload:                       row.before,
				"libraries/nexus/source/environment/EnterCloudflareWorkerEnvironment.ts": "export {};\n",
				"libraries/nexus/source/time/Clock.ts":                                   "export const Clock = 1;\n",
			} {
				fixture.write(name, text)
			}
			fixture.commit()
			ruleSettingsCacheRecord(fixture)
			before, _ := fixture.run(true, "--no-fix", "--json")
			fixture.write(preload, row.after)
			fixture.commit()
			warm, warmExit := fixture.run(true, "--no-fix", "--json")
			cold, coldExit := fixture.run(false, "--no-fix", "--json")

			requireReport := func(when string, output string, want bool) {
				test.Helper()
				isReported := false
				for finding := range strings.Lines(ruleSettingsCacheFindings(output)) {
					isReported = isReported ||
						strings.Contains(finding, "/"+main+`"`) && strings.Contains(finding, ruleName)
				}
				if isReported != want {
					test.Errorf("%s, the main is reported: %t, want %t\n%s", when, isReported, want, output)
				}
			}
			requireReport("before the edit", before, row.first)
			requireReport("after it, with no cache", cold, row.second)
			requireReport("after it, over the cache", warm, row.second)
			if ruleSettingsCacheFindings(warm) != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
				test.Errorf("the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n--- cold\n%s",
					warmExit, coldExit, warm, cold)
			}
		})
	}
}
