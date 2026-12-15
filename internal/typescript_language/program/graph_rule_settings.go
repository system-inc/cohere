package program

import (
	"fmt"
	"sort"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// ruleSettingsMemo is what the answers RuleSettingsFor hands a rule read once per graph, on the first ask: the
// registry's names as a set, and the distinct resolutions of the files the program lints. The configuration and the
// registry are the graph's when the first question is asked, which is after the command has set both.
type ruleSettingsMemo struct {
	registeredOnce sync.Once
	registered     map[string]bool

	lintedOnce sync.Once
	linted     []settings.Resolved

	// everywhere is RuleOnEverywhere's answer by rule name, filled as rules ask.
	everywhereMutex sync.Mutex
	everywhere      map[string]bool
}

// RuleSettingsFor is the rule.RuleSettings a rule is handed for a file the configuration resolved as resolution.
//
// RuleOnFor answers from resolution, the file's own settings with its overrides applied, and never from the rules
// the walk selected: a rule run only to measure Adamic readiness is selected while the configuration has it off.
// RuleOnEverywhere answers from the resolution of every file the program lints (lintedResolutions). With no
// configuration loaded both read every rule as off, since nothing has said any rule is on.
func (graph *Graph) RuleSettingsFor(resolution settings.Resolved) rule.RuleSettings {
	return fileRuleSettings{graph: graph, resolution: resolution}
}

// registersRule reports whether the registry holds ruleName, so a question about it can be answered. A name it does
// not hold reads as off, and panics under a test binary, where the walk names the panic as the asking rule's crash: a
// misspelled guard must fail the asking rule's fixtures, not read as a guard that is never on. With no registry,
// as a test that did not set one has, every name is answered from the configuration alone, as the walk's check of
// directive names is off then too.
func (graph *Graph) registersRule(question string, ruleName string) bool {
	if graph.RegisteredRuleNames == nil {
		return true
	}
	graph.ruleSettings.registeredOnce.Do(func() {
		graph.ruleSettings.registered = make(map[string]bool, len(graph.RegisteredRuleNames))
		for _, name := range graph.RegisteredRuleNames {
			graph.ruleSettings.registered[name] = true
		}
	})
	if graph.ruleSettings.registered[ruleName] {
		return true
	}
	if testing.Testing() {
		// Invariant: a rule asks only about rules the registry holds, so a name it does not hold is a misspelling, and
		// under a test binary the walk names this panic as the asking rule's crash, which fails its fixtures.
		panic(fmt.Sprintf("%s asked about %q, which is not a registered rule", question, ruleName))
	}
	return false
}

// lintedResolutions is the resolution of every file the program lints, one for each distinct resolution: each of
// ProjectFiles that no ignore pattern excludes. The whole program's, never the files a run walks, so a run scoped to
// one file answers RuleOnEverywhere as a whole run does.
func (graph *Graph) lintedResolutions() []settings.Resolved {
	graph.ruleSettings.lintedOnce.Do(func() {
		seen := map[*settings.ResolutionIdentity]bool{}
		for _, sourceFile := range graph.ProjectFiles() {
			resolution := graph.LintConfiguration.Resolve(sourceFile.FileName().AsString())
			if resolution.Ignored {
				continue
			}
			// A resolution with no identity is unique, so it is kept whatever came before it.
			if identity := resolution.Identity(); identity != nil {
				if seen[identity] {
					continue
				}
				seen[identity] = true
			}
			graph.ruleSettings.linted = append(graph.ruleSettings.linted, resolution)
		}
	})
	return graph.ruleSettings.linted
}

// ruleOnEverywhere reports whether every file the program lints has ruleName on. The configuration must be loaded.
func (graph *Graph) ruleOnEverywhere(ruleName string) bool {
	graph.ruleSettings.everywhereMutex.Lock()
	defer graph.ruleSettings.everywhereMutex.Unlock()
	if answer, answered := graph.ruleSettings.everywhere[ruleName]; answered {
		return answer
	}
	answer := true
	for _, resolution := range graph.lintedResolutions() {
		if !resolution.Enabled(ruleName) {
			answer = false
			break
		}
	}
	if graph.ruleSettings.everywhere == nil {
		graph.ruleSettings.everywhere = map[string]bool{}
	}
	graph.ruleSettings.everywhere[ruleName] = answer
	return answer
}

// RulesOffSomewhere is every registered rule that some file the program lints has off, sorted: exactly the rules
// RuleOnEverywhere answers false for. It is what the findings cache's key holds of RuleOnEverywhere, since a file
// added or removed can change the answer while no settings file and no asked file's bytes change. Nil with no
// configuration loaded, when RuleOnEverywhere answers false for every rule whatever the key holds.
func (graph *Graph) RulesOffSomewhere() []string {
	if graph.LintConfiguration == nil {
		return nil
	}
	off := []string{}
	for _, name := range graph.RegisteredRuleNames {
		if !graph.ruleOnEverywhere(name) {
			off = append(off, name)
		}
	}
	sort.Strings(off)
	return off
}
