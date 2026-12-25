package settings

import (
	"encoding/binary"
	"encoding/json"
	"sync"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// Status is why a rule did or did not run on a file.
type Status int

const (
	// StatusEnabled means the rule runs.
	StatusEnabled Status = iota

	// StatusScopedOff means the config configures this rule and turned it off, whether at the base
	// level or through an override. Someone decided this.
	StatusScopedOff

	// StatusUnconfigured means the config never mentions the rule at all. Nobody decided anything;
	// the rule was added to the registry and no one has said whether it should run.
	//
	// This is a different fact from StatusScopedOff and reporting them as one is a lie. A rule
	// nobody has configured is a rule waiting on a decision, and it should read that way rather
	// than as a deliberate exclusion.
	StatusUnconfigured

	// StatusFileIgnored means no rule runs on this file.
	StatusFileIgnored
)

// Resolved is one file's answer: whether it is linted at all, and which rules apply to it.
//
// Shared, not owned: files that resolve the same way get the same Rules map, so nothing may write into
// one (see resolutionMemo).
type Resolved struct {
	// Ignored is true when an ignorePattern excluded the file entirely.
	Ignored bool

	// IgnoredBy is the pattern that excluded it, so a report can say which one rather than only that
	// something did: the entry that keeps the type check, when one matched, since that is the one that decided.
	IgnoredBy string

	// TypesOnly is true for an ignored file an entry naming `"check": "Types"` matched: it is never linted or
	// formatted, and its type errors are still reported. An ignored file no such entry matched is never checked
	// at all, its type errors dropped with it (#cxeq6jw).
	TypesOnly bool

	// Rules is the effective setting per rule name after overrides are applied.
	Rules map[string]RuleSetting

	// NarrowedBy is the carried sets the last matching override's `rulesFrom` named, nil when none narrowed the
	// file: its lint is those sets' rules and every other rule is off, so a summary counts it as linted by them
	// alone rather than as fully linted.
	NarrowedBy []string

	// SettingsFile is the settings file of the nested repository whose configuration resolved the file, absolute,
	// there or not, and empty for a file the run's own configuration resolved (#r1wsj43). A rule's options decode
	// under it, and a guard it turns off names it.
	SettingsFile string

	// identity is the memo entry this resolution came from, nil for one built by hand.
	identity *ResolutionIdentity
}

// ResolutionIdentity names one distinct resolution of one Config, compared by pointer. A field of its own,
// because pointers to zero-size values need not be distinct.
type ResolutionIdentity struct {
	match string
}

// Identity is the same for every file of one Config that resolved the same way, and different otherwise,
// so a caller can derive what depends only on the resolution once per resolution rather than once per
// file: which rules apply, and their decoded options. Nil for a resolution with no identity, an ignored
// file or one built by hand, which a caller treats as unique.
func (resolved Resolved) Identity() *ResolutionIdentity {
	return resolved.identity
}

// resolutionMemo is a Config's resolutions, by which of its overrides a path matched.
//
// A resolution depends on nothing else: the base rules, then each matching override in order. So two
// paths matching the same overrides resolve identically, and copying the base map for each was the
// largest cost of resolving: 248 MB allocated on a cold run of a large project, one copy of about 500 settings per file
// (#9jpmqm9). A tree has a few dozen distinct override matches across thousands of files.
//
// Per Config, which under zero config means per variant of the detected sets: the whole stack's Config dispatches to a
// variant before anything is matched, so a React file and a Node file matching the same overrides still
// resolve through different variants (see Config.Resolve).
type resolutionMemo struct {
	mutex   sync.Mutex
	byMatch map[string]Resolved
}

// configurationGlobs is a Config's patterns compiled once (#hsd2dfb): ignore is IgnorePatterns by index,
// ignoreTypes whether the entry at that index keeps the type check, and overrides holds each override's Files
// by the same indices as Overrides.
type configurationGlobs struct {
	ignore      []settings_file.Glob
	ignoreTypes []bool
	overrides   [][]settings_file.Glob
}

// Enabled reports whether a rule runs on this file.
func (resolved Resolved) Enabled(ruleName string) bool {
	status, _ := resolved.StatusOf(ruleName)
	return status == StatusEnabled
}

// StatusOf reports why a rule runs or does not, and its setting when it has one.
func (resolved Resolved) StatusOf(ruleName string) (Status, RuleSetting) {
	if resolved.Ignored {
		return StatusFileIgnored, RuleSetting{}
	}
	setting, configured := resolved.settingFor(ruleName)
	if !configured {
		// A rule the config never mentions does not run. Defaulting the other way would mean adding
		// a rule to the registry silently turns it on across the whole tree, which is a decision
		// that belongs in the config rather than in a Go file.
		return StatusUnconfigured, RuleSetting{}
	}
	if setting.Severity == SeverityOff {
		return StatusScopedOff, setting
	}
	return StatusEnabled, setting
}

// RawOptionsFor returns every option element a rule was configured with, as JSON, or nil when it
// has none.
//
// Every element, not the first. This is ESLint's `context.options`, and it used to be `tuple[1]`
// alone, which is how `["error", {"object": true}, {"enforceForRenamedProperties": true}]` loaded
// clean, ran, and reported nothing on source the second element exists to flag. The list goes to
// `OptionsRegistry.Decode` whole, which is the one place that knows how many elements each rule
// takes and refuses the rest by name.
//
// Raw rather than decoded, because only the rule's own package knows the struct its options should
// become. The registry pairs each rule with a decoder; this returns the bytes that decoder reads.
// Handing a rule this JSON directly would fail its type assertion and make it decline every file,
// which is the inert-rule defect wearing a different hat.
func (resolved Resolved) RawOptionsFor(ruleName string) []json.RawMessage {
	setting, configured := resolved.settingFor(ruleName)
	if !configured {
		return nil
	}
	return setting.Options
}

// settingFor looks a rule up by its registry name, reconciling the plugin prefix.
//
// The config writes `nexus/consistency-no-enum`; the registry writes `consistency-no-enum`. The
// prefix names which plugin supplied a rule, which mattered when rules were loaded and means
// nothing now that they are compiled in.
//
// This has to be resolved somewhere, and getting it wrong is not subtle: matching on the exact name
// alone made every rule unconfigured, therefore disabled, and cohere printed 0 findings over 3,408
// files with exit 0. The coverage line is what caught it, reporting every rule scoped off for every
// file. A tool without that line would have shipped a green run that checked nothing.
//
// The suffix must fall on a `/` boundary. Plain suffix matching would let a config entry for
// `no-enum` silence `consistency-no-enum`, which is a rule nobody named.
func (resolved Resolved) settingFor(ruleName string) (RuleSetting, bool) {
	key, configured := resolved.keyFor(ruleName)
	if !configured {
		return RuleSetting{}, false
	}
	return resolved.Rules[key], true
}

// keyFor identifies the configuration key selected by the resolver for one registered name.
func (resolved Resolved) keyFor(ruleName string) (string, bool) {
	if _, configured := resolved.Rules[ruleName]; configured {
		return ruleName, true
	}

	// The suffix must fall on a `/` boundary, or a config entry for `no-enum` would silence
	// `consistency-no-enum`.
	//
	// Collected rather than returned on first match, which is the whole repair. The old loop
	// returned the first entry the range yielded, and Go randomises map iteration order, so a bare
	// registry name reachable from two prefixed config keys resolved differently between runs of one
	// binary over one config. Measured before this guard, with `@typescript-eslint/no-shadow` at
	// error and `nexus/no-shadow` at off: the bare name resolved enabled 157 times and disabled 43
	// times across 200 resolutions.
	//
	// That is the worst shape a configuration defect can take. A surprising result invites a re-run,
	// and a re-run here manufactures a second opinion rather than a confirmation.
	var matched string
	found := false
	ambiguous := false
	for configuredName := range resolved.Rules {
		if configuredName == ruleName || !KeyReachesRule(configuredName, ruleName) {
			continue
		}
		if found {
			ambiguous = true
			continue
		}
		matched = configuredName
		found = true
	}

	// Two prefixed entries reach one bare registry name and the config has not said which it means.
	// Reporting unconfigured is the honest answer: it routes to the caller that already knows how to
	// say "nobody has decided about this rule", rather than picking one at random and looking sure.
	if ambiguous {
		return "", false
	}
	return matched, found
}

// RuleAliases maps the non-exact keys this file resolves through to their registered names.
// Inherited and matching override keys are already in Rules. Exact keys and ambiguous fallbacks
// follow keyFor, so this does not invent aliases for unconfigured spellings or inactive overrides.
func (resolved Resolved) RuleAliases(registeredNames []string) map[string]string {
	aliases := map[string]string{}
	for _, name := range registeredNames {
		key, configured := resolved.keyFor(name)
		if !configured || key == name {
			continue
		}
		// A qualified key can reach nested registered names; name its most specific target, independent
		// of registry order. All targets considered here actually resolved through this key.
		if len(name) > len(aliases[key]) {
			aliases[key] = name
		}
	}
	return aliases
}

// KeyReachesRule reports whether a config key configures a registered rule: the key is the rule's
// name, or the rule's name qualified with a plugin prefix on a `/` boundary.
//
// One direction only. `nexus/consistency-no-enum` reaches a rule registered as
// `consistency-no-enum`, but a bare `no-unused-vars` does not reach a rule registered as
// `@typescript-eslint/no-unused-vars`. The load's refusal of a key that reaches no rule asks this same
// question (refuseKeysReachingNoRule): the report that came before it once tested the reverse direction,
// so after the 2026-10-02 rename it called a project's bare keys resolving while this function left all
// three rules unconfigured, and their findings disappeared with no warning.
//
// It is asked for every configured key against every rule not named exactly, for every file, so it
// allocates nothing: building "/"+ruleName for each comparison was about 0.2s of CPU in a cold run of a large project
// (#zqsdzbq).
func KeyReachesRule(key string, ruleName string) bool {
	if key == ruleName {
		return true
	}
	boundary := len(key) - len(ruleName) - 1
	return boundary >= 0 && key[boundary] == '/' && key[boundary+1:] == ruleName
}

// MatchedOverrideIndices returns the blocks applied to this resolution in precedence order.
// The indices name Config.Overrides; the memoized match is the resolver's source of truth.
func (resolved Resolved) MatchedOverrideIndices() []int {
	indices := []int{}
	if resolved.identity == nil {
		return indices
	}
	for remaining := []byte(resolved.identity.match); len(remaining) > 0; {
		index, width := binary.Uvarint(remaining)
		remaining = remaining[width:]
		indices = append(indices, int(index))
	}
	return indices
}

// UnusedDisable is a linter diagnostic configured in rules, not an AST rule in the registry.
const UnusedDisable = "unused-disable"

// AbbreviatedFolderName is the folder check discovery makes, configured in rules as UnusedDisable is and no AST rule
// in the registry either: a folder holds no file a rule could report in, so the walk that reads every directory
// judges each folder's name, for TypeScript, Go and Swift projects alike (#zyq63kk). Its setting is the chain's
// top-level one, since a folder is no file an override's patterns could match, and unconfigured it is off.
const AbbreviatedFolderName = "consistency-no-abbreviated-folder-name"

// PascalCaseTestsFileName is the folder check's second judgment, configured as AbbreviatedFolderName is: every file
// directly in a `tests` folder, whatever its extension, is named in PascalCase, its fixtures, goldens,
// recordings and pages among them. A `.json` or a `.golden` is no file a TypeScript rule is handed, so the walk that
// lists every directory judges it, by the test nexus/consistency-require-pascal-case-file-name asks
// (file_name_words.ReadPascalCaseFileName). Its setting is the chain's top-level one, and unconfigured it is off.
const PascalCaseTestsFileName = "consistency-require-pascal-case-tests-file-name"

// IsLinterCheck reports whether a rules key configures one of the linter's own checks, UnusedDisable,
// AbbreviatedFolderName or PascalCaseTestsFileName, rather than a rule in the registry.
func IsLinterCheck(name string) bool {
	return name == UnusedDisable || name == AbbreviatedFolderName || name == PascalCaseTestsFileName
}

// UnusedDisableSeverity honors file overrides and defaults to error, so a dead directive fails the run
// the way a finding does (#9137dhp). warn, which reports without failing, and off stay
// settable; ESLint's own default is warn, so a project that wants its parity sets it.
func (resolved Resolved) UnusedDisableSeverity() Severity {
	if setting, configured := resolved.Rules[UnusedDisable]; configured {
		return setting.Severity
	}
	return SeverityError
}
