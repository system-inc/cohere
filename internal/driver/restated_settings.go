package driver

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"

	"github.com/microsoft/TypeScript/tsc/shim/core"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/settings/settings_file/typescript_literal"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/settings_file_reader"
)

/*
 * A project that turned a rule on before its set did still loads once the set catches up (#mjh873q), and the run says
 * which rows and departures its settings files no longer need, as errors, with a fix that takes them out. The settings
 * are the same with and without them, so nothing else of the run changes, and a repository shared by projects on
 * different cohere releases has a form that loads under each: the one without them.
 *
 * They are found in the settings rather than in a program, so they are no rule's: a settings file often sits outside
 * the tsconfig, and no directive turns them off. Like a rule's finding, each is reported by one run. A project's own
 * settings are its run's to report on, and where several projects of a repository share one file, the run
 * settingsReporter names. A nested repository's are the run's that judges a file by them.
 */

// restatedSettingsRule is the rule a restated setting is reported under, and restatedRuleId its message id.
const (
	restatedSettingsRule = "settings"
	restatedRuleId       = "restated-rule"
)

// restatedSettings is one settings file with rules its project no longer has to set, and its text when the run began.
type restatedSettings struct {
	path  string
	text  string
	rules []settings.RestatedRule
}

// restatedSettingsOf is the settings files with restated rules this run reports on, each once, in the order they were
// loaded: the run's own chain's, unless yield leaves those to another project's run, and each nested repository's the
// run judges a file by.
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
	// A run that names paths is the only one those paths went to, so it leaves nothing to another.
	if !yield.RootSettings || !writeScope.Everything {
		restated = append(restated, lintConfiguration.Restated...)
	}
	for _, nested := range lintConfiguration.Nested() {
		if !nested.GovernsNoFile {
			restated = append(restated, nested.Configuration.Restated...)
		}
	}
	var files []restatedSettings
	places := map[string]int{}
	taken := map[settings.RestatedRule]bool{}
	for _, one := range restated {
		// Two chains can hold one file, a library's that the root's settings extend too.
		if taken[one] || !inScope(one.File) {
			continue
		}
		taken[one] = true
		place, isPlaced := places[one.File]
		if !isPlaced {
			contents, readError := os.ReadFile(one.File)
			if readError != nil {
				return nil, fmt.Errorf("reading what %s restates: %w", one.File, readError)
			}
			place = len(files)
			places[one.File] = place
			files = append(files, restatedSettings{path: one.File, text: string(contents)})
		}
		files[place].rules = append(files[place].rules, one)
	}
	return files, nil
}

// repair is the edit that takes every restated row and departure out of the file, and whether there is one. A JSON
// file has none: taking its last entry out leaves the comma before it, which JSON's other readers refuse.
func (file restatedSettings) repair() (edit.Proposal, bool) {
	if !settings_file_reader.ReadsAsTypeScript(file.path) {
		return edit.Proposal{}, false
	}
	entries := map[string][]string{}
	for _, restated := range file.rules {
		if restated.HasRow {
			entries["rules"] = append(entries["rules"], restated.Name)
		}
		if restated.HasDeparture {
			entries["departures"] = append(entries["departures"], restated.Name)
		}
	}
	var fixes []rule.Fix
	for _, removal := range typescript_literal.EntryRemovals(file.text, entries) {
		fixes = append(fixes, rule.Fix{Range: core.NewTextRange(removal.Start, removal.End)})
	}
	return edit.Proposal{
		RuleName:   restatedSettingsRule,
		Fixes:      fixes,
		MeasuredOn: edit.DigestOf(file.text),
	}, len(fixes) > 0
}

// findings is what is left of the file's restated rules in text, what it holds by now: each at its departure, or at its
// row when it has none. One that text no longer writes was taken out by the run's own fix, unless text is what the run
// began with, where an entry nobody can point at is reported at the file's start.
func (file restatedSettings) findings(text string) []runFinding {
	var findings []runFinding
	for _, restated := range file.rules {
		key := "rules"
		if restated.HasDeparture {
			key = "departures"
		}
		line, column, isWritten := settings_file.EntryPosition(file.path, text, key, restated.Name)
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
	return findings
}

// restatedMessage says what restated repeats, whose word it repeats, and what to take out.
func restatedMessage(restated settings.RestatedRule) string {
	said := fmt.Sprintf("%s already sets %s this way",
		relativeWhereBelow(filepath.Dir(restated.File), restated.SaidBy), restated.Name)
	switch {
	case restated.HasRow && restated.HasDeparture:
		return said + ", so this departure and its row under rules change nothing: remove both"
	case restated.HasDeparture:
		return said + ", so this departure departs from nothing: remove it"
	default:
		return said + ", so this row changes nothing: remove it"
	}
}

// reportRestatedSettings prints a finding for each restated rule the files still hold, once the fix phase has written
// what it writes, counts them in the summary and returns how many there were.
//
// Mutates: invocation each finding is counted in the run's summary
func reportRestatedSettings(invocation *cohereInvocation, out *bufio.Writer, files []restatedSettings) int {
	reported := 0
	for _, file := range files {
		text := file.text
		// A file that can't be read by now is reported as the run found it.
		if contents, readError := os.ReadFile(file.path); readError == nil {
			text = string(contents)
		}
		for _, finding := range file.findings(text) {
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
