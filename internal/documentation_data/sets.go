package documentation_data

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/library_sets"
)

// RuleSet is one rule set cohere carries, as a project that extends it alone sees it: the loader's own
// resolution, extends chain followed and plugin defaults applied, never a re-reading of the file.
type RuleSet struct {
	Name string `json:"name"`
	// Extends is what the set's own file names, in its order.
	Extends []string `json:"extends,omitempty"`
	// Plugins is every namespace the resolved chain declares.
	Plugins []string `json:"plugins,omitempty"`
	// RulesOn counts the resolved rules at warn or error, plugin defaults and the chain's included. It is
	// not CHANGELOG.md's per-set count, which counts the lines the set's own file turns on.
	RulesOn int `json:"rulesOn"`
	// Rules is every rule the resolved set names, off included, since an off is a ruling too. A generated set
	// carries none: it is shown by its inputs, Generated, since its rules are its consumers' rules again.
	Rules     []SetRule     `json:"rules,omitempty"`
	Overrides []SetOverride `json:"overrides,omitempty"`
	Generated *GeneratedSet `json:"generated,omitempty"`
}

// GeneratedSet is what a set written by a generator is made from, rather than the rules it holds: a library set
// (internal/settings/library_sets) is the strictest reading of the consumer chains that judge the library's code.
type GeneratedSet struct {
	// File is the set's committed file, from the module root, and Generator the command that writes it.
	File      string `json:"file"`
	Generator string `json:"generator"`
	// Library is the library the set judges from its own root, and RepresentativeFile the library file every
	// consumer chain is resolved on.
	Library            string `json:"library"`
	RepresentativeFile string `json:"representativeFile"`
	// Written counts the rule entries the set's own file writes over the set it extends.
	Written   int                 `json:"written"`
	Consumers []GeneratedConsumer `json:"consumers"`
	// Rankings is every ranking row the generator orders differing options by.
	Rankings []GeneratedRanking `json:"rankings"`
}

// GeneratedConsumer is one chain of sets that judges a library's code, and the repositories that put it there.
type GeneratedConsumer struct {
	Chain    string             `json:"chain"`
	Extends  []string           `json:"extends"`
	Mappings []GeneratedMapping `json:"mappings"`
}

// GeneratedMapping is one repository, and the file in it whose tsconfig paths map the library.
type GeneratedMapping struct {
	Repository string `json:"repository"`
	File       string `json:"file"`
}

// GeneratedRanking is one rule's ranking row: how the options its inputs set differently rank, and the allowance keys
// it intersects, by name.
type GeneratedRanking struct {
	Rule string   `json:"rule"`
	Kind string   `json:"kind"`
	Keys []string `json:"keys,omitempty"`
}

// SetRule is one rule's resolved setting in a set.
type SetRule struct {
	Name     string            `json:"name"`
	Severity string            `json:"severity"`
	Options  []json.RawMessage `json:"options,omitempty"`
}

// SetOverride is one glob-scoped block in a set's resolved chain.
type SetOverride struct {
	// DefinedIn is the set in the chain that wrote the block.
	DefinedIn string    `json:"definedIn"`
	Files     []string  `json:"files"`
	Reason    string    `json:"reason,omitempty"`
	Rules     []SetRule `json:"rules"`
}

// buildSets resolves every set, in name order.
func buildSets(inputs Inputs) ([]RuleSet, error) {
	sets := make([]RuleSet, 0, len(inputs.SetNames))
	for _, name := range inputs.SetNames {
		contents, setContentsError := inputs.SetContents(name)
		if setContentsError != nil {
			return nil, setContentsError
		}
		extends, ownExtendsError := ownExtends(contents)
		if ownExtendsError != nil {
			return nil, fmt.Errorf("documentation_data: %s: %w", name, ownExtendsError)
		}
		resolved, loadSetError := inputs.LoadSet(name)
		if loadSetError != nil {
			return nil, fmt.Errorf("documentation_data: resolving %s: %w", name, loadSetError)
		}

		set := RuleSet{
			Name:    name,
			Extends: extends,
			Plugins: append([]string(nil), resolved.Plugins...),
		}
		sort.Strings(set.Plugins)
		for _, setting := range resolved.Rules {
			if setting.Severity != settings.SeverityOff {
				set.RulesOn++
			}
		}
		if library, generated := generatedLibrary(inputs.GeneratedSets, name); generated {
			written, generatedSetError := generatedSet(library, inputs.Rankings, contents)
			if generatedSetError != nil {
				return nil, fmt.Errorf("documentation_data: %s: %w", name, generatedSetError)
			}
			set.Generated = &written
			sets = append(sets, set)
			continue
		}
		set.Rules = setRules(resolved.Rules)
		for _, override := range resolved.Overrides {
			set.Overrides = append(set.Overrides, SetOverride{
				DefinedIn: override.File,
				Files:     override.Files,
				Reason:    override.Reason,
				Rules:     setRules(override.Rules),
			})
		}
		sets = append(sets, set)
	}
	return sets, nil
}

// generatedLibrary is the library whose generated set is named name, if a generator writes it.
func generatedLibrary(libraries []library_sets.Library, name string) (library_sets.Library, bool) {
	for _, library := range libraries {
		if library.SetName() == name {
			return library, true
		}
	}
	return library_sets.Library{}, false
}

// generatedSet is a library set as its inputs show it, with contents, the set's own file, counted for the entries
// it writes.
func generatedSet(
	library library_sets.Library,
	rankings map[string]library_sets.Ranking,
	contents []byte,
) (GeneratedSet, error) {
	var file struct {
		Rules map[string]json.RawMessage `json:"rules"`
	}
	if decodeError := json.Unmarshal(contents, &file); decodeError != nil {
		return GeneratedSet{}, decodeError
	}
	set := GeneratedSet{
		File:               library_sets.SetsDirectory + "/" + library.SetFile,
		Generator:          library_sets.Generator,
		Library:            library.Name,
		RepresentativeFile: library.RepresentativeFile,
		Written:            len(file.Rules),
		Consumers:          make([]GeneratedConsumer, 0, len(library.Consumers)),
		Rankings:           make([]GeneratedRanking, 0, len(rankings)),
	}
	for _, consumer := range library.Consumers {
		mappings := make([]GeneratedMapping, 0, len(consumer.Mappings))
		for _, mapping := range consumer.Mappings {
			mappings = append(mappings, GeneratedMapping{Repository: mapping.Repository, File: mapping.File})
		}
		set.Consumers = append(set.Consumers, GeneratedConsumer{
			Chain:    consumer.Chain.Name,
			Extends:  consumer.Chain.Extends,
			Mappings: mappings,
		})
	}
	rules := make([]string, 0, len(rankings))
	for rule := range rankings {
		rules = append(rules, rule)
	}
	sort.Strings(rules)
	for _, rule := range rules {
		set.Rankings = append(set.Rankings, GeneratedRanking{
			Rule: rule,
			Kind: string(rankings[rule].Kind),
			Keys: slices.Sorted(maps.Keys(rankings[rule].Keys)),
		})
	}
	return set, nil
}

// setRules lists rule settings by name.
func setRules(settings map[string]settings.RuleSetting) []SetRule {
	rules := make([]SetRule, 0, len(settings))
	for name, setting := range settings {
		rules = append(rules, SetRule{Name: name, Severity: setting.Severity.String(), Options: setting.Options})
	}
	sort.Slice(rules, func(left, right int) bool { return rules[left].Name < rules[right].Name })
	return rules
}

// ownExtends reads a set file's `extends`, one name or a list.
func ownExtends(contents []byte) ([]string, error) {
	var file struct {
		Extends json.RawMessage `json:"extends"`
	}
	if decodeError := json.Unmarshal(contents, &file); decodeError != nil {
		return nil, decodeError
	}
	if len(file.Extends) == 0 {
		return nil, nil
	}
	var single string
	if decodeError := json.Unmarshal(file.Extends, &single); decodeError == nil {
		return []string{single}, nil
	}
	var many []string
	if decodeError := json.Unmarshal(file.Extends, &many); decodeError != nil {
		return nil, fmt.Errorf("extends is neither a name nor a list of names: %w", decodeError)
	}
	return many, nil
}
