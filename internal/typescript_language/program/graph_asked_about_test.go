package program_test

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// A guard off at the run's own top level has a line of RulesWeakenedSomewhere only while a rule that names it among its
// Guards may run (#p607bhs): one some key of the settings names, by its name or with a plugin's prefix, at the top
// level, in an override or in a nested repository's settings, or one the run measures for readiness. With no rule to
// ask, no finding rests on where the guard is off. One an override turns off keeps its line whoever asks, and one that
// only warns has a line while another may ask, wherever it was turned down (#pkjhz78). Every rule of a graph not told
// who asks has one.
func TestARuleOffAtTheTopLevelHasALineOnlyWhileAnotherMayAskAboutIt(test *testing.T) {
	test.Parallel()
	root := rulePlaceProject(test)
	on := settings.RuleSetting{Severity: settings.SeverityError}
	off := settings.RuleSetting{Severity: settings.SeverityOff}
	for _, row := range []struct {
		name string
		// arrange changes a graph whose settings turn the guard off and name no other rule, nil for no change.
		arrange func(graph *program.Graph)
		want    []string
		// severity is what every line says a rule is.
		severity settings.Severity
	}{
		{"nobody asks", nil, []string{}, settings.SeverityOff},
		{"the asking rule is on", func(graph *program.Graph) {
			graph.LintConfiguration.Rules[ruleTrusting.Name] = on
		}, []string{settingsGuardName}, settings.SeverityOff},
		{"a key with a plugin's prefix turns the asking rule on", func(graph *program.Graph) {
			graph.LintConfiguration.Rules["plugin/"+ruleTrusting.Name] = on
		}, []string{settingsGuardName}, settings.SeverityOff},
		{"an override turns the asking rule on for one file", func(graph *program.Graph) {
			graph.LintConfiguration.Overrides = []settings.Override{{
				Files: []string{"open.ts"},
				Rules: map[string]settings.RuleSetting{ruleTrusting.Name: on},
			}}
		}, []string{settingsGuardName}, settings.SeverityOff},
		{"a nested repository turns the asking rule on", func(graph *program.Graph) {
			nested := filepath.Join(root, "late")
			graph.LintConfiguration.AttachNested([]settings.NestedRepository{{
				Directory:    nested,
				SettingsFile: filepath.Join(nested, "Cohere.ts"),
				Configuration: &settings.Configuration{
					Root: nested, Rules: map[string]settings.RuleSetting{ruleTrusting.Name: on},
				},
			}})
		}, []string{settingsGuardName}, settings.SeverityOff},
		{"the run measures the asking rule for readiness", func(graph *program.Graph) {
			graph.Readiness = &program.Readiness{Options: map[string][]json.RawMessage{ruleTrusting.Name: nil}}
		}, []string{settingsGuardName}, settings.SeverityOff},
		{"nobody asks and an override turns the guard off", func(graph *program.Graph) {
			graph.LintConfiguration.Rules[settingsGuardName] = on
			graph.LintConfiguration.Overrides = []settings.Override{{
				Files: []string{"early/**"},
				Rules: map[string]settings.RuleSetting{settingsGuardName: off},
			}}
		}, []string{settingsGuardName}, settings.SeverityOff},
		{"nobody asks and an override has the guard only warn", func(graph *program.Graph) {
			graph.LintConfiguration.Rules[settingsGuardName] = on
			graph.LintConfiguration.Overrides = []settings.Override{{
				Files: []string{"early/**"},
				Rules: map[string]settings.RuleSetting{settingsGuardName: {Severity: settings.SeverityWarn}},
			}}
		}, []string{}, settings.SeverityWarn},
		{"the asking rule is on and the guard only warns", func(graph *program.Graph) {
			graph.LintConfiguration.Rules[ruleTrusting.Name] = on
			graph.LintConfiguration.Rules[settingsGuardName] = settings.RuleSetting{Severity: settings.SeverityWarn}
		}, []string{settingsGuardName}, settings.SeverityWarn},
		{"the graph isn't told who asks", func(graph *program.Graph) {
			graph.RegisteredGuards = nil
		}, []string{settingsGuardName, ruleTrusting.Name}, settings.SeverityOff},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			graph := rulePlaceGraph(test, root)
			graph.LintConfiguration = &settings.Configuration{
				Root: root, Rules: map[string]settings.RuleSetting{settingsGuardName: off},
			}
			graph.RegisteredGuards = map[string][]string{ruleTrusting.Name: ruleTrusting.Guards}
			if row.arrange != nil {
				row.arrange(graph)
			}
			names := []string{}
			where := strconv.Quote(row.severity.String()) + "\t\"early/early.ts\""
			for _, line := range graph.RulesWeakenedSomewhere() {
				quoted, rest, _ := strings.Cut(line, "\t")
				name, unquoteError := strconv.Unquote(quoted)
				if unquoteError != nil || !strings.HasPrefix(rest, where) {
					test.Errorf("a line doesn't say a rule is %s for early/early.ts first: %q", row.severity, line)
				}
				names = append(names, name)
			}
			if !reflect.DeepEqual(names, row.want) {
				test.Errorf("RulesWeakenedSomewhere has lines for %q, want %q", names, row.want)
			}
		})
	}
}
