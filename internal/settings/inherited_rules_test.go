package settings

import "testing"

// A layer inherits what the layers below it wrote and nothing it writes itself, whichever order its own keys are read
// in, and of two spellings of one ruling in a base it always inherits from the first by name.
func TestALayerInheritsWhatStoodBeforeItWroteAnything(test *testing.T) {
	test.Parallel()
	reach := newRuleReach([]string{"x", "y"})
	rules := map[string]RuleSetting{
		"structure/x": {Severity: SeverityOff},
		"nexus/x":     {Severity: SeverityError},
		"nexus/y":     {Severity: SeverityError},
	}
	inherited := newInheritedRules(rules, reach)
	rules["nexus/y"] = RuleSetting{Severity: SeverityOff}
	rules["y"] = RuleSetting{Severity: SeverityOff}

	for _, asked := range []struct {
		name     string
		from     string
		severity Severity
	}{
		{"x", "nexus/x", SeverityError},
		{"structure/x", "structure/x", SeverityOff},
		{"nexus/y", "nexus/y", SeverityError},
		{"y", "nexus/y", SeverityError},
	} {
		from, setting, isInherited, _ := inherited.settingOf(asked.name)
		if !isInherited || from != asked.from || setting.Severity != asked.severity {
			test.Errorf("%q inherits %q at %v (%t), want %q at %v", asked.name, from, setting.Severity, isInherited,
				asked.from, asked.severity)
		}
	}
	if from, _, isInherited, _ := inherited.settingOf("z"); isInherited {
		test.Errorf("a rule no layer below wrote inherits from %q", from)
	}
}
