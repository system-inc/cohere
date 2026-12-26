package driver

import (
	"github.com/system-inc/cohere/internal/go_language/contract"
)

// The records, as documentation/contract/Contract.md defines them. Fields the contract does not list are ignored by
// leaving them out of these types, which is what the contract asks of the driver.

type contractProvenanceRecord struct {
	Contract           *int   `json:"contract"`
	Program            string `json:"program"`
	Version            string `json:"version"`
	Commit             string `json:"commit"`
	SourceTreeModified bool   `json:"sourceTreeModified"`
	Toolchain          string `json:"toolchain"`
	SwiftSyntax        string `json:"swiftSyntax"`
	SwiftFormat        string `json:"swiftFormat"`
}

type contractProjectRecord struct {
	Root                string `json:"root"`
	Package             string `json:"package"`
	ElapsedMilliseconds int    `json:"elapsedMilliseconds"`
	FilesInPackage      int    `json:"filesInPackage"`
	FilesOurs           int    `json:"filesOurs"`
	FilesInScope        int    `json:"filesInScope"`

	// AssemblyInScope is the assembly files in scope beside them, which a Go run alone sends: vet judges them, and the
	// lint record counts them among the files it walked.
	AssemblyInScope  int    `json:"assemblyInScope"`
	ScopeDescription string `json:"scopeDescription"`
	Excluded         []struct {
		File   string `json:"file"`
		Reason string `json:"reason"`
		// Source is the rule that excluded the file, `path:line` relative to the project root, absent where no rule
		// did: contract 3 carries it as an optional field (#08cv2mp).
		Source string `json:"source"`
	} `json:"excluded"`
}

// contractUnreadableRecord is a file the child could not read, so nothing in it was checked. Contract 2
// made it a record: before, the child said only on stderr that it had fallen short, and the driver
// could believe it but not say which files.
type contractUnreadableRecord struct {
	File  string `json:"file"`
	Error string `json:"error"`
}

type contractFindingRecord struct {
	Source    string `json:"source"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	Severity  string `json:"severity"`
	Rule      string `json:"rule"`
	MessageId string `json:"messageId"`
	Message   string `json:"message"`
	// Suggestions are the repairs the child offers and never applies, `[]` when it offers none.
	Suggestions []contract.Suggestion `json:"suggestions"`
}

// contractUnusedRecord is one item of the --unused report. It carries a finding's place and words but is
// not a finding: the report is not a gate, so it is never counted and never moves the exit code, as the
// TypeScript unused report never does.
type contractUnusedRecord struct {
	File      string `json:"file"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	Rule      string `json:"rule"`
	MessageId string `json:"messageId"`
	Message   string `json:"message"`
	Subject   string `json:"subject"`
}

// contractUnusedCoverageRecord is what one rule of the --unused report looked at, so a report that checked
// nothing never reads like one that found nothing.
type contractUnusedCoverageRecord struct {
	Rule                string         `json:"rule"`
	FilesChecked        int            `json:"filesChecked"`
	FilesNotChecked     map[string]int `json:"filesNotChecked"`
	Checked             int            `json:"checked"`
	Skipped             map[string]int `json:"skipped"`
	Found               *int           `json:"found"`
	ElapsedMilliseconds int            `json:"elapsedMilliseconds"`
}

type contractFixRecord struct {
	FilesConsidered     int            `json:"filesConsidered"`
	FilesRewritten      int            `json:"filesRewritten"`
	FixesApplied        int            `json:"fixesApplied"`
	FixesRefused        int            `json:"fixesRefused"`
	RefusalsByReason    map[string]int `json:"refusalsByReason"`
	FilesReformatted    int            `json:"filesReformatted"`
	FilesNotFormatted   int            `json:"filesNotFormatted"`
	NotFormattedReasons map[string]int `json:"notFormattedReasons"`
	FormatScope         string         `json:"formatScope"`
	// ChangedFiles is every file the phase wrote, once each. Additive within contract 3: a child from
	// before it sends none, which is "not listed", never "no files changed", so it is a pointer.
	ChangedFiles *[]contractChangedFile `json:"changedFiles"`
	// NotWritten is every file the phase would have written and did not, since it is reached through a link to a real
	// path outside the root. Additive within contract 3: a child from before it sends none, and a pointer, as
	// ChangedFiles is, keeps that apart from a list that is empty.
	NotWritten *[]notWrittenFile `json:"notWritten"`
	// FormattingNotChecked is why cohere-swift formatted nothing: a `.swift-format` at or above its files (#bj5egnw),
	// or `--no-format` turning formatting off (#tv49q78). Additive within contract 3: absent when formatting ran, and
	// from a child before it, either way read as nothing skipped.
	FormattingNotChecked string `json:"formattingNotChecked"`
}

// contractChangedFile is one file the fix phase wrote: its fixes by the rule that made them, and whether the
// formatter changed it.
type contractChangedFile struct {
	File      string         `json:"file"`
	FixedBy   map[string]int `json:"fixedBy"`
	Formatted bool           `json:"formatted"`
}

type contractTypesRecord struct {
	Diagnostics         int      `json:"diagnostics"`
	Files               int      `json:"files"`
	ElapsedMilliseconds int      `json:"elapsedMilliseconds"`
	FilesWithoutRecord  []string `json:"filesWithoutRecord"`
	// WithheldInDependencyCgo and WithheldDependencyCgoDeclarations are cohere-go's, additive within contract
	// 3: what a run withheld because no cgo tool ran, the type errors in a dependency's cgo files by file, and
	// the count of dependency declarations given without bodies or initial values. cohere-swift sends neither,
	// which decodes as none.
	WithheldInDependencyCgo           []withheldCgoFile `json:"withheldInDependencyCgo"`
	WithheldDependencyCgoDeclarations int               `json:"withheldDependencyCgoDeclarations"`
	// CgoTranslation is cohere-go's too: how many packages the cgo tool translated, and how long that load took,
	// 0 and 0 on the load from source, which runs no cgo tool. cohere-swift sends none, which decodes as 0 and 0.
	CgoTranslation struct {
		Packages     int `json:"packages"`
		Milliseconds int `json:"milliseconds"`
	} `json:"cgoTranslation"`
	// CensusMissed is cohere-go's, additive within contract 3 (#yyv7nr2, #hd5bsqh): each file its load reached in
	// the workspace that its census never counted, with its package, absent when none. cohere-swift sends none.
	CensusMissed []censusMissedFile `json:"censusMissed"`
	// SdkIndexSeed is cohere-swift's, additive within contract 3: what the check of its standalone scripts did
	// with the toolchain's SDK index seed, its key and whether the run's store was seeded from it, absent when no
	// seed applied. cohere-go sends none.
	SdkIndexSeed *sdkIndexSeedUse `json:"sdkIndexSeed"`
	// Memory is cohere-go's, additive within contract 3: the memory limit its process ran under and where it
	// came from, printed in the account `--verbose` prints. cohere-swift sends none.
	Memory *goMemory `json:"memory"`
	// HeadersUnshared is cohere-go's, additive within contract 3 (#tb538na): why the run's listings did not
	// share each Go file's header through the child's copy of go/build, which happens only in a binary linked by a
	// Go release whose go/build is not the copy's. Absent when they shared them. cohere-swift sends none.
	HeadersUnshared string `json:"headersUnshared"`
}

type contractLintRecord struct {
	Findings int `json:"findings"`
	// TypeErrors is the type errors of a Go run's other builds, written in the lint phase as compiler finding records
	// beside the findings counted above, additive within contract 3 (#rw6tg3a). A child that writes none sends none.
	TypeErrors           int            `json:"typeErrors"`
	RulesRun             int            `json:"rulesRun"`
	FilesWalked          int            `json:"filesWalked"`
	NodesVisited         int            `json:"nodesVisited"`
	ElapsedMilliseconds  int            `json:"elapsedMilliseconds"`
	ReusedFrom           string         `json:"reusedFrom"`
	RulesSilent          []string       `json:"rulesSilent"`
	RulesWatchedAndQuiet int            `json:"rulesWatchedAndQuiet"`
	RulesScopedOff       map[string]int `json:"rulesScopedOff"`
	RulesNotConfigured   []string       `json:"rulesNotConfigured"`
	ConfigurationNote    string         `json:"configNote"`
	// FilesReplayed is, of FilesWalked, the files the child's cache answered for, additive within contract 3: always
	// sent by cohere-swift and cohere-go since #q5bqgkx, and nil from a child before them, which says nothing of it.
	FilesReplayed *int `json:"filesReplayed"`
	Crashes       []struct {
		File  string `json:"file"`
		Error string `json:"error"`
	} `json:"crashes"`
	// NotJudged is cohere-swift's, additive within contract 4 (#qbwphz7): each file its typed rules did not judge where
	// nothing of its own failed, and why, a clause that follows "since" and never names the file, so equal reasons are
	// one line. A file is here or in Crashes, never both. It is still in FilesWalked and counted as checked, since
	// every other rule judged it. Absent when there are none, and cohere-go sends none.
	NotJudged []struct {
		File   string `json:"file"`
		Reason string `json:"reason"`
	} `json:"notJudged"`
	// Cache is what cohere-go's per-package findings cache did, additive within contract 3. cohere-swift
	// sends none, which decodes as nil and prints nothing.
	Cache *packageCacheUse `json:"cache"`
	// Builds is every build cohere-go checked when it checked more than one, the host's first, additive within
	// contract 3. A run of one build and cohere-swift send none, which decodes as nil and prints nothing.
	Builds []checkedBuild `json:"builds"`
	// BuildsAtOnce is how many of those builds beside the host's cohere-go ran side by side, additive within
	// contract 3 (#b2t9xmf): a record of how the run ran, which changes nothing it found. Sent only with Builds.
	BuildsAtOnce int `json:"buildsAtOnce"`
	// MemoryLimitRaisedTo is the limit cohere-go ended under once it outgrew the one in its types record, additive
	// within contract 3, absent when it never did (#hescjc6).
	MemoryLimitRaisedTo uint64 `json:"memoryLimitRaisedTo"`
	// BuildsWidthLiveBytes is the host's live heap BuildsAtOnce was decided from, additive within contract 3, absent
	// when the decision needed none (#qwb6ns8).
	BuildsWidthLiveBytes uint64 `json:"buildsWidthLiveBytes"`
	// BuildsWidthFromHostLive is whether that heap alone decided BuildsAtOnce, every build's share at the share gate
	// low, additive within contract 3 (#ghb3rcn), absent when the first build's holding was measured instead.
	BuildsWidthFromHostLive bool `json:"buildsWidthFromHostLive"`
	// WithheldAsGenerated and WithheldAsCopied are cohere-go's, additive within contract 3: by rule, how many findings
	// of our own rules it dropped because their file is generated, or a copy of upstream source, `{}` when none.
	// cohere-swift sends neither, which decodes as nil and says nothing (#gqy2c8a).
	WithheldAsGenerated map[string]int `json:"withheldAsGenerated"`
	WithheldAsCopied    map[string]int `json:"withheldAsCopied"`
	// FindingsAccount is what became of every finding cohere-go's rules made, additive within contract 3 (#p34jyy2).
	// cohere-swift keeps none. Nil from a Go child is an account not given, which the run says and is never complete by
	// (findingsNotAccountedFor).
	FindingsAccount *contract.FindingsAccount `json:"findingsAccount"`
	// OffReasons is why the settings turn each rule off, for each off cohere-go's settings explain, additive
	// within contract 3 (#v11k0g2). Nil from a child that never explains its offs, cohere-swift's, so only an
	// child that sends it can say a rule is off with no reason given.
	OffReasons map[string]string `json:"offReasons"`
}

type contractPhaseRecord struct {
	Name                string `json:"name"`
	Outcome             string `json:"outcome"`
	ElapsedMilliseconds int    `json:"elapsedMilliseconds"`
	Detail              string `json:"detail"`
}

type contractRuleRecord struct {
	Name     string `json:"name"`
	Severity string `json:"severity"`
}

// contractInputsRecord is every path a check run's verdict depends on, absolute and sorted, which the Go and Swift
// children write once before their summary: each file whose bytes it read, each directory whose listing decided which
// packages or files exist, and each path whose absence the run depended on, such as a go.work in an ancestor.
// Additive within contract 3, and the run cache's proof for a child's run: the driver cannot watch what `go
// list`, SwiftPM or the child read in processes of their own, so the child says, and a run that ends without saying
// is never recorded.
type contractInputsRecord struct {
	Files       []string `json:"files"`
	Directories []string `json:"directories"`
	Absent      []string `json:"absent"`
	// Probed is each directory the child only asked about, held to being the same directory still, whatever is in it.
	// Absent from a record of a child that names none, Swift's among them.
	Probed []string `json:"probed"`
	// TrackedIgnored is each git index among Files the child read only for what it decides of a walk, which the run
	// cache keys on that rather than on the index's bytes (#m1daxxk). Absent from a record of a child before it.
	TrackedIgnored []contractTrackedIgnored `json:"trackedIgnored"`
}

// contractTrackedIgnored is one index a child read for a walk: the index, the root of its repository, and the
// directory walked relative to that root, slash separated, "" for the root.
type contractTrackedIgnored struct {
	Index string `json:"index"`
	Root  string `json:"root"`
	Scope string `json:"scope"`
}

type contractSummaryRecord struct {
	Findings *int  `json:"findings"`
	Complete *bool `json:"complete"`
	ExitCode *int  `json:"exitCode"`
	// UnguardedWorkspaceSums is cohere-go's, additive within contract 3 (#34r3v1y): each go.work.sum one of its go
	// list commands ran beside with no side copy of the go.work, so go may have rewritten it.
	UnguardedWorkspaceSums []string `json:"unguardedWorkspaceSums"`
	// GoVersionsDiffer is cohere-go's, additive within contract 3 (#10jd42n): the go command's version and the one
	// cohere-go was built with, when a load listed its packages through go list because the two differ.
	GoVersionsDiffer *goVersionsDiffer `json:"goVersionsDiffer"`
	// PlacedPackages is cohere-go's, additive within contract 3 (#hkd0np1): each placed package the run checked in its
	// module, carried for information. The inputs record names what each read there, so the run replays as any other.
	PlacedPackages []string `json:"placedPackages"`
	// PlacedPackagesChecked is cohere-go's, additive within contract 3 (#qabzp0w): how many of PlacedPackages the run
	// judged fresh, absent when it judged none.
	PlacedPackagesChecked int `json:"placedPackagesChecked"`
	// StoreSweep is cohere-go's, additive within contract 3 (#6vbh4x0): what the run's sweep of the project's findings
	// store did, absent when it removed nothing and left nothing.
	StoreSweep *storeSweep `json:"storeSweep"`
}
