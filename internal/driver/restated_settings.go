package driver

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/core"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/settings/settings_file/typescript_literal"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * A project that turned a rule on before its set did still loads once the set catches up (#mjh873q), and the run says
 * which departures of its settings files depart from nothing, as errors, with a fix that takes each out and its row
 * with it. The settings are the same with and without them, so nothing else of the run changes, and a repository
 * shared by projects on different cohere releases has a form that loads under each: the one without them.
 *
 * They are found in the settings rather than in a program, so they are no rule's: a settings file often sits outside
 * the tsconfig, and no directive turns them off. Like a rule's finding, each is reported by one run. A project's own
 * settings are its run's to report on, and where several projects of a repository share one file, the run
 * settingsReporter names. A nested repository's are the run's that loads them to judge its files.
 *
 * A setting for a rule cohere has retired goes the same way (#6j3ybeq). The project named a rule cohere had, so its
 * settings load without the line, everything else is checked, and the run says the line is there and takes it out.
 */

// restatedSettingsRule is the rule a restated setting is reported under, and restatedRuleId its message id.
const (
	restatedSettingsRule = "settings"
	restatedRuleId       = "restated-rule"
	// retiredRuleId is the message id of a setting for a rule cohere has retired.
	retiredRuleId = "retired-rule"
)

// restatedSettings is one settings file with departures from nothing, or with rules cohere has retired, and its text
// when the run began.
type restatedSettings struct {
	path    string
	text    string
	rules   []settings.RestatedRule
	retired []settings.RetiredRule
}

// restatedSettingsOf is the settings files with restated or retired rules this run reports on, each once, in the order
// they were loaded: the run's own chain's, unless yield leaves those to another project's run, and each nested
// repository's the run loaded. A repository whose files the run all ignores is never loaded.
//
// A run that names paths, which writeScope holds, reports only on a settings file among them. One started inside a
// nested repository, whose lintScope is then not everything, reports only on those of that repository, repositoryRoot.
func restatedSettingsOf(
	lintConfiguration *settings.Configuration,
	yield projectYield,
	writeScope formatScope,
	lintScope formatScope,
	repositoryRoot string,
) ([]restatedSettings, error) {
	inScope := func(path string) bool {
		if !writeScope.Everything {
			return writeScope.includes(filepath.Clean(path))
		}
		return lintScope.Everything || pathWithin(path, repositoryRoot)
	}
	var restated []settings.RestatedRule
	var retired []settings.RetiredRule
	if !yield.RootSettings {
		restated = append(restated, lintConfiguration.Restated...)
		retired = append(retired, lintConfiguration.Retired...)
	}
	for _, nested := range lintConfiguration.Nested() {
		restated = append(restated, nested.Configuration.Restated...)
		retired = append(retired, nested.Configuration.Retired...)
	}
	var files []restatedSettings
	places := map[string]int{}
	placeOf := func(path string) (int, error) {
		place, isPlaced := places[path]
		if isPlaced {
			return place, nil
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return 0, fmt.Errorf("reading the settings in %s that say nothing: %w", path, readError)
		}
		place = len(files)
		places[path] = place
		files = append(files, restatedSettings{path: path, text: string(contents)})
		return place, nil
	}
	// Two chains can hold one file, a library's that the root's settings extend too, so each is taken once.
	for _, one := range restated {
		if !inScope(one.File) {
			continue
		}
		place, readError := placeOf(one.File)
		if readError != nil {
			return nil, readError
		}
		if !slices.Contains(files[place].rules, one) {
			files[place].rules = append(files[place].rules, one)
		}
	}
	for _, one := range retired {
		if !inScope(one.File) {
			continue
		}
		place, readError := placeOf(one.File)
		if readError != nil {
			return nil, readError
		}
		if !slices.Contains(files[place].retired, one) {
			files[place].retired = append(files[place].retired, one)
		}
	}
	return files, nil
}

// current is what the file holds by now, or what it held when the run began where it can't be read.
func (file restatedSettings) current() string {
	contents, readError := os.ReadFile(file.path)
	if readError != nil {
		return file.text
	}
	return string(contents)
}

// repair is the edit that takes every such departure and its row out of the file, and every line that names a retired
// rule, and whether there is one. A rule that goes by another name now stays, since a person's word about it is lost
// with the line. A JSON file has none, since EntryRemovals reads a Cohere.ts alone: taking the last entry out of JSON
// would leave the comma before it, which JSON's other readers refuse. It is measured on what the file holds as it is
// asked, so each round of fixes asks it and one after the round that made it finds nothing to take out.
func (file restatedSettings) repair() (edit.Proposal, bool) {
	// The offsets count from after a byte order mark, as every proposal's do.
	text, _ := rule.CutByteOrderMark(file.current())
	entries := map[string][]string{}
	for _, restated := range file.rules {
		if restated.HasRow {
			entries["rules"] = append(entries["rules"], restated.Name)
		}
		entries["departures"] = append(entries["departures"], restated.Name)
	}
	var retired []string
	for _, one := range file.retired {
		if one.RenamedTo == "" {
			retired = append(retired, one.Name)
		}
	}
	for _, key := range []string{"rules", "reasons", "departures"} {
		entries[key] = append(entries[key], retired...)
	}
	removals := append(typescript_literal.EntryRemovals(text, entries),
		typescript_literal.OverrideRuleRemovals(text, retired)...)
	typescript_literal.SortRemovals(removals)
	var fixes []rule.Fix
	for _, removal := range removals {
		fixes = append(fixes, rule.Fix{Range: core.NewTextRange(removal.Start, removal.End)})
	}
	return edit.Proposal{
		RuleName:   restatedSettingsRule,
		Fixes:      fixes,
		MeasuredOn: edit.DigestOf(text),
	}, len(fixes) > 0
}

// restatedFindings is what is left of the file's restated rules in text, what it holds by now: each at its departure.
// One that text no longer writes was taken out by the run's own fix, unless text is what the run began with, where an
// entry nobody can point at is reported at the file's start.
func (file restatedSettings) restatedFindings(text string) []runFinding {
	var findings []runFinding
	for _, restated := range file.rules {
		line, column, isWritten := settings_file.EntryPosition(file.path, text, "departures", restated.Name)
		if !isWritten {
			if text != file.text {
				continue
			}
			line, column = 1, 1
		}
		findings = append(findings, runFinding{
			Path:      file.path,
			Line:      line,
			Column:    column,
			Severity:  "error",
			Rule:      restatedSettingsRule,
			MessageId: restatedRuleId,
			Message:   restatedMessage(restated),
		})
	}
	return append(findings, file.retiredFindings(text)...)
}

// retiredFindings is a finding at each place text, what the file holds by now, names a rule cohere has retired. As
// for a restated one, a rule nobody can point at in the text the run began with is reported at the file's start.
func (file restatedSettings) retiredFindings(text string) []runFinding {
	var findings []runFinding
	for _, retired := range file.retired {
		positions := settings_file.RuleKeyPositions(file.path, text, retired.Name)
		if len(positions) == 0 && text == file.text {
			positions = []typescript_literal.Position{{Line: 1, Column: 1}}
		}
		for _, position := range positions {
			findings = append(findings, runFinding{
				Path:      file.path,
				Line:      position.Line,
				Column:    position.Column,
				Severity:  "error",
				Rule:      restatedSettingsRule,
				MessageId: retiredRuleId,
				Message:   retiredMessage(retired),
			})
		}
	}
	return findings
}

// retiredMessage says why the rule went, and what to do with the line that names it.
func retiredMessage(retired settings.RetiredRule) string {
	if retired.RenamedTo != "" {
		return fmt.Sprintf("%s is %s now, since %s: name that rule here, or remove this", retired.Name,
			retired.RenamedTo, retired.Why)
	}
	return fmt.Sprintf("cohere no longer has %s, so this says nothing: remove it. It went because %s", retired.Name,
		retired.Why)
}

// restatedMessage says what restated repeats, whose word it repeats, and what to take out.
func restatedMessage(restated settings.RestatedRule) string {
	said := fmt.Sprintf("%s already sets %s this way",
		relativeWhereBelow(filepath.Dir(restated.File), restated.SaidBy), restated.Name)
	if restated.HasRow {
		return said + ", so this departure and its row under rules change nothing: remove both"
	}
	return said + ", so this departure departs from nothing: remove it"
}

// reportRestatedSettings prints a finding for each restated or retired rule the files still hold, once the fix phase
// has written what it writes, counts them in the summary and returns how many there were.
//
// Mutates: invocation each finding is counted in the run's summary
func reportRestatedSettings(invocation *cohereInvocation, out *bufio.Writer, files []restatedSettings) int {
	reported := 0
	for _, file := range files {
		for _, finding := range file.restatedFindings(file.current()) {
			printFinding(invocation, out, finding, fmt.Sprintf("%s:%d:%d - %s [%s/%s]\n",
				finding.Path, finding.Line, finding.Column, finding.Message, finding.Rule, finding.MessageId))
			reported++
		}
	}
	invocation.summary.Findings += reported
	return reported
}

// settingsReporter is the index among projects of the one whose run reports on the repository's own settings file,
// which governs every TypeScript project of one repository: the one at the root, or the first when the root holds none.
// -1 when no TypeScript project runs, since no other run reads the TypeScript settings.
func settingsReporter(projects []discoveredProject) int {
	first := -1
	for index, project := range projects {
		if project.Kind != projectKindTypeScriptProgram {
			continue
		}
		if project.Directory == "." {
			return index
		}
		if first < 0 {
			first = index
		}
	}
	return first
}
