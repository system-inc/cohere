// Package stub_rules is cohere's TypeScript rule catalog without the rules: one row per registered rule, with the
// name, aliases, option arity, whether it needs options and the package its Run lives in. A test binary that reads the
// catalog but judges no file registers these (Register) instead of linking every rule, so a change to a rule reruns
// only the binaries that link the rules. The table is generated from the real catalog by tools/generate, and a test in
// the registry's package refuses it when it differs.
package stub_rules

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// SettingsRow is one plugin whose settings the real rules read: the namespaces it is written under, its name, and the
// keys of its settings each of its rules declares, sorted.
type SettingsRow struct {
	Namespaces []string
	Plugin     string
	RuleKeys   map[string][]string
}

// Register registers a stub for every row of the table, and the settings every plugin reads, as the rule packages
// register what they stand for. It panics, as rule.Register does, when a rule of that name is already registered, so a
// binary linking the real rules cannot register the stubs beside them.
func Register() {
	registrants := make([]rule.Registrant, 0, len(Rows))
	for _, row := range Rows {
		registrants = append(registrants, row)
	}
	rule.Register(registrants...)
	for _, row := range SettingsRows {
		keysByRule := map[string]map[string]bool{}
		for ruleName, keys := range row.RuleKeys {
			keysByRule[ruleName] = map[string]bool{}
			for _, key := range keys {
				keysByRule[ruleName][key] = true
			}
		}
		rule.RegisterSettings(rule.SettingsRegistration{
			Namespaces: row.Namespaces,
			Split:      rule.SplitSettingsByRule(row.Plugin, func() map[string]map[string]bool { return keysByRule }),
			Plugin:     row.Plugin,
			RuleKeys:   func() map[string]map[string]bool { return keysByRule },
		})
	}
}
