package driver

import (
	"bufio"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/system-inc/cohere/internal/command_line/sentence"
	"github.com/system-inc/cohere/internal/go_language/contract"
)

// `--json` is the run for a program to read: newline-delimited JSON, one object per line, each with a
// `kind`. A finding is one line, each file the run fixed or formatted is one line, each crash is one
// line, and the summary is the last line, so a reader can stream the findings and still know the run
// ended by seeing it.
//
//	{"kind":"finding","path":"/repo/a.ts","line":3,"column":7,"severity":"error","rule":"nexus/...","messageId":"...","message":"...","suggestions":[]}
//	{"kind":"fixed","path":"/repo/b.ts","rules":["prefer-const"]}
//	{"kind":"formatted","path":"/repo/c.ts"}
//	{"kind":"crash","path":"/repo/d.ts","rule":"react-hooks/purity","cause":"..."}
//	{"kind":"summary","schemaVersion":1,"verdict":"pass",...}
//
// It is the second view of runSummary, beside the footer, and the one a consumer such as Structure's
// parity check reads. A consumer that parsed the human text read a layout cohere is free to change; this
// is a contract, versioned by schemaVersion and described in schema/CohereOutput.schema.json.

// outputSchemaVersion is the version of the `--json` contract. A change a reader could notice, such as
// a field removed or renamed or a meaning changed, raises it; a new optional field does not.
const outputSchemaVersion = 1

// findingJson is one finding's line: the finding's own fields beside its kind, and what its rule offered.
type findingJson struct {
	Kind string `json:"kind"`
	runFinding
	// Suggestions are the repairs the rule offered and no run applies, always written, `[]` for none. Last in the line,
	// so a reader that takes the first `message` or `messageId` it meets takes the finding's.
	Suggestions []findingSuggestion `json:"suggestions"`
}

func findingAsJson(finding runFinding, suggestions []findingSuggestion) findingJson {
	return findingJson{
		Kind:        "finding",
		runFinding:  finding,
		Suggestions: append([]findingSuggestion{}, suggestions...),
	}
}

// changedFileJson is one file the run rewrote, by fixing or by formatting.
type changedFileJson struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
	// Rules are the rules whose fixes were applied, for a fixed file, each once.
	Rules []string `json:"rules,omitempty"`
}

// changedFilesAsJson is a line per kind of rewrite: a file both fixed and formatted is a `fixed` line and
// a `formatted` line, so a reader counting either kind counts it.
func changedFilesAsJson(files []changedFile) []changedFileJson {
	lines := make([]changedFileJson, 0, len(files))
	for _, file := range files {
		if file.Fixed {
			rules := make([]string, 0, len(file.FixedBy))
			for rule := range file.FixedBy {
				rules = append(rules, rule)
			}
			sort.Strings(rules)
			lines = append(lines, changedFileJson{Kind: "fixed", Path: file.Path, Rules: rules})
		}
		if file.Formatted {
			lines = append(lines, changedFileJson{Kind: "formatted", Path: file.Path})
		}
	}
	return lines
}

// timingJson is a Go run's timing record under `--timing`, written through as the child wrote it, its kind beside
// its fields.
type timingJson struct {
	Kind string `json:"kind"`
	timingFields
}

// timingFields is contract.TimingRecord's fields without its methods. Embedded with its MarshalJSON, the record would
// be encoded by it alone and the kind beside it dropped. Its lists are never nil here, since a record without them is
// refused (contractRun.acceptTiming), so each is written `[]` when empty as the contract writes it.
type timingFields contract.TimingRecord

func timingAsJson(record contract.TimingRecord) timingJson {
	return timingJson{Kind: "timing", timingFields: timingFields(record)}
}

// timelineJson is a Go run's timeline record under `--timeline`, written through as the child wrote it, its kind
// beside its fields.
type timelineJson struct {
	Kind string `json:"kind"`
	timelineFields
}

// timelineFields is contract.TimelineRecord's fields without its methods, for the reason timingFields gives. Its stamps
// are never nil here, since a record without them is refused (contractRun.acceptTimeline), so they are written `[]`
// when empty as the contract writes them.
type timelineFields contract.TimelineRecord

func timelineAsJson(record contract.TimelineRecord) timelineJson {
	return timelineJson{Kind: "timeline", timelineFields: timelineFields(record)}
}

// summaryJson is runSummary as the last line. Durations are seconds, as a reader would compare them.
type summaryJson struct {
	Kind          string      `json:"kind"`
	SchemaVersion int         `json:"schemaVersion"`
	Label         string      `json:"label,omitempty"`
	Language      string      `json:"language,omitempty"`
	Verdict       string      `json:"verdict"`
	Seconds       float64     `json:"seconds"`
	GraphSeconds  float64     `json:"graphSeconds"`
	Rules         int         `json:"rules"`
	Phases        []phaseJson `json:"phases"`
	// FormattingSeconds is the part of the fix phase's seconds with a format in flight, absent when no
	// formatter ran.
	FormattingSeconds float64  `json:"formattingSeconds,omitempty"`
	Cache             cacheUse `json:"cache"`
	// Memory is what memory the run had, for a run of this process alone: a Go or Swift run's is its child's, which its
	// own records carry. Absent where cohere's memory policy set nothing (processMemory).
	Memory *memoryUse `json:"memory,omitempty"`

	// PackageCache is what cohere-go's per-package findings cache did, absent for every other run.
	PackageCache *packageCacheUse `json:"packageCache,omitempty"`
	// HeadersUnshared is why a Go run's listings did not share each Go file's header, absent when they shared them,
	// for a replay, and for every other run.
	HeadersUnshared string `json:"headersUnshared,omitempty"`
	// GoVersionsDiffer is the go command's version and cohere-go's when a Go run listed its packages through go list
	// because the two differ, absent when they match, for a replay, and for every other run (#10jd42n).
	GoVersionsDiffer *goVersionsDiffer `json:"goVersionsDiffer,omitempty"`
	// StoreSweep is what a Go run's sweep of its project's findings store did, absent when it removed nothing and left
	// nothing, for a replay, and for every other run (#6vbh4x0).
	StoreSweep *storeSweep `json:"storeSweep,omitempty"`
	// KnownBuilds is a line for each worker that runs a build cohere knows, Next's as OpenNext writes it, which no
	// workerd rule judges: neither a gap nor a failure, so apart from gaps. Absent when no worker runs one.
	KnownBuilds []string `json:"knownBuilds,omitempty"`
	// Builds is every build a Go run checked when it checked more than one, the host's first, absent for a run of
	// one build and every other run.
	Builds []checkedBuild `json:"builds,omitempty"`
	// BuildsAtOnce is how many of those builds beside the host's ran side by side, absent when builds is.
	BuildsAtOnce int `json:"buildsAtOnce,omitempty"`
	// BuildsWidthLiveBytes is the host's live heap buildsAtOnce was decided from, absent when the decision needed none
	// and for every other run, so a reader sees why the width was chosen without running the child alone (#qwb6ns8).
	BuildsWidthLiveBytes uint64 `json:"buildsWidthLiveBytes,omitempty"`
	// BuildsWidthFromHostLive is whether that heap alone decided buildsAtOnce, every build's share at the share gate
	// low (#ghb3rcn), absent when it did not and for every other run.
	BuildsWidthFromHostLive bool `json:"buildsWidthFromHostLive,omitempty"`

	TypeErrors     int `json:"typeErrors"`
	Findings       int `json:"findings"`
	FilesFixed     int `json:"filesFixed"`
	FilesFormatted int `json:"filesFormatted"`
	WouldChange    int `json:"wouldChange"`
	// NestedWouldChange is the part of WouldChange in nested repositories. WouldChangeConsidered is the files the fix
	// phase examined, the scope of the rest of it, and NestedWouldChangeConsidered the nested files the formatter
	// read. Each absent when zero, as on a run that wrote its fixes.
	NestedWouldChange           int `json:"nestedWouldChange,omitempty"`
	WouldChangeConsidered       int `json:"wouldChangeConsidered,omitempty"`
	NestedWouldChangeConsidered int `json:"nestedWouldChangeConsidered,omitempty"`
	// RepairsHeld is the repairs held because they would have left a type error or deleted a comment, or because a
	// runtime refused them, each finding's `fixHeld` saying why. Absent when zero.
	RepairsHeld int `json:"repairsHeld,omitempty"`
	// FormatIgnores is the part of findings that are format-ignore directives the format phase reported, each a
	// finding line of the rule `format`. Absent when zero.
	FormatIgnores int `json:"formatIgnores,omitempty"`
	// Cohered is the files rewritten; Checked and Cached split FilesInScope between fresh and cached.
	Cohered      int `json:"cohered"`
	FilesInScope int `json:"filesInScope"`
	Checked      int `json:"checked"`
	Cached       int `json:"cached"`
	// PlacedPackages is how many of a Go run's placed packages it judged fresh (`checked`) and how many a replay of the
	// whole run took from the cache (`cached`), which checked and cached, the host's files alone, never hold. Absent
	// for a run with no placed package and every other run (#qabzp0w).
	PlacedPackages *placedPackagesUse `json:"placedPackages,omitempty"`
	// TypesOnly is the files type-checked and never linted, beside FilesInScope: ones an ignore naming the type check
	// matched, and ones the project imports that its tsconfig doesn't name. Absent when there were none.
	TypesOnly int `json:"typesOnly,omitempty"`
	// FormatJoinedFromTestdata is how many of the program's files under testdata the format scope took, files the
	// format walk never enters. Absent when none.
	FormatJoinedFromTestdata int `json:"formatJoinedFromTestdata,omitempty"`
	// LintedByRulesFrom is the checked files an override's `rulesFrom` narrowed, each entry the sets one narrowing
	// named and how many files it held, linted by those sets' rules alone. Absent when nothing was narrowed.
	LintedByRulesFrom []rulesFromFiles `json:"lintedByRulesFrom,omitempty"`
	// NestedOffs is each nested repository whose own settings turn rules off for its files: the repository, its
	// settings file, the rules and how many of its linted files carry one. Absent when there is none.
	NestedOffs []nestedOffs `json:"nestedOffs,omitempty"`
	// NestedPins is each nested repository whose own `cohere` pin the running release does not meet: the repository,
	// its settings file, the pin as written and the release that judged it. Absent when there is none.
	NestedPins []nestedPin `json:"nestedPins,omitempty"`
	// ExcludedByIgnorePatterns is the files a Go run's settings file's ignorePatterns left out, by each entry's kind,
	// "none" for an entry that named none. Absent when they left out none, and for every other run.
	ExcludedByIgnorePatterns map[string]int `json:"excludedByIgnorePatterns,omitempty"`
	Nodes                    int            `json:"nodes"`
	// Gaps is every way the run fell short of checking everything. A reader deciding whether a green run
	// can be trusted reads this, not the verdict alone.
	Gaps runGaps `json:"gaps"`
	// Withheld is what a Go run withheld of our own rules' findings, by rule, in generated files (`asGenerated`) and in
	// copies of upstream source (`asCopied`), each `{}` when none. Present on every Go run and absent for every other
	// (#gqy2c8a).
	Withheld *withheldFindings `json:"withheld,omitempty"`
	// Swift is what only a Swift run says of itself: the SDK index seed its scripts' check used, as
	// `swift.sdkIndexSeed`. Absent for every other run.
	Swift *swiftSummary `json:"swift,omitempty"`
	// Adamic is the run's readiness, present only under --adamic-readiness (#9tgm3dq). A run that asked and
	// did not lint says not measured, and why, so a reader who asked never takes its absence for a pass.
	Adamic *readinessSummary `json:"adamic,omitempty"`
	// Error is why the run stopped before it could judge anything, in the words the human view prints, as
	// a tsconfig that does not load (#9zqayzh). Present only then, and the verdict is fail.
	Error string `json:"error,omitempty"`
	// IgnorePatterns is the root's ignorePatterns, each with its reason, kind, file and the paths it matched, then
	// cohere's defaults, then the `ignore` lines of each go.mod the run checks, present when the run discovered its
	// project (#cxeq6jw).
	IgnorePatterns []ignoreAccount `json:"ignorePatterns,omitempty"`
	// GoModulesIgnored are the Go modules discovery skipped, every Go file of each left out by its ignorePatterns, each
	// with its directory and its count of Go files, absent when it skipped none (#en9z6vh).
	GoModulesIgnored []ignoredGoModule `json:"goModulesIgnored,omitempty"`
}

// ignorePatternsJson is the root's ignorePatterns as a record of its own, for a run of several projects, whose
// summaries are each a project's: the list summaryJson carries for a run of one.
type ignorePatternsJson struct {
	Kind             string            `json:"kind"`
	IgnorePatterns   []ignoreAccount   `json:"ignorePatterns"`
	GoModulesIgnored []ignoredGoModule `json:"goModulesIgnored,omitempty"`
}

// phaseJson is one phase's outcome.
type phaseJson struct {
	Name    string  `json:"name"`
	Outcome string  `json:"outcome"`
	Seconds float64 `json:"seconds"`
	Detail  string  `json:"detail,omitempty"`
}

// summaryAsJson is the summary's last line.
func summaryAsJson(summary runSummary) summaryJson {
	verdict := "pass"
	if summary.failed() {
		verdict = "fail"
	}
	adamic := summary.Adamic
	if adamic == nil && summary.AdamicRequested {
		adamic = notMeasured("lint did not run")
	}
	phases := make([]phaseJson, 0, len(summary.Phases))
	for _, record := range summary.Phases {
		phases = append(phases, phaseJson{
			Name:    string(record.Name),
			Outcome: string(record.Outcome),
			Seconds: record.Elapsed.Seconds(),
			Detail:  record.Detail,
		})
	}
	return summaryJson{
		Kind:                        "summary",
		SchemaVersion:               outputSchemaVersion,
		Label:                       summary.Label,
		Language:                    summary.Language,
		Verdict:                     verdict,
		Seconds:                     summary.Total.Seconds(),
		GraphSeconds:                summary.Graph.Seconds(),
		Rules:                       summary.Rules,
		Phases:                      phases,
		FormattingSeconds:           summary.Formatting.Seconds(),
		Cache:                       summary.Cache,
		PackageCache:                summary.PackageCache,
		HeadersUnshared:             summary.HeadersUnshared,
		GoVersionsDiffer:            summary.GoVersionsDiffer,
		StoreSweep:                  summary.StoreSweep,
		KnownBuilds:                 summary.KnownBuilds,
		Builds:                      summary.Builds,
		BuildsAtOnce:                summary.BuildsAtOnce,
		BuildsWidthLiveBytes:        summary.BuildsWidthLiveBytes,
		BuildsWidthFromHostLive:     summary.BuildsWidthFromHostLive,
		TypeErrors:                  summary.TypeErrors,
		Findings:                    summary.Findings,
		FilesFixed:                  summary.filesFixed(),
		FilesFormatted:              summary.filesFormatted(),
		WouldChange:                 summary.WouldChange,
		NestedWouldChange:           summary.NestedWouldChange,
		WouldChangeConsidered:       summary.WouldChangeConsidered,
		NestedWouldChangeConsidered: summary.NestedWouldChangeConsidered,
		RepairsHeld:                 summary.RepairsHeld,
		FormatIgnores:               summary.FormatIgnores,
		Cohered:                     summary.cohered(),
		FilesInScope:                summary.FilesInScope,
		Checked:                     summary.FilesChecked,
		Cached:                      summary.FilesCached,
		PlacedPackages:              summary.PlacedPackages,
		TypesOnly:                   summary.FilesTypesOnly + summary.FilesImported,
		FormatJoinedFromTestdata:    summary.FormatJoinedFromTestdata,
		LintedByRulesFrom:           summary.LintedByRulesFrom,
		NestedOffs:                  summary.NestedOffs,
		NestedPins:                  summary.NestedPins,
		ExcludedByIgnorePatterns:    summary.ExcludedByIgnorePatterns,
		Nodes:                       summary.Nodes,
		Gaps:                        summary.Gaps,
		Withheld:                    summary.Withheld,
		Swift:                       summary.Swift,
		Adamic:                      adamic,
		IgnorePatterns:              summary.IgnorePatterns,
		GoModulesIgnored:            summary.GoModulesIgnored,
	}
}

// summaryJsonLine is the summary as the last line, newline included, and notes that the run printed it. Only a run of
// this process prints through here, a replay and a failed one included, so a run that did its work here says what
// memory it had.
//
// Mutates: invocation the run notes it printed its summary, so a failure after prints no second one
func summaryJsonLine(invocation *cohereInvocation, summary summaryJson) string {
	invocation.summaryWritten = true
	if summary.Language == typeScriptSummaryLanguage || summary.Language == formatSummaryLanguage {
		summary.Memory = processMemory()
	}
	return jsonLine(invocation, summary)
}

// writeSummaryLine prints the summary as the last line and notes that it did.
func writeSummaryLine(invocation *cohereInvocation, out *bufio.Writer, summary summaryJson) {
	fmt.Fprint(out, summaryJsonLine(invocation, summary))
}

// writeFailedRunSummary ends a run that stopped on an error with a summary line of its own under `--json`:
// verdict fail, the error as the sentence the human view prints, and the project's label in a repository with
// several. Every run ends on a summary, so a reader that saw none would read the stream as cut off, and one that
// counted the lines it did see would read a project that never loaded as one with nothing wrong (#9zqayzh). A
// run that already printed its summary prints nothing more, and the human views print nothing here: the error
// line on stderr is theirs.
func writeFailedRunSummary(invocation *cohereInvocation, out *bufio.Writer, runError error) {
	if invocation.output.Mode != outputJson || invocation.summaryWritten {
		return
	}
	summary := invocation.summary
	summary.Total = time.Since(invocation.started)
	if label := invocation.environmentValue(projectLabelVariable); label != "" {
		summary.Label = label
	}
	summary.Gaps.PhasesNotRun = summary.phasesNotRun()
	line := summaryAsJson(summary)
	line.Verdict = "fail"
	line.Error = sentence.FromError(runError)
	writeSummaryLine(invocation, out, line)
}

// writeJsonLine writes one object as one line, a value that does not encode reported to the run (see jsonLine).
func writeJsonLine[Value any](invocation *cohereInvocation, out *bufio.Writer, value Value) {
	fmt.Fprint(out, jsonLine(invocation, value))
}

// jsonLine is one object as one line, newline included. A value that does not encode is a line the reader never
// gets, so it is reported to the run's delivery, and the run exits nonzero saying so, rather than printing a
// stream with a record missing; the line is then empty.
func jsonLine[Value any](invocation *cohereInvocation, value Value) string {
	line, marshalError := json.Marshal(value)
	if marshalError != nil {
		invocation.streams.delivery.Report(fmt.Errorf("encoding a line of --json: %w", marshalError))
		return ""
	}
	return string(line) + "\n"
}
