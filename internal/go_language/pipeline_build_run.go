package go_language

import (
	"time"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/cache"
	"github.com/system-inc/cohere/internal/go_language/check"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/fact_reach"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// buildRun is what one build of the run found, the host's or an extra one's (#72n9mq0), which the merge of findings
// across builds reads: a build has a say on a file only where it compiled the file and analyzed its package, and every
// build analyzes every package it loaded, so a file a build does not compile takes the others' findings as they are.
type buildRun struct {
	build project.Build
	// compiled is every file of ours the build compiles, by path.
	compiled map[string]bool
	// analyzed is the load IDs the build analyzed: every package its load holds, none for an extra build whose load
	// found a type error.
	analyzed map[string]bool
	// said is every file of ours the build compiled into a package it analyzed, and every one of another language
	// beside one, whose build lines it judged (saidOf), by path: the files it has a say on, which the merge reads, made
	// where the load is known.
	said map[string]bool
	// leftOut is every Go and assembly file in scope the build leaves out of a package it analyzed, in order, which it
	// judged by the rules that read such files alone (leftOutJudgedIn). It has no say on one.
	leftOut []string
	// untouchedFiles are an extra build's alone: every file of ours its walk left untouched, compiled into a package
	// restored from the host's run unjudged and never analyzed (load.Loaded.Untouched), on which the build has no say,
	// so the host's findings stand there, and which the host checked.
	untouchedFiles map[string]bool
	// untouched counts the packages of ours those files are in (load.Loaded.Untouched), which the build covers by the
	// host's run rather than analyze.
	untouched int
	// result is check.Run's over the analyzed packages: their findings before suppression and scope, the rules that
	// ran, and every crash.
	result *check.Result
	// typeErrors are the load's compiler diagnostics for every package of the build, since a build type-checks the
	// whole workspace, and a call that type-checks on one platform only shows here.
	typeErrors []load.Diagnostic
	// inputs waits for what the build's load read to decide what it returned (load.Loaded.Inputs), the host's load's
	// for the host's build, so a run's replay key can stand for every build it checked.
	inputs func() load.Inputs
	// files are the digests of every file the build's findings cache keyed, those the host's gave an extra build's
	// included, and none for a build without one, kept so a test reads which files each build's keys hashed.
	files cache.FileDigests
	// reads are the host's reads of other packages, whole (wholeReads), on the host's run alone, which an extra build
	// restores a package by (#b2t9xmf).
	reads map[*packages.Package]*build_reads.Reads
	// loading and linting are the build's wall time loading the workspace and running the rules over it, over every
	// load and pass, its reloads' included.
	loading time.Duration
	linting time.Duration
	// waited is the host's alone: how long the extra builds waited, after its lint, for its walks of what each package
	// read of others to end (wholeReads), before any could start.
	waited time.Duration
	// checkedFromSource and packagesLoaded are an extra build's alone: the packages of its whole graph its first load
	// checked from source, and every package that load loaded, whose ratio weighs its lint at the gate (lintWeight).
	// checkedFromSourceRounds is every load's count, the first's and each reload's, which the record sums (#k8gty9e).
	// lintWait is how long its lint waited for that weight, and lintWaited whether it waited at all, so a wait under a
	// millisecond still reads as one. checkedFromSourceAtGate is the count its first load told the share gate before
	// its type check (load.Caching.AtGate), a lower bound on checkedFromSource's first round (lowShareAtGate), and
	// shareGateWait how long that load waited there, which loading leaves out.
	checkedFromSource       int
	checkedFromSourceRounds []int
	checkedFromSourceAtGate int
	packagesLoaded          int
	lintWait                time.Duration
	lintWaited              bool
	shareGateWait           time.Duration
	// heldAtLoadEnd and heldAtLintPeak are an extra build's alone, measured only under `--timing`: what it held beyond
	// the host's live heap as its load ended, and the most it held while its rules ran (heldWhileLinting).
	heldAtLoadEnd  uint64
	heldAtLintPeak uint64
	// inheritedFiles and inheritedFindings are an extra build's alone: the distinct files at least one of its
	// syntax-only rules took the host's findings on rather than walk, and how many findings it took, each rule's on
	// each file once (check.HostInheritance.Counts, #y6q1x2j).
	inheritedFiles    int
	inheritedFindings int
	// standingDeclarations and standingFindings are an extra build's alone, under the standing bodies' switch on the
	// census path: the standing declarations its confined rules took the host's findings in, and how many findings they
	// took there (check.HostStanding.Counts, #e4rd5dw).
	standingDeclarations int
	standingFindings     int
	// dependence is an extra build's alone, under `--build-dependence`: its judgment on the host's graph from its first
	// load (dependenceOf), nil otherwise.
	dependence *contract.BuildDependence
	// judged is an extra build's alone, under `--build-dependence`: the judgment its record was counted from and the
	// files it shares with the host's, which its facts are compared through once its lint has run (compareFacts).
	judged *buildJudgment
	// bodyReach is an extra build's alone, under the body reach census: which of the host's bodies its difference
	// reaches (body_reach_host.go, #w72zxtq), nil otherwise.
	bodyReach *buildBodyReach
	// factHosts are an extra build's alone, under the body reach census: the host's side of each package its census
	// judged that has one, as its last load's passes were handed it for the facts' reach (factReachSides.inBuild,
	// #aswfm7a), nil otherwise.
	factHosts map[string]fact_reach.Host
	// factReach is an extra build's alone, under the body reach census when it handed its passes the host's sides: its
	// last load's census of the facts' reach (buildFactReach), nil otherwise.
	factReach *buildFactReach
	// bodyDifferential is an extra build's alone, under the body differential: each body its reach leaves unreached
	// compared with the host's (build_body_differential.go), nil otherwise.
	bodyDifferential *buildBodyDifferential
	// fromSourceIdentifiers and bodyReachFromSource are an extra build's alone: the IDs of the packages its last load
	// checked from source, under the census's from-source record, and its census over the packages a plain run of it
	// recorded so, under the census reading that record (pipeline_body_reach_from_source.go), each nil otherwise.
	fromSourceIdentifiers []string
	bodyReachFromSource   *buildBodyReach
}
