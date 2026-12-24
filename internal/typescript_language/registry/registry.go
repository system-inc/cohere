// Package registry is the list of every rule cohere knows, read from the catalog the rule packages fill.
//
// The catalog is assembled rather than written down: each rule package registers its own rules in its own `init`
// (rule.Register). This package links none of them, so reading the catalog does not make a change to a rule a change
// to every package that reads it. A binary that wants the rules imports internal/typescript_language/every_rule.
package registry

import (
	"encoding/json"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// All returns every rule, as the framework holds it, in a stable order.
//
// Order is stable so that two runs over the same tree report findings in the same sequence, which
// is what makes a diff between them meaningful. `rule.Registered` sorts by name, so the order no
// longer depends on how a human kept a list tidy, nor on the order Go happens to run `init`.
func All() []rule.Entry {
	return rule.Registered()
}

// Names returns every registered rule's name, in the order All returns them.
func Names() []string {
	rules := All()
	names := make([]string, 0, len(rules))
	for _, registeredRule := range rules {
		names = append(names, registeredRule.Name)
	}
	return names
}

// Guards maps each rule that asks the settings about others to the ones it names (rule.Traits.Guards).
func Guards() map[string][]string {
	guards := map[string][]string{}
	for _, registeredRule := range All() {
		if len(registeredRule.Guards) > 0 {
			guards[registeredRule.Name] = registeredRule.Guards
		}
	}
	return guards
}

// Aliases maps each alias a rule declares (rule.Rule.Aliases) to the registered name it answers for, the
// spellings a disable directive may name a rule by besides its own.
func Aliases() map[string]string {
	aliases := map[string]string{}
	for _, registeredRule := range All() {
		for _, alias := range registeredRule.Aliases {
			aliases[alias] = registeredRule.Name
		}
	}
	return aliases
}

// Count is how many rules exist, for the coverage line.
func Count() int {
	return len(All())
}

// Options says how to decode each rule's configuration, and which rules cannot run without it.
//
// A rule declares its own options struct and only its own package knows that type, while the config
// layer holds JSON. A rule's registration carries the decoder across that gap, and this function
// only reshapes what the packages already declared.
//
// Required is the field that matters. `boundary-no-project-import` was enabled and inert for months
// under the gate cohere replaces: it declined every file when LibraryDirectory was empty, which is
// correct behavior for a misconfigured guard and indistinguishable from a rule with nothing to
// report. A liveness harness reporting `fixtures=54 live=53 dead=1` was the only thing that ever
// caught it. Marking such a rule required turns that silence into a failure.
//
// A rule that registers no decoder takes no options, which is the common case, and the config layer
// refuses any option written for it. Which decoder a rule registers is its arity (rule.Entry.Arity): Decode
// for one option element, DecodeOptionList for upstream's multi-element `context.options`. Every rule has an
// entry, so the config layer can hand back the rule's Unconfigured for a bare severity.
//
// This form knows no base, so a rule whose options name a place on disk can only take an absolute
// path from it and refuses a relative or absent one by name. The command uses OptionsAt.
func Options() settings.OptionsRegistry {
	return OptionsAt(rule.OptionsBase{})
}

// OptionsAt is Options for a run that knows where its config lives and which project it checks, so a
// rule registered with DecodeAt can anchor a relative path, or default an absent one, rather than
// matching nothing.
func OptionsAt(base rule.OptionsBase) settings.OptionsRegistry {
	options := settings.OptionsRegistry{}
	for _, entry := range rule.Registered() {
		ruleOptions := settings.RuleOptions{Required: entry.RequiresOptions, Unconfigured: entry.Unconfigured}
		// Bind reads base only under OptionArityAt, so handing it to every arity changes nothing for the others.
		decode := func(raw json.RawMessage) (rule.Bound, error) { return entry.Bind(raw, base) }
		switch entry.Arity {
		case rule.OptionArityOne, rule.OptionArityAt:
			ruleOptions.Decode = decode
		case rule.OptionArityList:
			ruleOptions.DecodeList = decode
		case rule.OptionArityNone:
			// No decoder: the config layer refuses any option element and binds the rule as Unconfigured.
		}
		options[entry.Name] = ruleOptions
	}
	return options
}
