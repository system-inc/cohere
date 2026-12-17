package library_sets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// SetsDirectory is where the sets are kept, from the module root.
const SetsDirectory = "internal/settings/sets"

// Generator is the command that writes the library sets, from the module root.
const Generator = "internal/settings/sets/tools/generate_libraries"

// ticket is the ruling every generated reason names.
const ticket = "#c8hbhd2"

// Report is what one library set holds and what its union left out, for the generator to print.
type Report struct {
	SetFile string
	// RulesOn is every rule the set turns on, and Written the rule entries it writes over cohere:typescript.
	RulesOn int
	Written int
	// Dropped is each override, ignore and settings block a consumer chain gives that another does not, which
	// the set leaves out.
	Dropped []string
}

// Build is every library set's file, keyed by its path from the module root and house-formatted, and what each
// holds. registeredNames are the registered rules, so a chain loads as a command loads it; scratch is a directory
// the consumer chains' settings files are written into and removed from.
func Build(scratch string, registeredNames []string) (map[string][]byte, []Report, error) {
	base, baseError := loadBase(scratch, registeredNames)
	if baseError != nil {
		return nil, nil, baseError
	}
	chains := map[string]*settings.Configuration{}
	files := map[string][]byte{}
	reports := make([]Report, 0, len(Libraries))
	for _, library := range Libraries {
		resolutions := make([]chainResolution, 0, len(library.Consumers))
		for _, consumer := range library.Consumers {
			configuration, loaded := chains[consumer.Chain.Name]
			if !loaded {
				var loadChainError error
				configuration, loadChainError = loadChain(scratch, consumer.Chain, registeredNames)
				if loadChainError != nil {
					return nil, nil, loadChainError
				}
				chains[consumer.Chain.Name] = configuration
			}
			resolved := configuration.Resolve(filepath.Join(scratch, filepath.FromSlash(library.RepresentativeFile)))
			if resolved.Ignored {
				return nil, nil, fmt.Errorf("library_sets: %s ignores %s, the file %s is judged by",
					consumer.Chain.Name, library.RepresentativeFile, library.Name)
			}
			resolutions = append(resolutions, chainResolution{
				chain:         consumer.Chain,
				configuration: configuration,
				resolved:      resolved,
			})
		}
		contents, report, writeSetError := writeSet(library, base, scratch, resolutions)
		if writeSetError != nil {
			return nil, nil, writeSetError
		}
		files[SetsDirectory+"/"+library.SetFile] = contents
		reports = append(reports, report)
	}
	return files, reports, nil
}

// chainResolution is one consumer chain, loaded, and its resolution on the library's representative file.
type chainResolution struct {
	chain         ConsumerChain
	configuration *settings.Configuration
	resolved      settings.Resolved
}

// baseSet is cohere:typescript as a library set inherits it: loaded, the rule keys its chain writes, which a
// library set departs from where it sets one differently, and the files of its chain.
type baseSet struct {
	configuration *settings.Configuration
	written       map[string]settings.RuleSetting
	layerPaths    map[string]bool
}

func loadBase(scratch string, registeredNames []string) (baseSet, error) {
	configuration, loadError := loadChain(scratch, ConsumerChain{
		Name:    librarySetBase,
		Extends: []string{librarySetBase},
	}, registeredNames)
	if loadError != nil {
		return baseSet{}, loadError
	}
	layers, readLayersError := settings_chain.ReadLayers(librarySetBase, "", "", nil)
	if readLayersError != nil {
		return baseSet{}, readLayersError
	}
	base := baseSet{
		configuration: configuration,
		written:       map[string]settings.RuleSetting{},
		layerPaths:    map[string]bool{},
	}
	for _, layer := range layers {
		base.layerPaths[layer.Path] = true
		for name := range layer.Raw.Rules {
			base.written[name] = configuration.Rules[name]
		}
	}
	return base, nil
}

// loadChain loads chain as a project whose own file names it under `extends` and nothing else, written into
// scratch and removed again.
func loadChain(scratch string, chain ConsumerChain, registeredNames []string) (*settings.Configuration, error) {
	extends, marshalError := json.Marshal(map[string][]string{"extends": chain.Extends})
	if marshalError != nil {
		return nil, marshalError
	}
	path := filepath.Join(scratch, "Consumer.json")
	if writeError := os.WriteFile(path, extends, 0o644); writeError != nil {
		return nil, writeError
	}
	configuration, loadError := settings.LoadFor(path, "", "", registeredNames)
	if removeError := os.Remove(path); removeError != nil && loadError == nil {
		loadError = removeError
	}
	if loadError != nil {
		return nil, fmt.Errorf("library_sets: loading %s, %s: %w", chain.Name, strings.Join(chain.Extends, ", "),
			loadError)
	}
	return configuration, nil
}

// setFile is a library set as it is written, its keys in the order the house sets keep them.
type setFile struct {
	Extends        string                     `json:"extends"`
	Settings       map[string]json.RawMessage `json:"settings,omitempty"`
	IgnorePatterns []ignoreEntryFile          `json:"ignorePatterns,omitempty"`
	Departures     map[string]string          `json:"departures,omitempty"`
	Rules          map[string]json.RawMessage `json:"rules"`
	Overrides      []overrideFile             `json:"overrides,omitempty"`
}

type ignoreEntryFile struct {
	Pattern string `json:"pattern"`
	Reason  string `json:"reason,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Check   string `json:"check,omitempty"`
}

type overrideFile struct {
	Files  []string                   `json:"files"`
	Rules  map[string]json.RawMessage `json:"rules"`
	Reason string                     `json:"reason,omitempty"`
}

// writeSet is one library's set, house-formatted, and its report.
func writeSet(
	library Library,
	base baseSet,
	scratch string,
	resolutions []chainResolution,
) ([]byte, Report, error) {
	report := Report{SetFile: library.SetFile}
	chainNames := make([]string, 0, len(resolutions))
	for _, resolution := range resolutions {
		chainNames = append(chainNames, resolution.chain.Name)
	}
	baseResolved := base.configuration.Resolve(filepath.Join(scratch, filepath.FromSlash(library.RepresentativeFile)))

	union, unionError := unionOf(library, baseResolved, resolutions)
	if unionError != nil {
		return nil, report, unionError
	}
	file := setFile{Extends: librarySetBase, Rules: map[string]json.RawMessage{}, Departures: map[string]string{}}
	for _, name := range sortedKeys(union) {
		ruling := union[name]
		report.RulesOn++
		inherited, inheritedConfigured := baseResolved.Rules[name]
		if inheritedConfigured && sameSetting(ruling.setting, inherited) {
			continue
		}
		written, isWritten := base.written[name]
		if isWritten && ruling.setting.Options == nil && written.Options != nil {
			// A bare severity keeps the options it inherits, so the set could not say "no options" over these.
			return nil, report, fmt.Errorf("library_sets: %s: %s resolves to no options, and %s gives it %s, which "+
				"a bare severity would keep", library.SetFile, name, librarySetBase, joinOptions(written.Options))
		}
		file.Rules[name] = settingJson(ruling.setting)
		report.Written++
		if isWritten {
			file.Departures[name] = ruling.reason(library, chainNames)
		}
	}

	sharedSettings(&file, &report, base, resolutions)
	sharedIgnoreEntries(&file, &report, base, resolutions)
	overridesError := sharedOverrides(&file, &report, library, base, resolutions, chainNames)
	if overridesError != nil {
		return nil, report, overridesError
	}
	exceptionsError := declaredExceptions(&file, library, union, Exceptions)
	if exceptionsError != nil {
		return nil, report, exceptionsError
	}
	if len(file.Departures) == 0 {
		file.Departures = nil
	}

	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	// The sets' reasons spell `<` and `&` as themselves, so the file reads as it would written by hand.
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "    ")
	if encodeError := encoder.Encode(file); encodeError != nil {
		return nil, report, encodeError
	}
	formatted, formatHouseError := native.FormatHouse(SetsDirectory+"/"+library.SetFile, buffer.Bytes())
	if formatHouseError != nil {
		return nil, report, formatHouseError
	}
	return formatted, report, nil
}

// ruling is one rule's place in a library's union: its setting, and the chains it came from.
type ruling struct {
	setting settings.RuleSetting
	// enabledBy is the chains that turn the rule on, empty for a rule only cohere:typescript turns on.
	enabledBy []string
	// offIn is the chains that turn off a rule cohere:typescript turns on.
	offIn []string
	// decidedBy is the kind of ranking row that chose the stricter of options set differently, empty where every
	// input gave the same.
	decidedBy RankingKind
	// agreementReason is the row's Reason where decidedBy is RankingChainsAgreement, which the departure says.
	agreementReason string
}

// reason is the departure a library set gives for a rule it sets differently from cohere:typescript.
func (ruling ruling) reason(library Library, chainNames []string) string {
	from := generatedFrom(library, chainNames)
	switch {
	case len(ruling.enabledBy) == 0:
		return from + librarySetBase + " turns it on and " + joinWords(ruling.offIn) + " " +
			verbFor(ruling.offIn, "turns", "turn") + " it off, and off is looser, so it is on, at error."
	case len(ruling.offIn) > 0:
		return from + joinWords(ruling.enabledBy) + " " + verbFor(ruling.enabledBy, "turns", "turn") +
			" it on as written here and " + joinWords(ruling.offIn) + " " + verbFor(ruling.offIn, "turns", "turn") +
			" it off, and off is looser, so it is on, at error."
	case ruling.decidedBy == RankingAllowance:
		return from + everyOne(chainNames) + " turns it on, and this keeps only the allowances all of them and " +
			librarySetBase + " grant, at error."
	case ruling.decidedBy == RankingRestriction:
		return from + everyOne(chainNames) + " turns it on, and this keeps every restriction any of them or " +
			librarySetBase + " names, at error."
	case ruling.decidedBy == RankingChainsAgreement:
		return from + everyOne(chainNames) + " turns it on as written here, and this keeps that form over " +
			librarySetBase + "'s, at error: " + ruling.agreementReason
	}
	return from + everyOne(chainNames) + " turns it on as written here, at error."
}

// everyOne is how a reason names all of a library's chains as the subject of a sentence.
func everyOne(chainNames []string) string {
	if len(chainNames) == 1 {
		return "it"
	}
	return "every one of them"
}

// generatedFrom opens every reason a library set gives: where the set came from, and the ruling it follows.
func generatedFrom(library Library, chainNames []string) string {
	chains := "the consumer chains that judge"
	if len(chainNames) == 1 {
		chains = "the one consumer chain that judges"
	}
	return "Generated as the strictest reading of " + chains + " the code of " + library.Name + ", " +
		joinWords(chainNames) + " (" + ticket + "): "
}

// verbFor is singular for one name and plural for more.
func verbFor(names []string, singular string, plural string) string {
	if len(names) == 1 {
		return singular
	}
	return plural
}

// unionOf is every rule a library's set turns on: each rule any consumer chain or cohere:typescript enables on the
// representative file, at error, with the strictest options. A rule cohere:typescript turns on that a chain turns
// off is in it, since off is looser.
func unionOf(
	library Library,
	baseResolved settings.Resolved,
	resolutions []chainResolution,
) (map[string]ruling, error) {
	names := map[string]bool{}
	for _, resolution := range resolutions {
		for name, setting := range resolution.resolved.Rules {
			if setting.Severity != settings.SeverityOff {
				names[name] = true
			}
		}
	}
	for name, setting := range baseResolved.Rules {
		if setting.Severity != settings.SeverityOff {
			names[name] = true
		}
	}
	delete(names, projectImportRule)

	union := map[string]ruling{projectImportRule: {
		setting:   settings.RuleSetting{Severity: settings.SeverityError},
		enabledBy: []string{"every recognized library (#g1rnk3t)"},
	}}
	var disagreements []string
	for _, name := range sortedKeys(names) {
		var enabling []settings.RuleSetting
		current := ruling{}
		for _, resolution := range resolutions {
			setting, configured := resolution.resolved.Rules[name]
			if configured && setting.Severity != settings.SeverityOff {
				enabling = append(enabling, setting)
				current.enabledBy = append(current.enabledBy, resolution.chain.Name)
				continue
			}
			current.offIn = append(current.offIn, resolution.chain.Name)
		}
		var house *settings.RuleSetting
		if setting, configured := baseResolved.Rules[name]; configured && setting.Severity != settings.SeverityOff {
			house = &setting
		}
		options, decidedBy, strictestError := strictestOptions(name, enabling, house)
		if strictestError != nil {
			disagreements = append(disagreements, strictestError.Error()+": "+
				everyInputsValue(name, resolutions, house))
			continue
		}
		options, dropError := withoutConsumerLocations(name, options)
		if dropError != nil {
			return nil, dropError
		}
		current.setting = settings.RuleSetting{Severity: settings.SeverityError, Options: options}
		current.decidedBy = decidedBy
		if decidedBy == RankingChainsAgreement {
			current.agreementReason = Rankings[name].Reason
		}
		union[name] = current
	}
	if len(disagreements) > 0 {
		return nil, fmt.Errorf("library_sets: %s: %s", library.SetFile, strings.Join(disagreements, "; and "))
	}
	return union, nil
}

// withoutConsumerLocations is options with every ConsumerLocations key of the rule taken out of its one option
// object, and no options at all once that object is empty. A key the table names for an options shape it can't read
// fails the generator by name rather than leaving a consumer's location in a library's set.
func withoutConsumerLocations(name string, options []json.RawMessage) ([]json.RawMessage, error) {
	var keys []string
	for _, location := range ConsumerLocations {
		if location.Rule == name {
			keys = append(keys, location.Key)
		}
	}
	if len(keys) == 0 || len(options) == 0 {
		return options, nil
	}
	if len(options) != 1 {
		return nil, fmt.Errorf("library_sets: %s takes %d option elements, and ConsumerLocations drops keys from "+
			"one option object only", name, len(options))
	}
	var object map[string]json.RawMessage
	if decodeError := json.Unmarshal(options[0], &object); decodeError != nil {
		return nil, fmt.Errorf("library_sets: %s's options are not an object ConsumerLocations can drop a key "+
			"from: %w", name, decodeError)
	}
	for _, key := range keys {
		delete(object, key)
	}
	if len(object) == 0 {
		return nil, nil
	}
	encoded, encodeError := json.Marshal(object)
	if encodeError != nil {
		return nil, encodeError
	}
	return []json.RawMessage{encoded}, nil
}

// strictestOptions is a rule's options in a library's set, and the ranking kind that decided them, empty where
// every input agreed. The inputs are each chain that enables the rule and, where cohere:typescript enables it,
// cohere:typescript's form, which every chain inherits: identical, they are kept; differing, the rule's ranking row
// says which is stricter. A difference no row resolves is an error naming the rule.
func strictestOptions(
	name string,
	enabling []settings.RuleSetting,
	house *settings.RuleSetting,
) ([]json.RawMessage, RankingKind, error) {
	inputs := slices.Clone(enabling)
	if house != nil {
		inputs = append(inputs, *house)
	}
	if allSameOptions(inputs) {
		return inputs[0].Options, "", nil
	}
	ranking, ranked := Rankings[name]
	if !ranked {
		return nil, "", fmt.Errorf("the consumer chains and %s give %s different options, and Rankings has no "+
			"row saying which is stricter", librarySetBase, name)
	}
	switch ranking.Kind {
	case RankingAllowance:
		options, allowanceError := intersectAllowances(name, ranking, inputs)
		return options, ranking.Kind, allowanceError
	case RankingRestriction:
		return unionOfElements(inputs), ranking.Kind, nil
	case RankingChainsAgreement:
		if ranking.AgreedOption == "" || ranking.Reason == "" {
			return nil, "", fmt.Errorf("%s's ranking row keeps the chains' agreed form, and does not name both the "+
				"form and why", name)
		}
		if len(enabling) > 0 && allSameOptions(enabling) && len(enabling[0].Options) == 1 &&
			sameJsonValue(enabling[0].Options[0], json.RawMessage(ranking.AgreedOption)) {
			return enabling[0].Options, ranking.Kind, nil
		}
		// The chains give some other form, so the row keeps nothing of its own and the allowances rank as any do.
		options, allowanceError := intersectAllowances(name, ranking, inputs)
		return options, RankingAllowance, allowanceError
	case RankingHouseDefault:
		if house == nil {
			return nil, "", fmt.Errorf("%s's ranking row keeps %s's form, and %s does not turn it on", name,
				librarySetBase, librarySetBase)
		}
		if !allSameOptions(enabling) {
			return nil, "", fmt.Errorf("the consumer chains give %s different options from one another, and its "+
				"ranking row says only that each loosens %s's", name, librarySetBase)
		}
		return house.Options, ranking.Kind, nil
	}
	return nil, "", fmt.Errorf("%s's ranking row is of kind %q, which this generator does not rank", name,
		ranking.Kind)
}

// allSameOptions reports whether every setting gives the same options.
func allSameOptions(inputs []settings.RuleSetting) bool {
	for _, setting := range inputs {
		if !sameOptions(setting.Options, inputs[0].Options) {
			return false
		}
	}
	return true
}

// unionOfElements is every option element any input gives, once each: the first input's in its order, then each
// later input's that no earlier one gave.
func unionOfElements(inputs []settings.RuleSetting) []json.RawMessage {
	var elements []json.RawMessage
	given := map[string]bool{}
	for _, setting := range inputs {
		for _, element := range setting.Options {
			if !given[compact(element)] {
				given[compact(element)] = true
				elements = append(elements, element)
			}
		}
	}
	return elements
}

// intersectAllowances reads each setting as one option object, none as an empty one, and keeps of each allowance key
// what every setting grants, and of every other key the value they all share.
func intersectAllowances(name string, ranking Ranking, enabling []settings.RuleSetting) ([]json.RawMessage, error) {
	objects := make([]map[string]json.RawMessage, 0, len(enabling))
	keys := map[string]bool{}
	for _, setting := range enabling {
		object := map[string]json.RawMessage{}
		switch len(setting.Options) {
		case 0:
		case 1:
			if decodeError := json.Unmarshal(setting.Options[0], &object); decodeError != nil {
				return nil, fmt.Errorf("%s's option is not the one object its ranking row reads: %w", name,
					decodeError)
			}
		default:
			return nil, fmt.Errorf("%s has %d option elements, and its ranking row reads one object", name,
				len(setting.Options))
		}
		for key := range object {
			keys[key] = true
		}
		objects = append(objects, object)
	}

	strictest := map[string]json.RawMessage{}
	for _, key := range sortedKeys(keys) {
		absence, named := ranking.Keys[key]
		if !named {
			first, present := objects[0][key]
			for _, object := range objects {
				value, has := object[key]
				if has != present || (has && compact(value) != compact(first)) {
					return nil, fmt.Errorf("the consumer chains set %s's %q differently, and its ranking row "+
						"names no such allowance", name, key)
				}
			}
			strictest[key] = first
			continue
		}
		if absence != KeyAbsenceStrict {
			return nil, fmt.Errorf("%s's ranking row reads %q as an allowance whose absence is %q, and only a key "+
				"whose absence is %q can be intersected: an intersection drops a key one chain leaves out, which "+
				"grants the rule's default for it", name, key, absence, KeyAbsenceStrict)
		}
		value, intersectError := intersectAllowance(name, key, objects)
		if intersectError != nil {
			return nil, intersectError
		}
		if value != nil {
			strictest[key] = value
		}
	}
	if len(strictest) == 0 {
		return nil, nil
	}
	encoded, marshalError := json.Marshal(strictest)
	if marshalError != nil {
		return nil, marshalError
	}
	return []json.RawMessage{encoded}, nil
}

// intersectAllowance is what every object grants under one allowance key, nil when that is nothing: a key absent
// from one is absent, a boolean is true only where every object says true, and a list keeps the entries every list
// holds, in the first's order.
func intersectAllowance(name string, key string, objects []map[string]json.RawMessage) (json.RawMessage, error) {
	values := make([]json.RawMessage, 0, len(objects))
	for _, object := range objects {
		value, present := object[key]
		if !present {
			return nil, nil
		}
		values = append(values, value)
	}
	var flag bool
	if json.Unmarshal(values[0], &flag) == nil {
		for _, value := range values {
			var each bool
			if decodeError := json.Unmarshal(value, &each); decodeError != nil {
				return nil, fmt.Errorf("%s's %q is a boolean in one chain and not in another", name, key)
			}
			if !each {
				return nil, nil
			}
		}
		return values[0], nil
	}
	lists := make([][]json.RawMessage, 0, len(values))
	for _, value := range values {
		var list []json.RawMessage
		if decodeError := json.Unmarshal(value, &list); decodeError != nil {
			return nil, fmt.Errorf("%s's %q is neither a boolean nor a list, so it reads as no allowance: %w",
				name, key, decodeError)
		}
		lists = append(lists, list)
	}
	var kept []json.RawMessage
	for _, entry := range lists[0] {
		everywhere := true
		for _, list := range lists[1:] {
			if !slices.ContainsFunc(list, func(other json.RawMessage) bool {
				return compact(other) == compact(entry)
			}) {
				everywhere = false
				break
			}
		}
		if everywhere {
			kept = append(kept, entry)
		}
	}
	if len(kept) == 0 {
		return nil, nil
	}
	return json.Marshal(kept)
}

// everyInputsValue names a rule's setting in every chain and in cohere:typescript, for the error that says they
// disagree.
func everyInputsValue(name string, resolutions []chainResolution, house *settings.RuleSetting) string {
	values := make([]string, 0, len(resolutions)+1)
	for _, resolution := range resolutions {
		setting, configured := resolution.resolved.Rules[name]
		value := "unconfigured"
		if configured {
			value = string(settingJson(setting))
		}
		values = append(values, resolution.chain.Name+" gives "+value)
	}
	if house != nil {
		values = append(values, librarySetBase+" gives "+string(settingJson(*house)))
	}
	return strings.Join(values, ", ")
}

// sharedSettings keeps each settings namespace every chain gives alike, and cohere:typescript does not already.
func sharedSettings(file *setFile, report *Report, base baseSet, resolutions []chainResolution) {
	namespaces := map[string]bool{}
	for _, resolution := range resolutions {
		for namespace := range resolution.configuration.Settings {
			namespaces[namespace] = true
		}
	}
	for _, namespace := range sortedKeys(namespaces) {
		first, present := resolutions[0].configuration.Settings[namespace]
		shared := present
		for _, resolution := range resolutions[1:] {
			value, has := resolution.configuration.Settings[namespace]
			shared = shared && has && compact(value) == compact(first)
		}
		if inherited, has := base.configuration.Settings[namespace]; has && shared &&
			compact(inherited) == compact(first) {
			continue
		}
		if !shared {
			report.Dropped = append(report.Dropped, fmt.Sprintf("settings[%q], which not every chain gives alike",
				namespace))
			continue
		}
		if file.Settings == nil {
			file.Settings = map[string]json.RawMessage{}
		}
		file.Settings[namespace] = first
	}
}

// sharedIgnoreEntries keeps each ignore entry a consumer set writes that every chain writes alike.
func sharedIgnoreEntries(file *setFile, report *Report, base baseSet, resolutions []chainResolution) {
	signatures := make([]map[string]bool, 0, len(resolutions))
	for _, resolution := range resolutions {
		signatureSet := map[string]bool{}
		for _, entry := range resolution.configuration.IgnoreEntries {
			if !base.layerPaths[entry.File] {
				signatureSet[ignoreSignature(entry)] = true
			}
		}
		signatures = append(signatures, signatureSet)
	}
	seen := map[string]bool{}
	for index, resolution := range resolutions {
		for _, entry := range resolution.configuration.IgnoreEntries {
			signature := ignoreSignature(entry)
			if base.layerPaths[entry.File] || seen[signature] {
				continue
			}
			seen[signature] = true
			if !inEvery(signatures, signature) {
				report.Dropped = append(report.Dropped, fmt.Sprintf("ignore %q from %s, in %s alone",
					entry.Pattern, entry.File, resolutions[index].chain.Name))
				continue
			}
			file.IgnorePatterns = append(file.IgnorePatterns, ignoreEntryFile{
				Pattern: entry.Pattern,
				Reason:  entry.Reason,
				Kind:    string(entry.Kind),
				Check:   string(entry.Check),
			})
		}
	}
}

func ignoreSignature(entry settings_file.IgnoreEntry) string {
	return strings.Join([]string{entry.Pattern, entry.Reason, string(entry.Kind), string(entry.Check)}, "\x00")
}

// sharedOverrides keeps each override a consumer set writes that every chain writes alike, with a departure for
// each rule a kept block that covers every file of its kind sets differently from cohere:typescript, as the loader
// requires.
func sharedOverrides(
	file *setFile,
	report *Report,
	library Library,
	base baseSet,
	resolutions []chainResolution,
	chainNames []string,
) error {
	signatures := make([]map[string]bool, 0, len(resolutions))
	for _, resolution := range resolutions {
		signatureSet := map[string]bool{}
		for _, override := range resolution.configuration.Overrides {
			if !base.layerPaths[override.File] {
				signatureSet[overrideSignature(override)] = true
			}
		}
		signatures = append(signatures, signatureSet)
	}
	seen := map[string]bool{}
	for index, resolution := range resolutions {
		for _, override := range resolution.configuration.Overrides {
			signature := overrideSignature(override)
			if base.layerPaths[override.File] || seen[signature] {
				continue
			}
			seen[signature] = true
			if override.RulesFrom != nil {
				return fmt.Errorf("library_sets: %s writes an override narrowed by rulesFrom, which a set cannot "+
					"carry", override.File)
			}
			if !inEvery(signatures, signature) {
				report.Dropped = append(report.Dropped, fmt.Sprintf("override for %s from %s, in %s alone",
					strings.Join(override.Files, ", "), override.File, resolutions[index].chain.Name))
				continue
			}
			written := overrideFile{Files: override.Files, Rules: map[string]json.RawMessage{}, Reason: override.Reason}
			for name, setting := range override.Rules {
				written.Rules[name] = settingJson(setting)
				inherited, isWritten := base.written[name]
				if !isWritten || !settings.CoversEveryFileOfItsKind(override.Files) {
					continue
				}
				compared := setting
				if compared.Options == nil {
					compared.Options = inherited.Options
				}
				if sameSetting(compared, inherited) {
					continue
				}
				if _, departs := file.Departures[name]; !departs {
					file.Departures[name] = generatedFrom(library, chainNames) + everyOne(chainNames) +
						" sets it so for " + strings.Join(override.Files, ", ") + ". " + override.Reason
				}
			}
			file.Overrides = append(file.Overrides, written)
		}
	}
	return nil
}

func overrideSignature(override settings.Override) string {
	rules := make([]string, 0, len(override.Rules))
	for _, name := range sortedKeys(override.Rules) {
		rules = append(rules, name+"="+string(settingJson(override.Rules[name])))
	}
	return strings.Join(override.Files, "\x01") + "\x00" + override.Reason + "\x00" + strings.Join(rules, "\x01")
}

func inEvery(signatureSets []map[string]bool, signature string) bool {
	for _, signatureSet := range signatureSets {
		if !signatureSet[signature] {
			return false
		}
	}
	return true
}

// declaredExceptions writes each exception, Exceptions for a set, as an override, after the ones the chains share. An exception for a
// rule the set does not turn on would turn it on for those files alone, and one whose files reach every file would
// be the rule's setting rather than an exception, so each fails the generator by name.
func declaredExceptions(file *setFile, library Library, union map[string]ruling, exceptions []Exception) error {
	for _, exception := range exceptions {
		if _, on := union[exception.Rule]; !on {
			return fmt.Errorf("library_sets: %s: the exception for %s names a rule the set does not turn on",
				library.SetFile, exception.Rule)
		}
		for _, pattern := range exception.Files {
			if pattern == "**" || settings.CoversEveryFileOfItsKind([]string{pattern}) {
				return fmt.Errorf("library_sets: %s: the exception for %s reaches every file with %q, so it is no "+
					"exception", library.SetFile, exception.Rule, pattern)
			}
		}
		if !json.Valid([]byte(exception.Options)) {
			return fmt.Errorf("library_sets: the exception for %s gives options that are not JSON: %s",
				exception.Rule, exception.Options)
		}
		file.Overrides = append(file.Overrides, overrideFile{
			Files: exception.Files,
			Rules: map[string]json.RawMessage{exception.Rule: settingJson(settings.RuleSetting{
				Severity: settings.SeverityError,
				Options:  []json.RawMessage{json.RawMessage(exception.Options)},
			})},
			Reason: exception.Reason,
		})
	}
	return nil
}

// settingJson is a setting as a set writes it: a bare severity, or the severity followed by its options.
func settingJson(setting settings.RuleSetting) json.RawMessage {
	severity, _ := json.Marshal(setting.Severity.String()) // Ignored: a string always marshals.
	if len(setting.Options) == 0 {
		return severity
	}
	elements := append([]json.RawMessage{severity}, setting.Options...)
	encoded, _ := json.Marshal(elements) // Ignored: each element is JSON a set file already parsed.
	return encoded
}

func sameSetting(left settings.RuleSetting, right settings.RuleSetting) bool {
	return left.Severity == right.Severity && sameOptions(left.Options, right.Options)
}

func sameOptions(left []json.RawMessage, right []json.RawMessage) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if compact(left[index]) != compact(right[index]) {
			return false
		}
	}
	return true
}

// sameJsonValue reports whether two JSON values decode to the same value, so `"\u001b"` and the byte it escapes are
// one string.
func sameJsonValue(left json.RawMessage, right json.RawMessage) bool {
	var leftValue, rightValue any
	if json.Unmarshal(left, &leftValue) != nil || json.Unmarshal(right, &rightValue) != nil {
		return false
	}
	return reflect.DeepEqual(leftValue, rightValue)
}

// compact is a JSON value without insignificant whitespace, or as written where it does not parse.
func compact(raw json.RawMessage) string {
	var buffer bytes.Buffer
	if compactError := json.Compact(&buffer, raw); compactError != nil {
		return string(raw)
	}
	return buffer.String()
}

func joinOptions(options []json.RawMessage) string {
	parts := make([]string, 0, len(options))
	for _, option := range options {
		parts = append(parts, compact(option))
	}
	return strings.Join(parts, ", ")
}

// joinWords is names as a sentence lists them: "a", "a and b", "a, b and c".
func joinWords(names []string) string {
	if len(names) <= 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func sortedKeys[Value any](values map[string]Value) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
