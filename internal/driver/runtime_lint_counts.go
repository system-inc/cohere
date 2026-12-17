package driver

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// lintFileCounts is what the summary says of the files lint judged across every program, which no one walk's coverage
// can say once runtimes lint some of them: the files in scope that lint checked, those that only keep the type check,
// those whose every linting program replayed them, the rules some program ran, the nodes every walk visited, and the
// rules that skipped every file they were offered.
type lintFileCounts struct {
	inScope   int
	typesOnly int
	replayed  int
	rules     int
	nodes     int
	skips     []ruleSkip
}

// lintFileCountsOf counts merged, whose coverage is the base walk's, over scope, the run's files: a file a plain ignore
// matched is in no count, and one an entry keeping the type check matched is types-only, as a single walk counts them
// (writeLintReport). The rules are every rule some walk offered a file, and the nodes are every walk's, the work done,
// since two runtimes may visit one file. Nil when no runtime walked, and the base walk's coverage says them.
func lintFileCountsOf(
	merged mergedLint,
	scope []*ast.SourceFile,
	configuration *settings.Configuration,
) *lintFileCounts {
	if len(merged.lints) == 0 {
		return nil
	}
	counts := &lintFileCounts{nodes: merged.result.Coverage.NodesVisited}
	walks := merged.lints
	if merged.baseShare != nil {
		walks = append(slices.Clone(walks), *merged.baseShare)
	}
	for _, sourceFile := range scope {
		fileName := sourceFile.FileName().AsString()
		if configuration != nil {
			if resolved := configuration.Resolve(fileName); resolved.Ignored {
				if resolved.TypesOnly {
					counts.typesOnly++
				}
				continue
			}
		}
		counts.inScope++
		if merged.result.ReplayedFiles[fileName] {
			counts.replayed++
		}
	}
	offered := map[string]bool{}
	for name, count := range merged.result.Coverage.RulesOffered {
		if count > 0 {
			offered[name] = true
		}
	}
	for _, walked := range walks {
		counts.nodes += walked.result.Coverage.NodesVisited
		for name, count := range walked.result.Coverage.RulesOffered {
			if count > 0 {
				offered[name] = true
			}
		}
	}
	counts.rules = len(offered)
	counts.skips = skipsAcrossPrograms(merged, scope, configuration)
	return counts
}

// skipsAcrossPrograms is each rule that skipped every file lint judged that its settings turn it on for, decided per
// file, since no one walk's coverage says what the programs together were offered: the base walk may have walked no
// file, or every file under the project's own settings when the fix phase's walk is reused, and two runtimes may walk
// one file. A file's notes are those of the program that linted it (mergeLint). A skip is kept by its reason, and for a
// covered skip the check that covers it, when every such file noted it; rulesSkippingEveryFile decides the same of
// one walk from its counts.
func skipsAcrossPrograms(
	merged mergedLint,
	scope []*ast.SourceFile,
	configuration *settings.Configuration,
) []ruleSkip {
	if configuration == nil {
		return nil
	}
	ruleNames := registeredRuleNames()
	enabledByResolution := map[*settings.ResolutionIdentity][]string{}
	enabledFiles := map[string]int{}
	skippedFiles := map[string]map[string]int{}
	for _, sourceFile := range scope {
		fileName := sourceFile.FileName().AsString()
		resolution := configuration.Resolve(fileName)
		if resolution.Ignored {
			continue
		}
		enabled, known := enabledByResolution[resolution.Identity()]
		if !known || resolution.Identity() == nil {
			enabled = nil
			for _, ruleName := range ruleNames {
				if resolution.Enabled(ruleName) {
					enabled = append(enabled, ruleName)
				}
			}
			enabledByResolution[resolution.Identity()] = enabled
		}
		for _, ruleName := range enabled {
			enabledFiles[ruleName]++
			for key := range merged.result.Notes[fileName][ruleName] {
				if strings.HasPrefix(key, rule.SkippedNotePrefix) ||
					strings.HasPrefix(key, rule.CoveredSkipNotePrefix) {
					if skippedFiles[ruleName] == nil {
						skippedFiles[ruleName] = map[string]int{}
					}
					skippedFiles[ruleName][key]++
				}
			}
		}
	}
	// Each key counted as many times as files noted it, against the files the rule was on for, as the walk's own
	// decision counts a key against the files it offered.
	notes := map[string]map[string]int{}
	offered := map[string]int{}
	for ruleName, keys := range skippedFiles {
		notes[ruleName] = keys
		offered[ruleName] = enabledFiles[ruleName]
	}
	return rulesSkippingEveryFile(notes, offered)
}
