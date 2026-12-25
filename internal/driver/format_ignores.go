package driver

import (
	"bufio"
	"fmt"
	"slices"
	"sort"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/format/native"
)

// The format phase's own findings about format-ignore directives (#ft27ahs): a directive with no reason, and a
// directive over a node the formatter prints the same without it. They are the formatter's to find, since only a
// printer can say what a node prints as, so they come from the format transform, in every language the formatter
// handles, and are reported where the fix phase reports, counted as findings and in the summary's own count.
//
// A file with one is never on record as formatted (formatRecord.observe), so the next run formats it again and finds
// it again, and a run that replays the whole run replays its finding lines with the rest. A run that writes takes a
// directive over a formatted node out as it formats, which leaves the file as the printer prints it: the node was
// printing the same already.

// ignoreJudge is a formatter that judges format-ignore directives: native.Resolving is one. A formatter that is not
// finds none, so a test's fake formatter reports what it always did.
type ignoreJudge interface {
	IgnoreFindings(fileName string, text string) ([]native.IgnoreFinding, error)
	WithoutDeadIgnores(fileName string, text string) (string, error)
}

// formatIgnoreRule is the rule a format-ignore finding is reported under, the formatter's, and its message ids.
const (
	formatIgnoreRule                   = "format"
	formatIgnoreWithoutReasonId        = "ignore-without-reason"
	formatIgnoreOverFormattedNodeId    = "ignore-over-formatted-node"
	formatIgnoreWithoutReasonMessage   = "format ignore without a reason"
	formatIgnoreOverFormattedNodeWords = "format ignore over a node the formatter prints the same"
)

// formatIgnores gathers the directive findings of one run's format transforms. A file is formatted more than once in
// a run, speculatively and again once its fixes land, so a finding is kept by the file and the text it was found in,
// and only the text the fix phase settled on is reported (settle).
type formatIgnores struct {
	// write is whether the run writes, which takes a directive over a formatted node out rather than reporting it.
	write bool

	mutex sync.Mutex
	// found holds each judged text that has a finding, by file and text. A text with none is not held.
	found map[formatIgnoreText][]native.IgnoreFinding
	// settled is the findings of the texts the fix phase settled on, set once it has.
	settled []runFinding
}

// formatIgnoreText is one file's text as a transform returned it.
type formatIgnoreText struct {
	fileName string
	text     string
}

func newFormatIgnores(write bool) *formatIgnores {
	return &formatIgnores{write: write, found: map[formatIgnoreText][]native.IgnoreFinding{}}
}

// judging wraps a format transform so every text it returns is judged: on a run that writes, with each directive over
// a formatted node taken out first. On a run that writes nothing, the text judged is not the one on disk, so each
// finding is placed at its directive in the text the transform was handed (native.PlacedInSource). A nil collector,
// or a formatter that judges nothing, hands the transform back.
func (ignores *formatIgnores) judging(inner edit.Transform, formatter fileFormatter) edit.Transform {
	judge, judges := formatter.(ignoreJudge)
	if ignores == nil || inner == nil || !judges {
		return inner
	}
	return func(fileName string, text string, parsed *ast.SourceFile) (string, error) {
		formatted, innerError := inner(fileName, text, parsed)
		if innerError != nil {
			return formatted, innerError
		}
		if ignores.write {
			withoutDead, removeError := judge.WithoutDeadIgnores(fileName, formatted)
			if removeError != nil {
				return "", fmt.Errorf("judging the format ignores of %s: %w", fileName, removeError)
			}
			formatted = withoutDead
		}
		findings, findingsError := judge.IgnoreFindings(fileName, formatted)
		if findingsError != nil {
			return "", fmt.Errorf("judging the format ignores of %s: %w", fileName, findingsError)
		}
		if !ignores.write {
			findings = native.PlacedInSource(fileName, text, formatted, findings)
		}
		if len(findings) > 0 {
			ignores.mutex.Lock()
			ignores.found[formatIgnoreText{fileName: fileName, text: formatted}] = findings
			ignores.mutex.Unlock()
		}
		return formatted, nil
	}
}

// holds is whether text, a file's text as a judged transform returned it, has a finding. A nil collector holds none.
func (ignores *formatIgnores) holds(fileName string, text string) bool {
	if ignores == nil {
		return false
	}
	ignores.mutex.Lock()
	defer ignores.mutex.Unlock()
	_, held := ignores.found[formatIgnoreText{fileName: fileName, text: text}]
	return held
}

// settle keeps the findings of the text each file ended the fix phase with, in the order of the files and of their
// texts. A file the transform declined or failed on, or whose formatted text was refused, ends with a text no judged
// transform returned, and has none.
func (ignores *formatIgnores) settle(results []edit.FileResult) {
	if ignores == nil {
		return
	}
	var settled []runFinding
	for _, result := range results {
		settled = append(settled, ignores.findingsOf(result.FileName, result.Text)...)
	}
	sort.SliceStable(settled, func(left int, right int) bool {
		return settled[left].Path < settled[right].Path
	})
	ignores.mutex.Lock()
	ignores.settled = settled
	ignores.mutex.Unlock()
}

// findingsOf is the findings of text, a file's text as a judged transform returned it, as a run reports them. A nil
// collector, or a text with none, has none.
func (ignores *formatIgnores) findingsOf(fileName string, text string) []runFinding {
	if ignores == nil {
		return nil
	}
	ignores.mutex.Lock()
	defer ignores.mutex.Unlock()
	var reported []runFinding
	for _, finding := range ignores.found[formatIgnoreText{fileName: fileName, text: text}] {
		reported = append(reported, formatIgnoreFinding(fileName, finding))
	}
	return reported
}

// reported is whether this run's own fix phase already settled on finding, so a nested repository's pass, which may
// format the same file, does not report it twice.
func (ignores *formatIgnores) reported(finding runFinding) bool {
	if ignores == nil {
		return false
	}
	ignores.mutex.Lock()
	defer ignores.mutex.Unlock()
	return slices.Contains(ignores.settled, finding)
}

// formatIgnoreFinding is a directive finding as a run reports it.
func formatIgnoreFinding(fileName string, finding native.IgnoreFinding) runFinding {
	reported := runFinding{
		Path:      fileName,
		Line:      finding.Line,
		Column:    finding.Column,
		Severity:  "error",
		Rule:      formatIgnoreRule,
		MessageId: formatIgnoreWithoutReasonId,
		Message:   formatIgnoreWithoutReasonMessage,
	}
	if finding.Kind == native.IgnoreOverFormattedNode {
		reported.MessageId, reported.Message = formatIgnoreOverFormattedNodeId, formatIgnoreOverFormattedNodeWords
		if finding.Frees != "" {
			reported.Message += ". It stays, since without it the `" + finding.Frees +
				"` above would silence type errors in the code below"
		}
	}
	return reported
}

// report prints each settled finding in the run's view and counts it in the summary, as a finding and in the
// summary's own count of them, and returns how many there were.
//
// Mutates: invocation each finding is counted in the run's summary
func (ignores *formatIgnores) report(invocation *cohereInvocation, out *bufio.Writer) int {
	if ignores == nil {
		return 0
	}
	return reportFormatIgnoreFindings(invocation, out, ignores.settled)
}

// reportFormatIgnoreFindings prints each directive finding in the run's view and counts it in the summary, as a
// finding and in the summary's own count of them, and returns how many there were.
//
// Mutates: invocation each finding is counted in the run's summary
func reportFormatIgnoreFindings(invocation *cohereInvocation, out *bufio.Writer, findings []runFinding) int {
	for _, finding := range findings {
		printFinding(invocation, out, finding, fmt.Sprintf("%s:%d:%d - %s [%s/%s]\n",
			finding.Path, finding.Line, finding.Column, finding.Message, finding.Rule, finding.MessageId))
	}
	invocation.summary.Findings += len(findings)
	invocation.summary.FormatIgnores += len(findings)
	return len(findings)
}
