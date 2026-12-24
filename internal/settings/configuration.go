// Package settings decides which rules apply to which files, from Cohere.ts and its chain as settings_file reads
// them.
//
// Without this, every rule is all-or-nothing across the whole tree, and the pressure that creates
// runs exactly backwards: the only way to accommodate one directory is to disable a rule
// everywhere, and a rule disabled everywhere is a judgment we have stopped enforcing. A narrow,
// path-scoped escape hatch is what keeps a rule enabled in the other 3,400 files. That is the same
// argument suppression comments make one line at a time, made one directory at a time.
//
// The live case is hundreds of findings: `consistency-require-type-suffix` firing across
// `libraries/structure/source/api/graphql/generated/`, which the gate cohere replaces correctly stays silent on.
// Generated GraphQL output is not ours to name, so a rule about how we name types has nothing to say about it.
package settings

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/system-inc/cohere/internal/settings/project_kind"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// Configuration is a resolved lint configuration: what runs everywhere, what never runs, and what changes
// per path.
type Configuration struct {
	// Rules is the base configuration, applying to every file not excluded.
	Rules map[string]RuleSetting

	// IgnorePatterns are paths no rule runs on at all: each of IgnoreEntries' globs, in the same order.
	IgnorePatterns []string

	// IgnoreEntries are the chain's `ignorePatterns` whole, the base's first: each glob with its reason, kind and
	// check when its author gave them, and the file that wrote it. What reports an ignore reads these.
	IgnoreEntries []settings_file.IgnoreEntry

	// Overrides apply in order, later blocks winning over earlier ones, which is how both ESLint and
	// oxlint resolve them. Order is preserved rather than sorted for exactly this reason.
	Overrides []Override

	// Plugins are the namespaces the config declares, which contribute their own rules without any
	// rules block naming them. See PluginDefaultRules.
	Plugins []string

	// Root is the directory glob patterns resolve against: the directory of the file cohere was
	// pointed at, whichever file in its `extends` chain a pattern was written in.
	Root string

	// Sources is every file the configuration was read from, the one cohere was pointed at first and
	// then each file it extends, in order, then the tsconfig chain its library was looked for through
	// when the project's own file names no `extends`, or only files in it (settings_chain.SourcesOf).
	// Anything keyed on the configuration's bytes (the findings cache, the run cache, the scoped-run
	// widening guard) must read all of them: a base edited alone changes what runs exactly as an edit to
	// the project's own file does.
	Sources []string

	// SourceDigests is each of Sources with the digest of the bytes this configuration was read from, for a cache's
	// key to hold: read again later, a source somebody saved meanwhile would be another configuration's.
	SourceDigests []settings_file.SourceDigest

	// Detection is how the project's own file, naming no `extends` or only files in it, was looked up for the
	// library it stands on, nil when its `extends` names a set or is empty. Its Account says where the sets came
	// from.
	Detection *settings_file.Detection

	// Workers is every wrangler config the project holds and the entries they run on workerd, found from the program
	// once it is built (settings_file.FindWorkers). Empty until the run finds them, for a project with none, and for a
	// run where neither nexus/correctness-no-node-global-on-workerd nor nexus/boundary-no-worker-translations-import
	// is on for any file, which reads no config.
	Workers settings_file.Workers

	// BaseFolders are where a Base project keeps its modules and its workers, read once the program is built
	// (settings_file.ReadBaseFolders). Empty for a run where base/boundary-no-module-worker-import is on for no file,
	// which reads no package.json for them.
	BaseFolders settings_file.BaseFolders

	// Departures are the rules a file in the chain sets differently from a file it extends, each with
	// the reason that file gave, keyed by rule name. Coverage reports them, so a departure is always
	// visible and never becomes a quiet allowance.
	Departures map[string]Departure

	// Restated are the departures of a project's own file that depart from nothing, by file and name. They change
	// nothing about what a file is judged by, and the run reports each.
	Restated []RestatedRule

	// Retired are the rules cohere no longer has that a project's own files still name, by file and name. Nothing in
	// this configuration holds them, and the run reports each.
	Retired []RetiredRule

	// OffReasons are why each rule the chain turns off at top level is off, keyed by rule name: the
	// sentence a file gave under `reasons`, or its departure's reason when the off departs from an
	// inherited ruling. Coverage prints each beside the rule. An off with no entry here is an allowance.
	OffReasons map[string]OffReason

	// CohereVersion is the range of cohere releases the project's own file accepts, or nil when it
	// pins none. Only the project's own file may pin: a set is read by every project that extends it,
	// and a range there would decide for all of them which release they run.
	CohereVersion *VersionRange

	// ProjectKind is what the project's own file declares under `project`, project_kind.Application when it
	// declares nothing. Only the project's own file may declare it: a set or a file another extends is read by
	// every project extending it, and a set is never a project.
	ProjectKind project_kind.Kind

	// unmetPin is checkCoherePin's refusal of CohereVersion by this binary's release, nil when it pins none or the
	// release meets it. LoadFor and LoadDetectedSets return it; a nested repository's load keeps it (LoadNestedFor).
	unmetPin error

	// Runtimes is each runtime the project's own file names under `runtimes`, sorted by name, or nil when it names
	// none. Only the project's own file may write them: a runtime's configuration is a path beside that file, and
	// a set or a file another extends would decide for every project extending it. The types phase checks each
	// runtime's files under its tsconfig (the driver's checkRuntimeTypes).
	Runtimes []Runtime

	// Settings is the project's own `settings`, keyed by plugin namespace, each value as written. Only
	// the project's own file may write it, for the reason only it may pin a release: a value in a set
	// would decide for every project extending it. Which namespaces a run reads, and which keys under
	// each, is the rule packages' to say (rule.RegisterSettings), checked before any rule decodes.
	Settings map[string]json.RawMessage

	// ruleWriters is the source that turned each rule key on or set it: the file or set that wrote it at
	// top level, the one that declared the plugin for a plugin default, or the one whose override names it.
	ruleWriters map[string]string

	// detectedSets is the per-file dispatch of a zero-config configuration, nil for one that names its sets.
	detectedSets *detectedSetsDispatch

	// settingsFingerprint is the digest of what this configuration's files are judged by, which the command computes
	// once and keeps here (KeepSettingsFingerprint), zero until it does. See SettingsFingerprintFor.
	settingsFingerprint [sha256.Size]byte

	// repositories is the per-file dispatch to the nested repositories whose own settings govern their files
	// (#r1wsj43), nil for a run with none and for every nested configuration itself.
	repositories *repositoryDispatch

	// reach is which registered rules each key configures, the load's own, so a narrowing can tell a key in
	// force that rules what a narrowed key rules from one that rules something else (see resolveMatch). Nil
	// for a configuration built by hand, which then compares keys exactly. Asked only under the resolution
	// memo's lock, since it fills its map as it is asked.
	reach *ruleReach

	// resolutionMemo is Resolve's results by match, created on first use. See resolutionMemo.
	resolutionMemo atomic.Pointer[resolutionMemo]

	// resolvedPaths is Resolve's results by path, created on first use and dropped by AttachNested. See
	// resolvedPaths.
	resolvedPaths atomic.Pointer[resolvedPaths]

	// compiledGlobs is IgnorePatterns and each override's Files, compiled on first use. See Config.globs.
	compiledGlobs atomic.Pointer[configurationGlobs]
}

// OffReasonFor returns why the rule named ruleName is off, found by its own key or by a key that reaches
// it, the way the resolver lets a key spelled differently configure a rule.
func (configuration *Configuration) OffReasonFor(ruleName string) (OffReason, bool) {
	if configuration == nil {
		return OffReason{}, false
	}
	if offReason, found := lookupByReach(configuration.OffReasons, ruleName); found {
		return offReason, true
	}
	// Under zero config, a rule a per-file set turns on is off wherever the set does not fit, and the set
	// says why. Asked only after the chain's own reasons, so a project's own off keeps its own.
	if configuration.detectedSets != nil && !configuration.TurnsOffAtTopLevel(ruleName) {
		return lookupByReach(configuration.detectedSets.gatedReasons, ruleName)
	}
	return OffReason{}, false
}

// TurnsOffAtTopLevel reports whether the chain's top-level rules turn the rule named ruleName off, by its
// own key or, when no key names it exactly, by a key that reaches it.
func (configuration *Configuration) TurnsOffAtTopLevel(ruleName string) bool {
	if configuration == nil {
		return false
	}
	if setting, found := configuration.Rules[ruleName]; found {
		return setting.Severity == SeverityOff
	}
	for key, setting := range configuration.Rules {
		if setting.Severity == SeverityOff && KeyReachesRule(key, ruleName) {
			return true
		}
	}
	return false
}

// OverrideDeciding is the override whose setting for the rule named ruleName is in force at path: the last one
// matching path that names the rule by a key reaching it, or a narrowing one after which none does, since a narrowing
// replaces every rule in force. Nil when no override decides, so the top-level setting is in force, or none at all,
// and for an ignored path. A report says with it which block turned a rule off for a file.
func (configuration *Configuration) OverrideDeciding(path string, ruleName string) *Override {
	if configuration == nil {
		return nil
	}
	if nested := configuration.repositories.governing(configuration, path); nested != nil {
		return nested.Configuration.OverrideDeciding(path, ruleName)
	}
	if configuration.detectedSets != nil {
		return configuration.detectedSets.variantFor(path).OverrideDeciding(path, ruleName)
	}
	indices := configuration.resolveOwn(path).MatchedOverrideIndices()
	for position := len(indices) - 1; position >= 0; position-- {
		override := &configuration.Overrides[indices[position]]
		for key := range override.Rules {
			if KeyReachesRule(key, ruleName) {
				return override
			}
		}
		if override.narrowing != nil {
			return override
		}
	}
	return nil
}

// KeepSettingsFingerprint keeps fingerprint as the digest of what this configuration judges all its files by alike: the
// bytes of every source of its chain, its library outcome and its detection fingerprint, which the command computes,
// since it knows the run's path anchor (driver.settingsFingerprintOf). Kept once per configuration, the run's and each
// nested repository's.
func (configuration *Configuration) KeepSettingsFingerprint(fingerprint [sha256.Size]byte) {
	configuration.settingsFingerprint = fingerprint
}

// SettingsFingerprint is the digest kept for this configuration alone, zero with none and for one never kept.
func (configuration *Configuration) SettingsFingerprint() [sha256.Size]byte {
	if configuration == nil {
		return [sha256.Size]byte{}
	}
	return configuration.settingsFingerprint
}

// SettingsFingerprintFor is the fingerprint of the settings that judge the file at path: that of the configuration
// governing it, a nested repository's when path is in one and the run's own otherwise (#r1wsj43), with which per-file
// sets the file gets under zero config. A file's cached findings are keyed on it, so an edit to one repository's
// settings re-judges that repository's files alone, and a file that changes sets is judged again while the rest
// replay (#p607bhs). Zero with no configuration, and for one whose fingerprint was never kept.
func (configuration *Configuration) SettingsFingerprintFor(path string) [sha256.Size]byte {
	if configuration == nil {
		return [sha256.Size]byte{}
	}
	if nested := configuration.repositories.governing(configuration, path); nested != nil {
		return nested.Configuration.ownSettingsFingerprintFor(configuration.absolutePath(path))
	}
	return configuration.ownSettingsFingerprintFor(path)
}

// ownSettingsFingerprintFor is SettingsFingerprintFor by this configuration alone, never a nested repository's. path is
// spelled as resolveOwn is handed it, so the sets named here are the ones the file resolves through.
func (configuration *Configuration) ownSettingsFingerprintFor(path string) [sha256.Size]byte {
	if configuration.detectedSets == nil || configuration.settingsFingerprint == [sha256.Size]byte{} {
		return configuration.settingsFingerprint
	}
	variant := configuration.detectedSets.variantOf(path)
	return sha256.Sum256(fmt.Appendf(nil, "%x\nreact %t\nnext %t\n", configuration.settingsFingerprint, variant.react,
		variant.next))
}

// SettingWriter is the file or set that wrote the setting in force for the rule key at path: the override that
// decides it there, or else the file of the chain that wrote it at top level, through the nested repository and the
// variant of the detected sets that resolve path. Empty when no file wrote it, as for an off padded into a variant for
// a set the file does not get, and when only a narrowing's `rulesFrom` turned it off, which is the narrowing's ruling
// and counted as one (rulesFromFiles).
func (configuration *Configuration) SettingWriter(path string, key string) string {
	if configuration == nil {
		return ""
	}
	if nested := configuration.repositories.governing(configuration, path); nested != nil {
		return nested.Configuration.SettingWriter(path, key)
	}
	if configuration.detectedSets != nil {
		return configuration.detectedSets.variantFor(path).SettingWriter(path, key)
	}
	if override := configuration.OverrideDeciding(path, key); override != nil {
		for written := range override.Rules {
			if KeyReachesRule(written, key) {
				return override.File
			}
		}
		return ""
	}
	return configuration.ruleWriters[key]
}

// RuleKeys returns every rule name the config mentions, in the base block or any override, at any
// severity, `off` included, and every name each nested repository's configuration mentions, since a directive in
// any file of the program is read against the one catalog.
//
// A key is evidence the rule exists somewhere even when cohere has not ported it: someone wrote a
// decision about it. That is what lets a suppression naming an unported rule be told apart from one
// naming a rule that exists nowhere.
func (configuration *Configuration) RuleKeys() []string {
	if configuration == nil {
		return nil
	}
	keys := make([]string, 0, len(configuration.Rules))
	for key := range configuration.Rules {
		keys = append(keys, key)
	}
	for _, override := range configuration.Overrides {
		for key := range override.Rules {
			keys = append(keys, key)
		}
		for key := range override.narrowing {
			keys = append(keys, key)
		}
	}
	for _, nested := range configuration.Nested() {
		keys = append(keys, nested.Configuration.RuleKeys()...)
	}
	return keys
}

// AttachNested hands the configuration the nested repositories of its run, each loaded on its own. From then on a
// file in one of them resolves by its configuration, after the ignores of every configuration enclosing it, and its
// RuleKeys join the run's.
func (configuration *Configuration) AttachNested(repositories []NestedRepository) {
	if len(repositories) == 0 {
		return
	}
	sorted := append([]NestedRepository(nil), repositories...)
	sort.SliceStable(sorted, func(first, second int) bool {
		return len(sorted[first].Directory) < len(sorted[second].Directory)
	})
	configuration.repositories = &repositoryDispatch{repositories: sorted}
	// A path asked about before now was resolved by this configuration alone.
	configuration.resolvedPaths.Store(nil)
}

// Nested is the nested repositories the configuration dispatches to, outermost first, none for a run with none.
func (configuration *Configuration) Nested() []NestedRepository {
	if configuration == nil || configuration.repositories == nil {
		return nil
	}
	return configuration.repositories.repositories
}

// GoverningRepository is the nested repository whose configuration governs path, the innermost holding it, or nil when
// the configuration's own does. Whatever an enclosing configuration's ignores say of path: a file is its repository's
// whether or not a parent checks it.
func (configuration *Configuration) GoverningRepository(path string) *NestedRepository {
	if configuration == nil {
		return nil
	}
	return configuration.repositories.governing(configuration, path)
}

// ignoredBy is the resolution of path when this configuration's own ignores leave it out, the zero resolution
// otherwise. Under zero config the ignores are every detected set's, which every variant shares.
func (configuration *Configuration) ignoredBy(path string) Resolved {
	return configuration.ignoredAt(settings_file.SplitPath(configuration.relativePath(path)))
}

// absolutePath is path as the dispatch matches it: absolute, a relative one taken from Root as the configuration's
// patterns read it.
func (configuration *Configuration) absolutePath(path string) string {
	if filepath.IsAbs(path) || configuration.Root == "" {
		return filepath.Clean(path)
	}
	return filepath.Join(configuration.Root, path)
}

// globs returns the Config's compiled patterns, compiling them on first use. Two goroutines racing to
// compile build the same answer, and the first one stored wins.
func (configuration *Configuration) globs() *configurationGlobs {
	if compiled := configuration.compiledGlobs.Load(); compiled != nil {
		return compiled
	}
	compiled := &configurationGlobs{
		ignore:      make([]settings_file.Glob, len(configuration.IgnorePatterns)),
		ignoreTypes: make([]bool, len(configuration.IgnorePatterns)),
		overrides:   make([][]settings_file.Glob, len(configuration.Overrides)),
	}
	for index, pattern := range configuration.IgnorePatterns {
		compiled.ignore[index] = settings_file.CompileGlob(pattern)
		// A configuration built with patterns alone, as a test's is, has no entries, and no entry keeps types.
		compiled.ignoreTypes[index] = index < len(configuration.IgnoreEntries) &&
			configuration.IgnoreEntries[index].Check == settings_file.IgnoreCheckTypes
	}
	for index, override := range configuration.Overrides {
		compiled.overrides[index] = make([]settings_file.Glob, len(override.Files))
		for fileIndex, pattern := range override.Files {
			compiled.overrides[index][fileIndex] = settings_file.CompileGlob(pattern)
		}
	}
	configuration.compiledGlobs.CompareAndSwap(nil, compiled)
	return configuration.compiledGlobs.Load()
}

// resolutions returns the Config's memo, creating it on first use.
func (configuration *Configuration) resolutions() *resolutionMemo {
	if memo := configuration.resolutionMemo.Load(); memo != nil {
		return memo
	}
	configuration.resolutionMemo.CompareAndSwap(nil, &resolutionMemo{byMatch: map[string]Resolved{}})
	return configuration.resolutionMemo.Load()
}

// Resolve computes the effective configuration for one file path.
//
// Precedence is base rules first, then each matching override in order, later blocks winning. That
// is how both ESLint and oxlint resolve, and matching them exactly is the whole point: cohere cannot
// be diffed honestly against the gate it replaces while the two disagree about which rules were
// even supposed to run.
//
// Under zero config the file resolves through the variant of the detected sets it gets (see detected_sets.go).
// That dispatch comes first, before the memo, so each variant memoizes its own resolutions.
//
// Resolutions are memoized by which overrides a path matched (see resolutionMemo), so the result is
// shared with every other path that matched the same ones, and then by path (see resolvedPaths), since a run asks
// about each file several times.
//
// A file in a nested repository resolves through that repository's own configuration, after every enclosing
// configuration's ignores (repositoryDispatch). That dispatch comes before the detected sets', which is each
// configuration's own.
func (configuration *Configuration) Resolve(path string) Resolved {
	paths := configuration.pathResolutions()
	if resolved, asked := paths.of(path); asked {
		return resolved
	}
	var resolved Resolved
	if configuration.repositories != nil {
		resolved = configuration.repositories.resolve(configuration, path)
	} else {
		resolved = configuration.resolveOwn(path)
	}
	paths.keep(path, resolved)
	return resolved
}

// pathResolutions returns the configuration's results by path, creating them on first use.
func (configuration *Configuration) pathResolutions() *resolvedPaths {
	if paths := configuration.resolvedPaths.Load(); paths != nil {
		return paths
	}
	configuration.resolvedPaths.CompareAndSwap(nil, newResolvedPaths())
	return configuration.resolvedPaths.Load()
}

// resolveOwn is Resolve by this configuration alone, never a nested repository's.
func (configuration *Configuration) resolveOwn(path string) Resolved {
	if configuration.detectedSets != nil {
		return configuration.detectedSets.variantFor(path).resolveOwn(path)
	}
	// Split once, and asked of every compiled pattern.
	segments := settings_file.SplitPath(configuration.relativePath(path))
	if ignored := configuration.ignoredAt(segments); ignored.Ignored {
		return ignored
	}
	globs := configuration.globs()

	// The match, as the indices of the overrides that apply, in order. On the stack for the common case
	// of a few dozen overrides, and looked up without converting it to a string, so a path whose match is
	// already memoized allocates nothing here.
	var matchStorage [64]byte
	match := matchStorage[:0]
	for index, files := range globs.overrides {
		within := configuration.Overrides[index].within
		if settings_file.MatchesAnyGlob(files, segments) && (within == 0 || matchHolds(match, within-1)) {
			match = binary.AppendUvarint(match, uint64(index))
		}
	}

	memo := configuration.resolutions()
	memo.mutex.Lock()
	defer memo.mutex.Unlock()
	if resolved, found := memo.byMatch[string(match)]; found {
		return resolved
	}
	resolved := configuration.resolveMatch(match)
	memo.byMatch[string(match)] = resolved
	return resolved
}

// ignoredAt is the resolution of an ignored path, split relative to Root, or the zero resolution when no ignore
// pattern matches it.
//
// Every pattern is asked, not just the first that matches, because an entry naming the type check keeps it
// whichever entry matched first: one written to keep types says so of its paths, and a broader plain entry
// beside it, `legacy/**` against `legacy/models/**`, is no ruling that they lose it (#cxeq6jw).
func (configuration *Configuration) ignoredAt(segments []string) Resolved {
	globs := configuration.globs()
	ignored := Resolved{}
	for index, pattern := range globs.ignore {
		if !pattern.Matches(segments) {
			continue
		}
		if !ignored.Ignored || (globs.ignoreTypes[index] && !ignored.TypesOnly) {
			ignored = Resolved{
				Ignored:   true,
				IgnoredBy: configuration.IgnorePatterns[index],
				TypesOnly: globs.ignoreTypes[index],
			}
		}
	}
	return ignored
}

// matchHolds reports whether a match, as Resolve builds it, names the override at index.
func matchHolds(match []byte, index int) bool {
	for remaining := match; len(remaining) > 0; {
		held, width := binary.Uvarint(remaining)
		remaining = remaining[width:]
		if int(held) == index {
			return true
		}
	}
	return false
}

// resolveMatch builds the resolution for one match: the base rules, then each override the match names,
// in order.
func (configuration *Configuration) resolveMatch(match []byte) Resolved {
	// The base map is copied rather than shared, because an override writes into the result and a
	// shared map would leak one file's overrides into every later file.
	effective := make(map[string]RuleSetting, len(configuration.Rules))
	for name, setting := range configuration.Rules {
		effective[name] = setting
	}

	var narrowedBy []string
	for remaining := match; len(remaining) > 0; {
		index, width := binary.Uvarint(remaining)
		remaining = remaining[width:]
		override := configuration.Overrides[index]
		if override.narrowing != nil {
			effective = configuration.narrowed(effective, override.narrowing)
			narrowedBy = override.RulesFrom
		}
		for name, setting := range override.Rules {
			// A bare severity re-states the rule's level and keeps its options, as ESLint does and as a
			// bare severity across `extends` already does. Dropping them changed what a rule checked on
			// every file the override matched (#na0hgjz).
			if setting.Options == nil {
				if inForce, configured := effective[name]; configured {
					setting.Options = inForce.Options
				}
			}
			effective[name] = setting
		}
	}

	return Resolved{Rules: effective, NarrowedBy: narrowedBy, identity: &ResolutionIdentity{match: string(match)}}
}

// narrowed is the rules in force once an override's `rulesFrom` applies: the named sets' rules, and every other
// rule off, so coverage reads each as turned off by a ruling rather than as one nobody configured.
//
// A key in force that rules what a narrowed key rules, `nexus/x` beside `x`, is dropped rather than turned off:
// left off beside the narrowed key, the two would reach one rule with no key naming it exactly, and the resolver
// reads that as unconfigured (Resolved.keyFor), so the rule the set turns on would not run. The linter's own
// checks (IsLinterCheck) are no rules and keep their settings: a narrowed file's directives are still accounted.
func (configuration *Configuration) narrowed(
	inForce map[string]RuleSetting,
	narrowing map[string]RuleSetting,
) map[string]RuleSetting {
	result := make(map[string]RuleSetting, len(inForce)+len(narrowing))
	for name, setting := range inForce {
		if IsLinterCheck(name) {
			result[name] = setting
			continue
		}
		if _, kept := narrowing[name]; kept || configuration.sharesRulingWithAny(name, narrowing) {
			continue
		}
		result[name] = RuleSetting{Severity: SeverityOff}
	}
	for name, setting := range narrowing {
		result[name] = setting
	}
	return result
}

// sharesRulingWithAny reports whether key configures a registered rule some key of narrowing configures too.
func (configuration *Configuration) sharesRulingWithAny(key string, narrowing map[string]RuleSetting) bool {
	if configuration.reach == nil {
		return false
	}
	for narrowedKey := range narrowing {
		if configuration.reach.sameRuling(key, narrowedKey) {
			return true
		}
	}
	return false
}

// relativePath expresses a path the way the config's patterns are written: relative to the config
// file, slash-separated, with no leading dot.
//
// Getting this wrong is silent in the dangerous direction. An absolute path never matches
// `modules/**`, so every override quietly stops applying and the rules they scoped off come back,
// which are exactly the findings this package exists to remove.
func (configuration *Configuration) relativePath(path string) string {
	normalized := filepath.ToSlash(path)

	if configuration.Root != "" && filepath.IsAbs(path) {
		if relative, relativePathError := filepath.Rel(configuration.Root, path); relativePathError == nil {
			normalized = filepath.ToSlash(relative)
		}
	}

	return strings.TrimPrefix(normalized, "./")
}

// InOurTiers reports whether this configuration's chain reaches one of our tier sets. See InOurTiers.
func (configuration *Configuration) InOurTiers() bool {
	return configuration != nil && settings_file.InOurTiers(configuration.Sources)
}

// Applied is the detected sets a zero-config run applied, and the ones it looked for and did not, with
// the evidence for each. Nil for a configuration that names its sets.
func (configuration *Configuration) Applied() []AppliedSet {
	if configuration == nil || configuration.detectedSets == nil {
		return nil
	}
	return configuration.detectedSets.applied
}

// SetsLine is the run's first line under zero config: each set it detects and why it applies or does not. For a
// project whose sets came from the library it stands on, it says which library and how it was reached. Empty
// for a configuration that names its own sets, since its file already says.
func (configuration *Configuration) SetsLine() string {
	if account := configuration.SetsAccount(); account != "" {
		return "sets: " + account
	}
	applied := configuration.Applied()
	if len(applied) == 0 {
		return ""
	}
	terms := make([]string, 0, len(applied))
	for _, set := range applied {
		if set.Applied {
			terms = append(terms, set.Name+" on "+set.Evidence)
			continue
		}
		terms = append(terms, set.Name+" not applied, "+set.Evidence)
	}
	return "sets: " + strings.Join(terms, "; ")
}

// WorkersLine is the run's line that says which wrangler configs it found and what each runs on workerd, empty for a
// project with none. Which files run on workerd decides what a rule refuses there, so it is said, never applied
// silently.
func (configuration *Configuration) WorkersLine() string {
	if configuration == nil {
		return ""
	}
	return configuration.Workers.Account(configuration.Root)
}

// SetsAccount is where the project's sets came from when the library it stands on gave them, the sentence
// settings_file.Detection.Account writes, and empty otherwise.
func (configuration *Configuration) SetsAccount() string {
	if configuration == nil {
		return ""
	}
	return configuration.Detection.Account()
}

// DetectionFingerprint is a digest of what detection decided for every file alike, for a cache keyed on what decides
// which rules run: whether each per-file set applies to any file, and the Tailwind entry. Which files get a set is not
// in it, or one component leaving would judge a whole project again (#p607bhs): SettingsFingerprintFor holds each
// file's own sets, which can change without its bytes when another file starts importing next. Empty for a
// configuration that names its sets.
func (configuration *Configuration) DetectionFingerprint() string {
	if configuration == nil || configuration.detectedSets == nil {
		return ""
	}
	detection := configuration.detectedSets.detection
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "react %t\nnext %t\ntailwind %s\n",
		len(detection.ReactFiles) > 0, len(detection.NextFiles) > 0, detection.TailwindEntryPoint)))
}
