package program_test

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestAGuardLessSevereInAFileWithdrawsTheTrustThere: a guard on everywhere is compared with the trusting rule file by
// file (#pkjhz78). WithdrawnTrusts names the first file by path where it only warns beside the rule's error, and none
// where the two are as severe as each other in every file. A guard off in some file is named for that one, whatever it
// is elsewhere. The findings key says nothing of a warning, which each file's own settings fingerprint holds, so
// turning a guard down judges only the files it is turned down for.
func TestAGuardLessSevereInAFileWithdrawsTheTrustThere(test *testing.T) {
	test.Parallel()
	root := rulePlaceProject(test)
	entries := rule_testing.EntriesOf(test, ruleTrusting)
	const guard, asker = settingsGuardName, "test-trusts-the-guard"
	type place struct {
		pattern, ruleName string
		severity          settings.Severity
	}
	const warn, off = settings.SeverityWarn, settings.SeverityOff
	for name, row := range map[string]struct {
		places    []place
		withdrawn string
		warns     bool
		keyed     int
	}{
		"both at an error": {},
		"the guard warns in two files": {
			places:    []place{{"late/**", guard, warn}, {"early/**", guard, warn}},
			withdrawn: "`early/early.ts` by the override for `early/**` in `Cohere.ts`", warns: true,
		},
		"both warn in one file": {
			places: []place{{"early/**", guard, warn}, {"early/**", asker, warn}},
		},
		"the guard warns in two files, and the rule in the first": {
			places:    []place{{"**/{early,late}.ts", guard, warn}, {"early/**", asker, warn}},
			withdrawn: "`late/late.ts` by the override for `**/{early,late}.ts` in `Cohere.ts`", warns: true,
		},
		"the guard warns where the rule is off": {
			places: []place{{"early/**", guard, warn}, {"early/**", asker, off}}, keyed: 1,
		},
		"the guard warns in the first file and is off in a later one": {
			places:    []place{{"early/**", guard, warn}, {"late/**", guard, off}},
			withdrawn: "`late/late.ts` by the override for `late/**` in `Cohere.ts`", keyed: 1,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			graph := rulePlaceGraph(test, root)
			for _, each := range row.places {
				graph.LintConfiguration.Overrides = append(graph.LintConfiguration.Overrides, settings.Override{
					Files: []string{each.pattern},
					Rules: map[string]settings.RuleSetting{each.ruleName: {Severity: each.severity}},
					File:  filepath.Join(root, "Cohere.ts"),
				})
			}
			withdrawn := graph.WithdrawnTrusts(entries)
			if row.withdrawn == "" {
				if len(withdrawn) != 0 {
					test.Errorf("WithdrawnTrusts is %+v, want none", withdrawn)
				}
			} else if len(withdrawn) != 1 || withdrawn[0].Off.Where() != row.withdrawn ||
				withdrawn[0].Warns != row.warns {
				test.Errorf("WithdrawnTrusts is %+v, want %s, a warning: %t", withdrawn, row.withdrawn, row.warns)
			}
			if keyed := graph.RulesOffSomewhere(); len(keyed) != row.keyed {
				test.Errorf("the findings key holds %q, want %d lines", keyed, row.keyed)
			}
		})
	}
}
