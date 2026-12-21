package library_sets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/json_value"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/text"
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
	// Ranked are the rules whose options a Rankings row decided in this set, sorted: those its inputs set
	// differently.
	Ranked []string
	// Off are the rules an Offs row turns off in this set, sorted.
	Off []string
	// On are the rules an Ons row turns on in this set, sorted.
	On []string
}

// Build is every library set's file, keyed by its path from the module root and in the standard format, and what each
// holds. registeredNames are the registered rules, so a chain loads as a command loads it; scratch is a directory
// the consumer chains' settings files are written into and removed from.
func Build(scratch string, registeredNames []string) (map[string][]byte, []Report, error) {
	if keptByError := consumerLocationsKeptByError(ConsumerLocations, Libraries); keptByError != nil {
		return nil, nil, keptByError
	}
	declaredError := declaredPerLibraryError(ProjectImportAllowances, SettingOverrides, Offs, Ons, Libraries)
	if declaredError != nil {
		return nil, nil, declaredError
	}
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
		projectImport, projectImportError := projectImportSetting(scratch, library, registeredNames)
		if projectImportError != nil {
			return nil, nil, projectImportError
		}
		contents, report, writeSetError := writeSet(library, base, scratch, resolutions, projectImport)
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

// setFile is a library set as it is written, its keys in the order the carried sets keep them.
type setFile struct {
	Extends        string                     `json:"extends"`
	Settings       map[string]json.RawMessage `json:"settings,omitempty"`
	IgnorePatterns []ignoreEntryFile          `json:"ignorePatterns,omitempty"`
	Departures     map[string]string          `json:"departures,omitempty"`
	Rules          map[string]json.RawMessage `json:"rules"`
	Reasons        map[string]string          `json:"reasons,omitempty"`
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

// writeSet is one library's set, in the standard format, and its report. projectImport is projectImportRule's setting
// in it (projectImportSetting).
func writeSet(
	library Library,
	base baseSet,
	scratch string,
	resolutions []chainResolution,
	projectImport settings.RuleSetting,
) ([]byte, Report, error) {
	report := Report{SetFile: library.SetFile}
	chainNames := make([]string, 0, len(resolutions))
	for _, resolution := range resolutions {
		chainNames = append(chainNames, resolution.chain.Name)
	}
	baseResolved := base.configuration.Resolve(filepath.Join(scratch, filepath.FromSlash(library.RepresentativeFile)))

	union, unionError := unionOf(library, baseResolved, resolutions, projectImport)
	if unionError != nil {
		return nil, report, unionError
	}
	onRules, onsError := declaredOns(library, union, Ons)
	if onsError != nil {
		return nil, report, onsError
	}
	report.On = onRules
	if optionsError := declaredLibraryOptions(library, union, LibraryOptions); optionsError != nil {
		return nil, report, optionsError
	}
	offReasons, offsError := declaredOffs(library, union, Offs)
	if offsError != nil {
		return nil, report, offsError
	}
	for name := range offReasons {
		delete(union, name)
	}
	file := setFile{
		Extends:    librarySetBase,
		Rules:      map[string]json.RawMessage{},
		Departures: map[string]string{},
		Reasons:    map[string]string{},
	}
	for _, name := range sortedKeys(union) {
		ruling := union[name]
		report.RulesOn++
		if ruling.decidedBy != "" {
			report.Ranked = append(report.Ranked, name)
		}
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
	for _, name := range sortedKeys(offReasons) {
		report.Off = append(report.Off, name)
		file.Rules[name] = settingJson(settings.RuleSetting{Severity: settings.SeverityOff})
		report.Written++
		// The loader reads an off of a rule cohere:typescript writes as a departure from it, and refuses a reason
		// under `reasons` beside one.
		if _, isWritten := base.written[name]; isWritten {
			file.Departures[name] = offReasons[name]
			continue
		}
		file.Reasons[name] = offReasons[name]
	}

	keptSettings, droppedSettings := sharedSettings(base, resolutions)
	overriddenSettings, settingOverridesError := withSettingOverrides(library, keptSettings, SettingOverrides)
	if settingOverridesError != nil {
		return nil, report, settingOverridesError
	}
	file.Settings = overriddenSettings
	report.Dropped = append(report.Dropped, droppedSettings...)
	keptIgnoreEntries, droppedIgnoreEntries := sharedIgnoreEntries(base, resolutions)
	file.IgnorePatterns = keptIgnoreEntries
	report.Dropped = append(report.Dropped, droppedIgnoreEntries...)
	keptOverrides, overrideDepartures, droppedOverrides, overridesError := sharedOverrides(library, base,
		resolutions, chainNames, file.Departures)
	if overridesError != nil {
		return nil, report, overridesError
	}
	for _, override := range keptOverrides {
		for name := range override.Rules {
			if _, off := offReasons[name]; off {
				return nil, report, fmt.Errorf("library_sets: %s turns %s off, and an override the consumer chains "+
					"share sets it for %s, which would turn it on there", library.SetFile, name,
					strings.Join(override.Files, ", "))
			}
		}
	}
	file.Overrides = keptOverrides
	maps.Copy(file.Departures, overrideDepartures)
	report.Dropped = append(report.Dropped, droppedOverrides...)
	exceptionOverrides, exceptionsError := declaredExceptions(library, union, Exceptions)
	if exceptionsError != nil {
		return nil, report, exceptionsError
	}
	file.Overrides = append(file.Overrides, exceptionOverrides...)
	if len(file.Departures) == 0 {
		file.Departures = nil
	}
	if len(file.Reasons) == 0 {
		file.Reasons = nil
	}

	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	// The sets' reasons spell `<` and `&` as themselves, so the file reads as it would written by hand.
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "    ")
	if encodeError := encoder.Encode(file); encodeError != nil {
		return nil, report, encodeError
	}
	formatted, formatStandardError := native.FormatStandard(SetsDirectory+"/"+library.SetFile, buffer.Bytes())
	if formatStandardError != nil {
		return nil, report, formatStandardError
	}
	return formatted, report, nil
}

// unionOf is every rule a library's set turns on: each rule any consumer chain or cohere:typescript enables on the
// representative file, at error, with the strictest options, and projectImportRule as projectImport gives it. A rule
// cohere:typescript turns on that a chain turns off is in it, since off is looser.
func unionOf(
	library Library,
	baseResolved settings.Resolved,
	resolutions []chainResolution,
	projectImport settings.RuleSetting,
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
		setting:   projectImport,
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
		var baseSetting *settings.RuleSetting
		if setting, configured := baseResolved.Rules[name]; configured && setting.Severity != settings.SeverityOff {
			baseSetting = &setting
		}
		options, decidedBy, strictestError := strictestOptions(name, enabling, baseSetting)
		if strictestError != nil {
			disagreements = append(disagreements, strictestError.Error()+": "+
				everyInputsValue(name, resolutions, baseSetting))
			continue
		}
		options, dropError := withoutConsumerLocations(library, name, options)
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
// object, but the keys whose KeptBy names library's set, and no options at all once that object is empty. A key the
// table names for an options shape it can't read fails the generator by name rather than leaving a consumer's
// location in a library's set.
func withoutConsumerLocations(library Library, name string, options []json.RawMessage) ([]json.RawMessage, error) {
	var keys []string
	for _, location := range ConsumerLocations {
		if location.Rule == name && !slices.Contains(location.KeptBy, library.SetName()) {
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

// projectImportSetting is projectImportRule's setting in library's set: at error, with the `allowed` list of the
// consumer set its ProjectImportAllowances row names, exactly as that set gives it, and no libraryDirectory; bare at
// error for a library with no row. The source set is loaded alone, as a project extending it alone loads it, so its
// list is the one cohere carries. A source set that does not turn the rule on with one option object holding
// `allowed` fails by name, since the library's contract would otherwise read as empty.
func projectImportSetting(scratch string, library Library, registeredNames []string) (settings.RuleSetting, error) {
	setting := settings.RuleSetting{Severity: settings.SeverityError}
	index := slices.IndexFunc(ProjectImportAllowances, func(allowance ProjectImportAllowance) bool {
		return allowance.Library == library.SetName()
	})
	if index < 0 {
		return setting, nil
	}
	source := ProjectImportAllowances[index].Source
	configuration, loadError := loadChain(scratch, ConsumerChain{Name: source, Extends: []string{source}},
		registeredNames)
	if loadError != nil {
		return setting, loadError
	}
	given, configured := configuration.Rules[projectImportRule]
	if !configured || given.Severity == settings.SeverityOff || len(given.Options) != 1 {
		return setting, fmt.Errorf("library_sets: %s takes %s's allowed list from %s, which does not turn it on "+
			"with one option object", library.SetFile, projectImportRule, source)
	}
	var object struct {
		Allowed *[]string `json:"allowed"`
	}
	if decodeError := json.Unmarshal(given.Options[0], &object); decodeError != nil {
		return setting, fmt.Errorf("library_sets: %s takes %s's allowed list from %s, whose option does not "+
			"decode: %w", library.SetFile, projectImportRule, source, decodeError)
	}
	if object.Allowed == nil {
		return setting, fmt.Errorf("library_sets: %s takes %s's allowed list from %s, which gives it none",
			library.SetFile, projectImportRule, source)
	}
	encoded, encodeError := json.Marshal(map[string][]string{"allowed": *object.Allowed})
	if encodeError != nil {
		return setting, encodeError
	}
	setting.Options = []json.RawMessage{encoded}
	return setting, nil
}

// withSettingOverrides is a copy of kept, the settings namespaces a library's chains share, with each of overrides for
// the library's set written over its key, the rest of the namespace as the chains share it. An override for a
// namespace the chains do not share, or whose block is not an object, fails by name, since it would write a block no
// chain gives.
func withSettingOverrides(
	library Library,
	kept map[string]json.RawMessage,
	overrides []SettingOverride,
) (map[string]json.RawMessage, error) {
	overridden := maps.Clone(kept)
	for _, override := range overrides {
		if override.Library != library.SetName() {
			continue
		}
		shared, present := overridden[override.Namespace]
		if !present {
			return nil, fmt.Errorf("library_sets: %s overrides settings[%q].%s, a namespace its consumer chains do "+
				"not share", library.SetFile, override.Namespace, override.Key)
		}
		var block map[string]json.RawMessage
		if decodeError := json.Unmarshal(shared, &block); decodeError != nil {
			return nil, fmt.Errorf("library_sets: %s overrides settings[%q].%s, and the chains' block is not an "+
				"object: %w", library.SetFile, override.Namespace, override.Key, decodeError)
		}
		if !json.Valid([]byte(override.Value)) {
			return nil, fmt.Errorf("library_sets: %s overrides settings[%q].%s with a value that is not JSON: %s",
				library.SetFile, override.Namespace, override.Key, override.Value)
		}
		block[override.Key] = json.RawMessage(override.Value)
		encoded, encodeError := json.Marshal(block)
		if encodeError != nil {
			return nil, encodeError
		}
		overridden[override.Namespace] = encoded
	}
	return overridden, nil
}

// declaredPerLibraryError fails by name a ProjectImportAllowances, SettingOverrides, Offs or Ons row whose library
// names a set no library writes, that names no source, key, rule or library, or that gives no reason, since a
// misspelled set would leave the library it meant without its contract, and a declaration with no reason would read
// as an oversight.
func declaredPerLibraryError(
	allowances []ProjectImportAllowance,
	overrides []SettingOverride,
	offs []Off,
	ons []On,
	libraries []Library,
) error {
	written := func(name string) bool {
		return slices.ContainsFunc(libraries, func(library Library) bool { return library.SetName() == name })
	}
	for _, allowance := range allowances {
		if !written(allowance.Library) {
			return fmt.Errorf("library_sets: the %s allowance for %s names a set no library in Libraries writes",
				projectImportRule, allowance.Library)
		}
		if allowance.Source == "" || allowance.Reason == "" {
			return fmt.Errorf("library_sets: the %s allowance for %s names no source set or gives no reason",
				projectImportRule, allowance.Library)
		}
	}
	for _, override := range overrides {
		if !written(override.Library) {
			return fmt.Errorf("library_sets: the settings[%q].%s override for %s names a set no library in "+
				"Libraries writes", override.Namespace, override.Key, override.Library)
		}
		if override.Namespace == "" || override.Key == "" || override.Reason == "" {
			return fmt.Errorf("library_sets: a settings override for %s names no namespace or key, or gives no "+
				"reason", override.Library)
		}
	}
	for _, off := range offs {
		// Go whitespace: a reason the set writes, which no JavaScript tool reads.
		if off.Rule == "" || len(off.Libraries) == 0 || text.TrimWhitespace(off.Reason) == "" {
			return fmt.Errorf("library_sets: the off of %q names no rule or no library set, or gives no reason",
				off.Rule)
		}
		for _, name := range off.Libraries {
			if !written(name) {
				return fmt.Errorf("library_sets: the off of %s names %s, a set no library in Libraries writes",
					off.Rule, name)
			}
		}
	}
	for _, on := range ons {
		// Go whitespace: a reason this table holds, which no JavaScript tool reads.
		if on.Rule == "" || len(on.Libraries) == 0 || text.TrimWhitespace(on.Reason) == "" {
			return fmt.Errorf("library_sets: the on of %q names no rule or no library set, or gives no reason", on.Rule)
		}
		for _, name := range on.Libraries {
			if !written(name) {
				return fmt.Errorf("library_sets: the on of %s names %s, a set no library in Libraries writes",
					on.Rule, name)
			}
		}
	}
	return nil
}

// declaredOns puts each rule an Ons row turns on in library's set into its union, at error with no options, and
// answers their names, sorted. An on of a rule the union already turns on would decide nothing, and two rows turning
// one rule on would read as two reasons for one setting, so each fails the generator by name.
//
// Mutates: union gains each rule an Ons row turns on for library
func declaredOns(library Library, union map[string]ruling, ons []On) ([]string, error) {
	var declared []string
	for _, on := range ons {
		if !slices.Contains(on.Libraries, library.SetName()) {
			continue
		}
		if slices.Contains(declared, on.Rule) {
			return nil, fmt.Errorf("library_sets: %s: two Ons rows turn %s on", library.SetFile, on.Rule)
		}
		if _, alreadyOn := union[on.Rule]; alreadyOn {
			return nil, fmt.Errorf("library_sets: %s: the on of %s names a rule the set already turns on",
				library.SetFile, on.Rule)
		}
		union[on.Rule] = ruling{
			setting:   settings.RuleSetting{Severity: settings.SeverityError},
			enabledBy: []string{"its Ons row"},
		}
		declared = append(declared, on.Rule)
	}
	slices.Sort(declared)
	return declared, nil
}

// declaredLibraryOptions gives each rule a LibraryOptions row names for library's set the row's options in its union,
// at error, with the row's reason as its departure. A row naming a set no library writes, a rule the set does not turn
// on, options that are not JSON, no reason, or a rule another row already gives options would decide nothing or
// decide it twice, so each fails the generator by name.
//
// Mutates: union takes each LibraryOptions row's options and reason for the rule it names for library
func declaredLibraryOptions(library Library, union map[string]ruling, rows []LibraryOption) error {
	given := map[string]bool{}
	for _, row := range rows {
		if !slices.ContainsFunc(Libraries, func(written Library) bool { return written.SetName() == row.Library }) {
			return fmt.Errorf("library_sets: the options row for %s names %s, a set no library in Libraries writes",
				row.Rule, row.Library)
		}
		if row.Library != library.SetName() {
			continue
		}
		existing, on := union[row.Rule]
		if !on {
			return fmt.Errorf("library_sets: %s: the options row for %s names a rule the set does not turn on",
				library.SetFile, row.Rule)
		}
		// Go whitespace: a reason the set writes, which no JavaScript tool reads.
		if !json.Valid([]byte(row.Options)) || text.TrimWhitespace(row.Reason) == "" {
			return fmt.Errorf("library_sets: %s: the options row for %s gives options that are not JSON, or no "+
				"reason", library.SetFile, row.Rule)
		}
		if given[row.Rule] {
			return fmt.Errorf("library_sets: %s: two options rows give %s its options", library.SetFile, row.Rule)
		}
		given[row.Rule] = true
		existing.setting = settings.RuleSetting{
			Severity: settings.SeverityError,
			Options:  []json.RawMessage{json.RawMessage(row.Options)},
		}
		existing.declaredReason = row.Reason
		union[row.Rule] = existing
	}
	return nil
}

// declaredOffs is the reason for each rule an Offs row turns off in library's set. An off of a rule the union does
// not turn on would decide nothing, and an off in the set of a library that keeps its own settings file would turn a
// rule off that the file says its debt for, so either fails the generator by name.
func declaredOffs(library Library, union map[string]ruling, offs []Off) (map[string]string, error) {
	reasons := map[string]string{}
	for _, off := range offs {
		if !slices.Contains(off.Libraries, library.SetName()) {
			continue
		}
		if library.OwnSettingsFile != "" {
			return nil, fmt.Errorf("library_sets: %s: the off of %s names %s, which keeps its own %s: it says its "+
				"debt there, so its set holds every rule of the union", library.SetFile, off.Rule, library.Name,
				library.OwnSettingsFile)
		}
		if _, on := union[off.Rule]; !on {
			return nil, fmt.Errorf("library_sets: %s: the off of %s names a rule the set does not turn on",
				library.SetFile, off.Rule)
		}
		if _, declared := reasons[off.Rule]; declared {
			return nil, fmt.Errorf("library_sets: %s: two Offs rows turn %s off", library.SetFile, off.Rule)
		}
		reasons[off.Rule] = off.Reason
	}
	return reasons, nil
}

// consumerLocationsKeptByError fails by name a ConsumerLocations row whose KeptBy names a set no library writes, or
// gives no KeptReason, since a misspelled set would drop the key from the library that owns the module, and a kept
// key with no reason would read as an oversight.
func consumerLocationsKeptByError(locations []ConsumerLocation, libraries []Library) error {
	for _, location := range locations {
		if len(location.KeptBy) > 0 && location.KeptReason == "" {
			return fmt.Errorf("library_sets: %s's %q is kept by %s, and its row gives no KeptReason", location.Rule,
				location.Key, strings.Join(location.KeptBy, ", "))
		}
		for _, kept := range location.KeptBy {
			if !slices.ContainsFunc(libraries, func(library Library) bool { return library.SetName() == kept }) {
				return fmt.Errorf("library_sets: %s's %q is kept by %s, which no library in Libraries writes",
					location.Rule, location.Key, kept)
			}
		}
	}
	return nil
}

// strictestOptions is a rule's options in a library's set, and the ranking kind that decided them, empty where
// every input agreed. The inputs are each chain that enables the rule and, where cohere:typescript enables it,
// cohere:typescript's form, which every chain inherits: identical, they are kept; differing, the rule's ranking row
// says which is stricter. A difference no row resolves is an error naming the rule.
func strictestOptions(
	name string,
	enabling []settings.RuleSetting,
	baseSetting *settings.RuleSetting,
) ([]json.RawMessage, RankingKind, error) {
	inputs := slices.Clone(enabling)
	if baseSetting != nil {
		inputs = append(inputs, *baseSetting)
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
	case RankingTypeScriptSetForm:
		if baseSetting == nil {
			return nil, "", fmt.Errorf("%s's ranking row keeps %s's form, and %s does not turn it on", name,
				librarySetBase, librarySetBase)
		}
		if !allSameOptions(enabling) {
			return nil, "", fmt.Errorf("the consumer chains give %s different options from one another, and its "+
				"ranking row says only that each loosens %s's", name, librarySetBase)
		}
		return baseSetting.Options, ranking.Kind, nil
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
func everyInputsValue(name string, resolutions []chainResolution, baseSetting *settings.RuleSetting) string {
	values := make([]string, 0, len(resolutions)+1)
	for _, resolution := range resolutions {
		setting, configured := resolution.resolved.Rules[name]
		value := "unconfigured"
		if configured {
			value = string(settingJson(setting))
		}
		values = append(values, resolution.chain.Name+" gives "+value)
	}
	if baseSetting != nil {
		values = append(values, librarySetBase+" gives "+string(settingJson(*baseSetting)))
	}
	return strings.Join(values, ", ")
}

// sharedSettings is each settings namespace every chain gives alike, and cohere:typescript does not already, nil
// where there is none, and what it leaves out for the report's Dropped.
func sharedSettings(base baseSet, resolutions []chainResolution) (map[string]json.RawMessage, []string) {
	var kept map[string]json.RawMessage
	var dropped []string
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
			dropped = append(dropped, fmt.Sprintf("settings[%q], which not every chain gives alike", namespace))
			continue
		}
		if kept == nil {
			kept = map[string]json.RawMessage{}
		}
		kept[namespace] = first
	}
	return kept, dropped
}

// sharedIgnoreEntries is each ignore entry a consumer set writes that every chain writes alike, and what it leaves
// out for the report's Dropped.
func sharedIgnoreEntries(base baseSet, resolutions []chainResolution) ([]ignoreEntryFile, []string) {
	var kept []ignoreEntryFile
	var dropped []string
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
				dropped = append(dropped, fmt.Sprintf("ignore %q from %s, in %s alone", entry.Pattern, entry.File,
					resolutions[index].chain.Name))
				continue
			}
			kept = append(kept, ignoreEntryFile{
				Pattern: entry.Pattern,
				Reason:  entry.Reason,
				Kind:    string(entry.Kind),
				Check:   string(entry.Check),
			})
		}
	}
	return kept, dropped
}

func ignoreSignature(entry settings_file.IgnoreEntry) string {
	return strings.Join([]string{entry.Pattern, entry.Reason, string(entry.Kind), string(entry.Check)}, "\x00")
}

// sharedOverrides is each override a consumer set writes that every chain writes alike; the departure, beside the
// set's departures so far, for each rule a kept block that covers every file of its kind sets differently from
// cohere:typescript, as the loader requires; and what it leaves out for the report's Dropped.
func sharedOverrides(
	library Library,
	base baseSet,
	resolutions []chainResolution,
	chainNames []string,
	departures map[string]string,
) ([]overrideFile, map[string]string, []string, error) {
	var kept []overrideFile
	added := map[string]string{}
	var dropped []string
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
				return nil, nil, nil, fmt.Errorf("library_sets: %s writes an override narrowed by rulesFrom, which a "+
					"set cannot carry", override.File)
			}
			if !inEvery(signatures, signature) {
				dropped = append(dropped, fmt.Sprintf("override for %s from %s, in %s alone",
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
				_, departs := departures[name]
				_, departsAlready := added[name]
				if !departs && !departsAlready {
					added[name] = generatedFrom(library, chainNames) + everyOne(chainNames) +
						" sets it so for " + strings.Join(override.Files, ", ") + ". " + override.Reason
				}
			}
			kept = append(kept, written)
		}
	}
	return kept, added, dropped, nil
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

// declaredExceptions is each exception, Exceptions for a set, as the override the set writes after the ones the
// chains share. An exception for a rule the set does not turn on would turn it on for those files alone, and one whose
// files reach every file would be the rule's setting rather than an exception, so each fails the generator by name.
func declaredExceptions(library Library, union map[string]ruling, exceptions []Exception) ([]overrideFile, error) {
	overrides := make([]overrideFile, 0, len(exceptions))
	for _, exception := range exceptions {
		if _, on := union[exception.Rule]; !on {
			return nil, fmt.Errorf("library_sets: %s: the exception for %s names a rule the set does not turn on",
				library.SetFile, exception.Rule)
		}
		for _, pattern := range exception.Files {
			if pattern == "**" || settings.CoversEveryFileOfItsKind([]string{pattern}) {
				return nil, fmt.Errorf("library_sets: %s: the exception for %s reaches every file with %q, so it "+
					"is no exception", library.SetFile, exception.Rule, pattern)
			}
		}
		if !json.Valid([]byte(exception.Options)) {
			return nil, fmt.Errorf("library_sets: the exception for %s gives options that are not JSON: %s",
				exception.Rule, exception.Options)
		}
		overrides = append(overrides, overrideFile{
			Files: exception.Files,
			Rules: map[string]json.RawMessage{exception.Rule: settingJson(settings.RuleSetting{
				Severity: settings.SeverityError,
				Options:  []json.RawMessage{json.RawMessage(exception.Options)},
			})},
			Reason: exception.Reason,
		})
	}
	return overrides, nil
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
// one string, and false where either does not parse.
func sameJsonValue(left json.RawMessage, right json.RawMessage) bool {
	leftValue, leftError := json_value.Parse(left)
	if leftError != nil {
		return false
	}
	rightValue, rightError := json_value.Parse(right)
	if rightError != nil {
		return false
	}
	return sameParsedValue(leftValue, rightValue)
}

// sameParsedValue reports whether two parsed JSON values are the same: objects by their members in any order, arrays
// element by element, numbers by the float64 each reads as, and strings, booleans and null as the plain values they
// are.
func sameParsedValue(left json_value.Value, right json_value.Value) bool {
	switch leftValue := left.(type) {
	case json_value.Object:
		rightObject, isObject := right.(json_value.Object)
		if !isObject || len(leftValue) != len(rightObject) {
			return false
		}
		for key, leftMember := range leftValue {
			rightMember, present := rightObject[key]
			if !present || !sameParsedValue(leftMember, rightMember) {
				return false
			}
		}
		return true
	case json_value.Array:
		rightArray, isArray := right.(json_value.Array)
		return isArray && slices.EqualFunc(leftValue, rightArray, sameParsedValue)
	case json_value.Number:
		rightNumber, isNumber := right.(json_value.Number)
		if !isNumber {
			return false
		}
		leftFloat, leftError := strconv.ParseFloat(string(leftValue), 64)
		rightFloat, rightError := strconv.ParseFloat(string(rightNumber), 64)
		return leftError == nil && rightError == nil && leftFloat == rightFloat
	case json_value.String, json_value.Boolean, json_value.Null:
		// Each is comparable, and values of two different shapes are unequal.
		return left == right
	}
	return false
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
