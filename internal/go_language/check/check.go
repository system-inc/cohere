// Package check is cohere-go's lint phase: every enabled rule over the loaded packages once, through
// checker.Analyze, with facts flowing across packages. One broken analyzer never takes the run down and is never
// silent: a panic, an error or a failed prerequisite becomes a crash, which makes the run incomplete, and every
// other rule's findings still come back.
//
// It takes and returns plain values; cohere-go turns them into the lint record and finding records.
package check

import (
	"cmp"
	"errors"
	"fmt"
	"go/token"
	"runtime"
	"slices"
	"strings"
	"time"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/disk_reads"
	"github.com/system-inc/cohere/internal/go_language/bounded"
	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/cgo_translation"
	"github.com/system-inc/cohere/internal/go_language/check/checker"
	"github.com/system-inc/cohere/internal/go_language/fact_reach"
	"github.com/system-inc/cohere/internal/go_language/fact_resolver"
	"github.com/system-inc/cohere/internal/go_language/findings_account"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/build_intermediate_representation"
	"github.com/system-inc/cohere/internal/go_language/rules/dispatch"
	"github.com/system-inc/cohere/internal/go_language/timeline"
	"github.com/system-inc/cohere/internal/go_language/timing"
)

// Options says how a run schedules its work.
type Options struct {
	// SingleThreaded runs one action at a time, for `--single-threaded`; the findings are the same either way.
	SingleThreaded bool

	// Cache is the per-package findings cache the run reads and writes, or nil for a run that does neither, as
	// under `--no-cache`. The findings are the same either way. The load is given it first (see
	// load.PackagesCached), so the packages it holds were never parsed; a session no load was given opens here,
	// over packages the load checked whole.
	Cache *CacheSession

	// Withheld is the load's Loaded.Withheld, which the cache keeps with each package it saves.
	Withheld map[*packages.Package]load.PackageWithheld

	// Root is the run's root, the absolute directory of its go.work or go.mod, inside which a generated file's
	// generator is looked for (ownGenerators): our own rules are judged in a file whose generator is a main package
	// there, since that file's cure is our own generator, and withheld in any other generated file (#fbvjw2m). Empty,
	// as in a run that names no root, every generated file is withheld. The findings cache keeps each file's header
	// words and never this judgment, so an entry is read alike under any root.
	Root string

	// DiskReads is what the look for a generated file's generator asks the disk through, for the run's inputs record,
	// or nil for a run whose reads nobody names.
	DiskReads *disk_reads.Reads

	// Bodiless is the load's Loaded.Bodiless, or Overlap.Bodiless for a run beside the load, which the cache keeps
	// with each package it saves, so a run restoring the package answers a question of a function it declares without
	// a body from its types alone (#b2t9xmf). Nil, every entry says it recorded none, and such a question reloads.
	Bodiless *load.Bodiless

	// FolderPackages is the load's Loaded.FolderPackages, or Overlap.FolderPackages for a run beside the load: whether
	// the package each external test package tests has files in this build, handed every pass on an external test
	// package under rule.FolderPackage (see checker.Options.FolderPackages), and held in that package's cache key
	// (CacheSession.keyInputs), since a rule that judges folders reads it there (#zmryat5). Nil, no pass holds it, and
	// such a rule reports every folder from every package in it, as before.
	FolderPackages *load.FolderPackages

	// Translations are the load's Loaded.Translations, or Overlap.Translations for a run beside the load: where the cgo
	// tool's edits are in each file that imports "C", so what a rule finds in the tool's own code is told from what it
	// finds in the author's (newFinding).
	Translations *cgo_translation.Translations

	// Platform is the target of the build the packages were loaded under, handed every pass under rule.Target, which
	// asmdecl and framepointer judge assembly by. Unset, each pass reads go/build's default context, the process's own.
	Platform rule.Platform

	// ReleaseAnalyzed lets each analyzed package's syntax and type information go once the rules have finished on it,
	// as a dependency's already go, rather than when the run ends; the Result is the same either way. Run then
	// leaves the analyzed packages without their Syntax and TypesInfo, so only a caller that runs once over a load
	// and reads neither afterwards sets it, as cohere-go does. A caller that runs again over the same load, as the
	// tests do over loads they share, leaves it unset.
	ReleaseAnalyzed bool

	// ReadFile is what every rule's pass.ReadFile reads a file through, or nil for the disk. A caller that holds the
	// bytes its load parsed serves them, so a rule that reads the source, as the long-line rule reads every file it
	// is given, reads exactly what the syntax was parsed from and never reads the disk again. The checker still
	// refuses a file the pass was not given.
	ReadFile func(filename string) ([]byte, error)

	// Ready and Abandon run the rules beside the load rather than after it, on a run whose cache has no store, which
	// restores only the standard library from the system cache, decided before the load checks anything: Ready is
	// load.Overlap's, so no rule starts on a package before the load has made it final, and Abandon, closed, starts
	// nothing more and has Run return ErrAbandoned once what started has finished, for a load whose end says the rules
	// must not run at all (see checker.Options).
	Ready   func(*packages.Package) <-chan struct{}
	Abandon <-chan struct{}

	// Timing is the run's collector under `--timing`, which each analyzer's run on each package is measured into, and
	// each dispatched listener's calls, read by its dispatcher under rule.Timed, or nil for a run that did not ask,
	// which measures nothing (#3apgjer). The findings are the same either way.
	Timing *timing.Collector

	// Counted, when not nil, is which files FilesWalked and NodesVisited count, of those the rules were given; nil
	// counts every one. cohere-go leaves out its project's files outside the scope, since a package's file the run
	// excludes is still the package's and read with it, and is not one the run checked. The findings, and the walks
	// the findings cache keeps, are the same either way.
	Counted func(file string) bool

	// Report, when not nil, is an analyzer that is no rule, run beside the rules on every package to analyze: it
	// reports nothing, and its result on each package is in Result.Reports. The findings cache keeps that result with
	// the package, so a package it restores still has one, and an entry written without it is a miss. Under
	// `--duplicates` it is the duplicates report's hasher (#jfvhbj7). Its ResultType must be a pointer to a type gob
	// can encode.
	Report *analysis.Analyzer

	// Reads, when not nil, is the load's Loaded.Reads, or Overlap.Reads for a run beside the load: each package's reads
	// of other packages, which the rules' fact reads join (see checker.Options.Reads), for an extra build to restore
	// the package by (#b2t9xmf). The run marks the packages it cannot vouch for, and hands them all back in
	// Result.Reads. The findings are the same either way.
	Reads map[*packages.Package]*build_reads.Reads

	// Declarations, when not nil, is handed each package checked from source while its syntax and type information are
	// whole, in its type-read walk (checker.Options.Declarations), every package of Reads no action reached included
	// (recordUnreachedTypes), so the must-check census's declarations graph holds every one (#anfjtr3). It needs Reads,
	// whose packages are every package the run walks. It may be handed a package more than once, from two walks at
	// once, and adds each once. Nil, as in every run but that census's, the walks are as they were.
	Declarations func(*packages.Package)

	// WalkSlots, when not nil, are the load's slots (load.Loaded.WalkSlots or load.Overlap.WalkSlots), which each
	// type-read walk takes one of below every package's work, so a walk beside the load never displaces its chain.
	// Nil, the walks take slots of their own, as many as there are cores.
	WalkSlots build_reads.Slots

	// Pool is the run's one set of slots, which every load and check of the run shares, the host's and every extra
	// build's (#ckm0hsp): the checker runs each action under one of them (checker.Options.Pool). Nil, the checker's
	// workers alone bound the actions, one per core.
	Pool *bounded.Pool

	// KeepForBuilds has the run keep, in Result.Host, the entry of each package it analyzed from source whose reads can
	// hold, for its extra builds to restore from (#b2t9xmf). It needs Cache and Reads, and only a run with extra builds
	// sets it, since keeping costs an entry's encoding of each package without a store and its bytes until the builds
	// end.
	KeepForBuilds bool

	// ExportFacts has the run hand back, in Result.Facts, every fact each package's analysis exported, dependencies
	// included, and every answer the fact resolver computed, for the census of facts across builds under
	// `--build-dependence` (#0ghk7vj). The findings are the same either way; only that census sets it, since
	// digesting every fact of a run is work no finding needs.
	ExportFacts bool

	// FactReach has the run hand back, in Result.FactReach, what the host's side of each analyzed package is made of
	// for the facts' reach (#aswfm7a): the answers the run holds, the packages' no-return predicates and the objects
	// whose answers hang on the order the run walked a package in (captureFactReach). Only a host's run with extra
	// builds sets it; the findings are the same either way.
	FactReach bool

	// RecordBodies has U1000's run on each analyzed package record what each function body adds to its graph
	// (#xeafx79), handed back with FactReach's capture of the package (FactReachPackage.Bodies), for an extra build
	// that leaves a body standing to splice the host's record in place of walking it. It needs FactReach, and only a
	// host's run whose extra builds leave bodies standing sets it, so no other run pays for a record. The findings are
	// the same either way.
	RecordBodies bool

	// FactReachPresence, when not nil, is how a run with FactReach reads what each package's bodies hold that the
	// presence rows read, and its marker interfaces, while the package's syntax and type information are whole
	// (FactReachPackage.Presence and Markers): standing_presence's (standing_presence.ReadPackage), which this package
	// never imports, so no rule package's registration rides into a binary that links cohere-go's core (#f5g7ym6).
	// Left nil, the run reads no presence, as a run without FactReach: every package is captured unread
	// (FactReachPackage.PresenceRead), and a build lints it whole.
	FactReachPresence func(read *packages.Package) (map[fact_reach.Place]fact_reach.BodyRecord, []string)

	// BodyRecorder is the analyzer whose action on each package RecordBodies' records are read off, and its reader,
	// for FactReach's capture (FactReachPackage.Bodies): U1000's (unused_code.Analyzer and unused_code.RecordedOf),
	// which this package never imports (#f5g7ym6, #xeafx79). Left unset, the run captures no package's records, as a
	// run without RecordBodies, so every package's side answers no body's record and a build walks every body. Run
	// refuses one with only its analyzer or only its reader set.
	BodyRecorder BodyRecorder

	// Inheritance, when not nil, is an extra build's take of the host's run for its syntax-only rules (#y6q1x2j): each
	// such rule skips each file it inherits and reports the host's findings there as its own (rule.InheritedFiles),
	// handed every pass under rule.Inherited (see checker.Options.Inheritance). Only an extra build restoring from the
	// host's run sets it (HostRun.Inheritance). The findings are the same either way.
	Inheritance rule.Inheritance

	// FactHosts, when not nil, is an extra build's host's side of each package for the facts' reach (#5vbs1np), by the
	// package's ID, nil for a package it lints whole: handed every pass on that package under rule.FactHost (see
	// checker.Options.FactHosts), so standing_facts compares the host's facts and answers with the build's before any
	// rule runs there. It is called from several actions at once. Only an extra build sets it.
	FactHosts func(packageId string) fact_reach.Host

	// FactReachSettle, when not nil, is the analyzer an extra build settles each package's standing bodies by for the
	// facts' reach (#aswfm7a), standing_facts', which this package never imports: rooted beside the rules on every
	// package the run analyzes from source, never on one it restores, its result on each is in
	// Result.FactReachSettled. A run none of whose rules requires ctrlflow roots it nowhere, and says why in
	// Result.FactReachUnsettled (settlingIn). It is no rule and no report: it reports nothing, an entry holds nothing
	// of it, and no cache key and no finding count reads it (checker.Options.Beside), so the findings and the entries
	// are the same either way. Its failure on a package is in Result.FactReachCrashes, never a finding and never a
	// failed run.
	FactReachSettle *analysis.Analyzer

	// Timeline is told each boundary of the run's analysis and its save under `--timeline`, as `check.analyze.begin`
	// and `.end` and `check.save.begin` and `.end`, the analysis holding the findings cache's first wave and its save,
	// nil for a run that did not ask, which tells nothing (#3v2zp7g). A field rather than package state, so two runs in
	// one process never stamp each other's timeline. The findings are the same either way.
	Timeline func(label string)

	// StandingBodies, when not nil, is an extra build's standing bodies (#e4rd5dw): asked once for each package with
	// StandingAfter's result there, what it answers is handed every pass on the package under rule.Standing (see
	// checker.Options.StandingBodies), so a confined rule hears no standing body and reports the host's findings there
	// as its own. StandingAfter, when StandingBodies is set too, is the analyzer every follower's action on a package
	// follows, a dispatcher's and the representation's build (followsStanding) and each of StandingFollowers, and whose
	// result there StandingBodies is asked with, standing_facts' on the census path, which this package never imports.
	// Where it is FactReachSettle and the run roots that nowhere (settlingIn), nothing stands. Both are called from
	// several actions at once. Only an extra build sets them, and no package StandingBodies answers anything for is
	// written to the findings cache (CacheSession.markStood).
	StandingBodies func(packageId string, after any) rule.StandingBodies
	StandingAfter  *analysis.Analyzer

	// StandingFollowers are the analyzers beyond the dispatchers and the representation's build whose action on a
	// package follows StandingAfter's there (followerOf): U1000's on the census path, which splices the host's record
	// of a standing body in place of walking it (#xeafx79), and which this package never imports (#f5g7ym6). Left
	// nil, no other analyzer follows, so U1000 walks every body, standing or not, as it does in a run with nothing
	// standing.
	StandingFollowers []*analysis.Analyzer

	// holdWalk, nil outside tests, is called with each type-read walk's package before it runs (see
	// build_reads.Walks), so a test can read Result.Reads while a walk is held.
	holdWalk func(owner *packages.Package)

	// withholdFactRoot, nil outside tests, names a package the run roots no analyzer that learns facts on though
	// factRootsOf would (#xqbqcbt), so a test can see what the decide makes of a package checked from source that no
	// action reaches.
	withholdFactRoot func(*packages.Package) bool

	// analyzedGraphs, nil outside tests, is handed every graph the run analyzed once the last has finished, so a test
	// can read which actions the run made.
	analyzedGraphs func(graphs []*checker.Graph)

	// KeptDependence and DependenceJoining, nil outside tests, are told of each package the host kept, with what its
	// set is computed from, as the host's pass asks its dependence set (HostRun.computeDependence), and of a reader
	// starting to wait for that pass (HostRun.DependenceComputed), so a test can hold a set and see who waits for it.
	KeptDependence    func(owner *packages.Package, restoring Restoring)
	DependenceJoining func()
}

// ErrorAbandoned is Run's error when Options.Abandon closed before every rule had run, so the result would be partial.
var ErrorAbandoned = errors.New("the rules were abandoned before they finished")

// Finding is one diagnostic of one rule. Positions are of the file as cohere-go read it, not as a `//line`
// directive renames it, so they agree with the edits' offsets and with the suppression comments in that file.
type Finding struct {
	Rule string
	File string

	// Line and Column are 1-based, the column counted in UTF-8 bytes, as go/token counts it.
	Line   int
	Column int

	// EndLine and EndColumn are where the diagnostic's range ends, exclusive, or 0 when the analyzer gave no end.
	EndLine   int
	EndColumn int

	// MessageId is the diagnostic's Category when it has one, which is where our own rules put it, else the
	// ported rule's upstream name, else the analyzer's name.
	MessageId string
	Message   string

	// WrittenByCgo is whether what was found is the cgo tool's making rather than the file's author's: it starts at a
	// name of C's in a file that imports "C" (cgo_translation.Edits), or is in a translation of one that kept the
	// tool's own positions. The run counts it as withheld in a generated file, whoever's rule it is, and never writes
	// it.
	WrittenByCgo bool

	// NamedFiles are the files of the places the rule says its message names (rule.NamedPlace), nil for most, so a
	// finding that names another package's file is known without reading its words (namesForeignFile).
	NamedFiles []string

	Suggestions []Suggestion
}

// Suggestion is one repair an analyzer offered, which cohere-go offers and never applies.
type Suggestion struct {
	Message string
	Edits   []Edit
}

// Edit replaces the bytes from Start to End of File with Text. The offsets are 0-based UTF-8 bytes. File is
// kept because an analyzer may edit a file of the package other than the one its finding is in.
type Edit struct {
	File  string
	Start int
	End   int
	Text  string
}

// Crash is a rule that did not finish on one package. File is the package's first Go file, since a rule runs
// per package and the record names a file.
type Crash struct {
	File  string
	Error string
}

// Result is one run.
//
// The lint record's counts come from here. RulesRun is rulesRun, FilesWalked is filesWalked, NodesVisited is
// nodesVisited, and len(Findings) is findings before suppression. rulesWatchedAndQuiet counts the rules with 0 in
// FindingsByRule that are not in CrashedRules: only such a rule ran on every package it was given and reported
// nothing. A crashed rule also has 0, from the packages it never finished, and counting it quiet would read a
// rule that saw nothing as a rule that found nothing. rulesSilent, the rules
// that listened to no file at all, is cohere-go's to name, since only it knows which rules the config kept from
// every file before they reached this run; a run over no files leaves every rule it was given silent.
type Result struct {
	// Findings are every diagnostic of every rule that finished, but our own rules' in a file generated by another
	// party's tool or copied (see WithheldAsGenerated and WithheldAsCopied), each once by rule, position and message,
	// sorted by file, line, column and rule. A rule that crashed on a package contributes no findings for it, since
	// what it reported before it stopped is not what it would have reported.
	Findings []Finding

	// Crashes are each rule that did not finish on a package, once each, sorted by file.
	Crashes []Crash

	RulesRun int

	// Account is what came of every finding the run's rules made or took from the host's run, up to Findings, which are
	// what it doesn't say was dropped (#p34jyy2). It's this run's alone, so a caller that runs again over a reload, or
	// that stopped the run, drops it with the findings it counted, and only the run that stands is ever counted.
	Account *findings_account.Account

	// FilesWalked is the distinct Go and assembly files of the analyzed packages, the files the rules were given, those
	// Options.Counted keeps.
	FilesWalked int

	// FilesReplayed is, of FilesWalked, the files whose every package holding them the findings cache restored, so no
	// rule ran on them this run and each verdict is the store's (#q5bqgkx). A file of a package the run analyzed from
	// source, a package and its test variant both holding it included, is no replayed file.
	FilesReplayed int

	// NodesVisited is the nodes of one ast.Inspect over those files.
	NodesVisited int

	// FindingsByRule is each rule's number of findings kept, 0 included, by rule name.
	FindingsByRule map[string]int

	// CrashedRules names, once each and sorted, every rule with a crash on at least one package. Whatever its count
	// in FindingsByRule, such a rule is never quiet.
	CrashedRules []string

	// WithheldAsGenerated is, by rule name, how many findings of our own rules were dropped because their file is
	// generated by a tool not the run's own (Options.Root), only for rules that had any. Our own rules are about how we
	// write code, which another party's generator does not answer to, while a vet or tools finding there is still a
	// bug in what we ship, so those stay. A file our own generator writes is judged, since its cure is the generator.
	// Any rule's finding of the cgo tool's making is counted here too (Finding.WrittenByCgo), a vet or tools rule's as
	// well as our own, since the tool wrote what it found.
	// The cohere-go writes these counts into the lint record, so a run over generated files never reads as clean when
	// it withheld what it found there.
	WithheldAsGenerated map[string]int

	// WithheldAsCopied is the same count for files that declare themselves copies of upstream source (see package
	// copied). A copy is foreign code we carry until upstream ships the fix, and restyling it to our convention would
	// bury its diff against upstream, the one thing about it a reader needs; vet, tools and staticcheck still judge it.
	// A file both generated and copied is counted as generated.
	WithheldAsCopied map[string]int

	// Cache is what the per-package findings cache did, all zero on a run without it.
	Cache CacheCounts

	// Reports is Options.Report's result on each analyzed package it finished on, live or restored, nil without one.
	// ReportCrashes are the packages it did not finish on, as Crashes says a rule's, which it never joins: the report
	// is no rule, and its crash leaves the lint phase's verdict whole.
	Reports       map[*packages.Package]any
	ReportCrashes []Crash

	// ReportsRestored is how many of Reports came from the findings cache rather than from an analysis this run.
	ReportsRestored int

	// FactReachSettled is Options.FactReachSettle's result on each package the run analyzed from source that it
	// finished on, by package ID, nil without it. FactReachCrashes are the packages it did not finish on, as Crashes
	// says a rule's, which it never joins: it is no rule, and its crash leaves the lint phase's verdict whole.
	FactReachSettled map[string]any
	FactReachCrashes []Crash

	// FactReachUnsettled is why the run rooted no Options.FactReachSettle though it was set, empty when it did or was
	// not asked to: "ctrlflow not in the run", for rules none of which requires ctrlflow (settlingIn).
	FactReachUnsettled string

	// Reloads are the IDs of the packages a question of a fact computed on demand reached restored, with no answer
	// stored, sorted (#w7zmvat wave 3). Each question was answered with a placeholder, and its pass ran on, so one run
	// names every package its passes need; the result is not the run's, and every package handed a placeholder is a
	// crash in it, never clean. The caller has the session reload them (CacheSession.Reload) and loads and runs again.
	Reloads []string

	// Replays is how many questions of a fact computed on demand the run answered by replaying the push's walk of a
	// package, every kind's (fact_resolver.Counts' Fallbacks), with the cache or without.
	Replays int

	// Reads is Options.Reads, each package's type reads from the load and fact reads from the rules in one, a package
	// marked never when a finding on it names a file not its own, which can change with a line of another package, or
	// when the findings cache restored it, so its rules read nothing this run. Nil when Options.Reads is. The type
	// reads are walked beside the run, and Run returns without waiting for them, so Reads is whole only once
	// ReadWalks.Wait has returned: every reader of Reads waits first.
	Reads map[*packages.Package]*build_reads.Reads

	// ReadWalks are the type-read walks Run left running, nil when Options.Reads is (see Reads).
	ReadWalks *build_reads.Walks

	// Facts are every fact the run's analyses exported under Options.ExportFacts (exportedFacts), nil without it.
	Facts []ExportedFact

	// RestoredAnswers are, under Options.ExportFacts, the answers the run's store holds of each package it restored,
	// as the resolver reads them, so a census can read a restored package's answers by objectpath (#ss4t5g6). Nil
	// without it, and for a package the store holds none of.
	RestoredAnswers map[*packages.Package]*fact_resolver.Answers

	// FactReach is what the run held of its facts for the facts' reach under Options.FactReach (captureFactReach), nil
	// without it.
	FactReach *FactReachCapture

	// Host is what the run kept for its extra builds under Options.KeepForBuilds, nil without it, and FromHost what an
	// extra build's session restored from the host's run (CacheSession.RestoreFromHost), all zero without one.
	Host     *HostRun
	FromHost HostRestoreCounts

	Elapsed time.Duration
}

// findingKey is what makes two findings the same finding.
type findingKey struct {
	rule    string
	file    string
	line    int
	column  int
	message string
}

// Run runs every rule over the analyzed packages, which are load.Loaded.Packages, loaded with every dependency
// from source. The rules are the enabled ones. It returns an error only when the rules cannot be run at all;
// what a rule gets wrong on a package is a Crash. The packages below analyzed come back without their syntax and
// type information, which the run let go once their facts were learned.
//
// With options.Cache, a package the cache holds is restored rather than analyzed: Analyze is given only the packages
// that missed, a restored package's facts reach the importers that missed as a run's would, and a restored package
// to analyze gives its findings and its files' walk from its entry, into the same dedupe and withholding as live
// ones. Every package that missed, with no load error and on which every action finished without one, is written
// once the graph has finished.
func Run(analyzed []*packages.Package, rules []rule.Rule, options Options) (*Result, error) {
	started := time.Now()
	ruleOf := make(map[*analysis.Analyzer]rule.Rule, len(rules))
	analyzers := make([]*analysis.Analyzer, 0, len(rules))
	for _, enabled := range rules {
		if enabled.Analyzer == nil {
			return nil, fmt.Errorf("running rule %s: it has no analyzer", enabled.Name)
		}
		if earlier, taken := ruleOf[enabled.Analyzer]; taken {
			return nil, fmt.Errorf("running rules %s and %s: they share analyzer %s, so no finding could say "+
				"which rule it is", earlier.Name, enabled.Name, enabled.Analyzer.Name)
		}
		ruleOf[enabled.Analyzer] = enabled
		analyzers = append(analyzers, enabled.Analyzer)
	}
	// roots are what the checker runs on every package to analyze: the rules, and the report beside them.
	roots := analyzers
	if options.Report != nil {
		// A root listed twice has one action per package, which rootActions files under its last index alone, leaving
		// the other's empty.
		if reporting, isRule := ruleOf[options.Report]; isRule {
			return nil, fmt.Errorf("running report %s: it is the analyzer of rule %s, so the run could not tell the "+
				"report's result from the rule's", options.Report.Name, reporting.Name)
		}
		roots = append(slices.Clone(analyzers), options.Report)
	}
	// The analyzer the facts' reach settles by, only beside rules that run ctrlflow (settlingIn), is rooted apart from
	// roots (checker.Options.Beside), which a rule's or the report's own root on a package would be instead.
	settler, unsettled := settlingIn(analyzers, options.FactReachSettle)
	if settle := options.FactReachSettle; settle != nil {
		if settling, isRule := ruleOf[settle]; isRule {
			return nil, fmt.Errorf("settling the facts' reach by %s: it is the analyzer of rule %s, so the run could "+
				"not tell its result from the rule's", settle.Name, settling.Name)
		}
		if settle == options.Report {
			return nil, fmt.Errorf("settling the facts' reach by %s: it is the run's report", settle.Name)
		}
	}
	wrapped := roots
	if settler != nil {
		wrapped = append(slices.Clone(roots), settler)
	}
	if wrapError := wrapRuns(wrapped); wrapError != nil {
		return nil, wrapError
	}
	record := &walkRecord{files: map[*packages.Package][]storedFile{}}
	if options.RecordBodies && !options.FactReach {
		return nil, errors.New("recording the bodies U1000 walks: the run captures no facts' reach, the one thing " +
			"that hands the records back, so every record would be made and let go")
	}
	if (options.BodyRecorder.Analyzer == nil) != (options.BodyRecorder.RecordedOf == nil) {
		return nil, errors.New("capturing the bodies' records: the body recorder names only its analyzer or only " +
			"its reader, so no action's records could be read")
	}
	if options.Declarations != nil && options.Reads == nil {
		return nil, errors.New("handing on the packages' declarations: the run records no reads, whose packages are " +
			"every one a walk reaches, so a package no action reached would be handed on by none")
	}
	if hostError := restoringFromHostRefuses(options); hostError != nil {
		return nil, hostError
	}
	if options.Ready != nil && options.Cache != nil && options.Cache.HasStore() {
		return nil, errors.New("running the rules beside the load: the findings cache's store restores packages the " +
			"load never checks and analyzes in waves, so a run with it waits for the load")
	}
	checkerOptions := DispatchOptions()
	checkerOptions.Sequential, checkerOptions.ReadFile = options.SingleThreaded, options.ReadFile
	checkerOptions.Ready, checkerOptions.Abandon = options.Ready, options.Abandon
	// Timed hands each dispatcher the run's collector, so it bills each listener's calls to the listener's rule.
	checkerOptions.Timing, checkerOptions.Timed = options.Timing, rule.Timed
	checkerOptions.Reads = options.Reads
	checkerOptions.Declarations = options.Declarations
	checkerOptions.Inheritance = options.Inheritance
	checkerOptions.FactHosts = options.FactHosts
	// The same table the findings cache keys an external test package's entry on (CacheSession.keyInputs), so a pass
	// never reads a bit its entry was not keyed by.
	if options.FolderPackages != nil {
		checkerOptions.FolderPackages = options.FolderPackages.HasFiles
	}
	if options.Platform != (rule.Platform{}) {
		checkerOptions.Platform = options.Platform
	}
	checkerOptions.RecordBodies = options.RecordBodies
	checkerOptions.FollowsStanding = followerOf(options.StandingFollowers)
	// The standing bodies follow StandingAfter, on the census path the analyzer the facts' reach settles by, so a run
	// that roots that nowhere (settlingIn) hands none: following it there would run it, and the answers it learns would
	// reach the entries.
	if options.StandingAfter == nil || options.StandingAfter != options.FactReachSettle || settler != nil {
		checkerOptions.StandingBodies, checkerOptions.StandingAfter = options.StandingBodies, options.StandingAfter
	}
	checkerOptions.Beside = settler
	checkerOptions.ListingsRead = listingsRead
	checkerOptions.Pool = options.Pool
	// The walks run beside the rules, and on past Run's return, so no package's walk sits at the end of the run's
	// chain; whoever reads the reads waits for them (Result.ReadWalks).
	var walks *build_reads.Walks
	if options.Reads != nil {
		walks = build_reads.NewWalks(runtime.GOMAXPROCS(0), options.WalkSlots, options.holdWalk, nil)
		checkerOptions.Walks = walks
	}
	if options.ReleaseAnalyzed {
		checkerOptions.Finished = record.take
	}
	// The run's resolver, which reads and keeps answers in the session's store once the session has restored (below).
	resolver := fact_resolver.New(nil)
	checkerOptions.Resolver = resolver
	// A run whose capture the body differential reads records who asked each answer (FactReachCapture.Askers), on
	// every resolver it asks through, before any pass runs.
	// And reads what each body holds that the presence rows read, while each package's syntax is whole: no later point
	// holds it (checker.Options.BodiesRead).
	// A run handed no reader reads none, and its presence stays nil, which reads as no presence at all.
	var presence *factReachPresence
	if options.FactReach {
		resolver.RecordAskers()
	}
	if options.FactReach && options.FactReachPresence != nil {
		presence = &factReachPresence{reader: options.FactReachPresence,
			read: map[string]map[fact_reach.Place]fact_reach.BodyRecord{}, markers: map[string][]string{}}
		checkerOptions.BodiesRead = presence.readBodies
	}
	session := options.Cache
	// A package anything stands in is never written to the store, whose entry would carry the host's findings there.
	if answer := checkerOptions.StandingBodies; answer != nil && session != nil {
		checkerOptions.StandingBodies = func(packageId string, after any) rule.StandingBodies {
			standing := answer(packageId, after)
			if standing != nil {
				session.markStood(packageId)
			}
			return standing
		}
	}
	if options.Report != nil && session != nil && session.known != nil && !session.known.reports[options.Report] {
		// Its entries would hold no report, and a package they restored would come back without one.
		return nil, fmt.Errorf("running report %s: the findings cache was opened without it", options.Report.Name)
	}
	toAnalyze := analyzed
	var graphs []*checker.Graph
	if session != nil {
		if !session.opened {
			var reachable []*packages.Package
			packages.Visit(analyzed, nil, func(visited *packages.Package) { reachable = append(reachable, visited) })
			session.Restore(load.LoaderSource, LoadedSizes(reachable), reachable, analyzed, options.FolderPackages)
		}
		// The resolver reads answers of the packages the session restored, and keeps those it computes for the store.
		// It is made once the session has restored, which lets go of the last run's. Under a run beside the load the
		// packages' types are not final yet, so only each restored package is known, once an action on it restores
		// it, and no store answers a package the run learns, which has none there.
		resolver = fact_resolver.New(session)
		checkerOptions.Resolver, session.resolver = resolver, resolver
		session.translations = options.Translations
		if options.FactReach {
			resolver.RecordAskers()
		}
		session.bodiless = options.Bodiless
		if options.Ready == nil {
			packages.Visit(analyzed, nil, func(visited *packages.Package) { session.know(visited) })
		}
		checkerOptions.Restored, checkerOptions.Restore = session.restoredInWave, session.restore
		// The first wave is analysis too, of the misses with no miss below them, and the save of what it analyzed, so
		// the check's analysis begins before it.
		timeline.Tell(options.Timeline, "check.analyze.begin")
		firstGraph, waveError := session.firstWave(roots, checkerOptions, options.Withheld)
		if waveError != nil {
			return nil, waveError
		}
		if firstGraph != nil {
			graphs = append(graphs, firstGraph)
		}
		// Every package to analyze that a wave restores is left out of the graph, one restored from the host's run
		// too: its findings, report and files come from its entry (gatheredPackage, reportsOf, analyzedFiles), and the
		// decide reads its facts from its entry (buildFacts), so a root on it, and the chain of fact analyzers such a
		// root seeded over what it imports, ran actions nothing read (#xqbqcbt). It is still reached, restored, where
		// a pass above it inherits its facts.
		toAnalyze = slices.DeleteFunc(slices.Clone(analyzed), session.restoredInWave)
		checkerOptions.FactRoots, checkerOptions.FactRootAnalyzers = factRootsOf(analyzed, toAnalyze, session,
			options.withholdFactRoot)
		// A session without a store counts only what it restored from the system cache, as a run without the cache
		// counts no wave.
		if (len(toAnalyze) > 0 || len(checkerOptions.FactRoots) > 0) && session.HasStore() {
			session.counts.Waves++
		}
	}
	if session == nil {
		timeline.Tell(options.Timeline, "check.analyze.begin")
	}
	graph, analyzeError := checker.Analyze(roots, toAnalyze, checkerOptions)
	timeline.Tell(options.Timeline, "check.analyze.end")
	if analyzeError != nil {
		return nil, fmt.Errorf("analyzing %d packages: %w", len(toAnalyze), analyzeError)
	}
	if abandoned(options.Abandon) {
		return nil, ErrorAbandoned
	}
	graphs = append(graphs, graph)
	if options.analyzedGraphs != nil {
		options.analyzedGraphs(graphs)
	}
	recordUnreachedTypes(options.Reads, options.Ready, walks, options.Declarations)
	// What the packages restored from the host's run read of other packages' answers is decided now, with no pass
	// running, before anything is saved over them.
	var hostReloads []string
	if session != nil {
		hostReloads = session.decideHostRestores(graphs)
	}
	rootsOf := rootActions(roots, analyzed, graphs)

	result := &Result{
		ReadWalks:           walks,
		RulesRun:            len(rules),
		FindingsByRule:      make(map[string]int, len(rules)),
		WithheldAsGenerated: map[string]int{},
		WithheldAsCopied:    map[string]int{},
	}
	for _, enabled := range rules {
		result.FindingsByRule[enabled.Name] = 0
	}
	files, restored := analyzedFiles(analyzed, session, record)
	generated, copies := withheldFiles(files, newOwnGenerators(options.Root, options.DiskReads))
	// known is every file of the load, which a finding's message is read for (see namesForeignFile), made only
	// once a package whose reads are recorded has a finding.
	var loadedFiles *knownFiles
	known := func() *knownFiles {
		if loadedFiles == nil {
			loadedFiles = newKnownFiles()
			packages.Visit(analyzed, nil, loadedFiles.addPackage)
		}
		return loadedFiles
	}
	// What the gather reads of each analyzed package, by its index in analyzed, read once rather than once per
	// analyzer.
	gathering := make([]gatheredPackage, len(analyzed))
	for index, analyzedPackage := range analyzed {
		gathering[index] = gatheredPackage{restored: session.restoredOf(analyzedPackage),
			reads: options.Reads[analyzedPackage]}
	}
	account := madeFindings(analyzers, ruleOf, analyzed, gathering, rootsOf, session, files)
	result.Account = account
	// found is each analyzer's findings on each package, by the analyzer's index in analyzers and the package's in
	// analyzed, nil where it crashed, all of them gathered before any is kept, so the findings kept and the set they
	// are deduplicated in are allocated once at their whole size.
	found := make([][][]Finding, len(analyzers))
	foundCount := 0
	seenCrashes := map[Crash]bool{}
	for analyzerIndex, analyzer := range analyzers {
		analyzerRule := ruleOf[analyzer]
		found[analyzerIndex] = make([][]Finding, len(analyzed))
		for packageIndex, analyzedPackage := range analyzed {
			gathered := &gathering[packageIndex]
			var packageFound []Finding
			if gathered.restored != nil {
				// An entry short of a rule the run asks is a miss before it reaches here (dropShortHits). One that
				// reached here all the same holds neither the rule's findings nor how many it made, so it would read as
				// a rule that found nothing, and as an account that adds up.
				held, isHeld := gathered.restored.analyses[analyzer]
				if !isHeld {
					return nil, fmt.Errorf("reading the analysis of %s: the entry it was restored from holds none of "+
						"analyzer %s", analyzedPackage.ID, analyzer.Name)
				}
				packageFound = held.findings
			} else {
				action := rootsOf[analyzerIndex][packageIndex]
				if action == nil {
					return nil, fmt.Errorf("reading the analysis of %s: analyzer %s has no action on it",
						analyzedPackage.ID, analyzer.Name)
				}
				if action.Err != nil {
					crash := Crash{File: firstFile(action.Package), Error: crashSentence(analyzerRule, action)}
					if !seenCrashes[crash] {
						seenCrashes[crash] = true
						result.Crashes = append(result.Crashes, crash)
					}
					if !slices.Contains(result.CrashedRules, analyzerRule.Name) {
						result.CrashedRules = append(result.CrashedRules, analyzerRule.Name)
					}
					crashedFindings(account, analyzerRule.Name, action.Tally())
					continue
				}
				packageFound = actionFindings(analyzerRule, action, options.Translations)
				for file, count := range action.Tally().Replaced {
					account.Dropped(findings_account.ReplacedByHost, analyzerRule.Name, file, count)
				}
			}
			if gathered.reads != nil && len(packageFound) > 0 {
				gathered.markForeignFindings(analyzedPackage, packageFound, known)
			}
			found[analyzerIndex][packageIndex] = packageFound
			foundCount += len(packageFound)
		}
	}
	// A file that imports "C" and whose translation was not read as it: what the rules found there has no place in the
	// file, so the run says so, as it says a rule that did not finish.
	for _, analyzedPackage := range analyzed {
		for _, unplaced := range options.Translations.UnplacedAmong(analyzedPackage.CompiledGoFiles) {
			account.Unread(unplaced.Translation)
			crash := Crash{File: unplaced.Written, Error: "cohere could not read cgo's translation of this file as " +
				"the file, so nothing a rule finds in it is reported: " + unplaced.Reason}
			if !seenCrashes[crash] {
				seenCrashes[crash] = true
				result.Crashes = append(result.Crashes, crash)
			}
		}
	}
	result.Findings = make([]Finding, 0, foundCount)
	seenFindings := make(map[findingKey]bool, foundCount)
	// In the order of graph.Roots, each analyzer over each package, so of two findings alike the one kept is the
	// one a run without the cache keeps.
	for analyzerIndex, analyzer := range analyzers {
		analyzerRule := ruleOf[analyzer]
		for _, packageFound := range found[analyzerIndex] {
			for _, finding := range packageFound {
				key := findingKey{finding.Rule, finding.File, finding.Line, finding.Column, finding.Message}
				if seenFindings[key] {
					account.Dropped(findings_account.Duplicate, finding.Rule, finding.File, 1)
					continue
				}
				seenFindings[key] = true
				if finding.WrittenByCgo || analyzerRule.Origin == rule.OriginOwn && generated[finding.File] {
					result.WithheldAsGenerated[finding.Rule]++
					withheldAs := findings_account.Generated
					if finding.WrittenByCgo {
						withheldAs = findings_account.WrittenByCgo
					}
					account.Dropped(withheldAs, finding.Rule, finding.File, 1)
					continue
				}
				if analyzerRule.Origin == rule.OriginOwn && copies[finding.File] {
					result.WithheldAsCopied[finding.Rule]++
					account.Dropped(findings_account.Copied, finding.Rule, finding.File, 1)
					continue
				}
				result.Findings = append(result.Findings, finding)
				result.FindingsByRule[finding.Rule]++
			}
		}
	}
	// A run that kept none hands back no slice at all, as one that never allocated it did.
	if len(result.Findings) == 0 {
		result.Findings = nil
	}
	if settler != nil {
		result.FactReachSettled, result.FactReachCrashes = settledOf(graphs)
	}
	result.FactReachUnsettled = unsettled
	if options.Report != nil {
		// The report is the last of roots.
		result.Reports, result.ReportCrashes, result.ReportsRestored = reportsOf(options.Report, analyzed, session,
			rootsOf[len(roots)-1])
	}
	slices.SortFunc(result.Findings, func(left, right Finding) int {
		return cmp.Or(
			cmp.Compare(left.File, right.File),
			cmp.Compare(left.Line, right.Line),
			cmp.Compare(left.Column, right.Column),
			cmp.Compare(left.Rule, right.Rule),
			// The rest only breaks ties, so the same input always reads the same.
			cmp.Compare(left.Message, right.Message),
		)
	})
	if session != nil {
		missingAnswers := session.reloadsOf(session.resolver)
		session.noteReloadReasons(missingAnswers, hostReloads)
		// A package restored from the host's run whose facts or answers do not hold here has no syntax to analyze, so
		// the build is loaded again with it checked from source, as a question's reload loads its package.
		result.Reloads = slices.Compact(slices.Sorted(slices.Values(append(missingAnswers, hostReloads...))))
	}
	if len(result.Reloads) > 0 {
		// The pipeline runs again over a load that checks the reloads from source and drops this result, but a caller
		// that does not must never read it as clean: each package handed a placeholder ran on a guess.
		for _, analyzedPackage := range analyzed {
			if analyzedPackage.Types != nil && resolver.Unsure(analyzedPackage.Types) {
				result.Crashes = append(result.Crashes, Crash{File: firstFile(analyzedPackage), Error: fmt.Sprintf(
					"the rules on %s were handed placeholders for answers of %s, which the run must load from "+
						"source, so it runs again", analyzedPackage.ID, strings.Join(result.Reloads, ", "))})
			}
		}
	}
	slices.SortFunc(result.Crashes, func(left, right Crash) int {
		return cmp.Or(cmp.Compare(left.File, right.File), cmp.Compare(left.Error, right.Error))
	})
	slices.Sort(result.CrashedRules)
	result.FilesWalked, result.NodesVisited = walk(files, options.Counted)
	result.FilesReplayed = replayedFiles(files, restored, options.Counted)
	assemblyWalked, assemblyReplayed := walkedAssembly(analyzed, restored, options.Counted)
	result.FilesWalked += assemblyWalked
	result.FilesReplayed += assemblyReplayed
	result.Replays = int(resolver.Fallbacks())
	if options.Reads != nil {
		for recorded, reads := range options.Reads {
			// A package an earlier wave of this run analyzed recorded its reads then; one the cache restored ran
			// nothing, and its entry keeps no reads yet.
			if session != nil && session.restored(recorded) {
				reads.MarkNever(build_reads.RestoredFromCache)
			}
		}
		result.Reads = options.Reads
	}
	// Beside the load, nothing is read, saved or kept of a package before the load has made it final, and nothing at
	// all once the pass is abandoned (awaitLoaded): a restored package's facts and answers read its types, which the
	// load sets from export data on its own goroutine (#641hyrh).
	if session != nil && options.Ready != nil && !session.awaitLoaded(options.Ready, options.Abandon) {
		return nil, ErrorAbandoned
	}
	// A restored package's facts by path and its answers are read before the run keeps its packages for the extra
	// builds, which lets the session's answers go.
	var unnamedFacts []ExportedFact
	var restoredAnswers map[*packages.Package]*fact_resolver.Answers
	if options.ExportFacts && session != nil {
		unnamedFacts, restoredAnswers = session.unnamedFacts(), session.restoredAnswers()
	}
	// Read as the rules' passes left the resolver, before the save computes packages whole for the store: that replays
	// walks no rule asked for and keeps an answer of every function they judge, which no body's rules read.
	if options.FactReach {
		result.FactReach = captureFactReach(resolver, analyzed, graphs, presence, options.BodyRecorder)
	}
	if session != nil {
		timeline.Tell(options.Timeline, "check.save.begin")
		session.save(graph, options.Withheld, files)
		timeline.Tell(options.Timeline, "check.save.end")
		result.Cache = session.counts
		result.FromHost = session.hostCounts()
		if options.KeepForBuilds && options.Reads != nil {
			result.Host = session.keepForBuilds(graphs, analyzed, options.Reads, options.Withheld, files,
				gatheredFindingsOf(analyzers, analyzed, gathering, rootsOf, found), walks,
				options.KeptDependence)
			if result.Host != nil {
				result.Host.joining = options.DependenceJoining
			}
		}
	}
	if options.ExportFacts {
		result.Facts = append(exportedFacts(graphs), computedAnswers(resolver, analyzed)...)
		result.Facts = append(result.Facts, unnamedFacts...)
		result.RestoredAnswers = restoredAnswers
	}
	result.Elapsed = time.Since(started)
	return result, nil
}

// recordUnreachedTypes starts, on walks, the walk of the type reads of each package of reads that no action reached,
// so nothing walked them as its last action finished (checker.Options.Reads): a dependency no analyzer that learns
// facts runs on, or a root the run does not analyze. Its type information and syntax are still whole, since only the
// checker lets them go, and only for a package it ran on. A package whose walk is claimed already, or marked never, is
// passed over, and one with no type information, whose types came from export data, is left to the load, which marks it
// never. Beside the load, ready is Options.Ready: a package no action reached may still be in its check, as a root the
// run does not analyze can be, so each is read only once it is final.
//
// Every package then ends its run in one of three ways. One checked from source and reached by an action is walked
// by the checker; one checked from source and reached by none, here; one the load knows can never be restored (types
// alone, cgo) or restored from the findings cache, marked never by the load or by Run.
//
// Under declarations (Options.Declarations), each walk here hands its package on first, and a package whose reads are
// claimed already that no walk was started for, one marked never that no action reached, is walked for its
// declarations alone, but for one the findings cache restored, which has none; declarations itself passes over a
// package with no type information, read once the walk runs.
func recordUnreachedTypes(
	reads map[*packages.Package]*build_reads.Reads,
	ready func(*packages.Package) <-chan struct{},
	walks *build_reads.Walks,
	declarations func(*packages.Package),
) {
	for unreached, packageReads := range reads {
		var final <-chan struct{}
		if ready != nil {
			final = ready(unreached)
		}
		if packageReads.Claimed() {
			// The checker walks every package it ran on, so a walk not started is of a package no action reached. One
			// the findings cache restored has no type information to add, so it is walked for nothing.
			if declarations != nil && !walks.Started(unreached) &&
				packageReads.Never() != build_reads.RestoredFromCache {
				walks.Go(unreached, final, func() { declarations(unreached) })
			}
			continue
		}
		walks.Go(unreached, final, func() {
			if declarations != nil {
				declarations(unreached)
			}
			if !packageReads.Claim() || unreached.TypesInfo == nil {
				return
			}
			packageReads.Record(unreached.Types, unreached.TypesInfo, unreached.Syntax)
		})
	}
}

// rootActions is each root action of graphs, by its analyzer's index in roots and then its package's index in analyzed,
// nil where no graph ran one. A later graph's action on a package is the one that counts: the second wave analyzes
// again a package of the first that it could not restore. A root on a package analyzed does not hold, as a first
// wave's on a package below them, is one the gather never reads.
func rootActions(
	roots []*analysis.Analyzer,
	analyzed []*packages.Package,
	graphs []*checker.Graph,
) [][]*checker.Action {
	analyzerIndex := make(map[*analysis.Analyzer]int, len(roots))
	for index, root := range roots {
		analyzerIndex[root] = index
	}
	// A package listed twice gets its action at every index it is listed at, since the gather reads each one.
	packageIndexes := make(map[*packages.Package][]int, len(analyzed))
	for index, analyzedPackage := range analyzed {
		packageIndexes[analyzedPackage] = append(packageIndexes[analyzedPackage], index)
	}
	actions := make([][]*checker.Action, len(roots))
	for index := range actions {
		actions[index] = make([]*checker.Action, len(analyzed))
	}
	for _, graph := range graphs {
		for _, action := range graph.Roots {
			rootIndex, isRoot := analyzerIndex[action.Analyzer]
			if !isRoot {
				continue
			}
			for _, packageIndex := range packageIndexes[action.Package] {
				actions[rootIndex][packageIndex] = action
			}
		}
	}
	return actions
}

// gatheredFindingsOf gives the findings the gather made of a root action's diagnostics, found by the analyzer's index
// in analyzers and the package's in analyzed, for an action the gather converted: a rule's on a package the findings
// cache did not restore, which rootsOf holds. Any other action, a dependency's or one a restored entry stood for, it
// has none of.
func gatheredFindingsOf(
	analyzers []*analysis.Analyzer,
	analyzed []*packages.Package,
	gathering []gatheredPackage,
	rootsOf [][]*checker.Action,
	found [][][]Finding,
) func(action *checker.Action) ([]Finding, bool) {
	analyzerIndexes := make(map[*analysis.Analyzer]int, len(analyzers))
	for index, analyzer := range analyzers {
		analyzerIndexes[analyzer] = index
	}
	packageIndexes := make(map[*packages.Package]int, len(analyzed))
	for index, analyzedPackage := range analyzed {
		// A package listed twice was gathered alike at each index, so its first is read.
		if _, listed := packageIndexes[analyzedPackage]; !listed {
			packageIndexes[analyzedPackage] = index
		}
	}
	return func(action *checker.Action) ([]Finding, bool) {
		analyzerIndex, isRule := analyzerIndexes[action.Analyzer]
		packageIndex, isAnalyzed := packageIndexes[action.Package]
		if !isRule || !isAnalyzed || gathering[packageIndex].restored != nil ||
			rootsOf[analyzerIndex][packageIndex] != action {
			return nil, false
		}
		return found[analyzerIndex][packageIndex], true
	}
}

// abandoned is whether abandon is closed, never for a nil one.
func abandoned(abandon <-chan struct{}) bool {
	select {
	case <-abandon:
		return true
	default:
		return false
	}
}

// DispatchOptions is new checker options holding what cohere-go's dispatchers read of the checker, as every run of the
// rules sets it, Run's and the parity harness's alike, so a port's tests run its rule as cohere-go does. Dependents
// hands each dispatcher the rules of this run that require it on a package, so it calls only their listeners, never
// those of a rule the run left out that registered on it all the same, and cohere-go's own representation records the
// expression map only where a rule that reads it runs. Failed and Tolerant let a dispatcher run past a listener's
// requirement failing on a package, so only that listener's rule fails there, as it did walking by itself, never every
// rule on the dispatcher. ForDependents keeps a dispatcher's requirement for its listeners only where a rule of this
// run requires it too, so what only a left-out rule reads never runs. Resolver is a new fact resolver, one for the run
// the options are made for, in which a fact asked on demand, as function_purity's, is computed (#w7zmvat), with no
// store, which Run gives the resolver of a run with the findings cache. Recorded hands each rule its package's reads,
// to record its lookups of other packages in, once Run sets Reads (#b2t9xmf). Modules hands each rule the module of
// each package of its package's import closure (#jqmhr86). Inherited hands each syntax-only rule the
// host's findings it inherits, once Run sets Inheritance (#y6q1x2j). FactHost hands each pass on a package the host's
// side of it for the facts' reach, once Run sets FactHosts (#5vbs1np). BodyRecords hands each pass the host's ask that
// U1000 record its bodies, once Run sets RecordBodies (#xeafx79). Standing hands each pass on a package what
// stands there, once Run sets StandingBodies (#e4rd5dw), and FollowsStanding names the actions that follow
// StandingAfter's there: each dispatcher's, and the representation's build, which then leaves unbuilt what stands for
// every rule its dispatcher starts (followsStanding), and Run's adds its Options.StandingFollowers (followerOf).
// FolderPackage hands each pass on an external test package whether the package it tests has files in the build, once
// Run sets FolderPackages (#zmryat5). Target hands each pass the platform of the build it is of, once Run sets
// Platform. Reported has every finding a pass is given counted as its rule reports it, and hands each pass the tallies
// (#p34jyy2).
func DispatchOptions() *checker.Options {
	return &checker.Options{
		Dependents:      rule.Dependents,
		Failed:          rule.Failed,
		Tolerant:        dispatch.IsDispatcher,
		ForDependents:   dispatch.ListenerRequirement,
		Resolver:        fact_resolver.New(nil),
		Resolved:        rule.Resolved,
		Recorded:        rule.Recorded,
		Modules:         rule.Modules,
		Inherited:       rule.Inherited,
		FactHost:        rule.FactHost,
		BodyRecords:     rule.BodyRecords,
		Standing:        rule.Standing,
		FollowsStanding: followsStanding,
		FolderPackage:   rule.FolderPackage,
		Target:          rule.Target,
		Reported:        rule.Reported,
	}
}

// followsStanding is whether analyzer's action on a package follows checker.Options.StandingAfter's there (#e4rd5dw):
// a dispatcher's, whose confined rules hear no standing body, and build_intermediate_representation's, so the
// representation is built less what stands for every rule its dispatcher starts rather than whole. Neither is
// required by standing_facts, the analyzer the census path follows, so no follower waits on itself.
func followsStanding(analyzer *analysis.Analyzer) bool {
	return dispatch.IsDispatcher(analyzer) || analyzer == build_intermediate_representation.Analyzer
}

// followerOf is what names the followers of a run whose Options.StandingFollowers are followers
// (checker.Options.FollowsStanding): followsStanding's and each of followers, U1000's on the census path (#xeafx79).
// With none it is followsStanding itself, so a run handed no followers follows as every run of DispatchOptions does.
func followerOf(followers []*analysis.Analyzer) func(*analysis.Analyzer) bool {
	if len(followers) == 0 {
		return followsStanding
	}
	return func(analyzer *analysis.Analyzer) bool {
		return followsStanding(analyzer) || slices.Contains(followers, analyzer)
	}
}

// actionFindings is what action found, as newFinding makes it.
func actionFindings(
	actionRule rule.Rule,
	action *checker.Action,
	translations *cgo_translation.Translations,
) []Finding {
	found := make([]Finding, 0, len(action.Diagnostics))
	for _, diagnostic := range action.Diagnostics {
		found = append(found, newFinding(actionRule, action.Package.Fset, translations, diagnostic))
	}
	return found
}

// newFinding is diagnostic as the rule that reported it. In a file that imports "C", whose syntax is the cgo tool's
// translation at the author's own positions, it is told apart where it starts at an edit of the tool's
// (Finding.WrittenByCgo), its message is read back from the tool's names to the author's, and none of its suggestions
// is kept: a rule words an edit from the syntax it reads, whose names the author never wrote.
func newFinding(
	enabled rule.Rule,
	fileSet *token.FileSet,
	translations *cgo_translation.Translations,
	diagnostic analysis.Diagnostic,
) Finding {
	start := fileSet.PositionFor(diagnostic.Pos, false)
	edits, isTranslated := translations.EditsOf(fileSet.File(diagnostic.Pos))
	found := Finding{
		Rule:      enabled.Name,
		File:      start.Filename,
		Line:      start.Line,
		Column:    start.Column,
		MessageId: cmp.Or(diagnostic.Category, enabled.UpstreamName, enabled.Analyzer.Name),
		Message:   diagnostic.Message,
		WrittenByCgo: edits.StartAt(diagnostic.Pos) ||
			len(translations.UnplacedAmong([]string{start.Filename})) > 0,
	}
	if diagnostic.End.IsValid() {
		end := fileSet.PositionFor(diagnostic.End, false)
		found.EndLine, found.EndColumn = end.Line, end.Column
	}
	for _, related := range diagnostic.Related {
		if rule.IsNamedPlace(related) {
			found.NamedFiles = append(found.NamedFiles, fileSet.PositionFor(related.Pos, false).Filename)
		}
	}
	if isTranslated {
		found.Message = cgo_translation.AuthorsNames(found.Message)
		return found
	}
	for _, fix := range diagnostic.SuggestedFixes {
		suggestion := Suggestion{Message: fix.Message}
		for _, textEdit := range fix.TextEdits {
			editStart := fileSet.PositionFor(textEdit.Pos, false)
			edit := Edit{File: editStart.Filename, Start: editStart.Offset, End: editStart.Offset,
				Text: string(textEdit.NewText)}
			// An insertion may leave End unset.
			if textEdit.End.IsValid() {
				edit.End = fileSet.PositionFor(textEdit.End, false).Offset
			}
			suggestion.Edits = append(suggestion.Edits, edit)
		}
		found.Suggestions = append(found.Suggestions, suggestion)
	}
	return found
}

// crashSentence says why action did not finish. When it failed because something it required failed, checker
// names only those prerequisites, so the sentence adds what each of them actually said, which is the cause.
func crashSentence(enabled rule.Rule, action *checker.Action) string {
	var causes []string
	for _, cause := range originatingFailures(action) {
		causes = append(causes, fmt.Sprintf("%s: %v", cause, cause.Err))
	}
	if len(causes) == 0 {
		return fmt.Sprintf("%s: %v", enabled.Name, action.Err)
	}
	slices.Sort(causes)
	return fmt.Sprintf("%s: %v, because %s", enabled.Name, action.Err, strings.Join(causes, "; "))
}

// originatingFailures is every action below action that failed on its own, with everything it required
// finished, rather than because a prerequisite failed. When an action ran past a failed prerequisite (see
// checker.Action.RanPast), as a dispatcher runs past a listener's failed requirement, and failed all the same, the
// failure is its own: the walk stops there and never names what it ran past as the cause.
func originatingFailures(action *checker.Action) []*checker.Action {
	seen := map[*checker.Action]bool{}
	var found []*checker.Action
	var visit func(below *checker.Action)
	visit = func(below *checker.Action) {
		if seen[below] || below.Err == nil {
			return
		}
		seen[below] = true
		prerequisiteFailed := false
		for _, dependency := range below.Deps {
			if dependency.Err != nil && !below.RanPast(dependency) {
				prerequisiteFailed = true
				visit(dependency)
			}
		}
		if !prerequisiteFailed {
			found = append(found, below)
		}
	}
	for _, dependency := range action.Deps {
		visit(dependency)
	}
	return found
}

// firstFile is the file a crash on analyzedPackage names: its first Go file as written, else the first file the
// rules were given, else the package's ID, so a crash never names nothing.
func firstFile(analyzedPackage *packages.Package) string {
	if len(analyzedPackage.GoFiles) > 0 {
		return analyzedPackage.GoFiles[0]
	}
	if len(analyzedPackage.CompiledGoFiles) > 0 {
		return analyzedPackage.CompiledGoFiles[0]
	}
	return analyzedPackage.ID
}

// analyzedFiles is each analyzed package's files as the rules were given them, with each one's walk and whether it
// is generated or copied: from the entry of a package the cache restored, which has no syntax; from the record
// taken as the checker finished a package, which then let go of its syntax; or from the syntax, of a package the
// checker had no action on. restored is each package the findings cache hit, whose rules ran on no file this run; a
// package an earlier wave of this run analyzed also gives its files from its entry, and is no hit.
func analyzedFiles(
	analyzed []*packages.Package,
	session *CacheSession,
	record *walkRecord,
) (files map[*packages.Package][]storedFile, restored map[*packages.Package]bool) {
	files = make(map[*packages.Package][]storedFile, len(analyzed))
	restored = map[*packages.Package]bool{}
	for _, analyzedPackage := range analyzed {
		if restoredFiles, hit := session.filesOf(analyzedPackage); hit {
			files[analyzedPackage] = restoredFiles
			restored[analyzedPackage] = session.restored(analyzedPackage)
			continue
		}
		if recorded, taken := record.files[analyzedPackage]; taken {
			files[analyzedPackage] = recorded
			continue
		}
		files[analyzedPackage] = storedFiles(analyzedPackage)
	}
	return files, restored
}

// withheldFiles is every file of the analyzed packages that go/ast.IsGenerated reads as generated, a comment line
// `// Code generated ... DO NOT EDIT.` before the package clause, but one own judges our own generator's, and every
// one whose header declares it a copy of upstream source (see package copied), judged on the syntax the rules were
// given rather than on a second read of the disk, which could disagree with it.
func withheldFiles(
	files map[*packages.Package][]storedFile,
	own *ownGenerators,
) (generated map[string]bool, copies map[string]bool) {
	generated, copies = map[string]bool{}, map[string]bool{}
	for _, packageFiles := range files {
		for _, file := range packageFiles {
			generated[file.Name] = generated[file.Name] || (file.Generated && !own.writes(file))
			copies[file.Name] = copies[file.Name] || file.Copied
		}
	}
	return generated, copies
}

// walk counts the distinct files the rules were given, the syntax trees go/packages parsed from each package's
// CompiledGoFiles, and the nodes of one ast.Inspect over them, of the files counted keeps, or of all when it is nil.
func walk(files map[*packages.Package][]storedFile, counted func(file string) bool) (filesWalked int, nodes int) {
	seen := map[string]bool{}
	for _, packageFiles := range files {
		for _, file := range packageFiles {
			if seen[file.Name] || (counted != nil && !counted(file.Name)) {
				continue
			}
			seen[file.Name] = true
			nodes += file.Nodes
		}
	}
	return len(seen), nodes
}

// replayedFiles counts, of the distinct files walk counts, those only restored packages hold: every package holding
// the file the cache restored, so no rule ran on it this run.
func replayedFiles(
	files map[*packages.Package][]storedFile,
	restored map[*packages.Package]bool,
	counted func(file string) bool,
) int {
	held, computed := map[string]bool{}, map[string]bool{}
	for analyzedPackage, packageFiles := range files {
		for _, file := range packageFiles {
			if counted != nil && !counted(file.Name) {
				continue
			}
			held[file.Name] = true
			if !restored[analyzedPackage] {
				computed[file.Name] = true
			}
		}
	}
	replayed := 0
	for name := range held {
		if !computed[name] {
			replayed++
		}
	}
	return replayed
}

// walkedAssembly counts the distinct `.s` files the packages compile, which vet's asmdecl, framepointer, buildtag and
// directive read, of those counted keeps, or of all when it is nil, and of them those only restored packages hold.
func walkedAssembly(
	analyzed []*packages.Package,
	restored map[*packages.Package]bool,
	counted func(file string) bool,
) (walked int, replayed int) {
	replays := map[string]bool{}
	for _, analyzedPackage := range analyzed {
		for _, file := range analyzedPackage.OtherFiles {
			if !strings.HasSuffix(file, ".s") || (counted != nil && !counted(file)) {
				continue
			}
			earlier, isSeen := replays[file]
			replays[file] = restored[analyzedPackage] && (earlier || !isSeen)
		}
	}
	for _, isReplayed := range replays {
		if isReplayed {
			replayed++
		}
	}
	return len(replays), replayed
}

// reportsOf is a report analyzer's result on every analyzed package, from its restored entry or from the action that
// ran it, the packages it crashed on, and how many it restored. actions are the report's root actions by the package's
// index in analyzed (rootActions), nil where none ran.
func reportsOf(
	report *analysis.Analyzer,
	analyzed []*packages.Package,
	session *CacheSession,
	actions []*checker.Action,
) (map[*packages.Package]any, []Crash, int) {
	reports := map[*packages.Package]any{}
	var crashes []Crash
	restoredCount := 0
	for packageIndex, analyzedPackage := range analyzed {
		if restored, hit := session.reportOf(report, analyzedPackage); hit {
			reports[analyzedPackage] = restored
			restoredCount++
			continue
		}
		ran := actions[packageIndex]
		if ran == nil {
			crashes = append(crashes, Crash{File: firstFile(analyzedPackage),
				Error: fmt.Sprintf("%s has no action on %s", report.Name, analyzedPackage.ID)})
			continue
		}
		if ran.Err != nil {
			crashes = append(crashes, Crash{File: firstFile(ran.Package), Error: ran.Err.Error()})
			continue
		}
		reports[analyzedPackage] = ran.Result
	}
	return reports, crashes, restoredCount
}
