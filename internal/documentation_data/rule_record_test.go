package documentation_data

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Every name the committed record holds is a rule now or is listed as retired, so a rule that left without its line is
// red here after every generator has run, and so is one whose line was lost later, in a merge say. That the record
// holds every rule and every retired name is TestTheRenderedFilesAreCurrent.
func TestEveryRecordedRuleIsHereOrListedAsRetired(test *testing.T) {
	test.Parallel()
	inputs := sourceInputs(test)
	if len(inputs.RuleRecord) < len(inputs.Registrations) {
		test.Errorf("the record holds %d names, fewer than the registry's %d", len(inputs.RuleRecord),
			len(inputs.Registrations))
	}
	for _, name := range UnlistedRetirements(inputs) {
		test.Error(UnlistedRetirementMessage(name))
	}
}

// recordWorld is a small cohere: its rules, the names it lists as retired, and the names its record holds.
type recordWorld struct {
	rules    []string
	retired  []string
	recorded []string
}

// inputs is what renderRuleRecord and UnlistedRetirements read of world, its record holding recorded.
func (world recordWorld) inputs(recorded []string) Inputs {
	inputs := Inputs{RetiredRules: world.retired, RuleRecord: recorded}
	for _, name := range world.rules {
		inputs.Registrations = append(inputs.Registrations, rule.Entry{Traits: rule.Traits{Name: name}})
	}
	return inputs
}

// A name leaves the record by hand alone: written again and again it holds what it held, today's rules and the retired
// ones. So a rule that left, or was renamed, is said until its line is there, however often the files are written.
func TestTheRuleRecordKeepsEveryNameUntilAPersonTakesItOut(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		world recordWorld
		// unlisted is the names said to be gone, and written the record as the generator leaves it.
		unlisted []string
		written  []string
	}{
		"nothing changed": {
			world:   recordWorld{rules: []string{"a", "c"}, retired: []string{"b"}, recorded: []string{"a", "b", "c"}},
			written: []string{"a", "b", "c"},
		},
		"a rule left and its line was forgotten": {
			world:    recordWorld{rules: []string{"a"}, retired: []string{"b"}, recorded: []string{"a", "b", "c"}},
			unlisted: []string{"c"},
			written:  []string{"a", "b", "c"},
		},
		"a rule left with its line": {
			world:   recordWorld{rules: []string{"a"}, retired: []string{"b", "c"}, recorded: []string{"a", "b", "c"}},
			written: []string{"a", "b", "c"},
		},
		"a retired rule's line was lost later": {
			world:    recordWorld{rules: []string{"a", "c"}, recorded: []string{"a", "b", "c"}},
			unlisted: []string{"b"},
			written:  []string{"a", "b", "c"},
		},
		"the record's line of a retired rule was lost": {
			world:   recordWorld{rules: []string{"a", "c"}, retired: []string{"b"}, recorded: []string{"a", "c"}},
			written: []string{"a", "b", "c"},
		},
		"a rule no release had left, and its line was deleted from the record": {
			world:   recordWorld{rules: []string{"a"}, retired: []string{"b"}, recorded: []string{"a", "b"}},
			written: []string{"a", "b"},
		},
		"a rule was renamed without its line": {
			world:    recordWorld{rules: []string{"a", "d"}, retired: []string{"b"}, recorded: []string{"a", "b", "c"}},
			unlisted: []string{"c"},
			written:  []string{"a", "b", "c", "d"},
		},
		"a rule was renamed with its line": {
			world: recordWorld{
				rules:    []string{"a", "d"},
				retired:  []string{"b", "c"},
				recorded: []string{"a", "b", "c"},
			},
			written: []string{"a", "b", "c", "d"},
		},
		"a new rule isn't recorded yet": {
			world: recordWorld{
				rules:    []string{"a", "c", "d"},
				retired:  []string{"b"},
				recorded: []string{"a", "b", "c"},
			},
			written: []string{"a", "b", "c", "d"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			recorded := row.world.recorded
			// Twice, since what the first writing loses only the second can miss.
			for range 2 {
				inputs := row.world.inputs(recorded)
				if unlisted := UnlistedRetirements(inputs); !slices.Equal(unlisted, row.unlisted) {
					test.Errorf("with %v recorded, %v read as gone and unlisted, want %v", recorded, unlisted,
						row.unlisted)
				}
				recorded = readRuleRecord(renderRuleRecord(inputs))
				if !slices.Equal(recorded, row.written) {
					test.Errorf("the record is written as %v, want %v", recorded, row.written)
				}
			}
		})
	}
}
