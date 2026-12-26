package driver

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/duplicate_functions"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// contractVersion is the version of documentation/contract/Contract.md this driver speaks.
const contractVersion = 4

// versionReport is what `cohere --version` prints about cohere itself: its provenance, then the Swift
// contract it speaks, on every platform and every build, since it is true of each. The release reads
// that line from the cohere it stages and refuses a cohere-swift that will not speak the same version,
// so the number comes from the binary that ships rather than from a copy that could drift.
func versionReport(invocation *cohereInvocation) string {
	return fmt.Sprintf("%s\n  swift contract: %d", invocation.provenance, contractVersion)
}

// contractMode is which question a child run answers, and so which records it may carry.
//
// The listing modes end without a summary by design: `--version` prints one provenance record and
// `--rules` prints rule records, as the contract says. A run in the checking mode that ends without a
// summary is a crash. The mode is what lets one absence mean two different things without the driver
// guessing which.
type contractMode string

const (
	contractModeCheck        contractMode = "Check"
	contractModeVersion      contractMode = "Version"
	contractModeRules        contractMode = "Rules"
	contractModeRulesEnabled contractMode = "RulesEnabled"
)

// The records, as documentation/contract/Contract.md defines them. Fields the contract does not list are ignored by
// leaving them out of these types, which is what the contract asks of the driver.

// contractOutcomes maps the contract's camelCase outcomes onto the ones pipeline_report.go prints.
var contractOutcomes = map[string]phaseOutcome{
	"ran":        outcomeRan,
	"skipped":    outcomeSkipped,
	"notReached": outcomeNotReached,
	"reused":     outcomeReused,
}

// contractRun renders one child run's records as they arrive, through the printers a TypeScript run
// uses, and refuses any stream that breaks the contract.
//
// Every refusal is an error rather than a skipped line, for the reason the contract gives: a skipped
// record is a finding nobody sees. And every count the stream states twice is compared, because two
// numbers that should agree and do not are a defect in one of them, and printing either would be
// printing a number nobody can vouch for.
//
// out is shown after each finding and each phase's line, so a person sees what the child found as it arrives,
// and a slow phase's line before its wait rather than when the run ends.
type contractRun struct {
	// invocation is the run this belongs to.
	invocation *cohereInvocation

	out  *bufio.Writer
	mode contractMode

	// language is the words this run prints for the child, so a sentence never names a language the run
	// is not checking.
	language contractLanguage

	// details is `--coverage`: name every rule once under its coverage fact rather than only counting.
	// A driver flag, never forwarded: the child's records already carry what it names.
	details bool

	// swiftSourceCommit is the commit whose Swift sources the child is guaranteed to be built from,
	// or empty when nothing vouches for it, and only cohere-swift's version lines print it. Set only
	// when the child came through the launcher's committed path, whose cache key is the object ids of
	// that commit's Swift inputs. The child itself says `commit dev` and must: one cached child serves
	// every commit with identical Swift inputs, so a commit baked into it would name whichever commit
	// built it first, true of the build and false of the run. The driver knows the run.
	swiftSourceCommit string

	// requested is which phases the caller asked for, by the flags the TypeScript run reads the same way
	// (contractRequestedPhases). A child that reports one of them skipped as not requested is refused: it
	// would turn a phase that was asked for and never ran into a run that looks complete. Nil, as in a test
	// that renders a stream with no command line, checks nothing.
	requested map[phaseName]bool

	// childEnvironment is what the child's process gets in its environment beyond the run's own, each
	// `NAME=value`: cohere-go's child mark (goChildVariable). Empty for a child that needs
	// nothing more, which is given the run's environment as it is.
	childEnvironment []string

	// yieldedDirectories are the directories of the Swift projects below this one that run on their own,
	// symbolic links resolved, when this run is one project of several. Their runs account for their files,
	// so the excluded files under them are left out of this run's notes and its gap. Nil checks nothing, and
	// only a Swift run sets it (see discovery.swiftYield).
	yieldedDirectories []string

	provenance *contractProvenanceRecord
	project    *contractProjectRecord
	summary    *contractSummaryRecord
	report     *pipelineReport
	rules      []contractRuleRecord

	// inputs is what the child said the run read, nil until its inputs record arrives. See goRunCacheProof.
	inputs *contractInputsRecord

	// timingRequested is `--timing` on a Go run, which the child answers with one timing record. A run that did not
	// ask is sent none, so a timing record there is a broken stream. timingReceived says the one record came.
	timingRequested bool
	timingReceived  bool
	// timelineRequested is `--timeline` on a Go run, which the child answers with one timeline record, the last
	// before the summary. A run that did not ask is sent none, so a timeline record there is a broken stream.
	// timelineReceived says the one record came.
	timelineRequested bool
	timelineReceived  bool
	// goMemory is the limit a Go run's child held its heap under, from its types record, kept until the lint record
	// says how many builds ran at once beside it, or the summary says none will (sayGoMemory).
	goMemory *goMemory

	// notLinted is each file a Go build compiled that no rule ran on, by path, with why (checkedBuild.NotLinted), from
	// the lint record, so writeExcluded names it as not checked rather than as checked by that build (#ytnvt8k).
	notLinted map[string]string

	// filesRewritten is how many files the fix phase wrote, so a run that rewrote the tree it checked is never
	// recorded as a verdict about that tree.
	filesRewritten int

	// cgoTranslated is whether the load ran the cgo tool, which reads C headers and a compiler no inputs record can
	// name, so such a run is never recorded. See goInputsUnnameable.
	cgoTranslated bool

	// findings is every finding record received; findingsInPhase only those since the last phase
	// record, which is how the types and lint records' own counts are checked.
	findings        int
	findingsInPhase int

	// nextPhase indexes phaseOrder: phases must arrive in pipeline order, each exactly once.
	nextPhase int

	// Gaps the records name outside the phase outcomes: files the compiler left no record for, and
	// files a rule crashed on. Each is already printed as a note; these count them for the summary.
	filesWithoutRecord int
	crashes            int
	unreadable         []contractUnreadableRecord
	// notJudged is whether the lint record names a file the typed rules did not judge, which the summary's gaps hold.
	notJudged bool

	// censusMissed is each file the types record says the load reached and the census never counted
	// (censusMissedTheLoad).
	censusMissed []censusMissedFile

	// linted is whether the lint phase ran, by its phase record, and findingsAccount the account of its findings the
	// lint record gave, nil when it gave none (findingsNotAccountedFor).
	linted          bool
	findingsAccount *contract.FindingsAccount

	// notWritten are the files the fix record names as not written, each reached through a link outside the root:
	// already printed as notes, and a gap that makes the run incomplete.
	notWritten []notWrittenFile

	// What the types records say a Go run withheld because no cgo tool ran, already printed as notes and held
	// for the summary's gaps. Neither makes the run incomplete: what was withheld is a dependency's, not the
	// project's to fix.
	withheldInDependencyCgo           []withheldCgoFile
	withheldDependencyCgoDeclarations int

	excludedPrinted bool

	// The --unused report: items held until their rule's coverage record says how many there are, so the
	// section prints with its count first, in the TypeScript report's shape. unusedCoverage counts the
	// coverage records, which an unused phase that ran must have.
	unusedHeadingPrinted bool
	unusedPending        []contractUnusedRecord
	unusedCoverage       int

	// duplicatesRequested is `--duplicates`, which only cohere-go takes, and duplicatesWritten whether its one
	// duplicates record came: a run that asked and ended without it is refused, as a report that never ran must not
	// read as one that found nothing.
	duplicatesRequested bool
	duplicatesWritten   bool

	// duplicatesUnanswered is why a child with no duplicates report did not run one under `--duplicates`, printed
	// as a report that did not run before the run's end, and empty otherwise.
	duplicatesUnanswered string

	// resolvedRoot and givenRoot are the project root as the child names it and as the run was given it, each as a
	// JSON string spells it, set only where the two differ: cohere-go resolves a root reached through a symbolic link
	// (#yyv7nr2) and names its files under the real path, and each record but the inputs record is respelled under
	// the root as given before it is read (respelledUnderGivenRoot).
	resolvedRoot []byte
	givenRoot    []byte
}

// newContractRun starts rendering one language's run, naming the step nothing can skip by what the child
// describes first, its package, module or workspace.
//
// The run's `--no-cache` is the driver's flag, passed to the child through its arguments, so the report reads
// it here: the summary's `cache.off` and the account's note say it, as a TypeScript run's do, in the words of what
// the child keeps (contractLanguage.CacheOffDetail). Without it every Swift summary said the cache was on under
// `--no-cache`, a report that lies about what ran.
//
// Mutates: invocation the summary names the language here, so a run whose child ends before it says anything still
// names what it was to check (#q5bqgkx)
func newContractRun(
	invocation *cohereInvocation,
	out *bufio.Writer,
	mode contractMode,
	language contractLanguage,
	rootNote string,
	processStart time.Time,
) *contractRun {
	invocation.summary.Language = language.Name
	return &contractRun{
		invocation: invocation,
		out:        out,
		mode:       mode,
		language:   language,
		report: &pipelineReport{
			invocation:            invocation,
			processStart:          processStart,
			rootNote:              rootNote,
			graphLabel:            language.Container,
			graphNotBuiltSentence: fmt.Sprintf("no %s was described and no phase ran", language.Container),
			cacheOff:              invocation.cacheOff,
			cacheOffDetail:        language.CacheOffDetail,
		},
	}
}

// accept renders one line of the child's stdout.
func (run *contractRun) accept(line []byte) error {
	var envelope struct {
		Kind string `json:"kind"`
	}
	if decodeError := json.Unmarshal(line, &envelope); decodeError != nil {
		return fmt.Errorf("a line that is not a record: %q (%w)", truncateForError(line), decodeError)
	}

	if run.summary != nil {
		return fmt.Errorf("a %q record after the summary, which is always last", envelope.Kind)
	}
	if run.provenance == nil && envelope.Kind != "provenance" {
		return fmt.Errorf("the first record was %q, and provenance is always first", envelope.Kind)
	}
	// A second timeline record is acceptTimeline's to refuse by name.
	if run.timelineReceived && envelope.Kind != "summary" && envelope.Kind != "timeline" {
		return fmt.Errorf("a %q record after the timeline record, which is the last before the summary",
			envelope.Kind)
	}

	// The inputs record is kept as the child read it, since the run cache stats those paths, under either root.
	spelled := line
	if envelope.Kind != "inputs" {
		spelled = run.respelledUnderGivenRoot(line)
	}

	switch envelope.Kind {
	case "provenance":
		return decodeRecord(spelled, &contractProvenanceRecord{}, run.acceptProvenance)
	case "project":
		return decodeRecord(spelled, &contractProjectRecord{}, run.acceptProject)
	case "unreadable":
		return decodeRecord(spelled, &contractUnreadableRecord{}, run.acceptUnreadable)
	case "finding":
		return decodeRecord(spelled, &contractFindingRecord{}, run.acceptFinding)
	case "fix":
		return decodeRecord(spelled, &contractFixRecord{}, run.acceptFix)
	case "types":
		return decodeRecord(spelled, &contractTypesRecord{}, run.acceptTypes)
	case "lint":
		return decodeRecord(spelled, &contractLintRecord{}, run.acceptLint)
	case "phase":
		return decodeRecord(spelled, &contractPhaseRecord{}, run.acceptPhase)
	case "rule":
		return decodeRecord(spelled, &contractRuleRecord{}, run.acceptRule)
	case "unused":
		return decodeRecord(spelled, &contractUnusedRecord{}, run.acceptUnused)
	case "unusedCoverage":
		return decodeRecord(spelled, &contractUnusedCoverageRecord{}, run.acceptUnusedCoverage)
	case "duplicates":
		return decodeRecord(spelled, &duplicate_functions.Report{}, run.acceptDuplicates)
	case "inputs":
		return decodeRecord(spelled, &contractInputsRecord{}, run.acceptInputs)
	case "timing":
		return decodeRecord(spelled, &contract.TimingRecord{}, run.acceptTiming)
	case "timeline":
		return decodeRecord(spelled, &contract.TimelineRecord{}, run.acceptTimeline)
	case "summary":
		return decodeRecord(spelled, &contractSummaryRecord{}, run.acceptSummary)
	default:
		// An unknown kind is refused rather than ignored: it is a record this driver cannot render,
		// so whatever it carried would reach nobody.
		return fmt.Errorf("a record of unknown kind %q", envelope.Kind)
	}
}

// spellUnderGivenRoot makes the run read each record's paths under root as the run was given it, where the child names
// them under root's real path, so a cold run prints the paths its replay prints (#k68pw60): the run cache records a
// run's output with either spelling of the root as one, and replays it under the root as given.
func (run *contractRun) spellUnderGivenRoot(root string) {
	anchor := program.NewPathAnchor(root)
	if anchor.Resolved() == anchor.Root() {
		return
	}
	run.resolvedRoot, run.givenRoot = jsonStringContents(anchor.Resolved()), jsonStringContents(anchor.Root())
}

// respelledUnderGivenRoot is line with each whole path under the resolved root moved under the root as given, by the
// rule the run cache records a run's output with (replaceRoot), and line itself where the two roots are one.
func (run *contractRun) respelledUnderGivenRoot(line []byte) []byte {
	if run.resolvedRoot == nil {
		return line
	}
	return replaceRoot(line, run.resolvedRoot, run.givenRoot)
}

// jsonStringContents is text as it reads between the quotes of a JSON string the child writes, which escapes no <, >
// or & (contract.Writer).
func jsonStringContents(text string) []byte {
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	// Ignored: a string always encodes.
	_ = encoder.Encode(text)
	quoted := bytes.TrimSuffix(encoded.Bytes(), []byte("\n"))
	return quoted[1 : len(quoted)-1]
}

// decodeRecord decodes a line into its record type and hands it on.
func decodeRecord[Record any](line []byte, record *Record, accept func(*Record) error) error {
	if decodeError := json.Unmarshal(line, record); decodeError != nil {
		return fmt.Errorf("a record that does not decode: %q (%w)", truncateForError(line), decodeError)
	}
	return accept(record)
}

func (run *contractRun) acceptProvenance(record *contractProvenanceRecord) error {
	if run.provenance != nil {
		return fmt.Errorf("a second provenance record")
	}
	// Checked here as well as by the child against `--contract`, because the flag and the record are
	// two independent ways for the versions to disagree, and the contract asks for both.
	if record.Contract == nil || *record.Contract != contractVersion {
		spoken := "none"
		if record.Contract != nil {
			spoken = fmt.Sprint(*record.Contract)
		}
		return fmt.Errorf(
			"the child speaks contract %s and this driver speaks contract %d",
			spoken,
			contractVersion,
		)
	}
	run.provenance = record
	run.report.contractSourceTreeModified = record.SourceTreeModified
	return nil
}

func (run *contractRun) acceptProject(record *contractProjectRecord) error {
	if run.mode != contractModeCheck {
		return fmt.Errorf("a project record in a %s run", run.mode)
	}
	if run.project != nil {
		return fmt.Errorf("a second project record")
	}
	run.project = record

	elapsed := time.Duration(record.ElapsedMilliseconds) * time.Millisecond
	line := fmt.Sprintf("%s described in %s: %d %s in the %s, %d of them ours",
		run.language.Container, round(elapsed), record.FilesInPackage, run.language.FileNoun, run.language.Container,
		record.FilesOurs)
	if record.FilesInScope != record.FilesOurs || record.ScopeDescription != "" {
		line += fmt.Sprintf(", %d in scope (%s)", record.FilesInScope, record.ScopeDescription)
	}
	if record.AssemblyInScope > 0 {
		line += fmt.Sprintf(", with %s in scope", counted(record.AssemblyInScope, "assembly file", "assembly files"))
	}
	// The invocation's, as a TypeScript run's graph line is: it says what this run took to describe the project,
	// which a replay did not spend (see invocationTag).
	printInvocation(run.invocation, accountOutput(run.invocation, run.out), "%s\n", line)
	streams.Show(run.out)
	// Checked is what a phase examined, so it starts at none: the types and lint records set it as they come. A run
	// whose files no phase reached reads none checked beside the gap that names them (#1hva1ya).
	run.invocation.summary.FilesInScope, run.invocation.summary.FilesChecked = record.FilesInScope, 0
	// Only lint reads assembly, so a run that asks for no lint has nothing to check in it. A run with no command line,
	// a test's, asks for everything (requested).
	lintable := 0
	if run.requested == nil || run.requested[phaseLint] {
		lintable = record.AssemblyInScope
	}
	run.invocation.summary.Gaps.NothingToCheck = record.FilesInScope+lintable == 0

	run.report.graph = elapsed
	run.report.filesInScope = record.FilesInScope
	run.report.filesInProgram = record.FilesOurs
	return nil
}

// acceptUnreadable holds a file nothing checked, to be named with the excluded files and counted as a
// gap. Its place is fixed, after the project and before the first phase, so the files a run could not
// read are all known before any phase reports on the files it could.
func (run *contractRun) acceptUnreadable(record *contractUnreadableRecord) error {
	if run.mode != contractModeCheck {
		return fmt.Errorf("an unreadable record in a %s run", run.mode)
	}
	if run.project == nil {
		return fmt.Errorf("an unreadable record before the project record")
	}
	if run.nextPhase > 0 {
		return fmt.Errorf(
			"an unreadable record after phase %s, and contract 2 places them before the first phase",
			phaseOrder[run.nextPhase-1],
		)
	}
	if record.File == "" {
		return fmt.Errorf("an unreadable record with no file")
	}
	run.unreadable = append(run.unreadable, *record)
	return nil
}

func (run *contractRun) acceptPhase(record *contractPhaseRecord) error {
	if run.mode != contractModeCheck {
		return fmt.Errorf("a phase record in a %s run", run.mode)
	}
	if run.nextPhase >= len(phaseOrder) || string(phaseOrder[run.nextPhase]) != record.Name {
		expected := "nothing more"
		if run.nextPhase < len(phaseOrder) {
			expected = string(phaseOrder[run.nextPhase])
		}
		return fmt.Errorf("a phase record for %q where the pipeline order expects %s", record.Name, expected)
	}
	outcome, known := contractOutcomes[record.Outcome]
	if !known {
		return fmt.Errorf(
			"phase %s has outcome %q, which is not one of ran, skipped, notReached, reused",
			record.Name,
			record.Outcome,
		)
	}
	if phaseOrder[run.nextPhase] == phaseUnused {
		if len(run.unusedPending) > 0 {
			return fmt.Errorf(
				"%d unused records arrived with no unusedCoverage record to count them",
				len(run.unusedPending),
			)
		}
		if record.Outcome == "ran" && run.unusedCoverage == 0 {
			return fmt.Errorf("the unused phase ran and no unusedCoverage record said what it looked at")
		}
	}
	name := phaseOrder[run.nextPhase]
	if run.requested[name] && skippedAsNotRequested(phaseRecord{Outcome: outcome, Detail: record.Detail}) {
		return fmt.Errorf("the %s phase was asked for, and the child skipped it as %q", name, record.Detail)
	}
	if name == phaseLint {
		run.linted = outcome == outcomeRan || outcome == outcomeReused
	}
	run.nextPhase++
	run.findingsInPhase = 0
	run.report.record(name, outcome, time.Duration(record.ElapsedMilliseconds)*time.Millisecond, record.Detail)
	return nil
}

// contractRequestedPhases is which phases a command line asks for, read as the TypeScript run reads it: no
// phase flag asks for fix, types and lint; `--fix`, `--types` or `--lint` asks for only the ones named;
// and any `--unused` flag asks for unused as well. `--format-only` asks for fix alone, narrowed to
// formatting, so the child's types and lint skipped as not requested are no gap. Takes the flag reader as
// a parameter so a test can state its flags, as contractArguments does.
func contractRequestedPhases(given map[string]bool, value func(string) string) map[phaseName]bool {
	named := func(flag string) bool { return given[flag] && value(flag) == "true" }
	if named("format-only") {
		return map[phaseName]bool{phaseFix: true}
	}
	anyPhaseNamed := named("fix") || named("types") || named("lint")
	return map[phaseName]bool{
		phaseFix:    named("fix") || !anyPhaseNamed,
		phaseTypes:  named("types") || !anyPhaseNamed,
		phaseLint:   named("lint") || !anyPhaseNamed,
		phaseUnused: named("unused") || named("unused-all") || named("unused-deep"),
	}
}

func (run *contractRun) acceptRule(record *contractRuleRecord) error {
	if run.mode != contractModeRules && run.mode != contractModeRulesEnabled {
		return fmt.Errorf("a rule record in a %s run", run.mode)
	}
	run.rules = append(run.rules, *record)
	return nil
}

// acceptDuplicates prints the duplicates report, which comes once, after every phase, and only when it was asked for.
// It is never a finding: no count moves and the exit code stays the child's.
func (run *contractRun) acceptDuplicates(record *duplicate_functions.Report) error {
	if !run.duplicatesRequested {
		return fmt.Errorf("a duplicates record in a run that did not ask for --duplicates")
	}
	if run.duplicatesWritten {
		return fmt.Errorf("a second duplicates record")
	}
	if run.nextPhase < len(phaseOrder) {
		return fmt.Errorf("a duplicates record before the %s phase, and it comes after every phase",
			phaseOrder[run.nextPhase])
	}
	run.duplicatesWritten = true
	writeDuplicatesReport(run.invocation, run.out, *record)
	return nil
}

// acceptInputs keeps what a check run read, once. Every path must be absolute: the driver stats them from a
// working directory that need not be the child's, so a relative one would prove a different file unchanged. And a
// record naming no file is refused, since a check run reads at least the file its project is defined by, a go.mod or
// a Package.swift, and an empty proof matches any tree.
func (run *contractRun) acceptInputs(record *contractInputsRecord) error {
	if run.mode != contractModeCheck {
		return fmt.Errorf("an inputs record in a %s run", run.mode)
	}
	if run.inputs != nil {
		return fmt.Errorf("a second inputs record")
	}
	if len(record.Files) == 0 {
		return fmt.Errorf("an inputs record naming no file, and a check run reads at least its project's definition")
	}
	for _, paths := range [][]string{record.Files, record.Directories, record.Probed, record.Absent} {
		for _, path := range paths {
			if !filepath.IsAbs(path) {
				return fmt.Errorf("an inputs record naming %q, which is not an absolute path", path)
			}
		}
	}
	run.inputs = record
	return nil
}

// acceptTiming prints what a Go run's CPU went to, once, under `--timing` (#3apgjer): as a table in the human views,
// under the lint line it arrives after, and written through as a `timing` line under `--json`. The record is the
// child's own type rather than a copy of it, since only cohere-go writes one.
//
// Refused in a run that did not ask, a second time, after the inputs record the contract places it before, with a
// list missing where the contract writes `[]`, and with a shared row of a kind this driver cannot label, each
// for the reason accept refuses an unknown record: a figure nobody can vouch for, or one printed under the wrong
// name, is worse than none.
func (run *contractRun) acceptTiming(record *contract.TimingRecord) error {
	if run.mode != contractModeCheck {
		return fmt.Errorf("a timing record in a %s run", run.mode)
	}
	if !run.timingRequested {
		return fmt.Errorf("a timing record in a run that did not ask for one with --timing")
	}
	if run.timingReceived {
		return fmt.Errorf("a second timing record")
	}
	if run.inputs != nil {
		return fmt.Errorf("a timing record after the inputs record, and the contract places it before")
	}
	if record.Rules == nil || record.Shared == nil {
		return fmt.Errorf("a timing record missing its rules or shared list, which the contract writes [] when empty")
	}
	for _, row := range record.Shared {
		switch row.Kind {
		case contract.SharedIntermediateRepresentation, contract.SharedDispatcher, contract.SharedAnalyzer:
		default:
			return fmt.Errorf("a timing record's shared row %s of unknown kind %q", row.Name, row.Kind)
		}
	}
	run.timingReceived = true
	if run.invocation.output.Mode == outputJson {
		writeJsonLine(run.invocation, run.out, timingAsJson(*record))
	} else {
		printContractTimings(run.out, record)
	}
	streams.Show(run.out)
	return nil
}

// acceptTimeline prints when each phase and each build of a Go run began and ended, once, under `--timeline`
// (#3v2zp7g): as a table in the human views, after the lint line and the timing table when there is one, and written
// through as a `timeline` line under `--json`. The record is the child's own type, since only cohere-go writes
// one.
//
// Refused in a run that did not ask, a second time, before every phase has its record, and with its stamps missing
// where the contract writes `[]`, for the reason accept refuses an unknown record. That it is the last before the
// summary is accept's to hold, since only the record after it can break it.
func (run *contractRun) acceptTimeline(record *contract.TimelineRecord) error {
	if run.mode != contractModeCheck {
		return fmt.Errorf("a timeline record in a %s run", run.mode)
	}
	if !run.timelineRequested {
		return fmt.Errorf("a timeline record in a run that did not ask for one with --timeline")
	}
	if run.timelineReceived {
		return fmt.Errorf("a second timeline record")
	}
	if run.nextPhase < len(phaseOrder) {
		return fmt.Errorf("a timeline record before the %s phase, and it comes after every phase",
			phaseOrder[run.nextPhase])
	}
	if record.Stamps == nil {
		return fmt.Errorf("a timeline record missing its stamps, which the contract writes [] when empty")
	}
	run.timelineReceived = true
	if run.invocation.output.Mode == outputJson {
		writeJsonLine(run.invocation, run.out, timelineAsJson(*record))
	} else {
		printGoTimeline(run.out, record)
	}
	streams.Show(run.out)
	return nil
}

// sayGoMemory prints, once, the limit a Go run's child held its heap under and why, with buildsAtOnce, how many
// builds beside the host's ran side by side under it, 0 for a run of one build or one whose lint never ran (#jrr6a5x),
// and raisedTo, the limit it ended under once it outgrew that one, 0 when it never did.
// It is the invocation's, as the types line is, since a replay started no child. The lint record says the width, so
// the line waits for it, and the summary says it for a run that wrote none.
func (run *contractRun) sayGoMemory(buildsAtOnce int, raisedTo uint64) {
	if run.goMemory == nil {
		return
	}
	printInvocation(run.invocation, accountOutput(run.invocation, run.out), "  %s\n",
		run.goMemory.line(buildsAtOnce, raisedTo))
	run.goMemory = nil
	streams.Show(run.out)
}

// truncateForError keeps a refused line short enough to read in an error.
func truncateForError(line []byte) string {
	const limit = 200
	if len(line) <= limit {
		return string(line)
	}
	return text.Shorten(string(line), limit) + "…"
}
