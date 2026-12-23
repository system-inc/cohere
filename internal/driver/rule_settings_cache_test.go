package driver

import (
	"regexp"
	"strings"
)

// A rule may ask whether another rule is on for its file, or as severe in every linted file (rule.Context.RuleOnFor
// and RuleAsSevereEverywhere), so its cached verdict must not replay once the answer changes. The answers are carried
// by the findings cache's key, and these hold the command's key to it. program's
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
