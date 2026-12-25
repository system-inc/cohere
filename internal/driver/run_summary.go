package driver

import (
	"fmt"
	"time"
)

// runFinding is one finding, a rule's or a type error, whose rule is then its TypeScript code (TS2322).
// Both views print the same fields: the human line `path:line:col severity rule message`, and `--json`.
type runFinding struct {
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Severity string `json:"severity"`
	Rule     string `json:"rule"`
	// MessageId names which of a rule's messages this is. Empty for a type error.
	MessageId string `json:"messageId,omitempty"`
	Message   string `json:"message"`
	// Runtimes are the runtimes whose programs found this finding, a type error or a rule's, in name order. Absent for
	// one the project's own program found, and for every other finding.
	Runtimes runtimeNames `json:"runtimes,omitempty"`
	// FixHeld is why the fix phase did not make this finding's repair: the runtimes that refused it and what they
	// found (askRuntimes), the type error it would have left (typeGuard), or the comment it would have deleted
	// (heldForComments). Absent for a finding whose repair nobody held, and for every other finding.
	FixHeld fixHeld `json:"fixHeld,omitzero"`
}

// typeScriptSummaryLanguage and formatSummaryLanguage are runSummary.Language for the run in this process: the
// TypeScript pipeline's, and the format project's of a root no TypeScript project holds. An engine's run names its
// own (contractLanguage.Name).
const (
	typeScriptSummaryLanguage = "TypeScript"
	formatSummaryLanguage     = "Format"
)

// runSummary is everything a finished run can say about itself, gathered in one place so every way of
// printing it reads the same facts: the footer a default run ends with, the full account under
// `--verbose`, and whatever comes next. Rendering is kept out of it, and each renderer is thin.
//
// It holds what ran and what it cost, what was found and changed, how much was checked, what the cache
// supplied, and, kept apart because no renderer may drop it, every way the run fell short of checking
// everything.
type runSummary struct {
	// Label is the project's path in a repository with several. Empty for a project checked on its own.
	Label string

	// Language is what the run checked, as `--json` names it: TypeScript, Go or Swift, or Format for the format
	// project of a root no TypeScript project holds (#q5bqgkx). Empty for a summary no project's run made, the folder
	// check's and the combined footer's.
	Language string

	// FormatProject is whether this is the format project of a root no TypeScript project holds, which has no
	// program, so the type check and the lint rules it never runs are no gap in it.
	FormatProject bool

	// Total is the run's wall clock, the number a developer waited for.
	Total time.Duration
	// Graph is how long reading, parsing and binding the program took, zero when no graph was built.
	Graph time.Duration
	// Phases is each phase's outcome and time, as the pipeline recorded them.
	Phases []phaseRecord
	// Rules is the rules that ran.
	Rules int
	// Formatting is the part of the fix phase's time with a format in flight, zero when no formatter ran.
	// The fix phase's own time holds it; the footer shows 🪄 as the rest.
	Formatting time.Duration

	Cache cacheUse
	// PackageCache is what cohere-go's per-package findings cache did, nil for every other run.
	PackageCache *packageCacheUse
	// HeadersUnshared is why a Go run's listings did not share each Go file's header (#fnsk1jv), empty when they
	// shared them and for every other run. A replay started no child, so it carries none.
	HeadersUnshared string
	// GoVersionsDiffer is the go command's version and cohere-go's when a Go run listed its packages through go list
	// because the two differ (#10jd42n), nil when they match and for every other run. Neither a gap nor a failure, so
	// it is apart from Gaps. A replay listed nothing, so it carries none.
	GoVersionsDiffer *goVersionsDiffer
	// StoreSweep is what a Go run's sweep of its project's findings store did (#6vbh4x0), nil when it removed nothing
	// and left nothing and for every other run. Neither a gap nor a failure, so it is apart from Gaps. A replay swept
	// nothing, so it carries none.
	StoreSweep *storeSweep
	// KnownBuilds is a line for each worker that runs a build cohere knows, Next's as OpenNext writes it
	// (settings_file.Workers.NextBuildLines), nil when none does. No workerd rule judges a build's output, and this
	// one is known, so it is neither a gap nor a failure, and is apart from Gaps.
	KnownBuilds []string
	// Builds is every build a Go run checked when it checked more than one, the host's first, nil for a run of one
	// build and every other run. A replay keeps them, since the verdict it repeats was merged from them.
	Builds []checkedBuild
	// BuildsAtOnce is how many of Builds beside the host's ran side by side, 0 when Builds is nil. A replay keeps it
	// with them, as the record of the run that checked them.
	BuildsAtOnce int
	// BuildsWidthLiveBytes is the host's live heap BuildsAtOnce was decided from, 0 when the decision needed none.
	BuildsWidthLiveBytes uint64
	// BuildsWidthFromHostLive is whether that heap alone decided BuildsAtOnce, at the share gate (#ghb3rcn).
	BuildsWidthFromHostLive bool

	TypeErrors int
	Findings   int
	// WarningFindings are included in Findings and reported, but do not fail the verdict.
	WarningFindings int

	// Changed is each file the run rewrote, by fixing, formatting or both: the files it cohered, the
	// brand's verb for altering. WouldChange is the files a `--no-fix` run found a fix or formatting
	// would rewrite, which fail it, its nested repositories' included: a reader that counts the finding
	// lines counts those too, and the release cut's gate holds the two equal.
	Changed     []changedFile
	WouldChange int
	// NestedWouldChange is the part of WouldChange in nested repositories, each a file their own run would
	// rewrite. WouldChangeConsidered is the files this run's fix phase examined, the scope its own part of
	// WouldChange was found in, and NestedWouldChangeConsidered the nested files the formatter read, the
	// scope of NestedWouldChange. Each count is said against its own scope, never the program's files: a run
	// at adamic's root read "6,394 files would change (3,165 checked)", nested drift added to its own and
	// both set against a program that holds neither its JSON nor its Markdown (#hb90yfp).
	NestedWouldChange           int
	WouldChangeConsidered       int
	NestedWouldChangeConsidered int
	// RepairsHeld is the repairs held because a runtime refused them (askRuntimes), because they would have left a type
	// error (typeGuard) or because they would have deleted a comment (heldForComments), counted as the findings that
	// say so when lint runs, and as the fix phase held them when it does not: not a finding of its own,
	// and not a gap, since every finding is still reported.
	RepairsHeld int

	// FormatIgnores is the part of Findings that are format-ignore directives the format phase reported: without a
	// reason, or over a node the formatter prints the same (see format_ignores.go).
	FormatIgnores int

	// FilesInScope is every file the run was to account for. FilesChecked is the ones a phase examined fresh,
	// and FilesCached the ones the cache answered for, so the two are at most FilesInScope, and short of it only
	// by files no phase reached, which a gap names (#1hva1ya); countsAgree holds them to it. The split is the
	// point: a warm run that checked three files and took the rest from the cache must not read like one that
	// checked them all again, and a run that checked none must not read like one that checked them all.
	FilesInScope int
	FilesChecked int
	FilesCached  int
	// PlacedPackages is how many of a Go run's placed packages it judged fresh and how many a replay took from the run
	// cache, which no file count above holds (#qabzp0w). Nil for a run with no placed package and every other run.
	PlacedPackages *placedPackagesUse
	// FilesTypesOnly is the files an ignore naming `"check": "Types"` matched, beside FilesInScope and not in it:
	// type-checked, and never linted or formatted, so a reader sees how much of the program only the type check
	// reads (#cxeq6jw). A file a plain ignore matched is in neither, since it is never checked at all.
	FilesTypesOnly int
	// FilesImported is the files the project imports and its tsconfig doesn't name that were type-checked
	// (program.Graph.ImportedFiles). Like FilesTypesOnly's they are beside FilesInScope and never linted, and the
	// footer and --json count the two together. Apart here, since a run that left out every file of the project's own
	// checked nothing of it, whatever they import.
	FilesImported int
	// LintedByRulesFrom is the files among those checked that an override's `rulesFrom` narrowed, by the sets each
	// narrowing named: linted by those sets' rules alone, so a reader never takes them for fully linted (#xm60qr6).
	// Nil when nothing was narrowed. A replay keeps it, since the verdict it repeats was reached with those rules.
	LintedByRulesFrom []rulesFromFiles
	// NestedOffs is what each nested repository's own settings turn off for its files, by repository (#r1wsj43): the
	// root's footer names each, so a submodule's debt stays visible from the root. Nil when no nested repository's own
	// chain turns anything off. A replay keeps it, since the verdict it repeats was reached under those settings.
	NestedOffs []nestedOffs
	// NestedPins is each nested repository whose own `cohere` pin the running release does not meet, which judged it
	// all the same (#r1wsj43, S6). Nil when there is none. A replay keeps it, since the release that judged it is
	// the one the replay repeats.
	NestedPins []nestedPin
	// ExcludedByIgnorePatterns is how many files a Go project record left out by the settings file's ignorePatterns,
	// by the kind each entry named, "none" for one that named no kind (#en9z6vh). Nil when it left out none.
	ExcludedByIgnorePatterns map[string]int
	// GoModulesIgnored are the Go modules this run's discovery skipped, every Go file of each left out by its
	// ignorePatterns, set beside IgnorePatterns after the run is recorded, as discovery is this run's to say.
	GoModulesIgnored []ignoredGoModule `json:"-"`
	// Nodes is the syntax nodes the run counted. A TypeScript run counts those it walked this run, in the checked files
	// alone, and says its cached files' apart (coverage.NodesReplayed); cohere-go and cohere-swift count every walked
	// file's, the cached ones' included, from what their caches kept (#q5bqgkx).
	Nodes int

	// FormatJoinedFromTestdata is how many of the program's files under a testdata directory the format scope took:
	// the format walk never enters testdata, so these are the files a program compiles there.
	FormatJoinedFromTestdata int

	// Adamic is the run's readiness, nil for a run that did not lint or did not ask. See readiness.go.
	Adamic *readinessSummary

	// AdamicRequested is --adamic-readiness, so a run that asked and could not measure says why.
	AdamicRequested bool

	// Skips is each rule that declined every file it was offered. Whether one is a gap depends on its cover
	// having run, which uncoveredSkips decides once the phases are known, into Gaps.
	Skips []ruleSkip

	Gaps runGaps

	// Withheld is what a Go run withheld of our own rules' findings in generated and copied files, nil for every other
	// run (#gqy2c8a). Not a gap: those files are not ours to restyle, so nothing went unchecked that should have been.
	// A replay keeps it, since the verdict it repeats left those findings out.
	Withheld *withheldFindings

	// Swift is what only a Swift run says of itself, nil for every other run and for a Swift run with nothing to say.
	Swift *swiftSummary

	// ProgramBuilds are the children this invocation built before it checked, which no record or replay keeps,
	// since a build is this invocation's (program_build.go).
	ProgramBuilds []programBuild `json:"-"`

	// IgnorePatterns are the root's ignorePatterns as this invocation's discovery counted them, which no record
	// keeps, since discovery runs again on every run (ignore_account.go). Findings already counts each dead one
	// (unused_ignore.go).
	IgnorePatterns []ignoreAccount `json:"-"`
}

// ruleSkip is a rule that declined every file it was offered: why, and the check that reports the same
// thing in its place, empty when none does.
type ruleSkip struct {
	Rule      string
	Reason    string
	CoveredBy string
}

// uncoveredSkips counts the skips that left something unchecked: every skip with no cover, and every
// covered skip whose cover did not run this run. The one cover today is the types phase, which ran only
// when it ran to its end and lint was not cut off behind it, since a bail is a types phase that stopped
// the run rather than one that stood in for a rule.
func (summary runSummary) uncoveredSkips() int {
	count := 0
	for _, skip := range summary.Skips {
		if skip.CoveredBy == "" || !summary.coverRan(skip.CoveredBy) {
			count++
		}
	}
	return count
}

func (summary runSummary) coverRan(cover string) bool {
	if cover != "types" {
		return false
	}
	typesRan, lintCutOff := false, false
	for _, record := range summary.Phases {
		switch {
		case record.Name == phaseTypes && record.Outcome == outcomeRan:
			typesRan = true
		case record.Name == phaseLint && record.Outcome == outcomeNotReached:
			lintCutOff = true
		}
	}
	return typesRan && !lintCutOff
}

// cohered is the files the run rewrote, which is what the 🪄 and 💅 lines above the footer list.
func (summary runSummary) cohered() int {
	return len(summary.Changed)
}

// countsAgree checks that checked and cached are at most every file in scope, so neither count can drift
// past it unnoticed. The other invariant, that the cohered count is the number of 🪄 and 💅 lines,
// holds by construction, since both come from Changed, and a test pins it.
func (summary runSummary) countsAgree() error {
	if summary.FilesChecked+summary.FilesCached > summary.FilesInScope {
		return fmt.Errorf("%d checked and %d cached are more than the %d files in scope",
			summary.FilesChecked, summary.FilesCached, summary.FilesInScope)
	}
	return nil
}

// changedFile is one file the run rewrote.
type changedFile struct {
	// Path is relative to the project root, as a reader scanning the list would want it.
	Path      string
	Fixed     bool
	Formatted bool
	// FixedBy counts the fixes applied, by the rule that made them.
	FixedBy map[string]int
}

// filesFixed and filesFormatted count the changed files of each kind; a file can be both.
func (summary runSummary) filesFixed() int {
	count := 0
	for _, file := range summary.Changed {
		if file.Fixed {
			count++
		}
	}
	return count
}

func (summary runSummary) filesFormatted() int {
	count := 0
	for _, file := range summary.Changed {
		if file.Formatted {
			count++
		}
	}
	return count
}

// uncheckedContractFile is one file of a child run's gap: the file as the child names it, the child's reason for
// leaving it out, or for not judging it by its typed rules (runGaps.NotJudged), and the language whose child left it,
// which the footer's marker names, "Swift files not checked".
// The format phase's own unchecked files are uncheckedFile (format_only.go), a different fact.
type uncheckedContractFile struct {
	File     string `json:"file"`
	Reason   string `json:"reason"`
	Language string `json:"language"`
}

// notWrittenFile is one file a fix phase did not write: the file as the child reached it, and its real path, outside
// the root. The same fields cohere-go's fix record writes (internal/go_language/contract.NotWrittenFile), so the
// record decodes into it and `--json` writes it as is.
type notWrittenFile struct {
	File     string `json:"file"`
	RealPath string `json:"realPath"`
}

// censusMissedFile is a file a child's load reached that its census never counted, with its package (#hd5bsqh):
// the same fields cohere-go's types record writes (internal/go_language/contract.CensusMissedFile).
type censusMissedFile struct {
	Package string `json:"package"`
	File    string `json:"file"`
}

// withheldCgoFile is one file of a dependency with cgo files whose type errors a Go run withheld: its package,
// the file as the child names it, and how many errors it held. The same fields cohere-go's types record
// writes (internal/go_language/contract.WithheldFile), so the record decodes into it and `--json` writes it as is.
type withheldCgoFile struct {
	Package string `json:"package"`
	File    string `json:"file"`
	Errors  int    `json:"errors"`
}

// phasesNotRun are the check's phases this summary has no record of: fix, types and lint, the opt-in phases
// aside. Asked only of a run that stopped on an error, whose summary holds the phases it reached, if any; a
// replay records no phase and stopped before nothing.
func (summary runSummary) phasesNotRun() []string {
	var missing []string
	for _, name := range phaseOrder {
		if optInPhases[name] {
			continue
		}
		recorded := false
		for _, record := range summary.Phases {
			recorded = recorded || record.Name == name
		}
		if !recorded {
			missing = append(missing, string(name))
		}
	}
	return missing
}

// failed is whether errors, required rewrites, crashes, files the typed rules did not judge, a rule stopped when its
// types ran out, a missing generated file, a finding unaccounted for or a phase that never ran fail the run. A phase
// recorded not reached, or named in Gaps.PhasesNotRun, would have run and did not, so the run exits nonzero and the
// footer and `--json` agree with the exit. A phase nobody asked for is recorded skipped and stays a warning. Warnings
// stay in the finding total without failing it, including when the summary is replayed from the run cache.
func (summary runSummary) failed() bool {
	return summary.TypeErrors > 0 || summary.phaseNotReached() || summary.Findings > summary.WarningFindings ||
		summary.WouldChange > 0 || summary.Gaps.CrashedFiles > 0 || summary.Gaps.RuleCrashes > 0 ||
		len(summary.Gaps.NotJudged) > 0 || len(summary.Gaps.RulesStopped) > 0 ||
		len(summary.Gaps.MissingGenerated) > 0 ||
		summary.Gaps.nothingChecked() || len(summary.Gaps.CensusMissed) > 0 || summary.Gaps.Held != nil ||
		len(summary.Gaps.FindingsUnaccounted) > 0 || summary.Gaps.NoFindingsAccount
}

// phaseNotReached is whether a phase that would have run never got the chance: recorded not reached, or named in
// Gaps.PhasesNotRun because the run stopped before it.
func (summary runSummary) phaseNotReached() bool {
	for _, record := range summary.Phases {
		if record.Outcome == outcomeNotReached {
			return true
		}
	}
	return len(summary.Gaps.PhasesNotRun) > 0
}

// swiftSummary is what only a Swift run says of itself.
type swiftSummary struct {
	// SdkIndexSeed is what the check of the standalone scripts did with the toolchain's SDK index seed, nil when no
	// seed applied, since the check's store was not empty.
	SdkIndexSeed *sdkIndexSeedUse `json:"sdkIndexSeed,omitempty"`
}

// sdkIndexSeedUse is the seed's key, the name of its folder under the user's caches, and whether the run's store was
// seeded from it rather than indexing the SDK afresh.
type sdkIndexSeedUse struct {
	Key string `json:"key"`
	Hit bool   `json:"hit"`
}
