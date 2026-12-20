package driver

import (
	"regexp"
	"strings"
)

// A rule may ask whether another rule is on for its file or for every linted file (rule.Context.RuleOnFor and
// RuleOnEverywhere), so its cached verdict must not replay once the answer changes. The answers are carried by the
// findings cache's key, and these hold the command's key to it. program's
// TestAMovedKeyReRunsARuleWhoseGuardWasTurnedOff holds that a moved key gives the asking rule the new answer on a
// warm run.

// ruleSettingsCacheFindings is the findings of a `--json` run, one per line, so a warm run and a cold one can be
// compared without what describes the invocation.
func ruleSettingsCacheFindings(output string) string {
	finding := regexp.MustCompile(`"path":"[^"]*","line":\d+,"column":\d+,"severity":"\w+","rule":"[^"]+"`)
	return strings.Join(finding.FindAllString(output, -1), "\n")
}

// ruleSettingsCacheRecord runs until an unchanged tree replays, so the findings are on record: a run over files
// written this second is not recorded.
func ruleSettingsCacheRecord(fixture *runCacheFixture) {
	fixture.test.Helper()
	fixture.run(true, "--no-fix")
	fixture.run(true, "--no-fix")
	if output, _ := fixture.run(true, "--no-fix"); !isRunCacheReplay(output) {
		fixture.test.Fatalf(
			"an unchanged tree did not replay, so the findings may never have been recorded:\n%s",
			output,
		)
	}
}

// ruleSettingsCacheHoldWarmToCold runs warm and cold, requires the warm run to say the findings key moved, and holds
// its findings and exit to the cold run's.
func ruleSettingsCacheHoldWarmToCold(fixture *runCacheFixture, change string) {
	fixture.test.Helper()
	warm, warmExit := fixture.run(true, "--no-fix", "--json")
	cold, coldExit := fixture.run(false, "--no-fix", "--json")
	if want := `"findingsMissReason":"the findings on record were taken under another key: the configuration`; !strings.
		Contains(warm, want) {
		fixture.test.Errorf("after %s the findings key did not move (%s), so a rule asking about another "+
			"rule's settings would replay its old verdict:\n%s", change, want, warm)
	}
	if ruleSettingsCacheFindings(warm) != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
		fixture.test.Errorf("after %s the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n"+
			"--- cold\n%s", change, warmExit, coldExit, warm, cold)
	}
}
