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

	// weakest is each rule's weakest severity by name (weakestOf), filled as rules ask.
	weakestMutex sync.Mutex
	weakest      map[string]weakestSeverity
}

// lintedResolution is one distinct resolution of the files the program lints, with the first of its files in path
// order, relative to the project root.
type lintedResolution struct {
	file       string
	path       string
	resolution settings.Resolved
}

// weakestSeverity is the weakest severity one rule has over the files the program lints, off the weakest of all, and
// where it has it, which is empty when that is an error, and so the rule is one everywhere.
type weakestSeverity struct {
	severity settings.Severity
	where    rule.RuleWeakened
}

// RuleSettingsFor is the rule.RuleSettings a rule is handed for a file the configuration resolved as resolution.
//
// RuleOnFor answers from resolution, the file's own settings with its overrides applied, and never from the rules
// the walk selected: a rule run only to measure Adamic readiness is selected while the configuration has it off.
// RuleLessSevereSomewhere reads the asking rule's severity from it too, and the other rule's from the resolution of
// every file the program lints (lintedResolutions). With no configuration loaded each reads every rule as off, since
// nothing has said any rule is on.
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
// to one file answers RuleLessSevereSomewhere as a whole run does, and in path order, so the file it names is the same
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

// weakestOf is the weakest severity ruleName has over the files the program lints, off the weakest of all, with the
// first file in path order that has it and the override whose setting is in force there when one is
// (settings.Configuration.OverrideDeciding). The configuration must be loaded.
func (graph *Graph) weakestOf(ruleName string) weakestSeverity {
	if graph.RuleSettingsFrom != nil {
		return graph.RuleSettingsFrom.weakestOf(ruleName)
	}
	graph.ruleSettings.weakestMutex.Lock()
	defer graph.ruleSettings.weakestMutex.Unlock()
	if answer, answered := graph.ruleSettings.weakest[ruleName]; answered {
		return answer
	}
	answer := weakestSeverity{severity: settings.SeverityError}
	var weakest lintedResolution
	for _, linted := range graph.lintedResolutions() {
		if severity := severityIn(linted.resolution, ruleName); severity < answer.severity {
			answer.severity, weakest = severity, linted
		}
		if answer.severity == settings.SeverityOff {
			break
		}
	}
	if answer.severity < settings.SeverityError {
		answer.where = rule.RuleWeakened{Warns: answer.severity != settings.SeverityOff, File: weakest.file}
		if override := graph.LintConfiguration.OverrideDeciding(weakest.path, ruleName); override != nil {
			answer.where.OverrideFiles = override.Files
			answer.where.OverrideIn = graph.rootRelative(override.File)
		} else if weakest.resolution.SettingsFile != "" {
			answer.where.SettingsIn = graph.rootRelative(weakest.resolution.SettingsFile)
		}
	}
	if graph.ruleSettings.weakest == nil {
		graph.ruleSettings.weakest = map[string]weakestSeverity{}
	}
	graph.ruleSettings.weakest[ruleName] = answer
	return answer
}

// severityIn is the severity a resolution gives ruleName, off when it never names the rule.
func severityIn(resolution settings.Resolved, ruleName string) settings.Severity {
	status, setting := resolution.StatusOf(ruleName)
	if status != settings.StatusEnabled {
		return settings.SeverityOff
	}
	return setting.Severity
}

// rootRelative is path relative to the configuration's root, slash-separated, or path as it is when it has none.
func (graph *Graph) rootRelative(path string) string {
	relative, relativeError := filepath.Rel(graph.LintConfiguration.Root, path)
	if relativeError != nil {
		return path
	}
	return filepath.ToSlash(relative)
}

// RulesWeakenedSomewhere is the registered rules that are off or only warn for some file the program lints, where a
// finding may rest on it, sorted, each with everything RuleLessSevereSomewhere's answer says of where, as `name
// severity file overrideIn patterns settingsIn`, each part quoted (ruleWeakenedLine). A rule another may ask about
// (askedAbout) with no line is an error everywhere, so the lines hold each one's weakest severity whole.
//
// It is what the findings cache's key holds of RuleLessSevereSomewhere, since a file added or removed can change a
// guard's weakest severity, or the first file that has it, which a finding may name, while no settings file and no
// asked file's bytes change. The words of where are here too, the override's file and patterns and the nested
// repository's settings file (rule.RuleWeakened.Where): a withdrawn trust's finding names them, and they may come from
// a repository other than the finding's own, whose settings no entry's own fingerprint holds (#r1wsj43). Nil with no
// configuration loaded, when every rule reads as off whatever the key holds.
//
// A rule nobody asks about has a line only where an override or a nested repository's settings turn it off, which
// keeps the key wider than any answer needs. Its warnings have none, or any warning raised to an error would judge
// every file again (#pkjhz78). Nor has it one where the run's own top level turns it off or never names it: that is
// most of a project's rules for its first file, so a file sorting before it would move a line for each and judge the
// whole project again (#p607bhs).
func (graph *Graph) RulesWeakenedSomewhere() []string {
	if graph.LintConfiguration == nil {
		return nil
	}
	asked := graph.askedAbout()
	weakened := []string{}
	for _, name := range graph.RegisteredRuleNames {
		weakest := graph.weakestOf(name)
		if weakest.severity == settings.SeverityError {
			continue
		}
		isOffBelowTheTop := weakest.severity == settings.SeverityOff &&
			(len(weakest.where.OverrideFiles) > 0 || weakest.where.SettingsIn != "")
		if asked(name) || isOffBelowTheTop {
			weakened = append(weakened, ruleWeakenedLine(name, weakest.where))
		}
	}
	sort.Strings(weakened)
	return weakened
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

// ruleWeakenedLine is one rule's line of RulesWeakenedSomewhere: the rule's name, off or a warning, the file, the
// override's file, its patterns and the nested settings file, each quoted, so no pattern holding a comma or a tab reads
// as two, and no two answers share a line.
func ruleWeakenedLine(name string, where rule.RuleWeakened) string {
	severity := settings.SeverityOff
	if where.Warns {
		severity = settings.SeverityWarn
	}
	patterns := make([]string, 0, len(where.OverrideFiles))
	for _, pattern := range where.OverrideFiles {
		patterns = append(patterns, strconv.Quote(pattern))
	}
	return strings.Join([]string{
		strconv.Quote(name),
		strconv.Quote(severity.String()),
		strconv.Quote(where.File),
		strconv.Quote(where.OverrideIn),
		"[" + strings.Join(patterns, ",") + "]",
		strconv.Quote(where.SettingsIn),
	}, "\t")
}

// WithdrawnTrust is a rule whose verdict trusts another rule, its guard, to be as severe as itself in every file the
// program lints (rule.Traits.Guards), and where the settings weaken that guard, which withdraws the trust in every file
// the rule is more severe in.
type WithdrawnTrust struct {
	Rule     string
	Guard    string
	Weakened rule.RuleWeakened
}

// WithdrawnTrusts is every trust withdrawn among rules: each guard of each rule the settings turn on for some linted
// file, where some linted file has that guard off, or only warns with it while another has the rule at an error, sorted
// by rule and then in the order the rule names its guards. `--verbose` lists them, so a count that grew after an
// override for one file reads as the trust it withdrew (#pcdwwnr). None with no configuration loaded, when no rule is
// on anywhere to trust anything.
func (graph *Graph) WithdrawnTrusts(rules []rule.Entry) []WithdrawnTrust {
	if graph.LintConfiguration == nil {
		return nil
	}
	var withdrawn []WithdrawnTrust
	for _, subject := range rules {
		if len(subject.Guards) == 0 {
			continue
		}
		strongest := graph.strongestOf(subject.Name)
		if strongest == settings.SeverityOff {
			continue
		}
		for _, guard := range subject.Guards {
			if weakest := graph.weakestOf(guard); weakest.severity < strongest {
				withdrawn = append(withdrawn, WithdrawnTrust{Rule: subject.Name, Guard: guard, Weakened: weakest.where})
			}
		}
	}
	sort.SliceStable(withdrawn, func(first, second int) bool { return withdrawn[first].Rule < withdrawn[second].Rule })
	return withdrawn
}

// strongestOf is the most severe any file the program lints has ruleName. The configuration must be loaded.
func (graph *Graph) strongestOf(ruleName string) settings.Severity {
	strongest := settings.SeverityOff
	for _, linted := range graph.lintedResolutions() {
		strongest = max(strongest, severityIn(linted.resolution, ruleName))
	}
	return strongest
}
