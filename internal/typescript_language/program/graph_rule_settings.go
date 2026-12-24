package program

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// ruleSettingsMemo is what the answers RuleSettingsFor hands a rule read once per graph, on the first ask: the
// registry's names as a set, and the distinct resolutions of the files the program lints. The configuration and the
// registry are the graph's when the first question is asked, which is after the command has set both.
type ruleSettingsMemo struct {
	registeredOnce sync.Once
	registered     map[string]bool

	lintedOnce sync.Once
	linted     []lintedResolution

	// offSomewhere is RuleOffSomewhere's answer by rule name, filled as rules ask.
	offSomewhereMutex sync.Mutex
	offSomewhere      map[string]ruleOffAnswer
}

// lintedResolution is one distinct resolution of the files the program lints, with the first of its files in path
// order, relative to the project root.
type lintedResolution struct {
	file       string
	path       string
	resolution settings.Resolved
}

// ruleOffAnswer is RuleOffSomewhere's answer for one rule: where it is off, and whether it is off anywhere.
type ruleOffAnswer struct {
	where rule.RuleOff
	off   bool
}

// RuleSettingsFor is the rule.RuleSettings a rule is handed for a file the configuration resolved as resolution.
//
// RuleOnFor answers from resolution, the file's own settings with its overrides applied, and never from the rules
// the walk selected: a rule run only to measure Adamic readiness is selected while the configuration has it off.
// RuleOffSomewhere, and RuleOnEverywhere through it, answers from the resolution of every file the program lints
// (lintedResolutions). With no configuration loaded both read every rule as off, since nothing has said any rule is
// on.
func (graph *Graph) RuleSettingsFor(resolution settings.Resolved) rule.RuleSettings {
	return fileRuleSettings{graph: graph, resolution: resolution}
}

// registersRule reports whether the registry holds ruleName, so a question about it can be answered. A name it does
// not hold reads as off, and panics under a test binary, where the walk names the panic as the asking rule's crash: a
// misspelled guard must fail the asking rule's fixtures, not read as a guard that is never on. With no registry,
// as a test that did not set one has, every name is answered from the configuration alone, as the walk's check of
// directive names is off then too.
func (graph *Graph) registersRule(question string, ruleName string) bool {
	if graph.RegisteredRuleNames == nil {
		return true
	}
	graph.ruleSettings.registeredOnce.Do(func() {
		graph.ruleSettings.registered = make(map[string]bool, len(graph.RegisteredRuleNames))
		for _, name := range graph.RegisteredRuleNames {
			graph.ruleSettings.registered[name] = true
		}
	})
	if graph.ruleSettings.registered[ruleName] {
		return true
	}
	if testing.Testing() {
		// Invariant: a rule asks only about rules the registry holds, so a name it does not hold is a misspelling, and
		// under a test binary the walk names this panic as the asking rule's crash, which fails its fixtures.
		panic(fmt.Sprintf("%s asked about %q, which is not a registered rule", question, ruleName))
	}
	return false
}

// lintedResolutions is the resolution of every file the program lints, one for each distinct resolution, in path
// order: each of ProjectFiles that no ignore pattern excludes, sorted by its path relative to the project root, with
// a resolution kept at the first file that has it. The whole program's, never the files a run walks, so a run scoped
// to one file answers RuleOffSomewhere as a whole run does, and in path order, so the file it names is the same
// whichever order the compiler lists the program in.
func (graph *Graph) lintedResolutions() []lintedResolution {
	if graph.RuleSettingsFrom != nil {
		return graph.RuleSettingsFrom.lintedResolutions()
	}
	graph.ruleSettings.lintedOnce.Do(func() {
		graph.resolveProjectFiles()
		files := make([]lintedResolution, 0, len(graph.ProjectFiles()))
		for _, sourceFile := range graph.ProjectFiles() {
			path := sourceFile.FileName().AsString()
			relative := path
			if rooted, relativeError := filepath.Rel(graph.LintConfiguration.Root, path); relativeError == nil {
				relative = filepath.ToSlash(rooted)
			}
			files = append(files, lintedResolution{file: relative, path: path})
		}
		sort.Slice(files, func(first, second int) bool { return files[first].file < files[second].file })
		seen := map[*settings.ResolutionIdentity]bool{}
		for _, file := range files {
			resolution := graph.LintConfiguration.Resolve(file.path)
			if resolution.Ignored {
				continue
			}
			// A resolution with no identity is unique, so it is kept whatever came before it.
			if identity := resolution.Identity(); identity != nil {
				if seen[identity] {
					continue
				}
				seen[identity] = true
			}
			file.resolution = resolution
			graph.ruleSettings.linted = append(graph.ruleSettings.linted, file)
		}
	})
	return graph.ruleSettings.linted
}

// resolveProjectFiles resolves the settings of every project file on every core, so the pass over the files that asked,
// and each one after it, reads answers the configuration keeps (settings.Configuration.Resolve).
func (graph *Graph) resolveProjectFiles() {
	files := graph.ProjectFiles()
	workers := graph.Workers()
	var waitGroup sync.WaitGroup
	for worker := range workers {
		waitGroup.Go(func() {
			for index := worker; index < len(files); index += workers {
				graph.LintConfiguration.Resolve(files[index].FileName().AsString())
			}
		})
	}
	waitGroup.Wait()
}

// ruleOffSomewhere is where ruleName is off for a file the program lints: the first such file in path order, with
// the override whose setting is in force there when one is (settings.Configuration.OverrideDeciding). The
// configuration must be loaded.
func (graph *Graph) ruleOffSomewhere(ruleName string) (rule.RuleOff, bool) {
	if graph.RuleSettingsFrom != nil {
		return graph.RuleSettingsFrom.ruleOffSomewhere(ruleName)
	}
	graph.ruleSettings.offSomewhereMutex.Lock()
	defer graph.ruleSettings.offSomewhereMutex.Unlock()
	if answer, answered := graph.ruleSettings.offSomewhere[ruleName]; answered {
		return answer.where, answer.off
	}
	answer := ruleOffAnswer{}
	for _, linted := range graph.lintedResolutions() {
		if linted.resolution.Enabled(ruleName) {
			continue
		}
		answer = ruleOffAnswer{where: graph.whereSet(linted, ruleName), off: true}
		break
	}
	if graph.ruleSettings.offSomewhere == nil {
		graph.ruleSettings.offSomewhere = map[string]ruleOffAnswer{}
	}
	graph.ruleSettings.offSomewhere[ruleName] = answer
	return answer.where, answer.off
}

// rootRelative is path relative to the configuration's root, slash-separated, or path as it is when it has none.
func (graph *Graph) rootRelative(path string) string {
	relative, relativeError := filepath.Rel(graph.LintConfiguration.Root, path)
	if relativeError != nil {
		return path
	}
	return filepath.ToSlash(relative)
}

// RulesOffSomewhere is the registered rules that some file the program lints has off and a finding may rest on, sorted,
// each with everything RuleOffSomewhere's answer says of where, as `name file overrideIn patterns settingsIn`, each
// part quoted (ruleOffSomewhereLine). It is what the findings cache's key holds of RuleOffSomewhere, since a file added
// or removed can change which rules are off somewhere, or the first file one is off for, which a finding may name,
// while no settings file and no asked file's bytes change. The words of where it is off are here too, the override's
// file and patterns and the nested repository's settings file (rule.RuleOff.Where): a withdrawn trust's finding names
// them, and they may come from a repository other than the finding's own, whose settings no entry's own fingerprint
// holds (#r1wsj43). Nil with no configuration loaded, when RuleOffSomewhere answers off for every rule whatever the
// key holds.
//
// Every rule another may ask about (askedAbout) that is off somewhere is here. One nobody asks about is here only
// where an override or a nested repository's settings decide the first file it is off for, which keeps the key wider
// than any answer needs. The rest, off at the run's own top level or never named, say nothing a finding could hold:
// most of a project's rules are off for its first file, so a file sorting before it would move a line for each and
// judge the whole project again (#p607bhs).
func (graph *Graph) RulesOffSomewhere() []string {
	if graph.LintConfiguration == nil {
		return nil
	}
	asked := graph.askedAbout()
	off := []string{}
	for _, name := range graph.RegisteredRuleNames {
		where, isOff := graph.ruleOffSomewhere(name)
		if isOff && (asked(name) || len(where.OverrideFiles) > 0 || where.SettingsIn != "") {
			off = append(off, ruleOffSomewhereLine(name, where))
		}
	}
	sort.Strings(off)
	return off
}

// askedAbout is whether a rule that may run in this program may ask about the rule named: one it names among its Guards
// (RegisteredGuards). A rule may run where some key of the settings names it, at any severity and whichever files the
// key reaches, or where the run measures it for readiness, which runs a rule the settings leave off. Read from the
// settings and never from the files, so the answer holds for a runtime's program, whose files the base may not have.
// With no RegisteredGuards any rule may be asked about.
func (graph *Graph) askedAbout() func(ruleName string) bool {
	if graph.RegisteredGuards == nil {
		return func(string) bool { return true }
	}
	keys := graph.LintConfiguration.RuleKeys()
	asked := map[string]bool{}
	for asker, guards := range graph.RegisteredGuards {
		named := slices.ContainsFunc(keys, func(key string) bool { return settings.KeyReachesRule(key, asker) })
		if !named && !graph.Readiness.Measures(asker) {
			continue
		}
		for _, guard := range guards {
			asked[guard] = true
		}
	}
	return func(ruleName string) bool { return asked[ruleName] }
}

// ruleOffSomewhereLine is one rule's line of RulesOffSomewhere: the rule's name, the file, the override's file, its
// patterns and the nested settings file, each quoted, so no pattern holding a comma or a tab reads as two, and no two
// answers share a line.
func ruleOffSomewhereLine(name string, where rule.RuleOff) string {
	patterns := make([]string, 0, len(where.OverrideFiles))
	for _, pattern := range where.OverrideFiles {
		patterns = append(patterns, strconv.Quote(pattern))
	}
	return strings.Join([]string{
		strconv.Quote(name),
		strconv.Quote(where.File),
		strconv.Quote(where.OverrideIn),
		"[" + strings.Join(patterns, ",") + "]",
		strconv.Quote(where.SettingsIn),
	}, "\t")
}

// whereSet is a linted file and the settings that give ruleName its severity there: the override in force when one is
// (settings.Configuration.OverrideDeciding), and otherwise the top level, a nested repository's named.
func (graph *Graph) whereSet(linted lintedResolution, ruleName string) rule.RuleOff {
	where := rule.RuleOff{File: linted.file}
	if override := graph.LintConfiguration.OverrideDeciding(linted.path, ruleName); override != nil {
		where.OverrideFiles = override.Files
		where.OverrideIn = graph.rootRelative(override.File)
	} else if linted.resolution.SettingsFile != "" {
		where.SettingsIn = graph.rootRelative(linted.resolution.SettingsFile)
	}
	return where
}

// WithdrawnTrust is a rule whose verdict trusts another rule, its guard (rule.Traits.Guards), and where the settings
// withdraw that trust: in every file where Off turns the guard off, and where Warns is set only in files such as Off,
// where the guard warns beside an error of the rule's (#pkjhz78).
type WithdrawnTrust struct {
	Rule  string
	Guard string
	Off   rule.RuleOff
	Warns bool
}

// WithdrawnTrusts is every trust withdrawn among rules: each guard of each rule the settings turn on for some linted
// file, where some linted file has that guard off, or else less severe than the rule is in the same file, sorted by
// rule and then in the order the rule names its guards. `--verbose` lists them, so a count that grew after an override
// for one file reads as the trust it withdrew (#pcdwwnr). None with no configuration loaded, when no rule is on
// anywhere to trust anything.
func (graph *Graph) WithdrawnTrusts(rules []rule.Entry) []WithdrawnTrust {
	if graph.LintConfiguration == nil {
		return nil
	}
	var withdrawn []WithdrawnTrust
	for _, subject := range rules {
		if len(subject.Guards) == 0 || !graph.ruleOnSomewhere(subject.Name) {
			continue
		}
		for _, guard := range subject.Guards {
			if off, isOff := graph.ruleOffSomewhere(guard); isOff {
				withdrawn = append(withdrawn, WithdrawnTrust{Rule: subject.Name, Guard: guard, Off: off})
			} else if warned, isLess := graph.lessSevereSomewhere(guard, subject.Name); isLess {
				withdrawn = append(withdrawn,
					WithdrawnTrust{Rule: subject.Name, Guard: guard, Off: warned, Warns: true})
			}
		}
	}
	sort.SliceStable(withdrawn, func(first, second int) bool { return withdrawn[first].Rule < withdrawn[second].Rule })
	return withdrawn
}

// lessSevereSomewhere is the first linted file in path order that has guard on and less severe than ruleName is in that
// same file, and the settings that make it so. The configuration must be loaded.
func (graph *Graph) lessSevereSomewhere(guard string, ruleName string) (rule.RuleOff, bool) {
	for _, linted := range graph.lintedResolutions() {
		status, setting := linted.resolution.StatusOf(guard)
		ruleStatus, ruleSetting := linted.resolution.StatusOf(ruleName)
		if status == settings.StatusEnabled && ruleStatus == settings.StatusEnabled &&
			setting.Severity < ruleSetting.Severity {
			return graph.whereSet(linted, guard), true
		}
	}
	return rule.RuleOff{}, false
}

// ruleOnSomewhere reports whether some file the program lints has ruleName on. The configuration must be loaded.
func (graph *Graph) ruleOnSomewhere(ruleName string) bool {
	for _, linted := range graph.lintedResolutions() {
		if linted.resolution.Enabled(ruleName) {
			return true
		}
	}
	return false
}
