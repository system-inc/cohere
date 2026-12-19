package registry

import (
	"bytes"
	"os"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/stub_rules"
)

const regenerateStubTable = "go run ./command/steward exec -- go run ./internal/typescript_language/stub_rules/tools/generate"

// A test binary that registers the stub table (stub_rules.Register) in place of the rules judges against the table's
// catalog, so a rule added, renamed or reshaped without regenerating the table would leave those tests judging an old
// one. This binary links every rule, so it holds the table to the real catalog: every rule's name, aliases, option
// arity, whether it needs options and the package its Run lives in.
func TestTheStubTableIsTheRegisteredCatalog(test *testing.T) {
	test.Parallel()
	real := map[string]rule.Entry{}
	for _, entry := range rule.Registered() {
		real[entry.Name] = entry
	}
	if len(real) == 0 {
		test.Fatal("no rule is registered, so this test compared nothing")
	}
	stubbed := map[string]rule.Stub{}
	for _, row := range stub_rules.Rows {
		stubbed[row.Name] = row
	}
	for name, entry := range real {
		row, isStubbed := stubbed[name]
		switch {
		case !isStubbed:
			test.Errorf(
				"rule %q has no row in the stub table, so a test binary on the stubs would not know it exists: "+
					"regenerate with `%s`",
				name,
				regenerateStubTable,
			)
		case !slices.Equal(row.Aliases, entry.Aliases) || row.Arity != entry.Arity ||
			row.RequiresOptions != entry.RequiresOptions || row.RunPackage != entry.RunPackage:
			test.Errorf("rule %q differs from its row in the stub table (aliases %v, arity %q, requires options %t, "+
				"run package %q): regenerate with `%s`", name, entry.Aliases, entry.Arity, entry.RequiresOptions,
				entry.RunPackage, regenerateStubTable)
		}
	}
	for name := range stubbed {
		if _, isRegistered := real[name]; !isRegistered {
			test.Errorf("the stub table has a row for %q, which no rule registers: regenerate with `%s`",
				name, regenerateStubTable)
		}
	}
	registrations := rule.RegisteredSettings()
	if len(registrations) != len(stub_rules.SettingsRows) {
		test.Errorf("%d plugins' settings are read and the stub table has %d: regenerate with `%s`",
			len(registrations), len(stub_rules.SettingsRows), regenerateStubTable)
	}
	for _, registration := range registrations {
		matched := slices.ContainsFunc(stub_rules.SettingsRows, func(row stub_rules.SettingsRow) bool {
			if row.Plugin != registration.Plugin || !slices.Equal(row.Namespaces, registration.Namespaces) ||
				len(row.RuleKeys) != len(registration.RuleKeys()) {
				return false
			}
			for ruleName, keys := range registration.RuleKeys() {
				if len(row.RuleKeys[ruleName]) != len(keys) {
					return false
				}
				for _, key := range row.RuleKeys[ruleName] {
					if !keys[key] {
						return false
					}
				}
			}
			return true
		})
		if !matched {
			test.Errorf("the settings %s reads differ from the stub table's row for it: regenerate with `%s`",
				registration.Plugin, regenerateStubTable)
		}
	}
	// The committed file is also the generator's exact output, so a hand edit or a stale format is refused.
	generated, generateError := stub_rules.GenerateTable()
	if generateError != nil {
		test.Fatal(generateError)
	}
	committed, readError := os.ReadFile("../stub_rules/table.go")
	if readError != nil {
		test.Fatal(readError)
	}
	if !bytes.Equal(generated, committed) {
		test.Errorf(
			"the committed stub table is not what the generator writes: regenerate with `%s`",
			regenerateStubTable,
		)
	}
}
