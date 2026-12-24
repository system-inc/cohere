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

// A guard off at the run's own top level has a line of RulesOffSomewhere only while a rule that names it among its
// Guards may run (#p607bhs): one some key of the settings names, by its name or with a plugin's prefix, at the top
// level, in an override or in a nested repository's settings, or one the run measures for readiness. With no rule to
// ask, no finding rests on where the guard is off. One an override decides keeps its line whoever asks, and so does
// every rule of a graph not told who asks.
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
	}{
		{"nobody asks", nil, []string{}},
		{"the asking rule is on", func(graph *program.Graph) {
			graph.LintConfiguration.Rules[ruleTrusting.Name] = on
		}, []string{settingsGuardName}},
		{"a key with a plugin's prefix turns the asking rule on", func(graph *program.Graph) {
			graph.LintConfiguration.Rules["plugin/"+ruleTrusting.Name] = on
		}, []string{settingsGuardName}},
		{"an override turns the asking rule on for one file", func(graph *program.Graph) {
			graph.LintConfiguration.Overrides = []settings.Override{{
				Files: []string{"open.ts"},
				Rules: map[string]settings.RuleSetting{ruleTrusting.Name: on},
			}}
		}, []string{settingsGuardName}},
		{"a nested repository turns the asking rule on", func(graph *program.Graph) {
			nested := filepath.Join(root, "late")
			graph.LintConfiguration.AttachNested([]settings.NestedRepository{{
				Directory:    nested,
				SettingsFile: filepath.Join(nested, "Cohere.ts"),
				Configuration: &settings.Configuration{
					Root: nested, Rules: map[string]settings.RuleSetting{ruleTrusting.Name: on},
				},
			}})
		}, []string{settingsGuardName}},
		{"the run measures the asking rule for readiness", func(graph *program.Graph) {
			graph.Readiness = &program.Readiness{Options: map[string][]json.RawMessage{ruleTrusting.Name: nil}}
		}, []string{settingsGuardName}},
		{"nobody asks and an override turns the guard off", func(graph *program.Graph) {
			graph.LintConfiguration.Rules[settingsGuardName] = on
			graph.LintConfiguration.Overrides = []settings.Override{{
				Files: []string{"early/**"},
				Rules: map[string]settings.RuleSetting{settingsGuardName: off},
			}}
		}, []string{settingsGuardName}},
		{"the graph isn't told who asks", func(graph *program.Graph) {
			graph.RegisteredGuards = nil
		}, []string{settingsGuardName, ruleTrusting.Name}},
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
			for _, line := range graph.RulesOffSomewhere() {
				quoted, rest, _ := strings.Cut(line, "\t")
				name, unquoteError := strconv.Unquote(quoted)
				if unquoteError != nil || !strings.HasPrefix(rest, `"early/early.ts"`) {
					test.Errorf("a line doesn't name a rule off for early/early.ts first: %q", line)
				}
				names = append(names, name)
			}
			if !reflect.DeepEqual(names, row.want) {
				test.Errorf("RulesOffSomewhere has lines for %q, want %q", names, row.want)
			}
		})
	}
}
