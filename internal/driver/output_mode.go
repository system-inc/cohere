package driver

import (
	"bufio"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// How a run prints. The default is the human view: the files cohere rewrote, the findings, and one
// footer line. `--verbose` is everything a run printed before the footer existed, then the footer.
// `--json` is newline-delimited JSON for a program to read. The three read the same runSummary.
type outputMode int

const (
	outputHuman outputMode = iota
	outputVerbose
	outputJson
)

// outputSettings is the run's choice of view, set once from the flags and the project's settings.
type outputSettings struct {
	Mode outputMode
	// Phases puts where the time went first inside the footer's parentheses.
	Phases bool
	// Style colors the human view on a terminal.
	Style textStyle
}

// accountOutput is where a line that accounts for the run goes: the phase lines, the coverage block, the
// scopes and notes. Under `--verbose` that is out; in the human view and under `--json` it is nowhere,
// since the footer says what a reader needs and `--json` prints nothing a program did not ask for.
func accountOutput(invocation *cohereInvocation, out *bufio.Writer) *bufio.Writer {
	if invocation.output.Mode == outputVerbose {
		return out
	}
	return discardedOutput()
}

// showWarning delivers a warning or note just written to the run's streams.errors where it happened, among the
// findings, as it landed when stderr was written straight to the terminal: stdout first, so nothing said before the
// warning on stdout is left behind it, then stderr. Main goroutine only, as the streams are.
func showWarning(invocation *cohereInvocation) {
	streams.Show(invocation.streams.output)
	streams.Show(invocation.streams.errors)
}

// discardedOutput is a stream for a line no one reads, a stream rather than io.Discard so that every print through
// accountOutput writes to a *bufio.Writer (see package streams). A fresh one each time rather than one shared,
// because io.Discard was safe from any goroutine and a shared buffer is not, and the printers' tests render in
// parallel. Its buffer is small, since nothing it holds is ever read.
func discardedOutput() *bufio.Writer {
	return bufio.NewWriterSize(io.Discard, 16)
}

// printFinding prints one finding in the view the run asked for: as it always printed under `--verbose`,
// as `path:line:col severity rule message` in the human view, as a line of JSON under `--json`. Each is shown
// as it is printed, since what follows a finding is often seconds of work, and a person watches them arrive.
func printFinding(invocation *cohereInvocation, out *bufio.Writer, finding runFinding, verboseLine string) {
	printFindingOffering(invocation, out, finding, nil, verboseLine)
}

// printFindingOffering is printFinding for a finding whose rule may offer suggestions, which the text views print on
// lines of their own under it (suggestionLines) and `--json` holds in the finding's line.
//
// Mutates: invocation the run remembers the suggestions it printed
func printFindingOffering(
	invocation *cohereInvocation,
	out *bufio.Writer,
	finding runFinding,
	suggestions []findingSuggestion,
	verboseLine string,
) {
	invocation.open.add(invocation.workingDirectory, invocation.streams.printedPath(finding.Path))
	switch invocation.output.Mode {
	case outputVerbose:
		fmt.Fprint(out, verboseLine)
	case outputJson:
		writeJsonLine(invocation, out, findingAsJson(finding, suggestions))
	default:
		fmt.Fprintln(out, findingLine(finding, invocation.output.Style))
	}
	if invocation.output.Mode != outputJson {
		for _, line := range suggestionLines(invocation, finding, suggestions) {
			fmt.Fprintln(out, line)
		}
	}
	streams.Show(out)
}

// compilerFinding is a type error as a runFinding: its rule is its TypeScript code, and runtimes the runtimes whose
// programs found it, none for the project's own program.
func compilerFinding(diagnostic *ast.Diagnostic, runtimes []string) runFinding {
	finding := runFinding{
		Severity: "error",
		Rule:     fmt.Sprintf("TS%d", diagnostic.Code()),
		Message:  singleLineDescription(diagnosticMessage(diagnostic)),
		Runtimes: runtimeNamesOf(runtimes),
	}
	if sourceFile := diagnostic.File(); sourceFile != nil {
		line, character := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile, diagnostic.Loc().Pos())
		finding.Path, finding.Line, finding.Column = sourceFile.FileName().AsString(), line+1, character+1
	}
	return finding
}

// ruleFinding is a rule's diagnostic as a runFinding, with the severity the settings give the rule for
// its file. Unnamed rules report as errors, and so does the unused-disable linter diagnostic by default.
func ruleFinding(diagnostic rule.Diagnostic, lintConfiguration *settings.Configuration) runFinding {
	finding := runFinding{
		Severity:  "error",
		Rule:      diagnostic.RuleName,
		MessageId: diagnostic.Message.Id,
		Message:   singleLineDescription(diagnostic.Message.Description),
	}
	if diagnostic.RuleName == settings.UnusedDisable {
		path, _, _ := diagnostic.Location()
		finding.Severity = unusedDisableSeverity(lintConfiguration, path).String()
	}
	if sourceFile := diagnostic.SourceFile; sourceFile != nil {
		finding.Path, finding.Line, finding.Column = diagnostic.Location()
		if lintConfiguration != nil {
			if setting, named := lintConfiguration.Resolve(
				sourceFile.FileName().AsString(),
			).Rules[diagnostic.RuleName]; named &&
				setting.Severity == settings.SeverityWarn {
				finding.Severity = "warn"
			}
		}
	}
	return finding
}

// writeRunEnd ends the run's output with what the view calls for: under `--verbose` the phase line and its
// account, then the footer; in the human view the footer; under `--json` the summary line. The footer is
// written as describing this invocation, since its time is this run's, so the run cache never replays it
// as recorded; a replay renders its own from the stored summary.
//
// Mutates: invocation the run's open report learns here whether the run checked everything
func writeRunEnd(invocation *cohereInvocation, report *pipelineReport, out *bufio.Writer) {
	nameFixCrashes(invocation, report, out)
	summary := invocation.summary
	summary.Phases = report.records
	summary.Graph = report.graph
	if !report.processStart.IsZero() {
		summary.Total = time.Since(report.processStart)
	}
	summary.Cache.Off = report.cacheOff
	if report.cacheOff {
		summary.Cache.OffReason = invocation.cachesOffReason
	}
	// A run whose command line the run cache never records says which argument keeps it off, as a run that missed says
	// why: under `--verbose` and in `--json` (#1rckjwz). One with every cache off says that instead.
	if invocation.runCache == nil && !report.cacheOff {
		summary.Cache.MissReason = invocation.runCacheRefused
	}
	if session := invocation.runCache; session != nil {
		summary.Cache.MissReason = session.missed
	}
	if caches := invocation.baseCaches(); caches != nil && (caches.findings != nil || caches.findingsMissed != "") {
		summary.Cache.FindingsMissReason = caches.findingsMissed
		if summary.Cache.FindingsMissReason == "" {
			summary.Cache.FindingsMissReason = caches.findings.Misses()
		}
	}
	// Decided here, once the phases are known, and kept: a replay prints this count rather than judging the
	// skips again against phases it did not run.
	summary.Gaps.RulesSkippingEverything = summary.uncoveredSkips()
	summary.Gaps.ModifiedBuild = invocation.provenance.SourceTreeModified || report.contractSourceTreeModified
	// The phase line's sentence points at notes only --verbose prints, so the footer says the gap itself:
	// each path that finds one sets Gaps with its count. A gap nothing counted still shows, saying where
	// to look, so no run falls short in silence.
	if report.incompleteBeyondPhases != "" && summary.Gaps.Unread == "" && summary.Gaps.CrashedFiles == 0 &&
		len(summary.Gaps.NotJudged) == 0 && len(summary.Gaps.NotWritten) == 0 &&
		len(summary.Gaps.FindingsUnaccounted) == 0 &&
		!summary.Gaps.NoFindingsAccount {
		summary.Gaps.Unread = "the run fell short of checking everything; --verbose says where"
	}
	if report.filesInScope > 0 && report.filesInScope < report.filesInProgram {
		summary.Gaps.ProgramFiles = report.filesInProgram
	}
	// Recorded, since the key covers the paths and the settings that decide it, so a replay names it too.
	summary.Gaps.FolderCheckSkipped = invocation.folderCheckSkipped
	summary.Gaps.TestSupportFilesNotJudged = invocation.testSupportFilesNotJudged
	summary.Gaps.UntracedWorkers = invocation.untracedWorkers
	summary.KnownBuilds = invocation.knownBuilds
	// In a repository with several projects each is its own run, told its path, the root's as ".".
	if label := invocation.environmentValue(projectLabelVariable); label != "" {
		summary.Label = label
	}
	if invocation.open != nil {
		invocation.open.Checked = summary.Gaps.CrashedFiles == 0 && summary.Gaps.RuleCrashes == 0 &&
			len(summary.Gaps.NotJudged) == 0 && !summary.Gaps.NothingToCheck && summary.Gaps.Unread == ""
	}
	if invocation.open != nil && len(summary.Gaps.RulesStopped) > 0 {
		invocation.open.Checked = false
	}
	recordRunSummary(invocation, summary)
	// After the record, since it is what this invocation's discovery found and not part of the run: discovery's
	// ignores and their counts would otherwise be said, or left out, by every replay, and so would an ignore
	// that matched nothing (see ignore_account.go).
	summary.IgnorePatterns = invocation.discoveredIgnores
	summary.GoModulesIgnored = invocation.discoveredGoModulesIgnored
	summary.Findings += unusedIgnoreCount(invocation.discoveredIgnores)
	summary.ProgramBuilds = builtPrograms(invocation)
	// After the record too: which other runs held the cache is this invocation's to say.
	summary.Cache = summary.Cache.withRuns(invocation)

	// Discovery's ignores come after everything a recording keeps, just before the footer, which is where a
	// replay says them too: after the recorded report (see replayRunCache).
	switch invocation.output.Mode {
	case outputVerbose:
		report.Write(out)
		if line := summary.Cache.missLine(); line != "" {
			printInvocation(invocation, out, "%s\n", line)
		}
		writeDiscoveredIgnores(invocation, out)
		// The footer marks the gap in a word; the account says it whole.
		if summary.Gaps.TestSupportFilesNotJudged != "" {
			printInvocation(invocation, out, "%s\n", summary.Gaps.TestSupportFilesNotJudged)
		}
		printInvocation(invocation, out, "%s\n",
			footer(summary, invocation.output.Style, footerOptions{Phases: invocation.output.Phases, Verbose: true}))
	case outputJson:
		writeDiscoveredIgnores(invocation, out)
		printInvocation(
			invocation,
			out,
			"%s",
			programBuildLines(invocation, summary.ProgramBuilds)+summaryJsonLine(invocation, summaryAsJson(summary)),
		)
	default:
		writeDiscoveredIgnores(invocation, out)
		// One of several projects hands its summary to the root's one line instead (combined_footer.go).
		if !handSummaryToRoot(invocation, summary) {
			printInvocation(invocation, out, "%s\n",
				footer(summary, invocation.output.Style, footerOptions{Phases: invocation.output.Phases}))
		}
	}
}

// changedFilesFrom is the fix pass's account of what it rewrote, as the summary keeps it: each path
// relative to the project root, whether fixes landed, whether the formatter changed it, and the fixes by
// rule. The child names the formatter among a file's changers as "format".
func changedFilesFrom(files []edit.ChangedFile, root string) []changedFile {
	changed := make([]changedFile, 0, len(files))
	for _, file := range files {
		path := file.FileName
		if relative, relativePathError := filepath.Rel(
			root,
			file.FileName,
		); relativePathError == nil && !strings.HasPrefix(relative, "..") {
			path = relative
		}
		entry := changedFile{Path: path, FixedBy: file.FixesByRule}
		for _, changer := range file.Changers {
			if changer == "format" {
				entry.Formatted = true
			} else {
				entry.Fixed = true
			}
		}
		changed = append(changed, entry)
	}
	return changed
}

// printChangedFiles lists the files the fix phase rewrote, above the findings, in the human view, and as
// lines of JSON under `--json`. `--verbose` has the fix phase's own line for it instead.
func printChangedFiles(invocation *cohereInvocation, out *bufio.Writer, changed []changedFile) {
	switch invocation.output.Mode {
	case outputJson:
		for _, line := range changedFilesAsJson(changed) {
			writeJsonLine(invocation, out, line)
		}
	case outputHuman:
		for _, line := range changedFileLines(changed, invocation.output.Style) {
			fmt.Fprintln(out, line)
		}
	}
}

// unusedDisableSeverity is shared by rendering and check-only fixes, including nil-config harnesses.
func unusedDisableSeverity(lintConfiguration *settings.Configuration, path string) settings.Severity {
	resolved := settings.Resolved{}
	if lintConfiguration != nil {
		resolved = lintConfiguration.Resolve(path)
	}
	return resolved.UnusedDisableSeverity()
}

func lintWarningCount(diagnostics []rule.Diagnostic, lintConfiguration *settings.Configuration) int {
	warnings := 0
	for _, diagnostic := range diagnostics {
		if ruleFinding(diagnostic, lintConfiguration).Severity == "warn" {
			warnings++
		}
	}
	return warnings
}
