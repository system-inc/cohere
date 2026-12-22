// cohere:copied golang.org/x/tools@v0.50.0 go/analysis/checker/checker.go
// cohere:until x/tools resolves the TODO(adonovan) in Analyze, "opt: clear
// them earlier, so we can release large data structures like SSA sooner",
// and lets a dependency's syntax go. Then this copy goes away and check
// imports golang.org/x/tools/go/analysis/checker again.
//
// cohere: copied at v0.50.0, whose checker.go v0.53.0, the version
// go.mod requires and cohere links, holds byte for byte (#0dqtgdd).
// Diff this file against the upstream path at the version cohere links
// to bump it; every change is marked
// "cohere:", and a test in internal/go_language/copied holds every other
// line to upstream's, byte for byte.
//
// The changes are twenty-four.
//
// The first is the release. Upstream's Analyze keeps every action's
// Result until the whole graph finishes, under its own "TODO(adonovan):
// opt: clear them earlier, so we can release large data structures like
// SSA sooner" (checker.go:210-219 at v0.50.0, :213 at v0.49.0). On
// cohere's own tree that holds the intermediate representation of every
// package in the graph at once. Here an action's Result is released when the last
// action that reads it has finished (releaseInputs).
//
// The second is bounded scheduling, which lets the release free
// anything in time (schedule, in scheduler.go beside this file).
// Upstream's execAll(roots) starts every action at once, about 950 on
// cohere's own root, so every package's syntax, types and intermediate
// representation are live together, the collector marks all of it on every cycle, and
// the largest packages finish last. Here the actions on one package are
// a group, which waits until every action on another package that it
// inherits facts from has finished, then for one of a bounded number of
// slots, granted largest package first. It replaces an earlier change,
// prepare, which ordered each action's facts from below before its
// horizontal dependencies, so that an analyzer with a large Result and no
// facts, such as buildir, did not start on every package at once.
//
// Measured on cohere's own root under cohere-go's 5 GiB memory cap
// (collection off, the limit driving it), cohere-go alone, cold, four
// interleaved runs each, the same records in every run, at a load
// average of 35 to 41:
//
//	prepare:  10.0 to 16.0s wall, 69 to 78s user (mean 73.6),
//	          5.67 to 5.86 GB peak, 17 to 21 collections
//	schedule:  8.2 to 11.7s wall, 45 to 48s user (mean 45.9),
//	          5.45 to 5.53 GB peak, 10 collections
//
// The cap is what cohere-go ships, so the cap regime is the one that
// decides: at GOGC=100 a collector with twice the live heap to spare
// never works at a limit.
//
// The third is releaseSyntax: a package Analyze was not given, a
// dependency analyzed only for its facts, lets go of its syntax trees and
// type information once its last action has finished, and so does a
// package it was given when Options.Finished is set, after Finished. On cohere's root the
// dependencies' syntax and type information are 765 MB of the load's
// 1.6 GB live heap. Measured under the cap, interleaved, the same 335
// findings in every run, at a load average of 16 to 128:
//
//	without: collector 11.5 to 17.5s CPU (mean 15.7, 4 runs),
//	         36 to 48s user (mean 44.0, 6 runs)
//	with:    collector 9.5 to 16.4s CPU (mean 13.1, 4 runs),
//	         40 to 44s user (mean 41.9, 6 runs)
//
// Peak RSS is the cap's either way, about 5.6 GB, since with collection
// off the heap grows to the limit before the first cycle.
//
// The fourth is the restore, the seam cohere-go's per-package findings
// cache goes through. Options.Restored names the packages whose findings
// and facts the cache already holds. An action on such a package gets no
// horizontal prerequisites, so nothing on the package runs. It still
// finishes its vertical ones and inherits their facts as any action does,
// then Options.Restore adds the package's own facts from the cache, with
// RestoreObjectFact and RestorePackageFact, in place of a pass. An
// importer then inherits them as it would have inherited them from a run.
// ExportedFacts is what such an entry is written from: the facts an
// action exported that its importers read.
//
// The fifth is Options.ReadFile, the option upstream keeps unexported
// under its "TODO(adonovan): expose ReadFile", exported. cohere-go
// holds every file in scope as its load parsed it, and gives each pass
// those bytes, so a rule that reads the source, as the long-line rule
// reads every file, reads none from disk again. CheckedReadFile still
// guards which files a pass may read. Measured on cohere's own root,
// cohere-go alone, cold, two runs each at a load average of 13 to 17,
// the long-line rule's CPU went from 0.56 to 0.65s, 0.53 to 0.59s of it
// in os.ReadFile, to 0.19 to 0.20s, none of it reading a file.
//
// The sixth is ready actions, inside the packages the second change
// admits (schedule). There a goroutine started for every action on a
// package, and execAll another for each of its prerequisites, finished
// ones on imported packages included: a trace of a cold run on cohere's
// root found up to 2,312 goroutines runnable while 12 to 93 actions ran,
// and the critical chain's actions queued behind the rest. Here an action
// is queued once its horizontal prerequisites have finished, `GOMAXPROCS`
// workers run the queue, the package on the longest weighted path to the
// end of the graph first, and execOnce runs its prerequisites inline,
// where each has already finished. Measured on cohere's own root, the
// cohere-go alone, cold, six interleaved runs each, the same records in
// every run, at a load average of 4.9 to 15.7, medians:
//
//	before: 3.91s wall, 31.0s user, 3.31s sys, lint 2.59s
//	after:  3.66s wall, 28.8s user, 3.30s sys, lint 2.40s
//
// Peak RSS, 8.4 to 8.5 GB, and involuntary context switches, 82,000 to
// 123,000, did not move.
//
// The seventh is Options.Dependents. When it is set, each pass holds,
// in its ResultOf under that analyzer, the set of analyzers whose
// actions on the same package require this action: the horizontal
// dependents the first change already counts as readers of its Result.
// cohere-go's dispatchers walk a package once for every rule
// registered on them, and a rule registers as its package initializes,
// whether or not a run enables it; the set is how a dispatcher calls
// only the listeners of the rules this graph runs, per graph, with no
// state shared between runs.
//
// The eighth is Options.Failed and Options.Tolerant. A dispatcher requires
// every one of its listeners' Requires, so where upstream fails any action
// whose prerequisite failed, one listener's requirement failing on a
// package, staticcheck's config on a malformed staticcheck.conf, would
// fail the dispatcher there and every rule on it, where the rule alone
// would have failed walking by itself. An action Tolerant names runs past
// a failed prerequisite on its own package, without its input, and reads
// under Failed what failed and how, so a dispatcher starts every listener
// but those whose own requirements failed. A failed vertical prerequisite
// still fails it, and every other action fails as upstream's does.
// Action.RanPast says which failures an action ran past, so a caller
// tracing a failure to its cause stops at an error the action ended with
// on its own, rather than naming what it ran past.
//
// The ninth is Options.ForDependents. A dispatcher requires every one
// of its listeners' Requires, and every listener is registered whether
// or not the run enables its rule, so an analyzer only a left-out
// rule's listener reads ran on every package, staticcheck's purity and
// nilness facts on every dependency whenever any IR rule was on. Each
// rule's own analyzer requires what its listener does, so here an edge
// that ForDependents names is kept only where an action requiring the
// dispatcher on that package requires the same analyzer too. The rest
// are dropped before the graph is scheduled, and an action no kept edge
// reaches is in no group and never runs, nor counts as a reader.
// Measured on the reference tree with SA4017, SA4018, SA4023 and
// S1011 off, cold, three interleaved runs each, the same records in
// every run, at a load average of 18 to 22:
//
//	before: 23.2 to 24.1s user (mean 23.6), 4.7 to 5.6s wall
//	after:  22.5 to 23.2s user (mean 22.9), 4.7 to 5.3s wall
//
// The tenth is readiness, the seam a run beside the load goes through.
// Options.Ready says when each package is final for analysis, and the
// scheduler starts no action on it before then; Options.Abandon stops
// the graph from starting anything more, for a load whose end says the
// rules must not run at all.
//
// The eleventh is Options.Timing, the seam `--timing` measures through
// (#3apgjer). Upstream records each action's wall time in
// Action.Duration, which counts what the action waited for as much as
// what it did, and the dependencies its once.Do ran inline. Here, when
// Timing is set, the call to the analyzer's Run alone is measured on a
// thread held for it, by that thread's own CPU clock, and added to the
// collector under the analyzer's name. A restored action runs nothing,
// so nothing is added for it. Options.Timed keys the collector in every
// pass's ResultOf, as Options.Dependents keys its set, so a dispatcher
// can bill each listener's calls to its rule. Unset, nothing is measured
// and every pass is upstream's.
//
// The twelfth is Options.Resolver, the seam a fact computed on demand
// goes through (#w7zmvat). The resolver is told of each action that ran to
// the end without error, as its Run returns and before releaseInputs and
// releaseSyntax let go of what it read, so it can keep its own reference to
// a package's syntax, type information and ctrlflow's graphs, and build a
// dependency's functions only when a reader asks of one, where a pushed fact
// is learned on every function of every dependency. Options.Resolved keys
// the resolver in every pass's ResultOf, as Options.Timed keys the
// collector. Unset, nothing is told and every pass is upstream's. Two
// accessors serve it: Action.PackageActions, every action on an action's
// package, and Action.Dependents, the set a pass holds under
// Options.Dependents. From them the resolver reads, when ctrlflow finishes
// on a package, whether build_intermediate_representation runs there and
// whether its readers ask for the expression map, so it shares that
// package with them and builds a root once (#wt5vaft).
//
// The thirteenth is Options.Reads, the seam an extra build's restore
// records through (#b2t9xmf). An extra build restores a package from the
// host's run only when everything it read of other packages is the same
// there, and a fact of another package is such a read. So when Reads
// holds the action's package, ObjectFact and PackageFact add each fact
// asked of another package's object or of another package to it, a miss
// as much as a hit, since a build where the fact is there would analyze
// the package differently, each action gathering its reads with no lock
// and publishing them once, as its run ends. Options.Recorded keys the package's reads in
// every pass's ResultOf, as Options.Resolved keys the resolver, so a rule
// records there what else it asks of other packages. And releaseSyntax,
// once the last action on a package has finished, walks the package's
// type reads into them before its type information goes, on a goroutine
// of Options.Walks when it is set, which lets the package go once the
// walk ends, so neither the load's chain nor the rules' waits on it.
// Unset, nothing is recorded and both are upstream's.
//
// The fourteenth is Options.Inheritance, the seam an extra build takes
// the host's findings of a syntax-only rule through (#y6q1x2j).
// Options.Inherited keys it in every pass's ResultOf, as Options.Resolved
// keys the resolver, so a syntax-only rule's run skips each file it
// inherits and reports the host's findings there as its own. The checker
// never reads it. Unset, ResultOf holds no inheritance.
//
// The fifteenth is Options.FactHosts, the seam an extra build takes the
// host's side of a package through for the facts' reach (#5vbs1np). An
// extra build lints only the function bodies a difference reaches and
// takes the host's findings for the rest, which holds only while every
// fact and answer those bodies' rules read is equal in the build, so the
// build's pass on the package compares the host's with its own before
// any rule runs there. FactHosts answers that host's side for a package,
// by its ID, and Options.FactHost keys it in the ResultOf of every pass
// on that package, as Options.Recorded keys the package's reads. The
// checker never reads it. Unset, or for a package FactHosts answers nil
// of, ResultOf holds no host's side.
//
// The sixteenth is Options.Beside, one analyzer more that Analyze roots
// on each package it is given that Options.Restored does not name, as it
// roots the analyzers, and keeps apart from them in Graph.Beside: a
// root whose result its caller reads, as an extra build reads which of a
// package's bodies stand for the facts' reach (#aswfm7a), that is no
// rule and no report. Graph.Roots and Graph.All never hold it, so a
// reader of the roots, the cache's save among them, never meets it; it
// is reached, grouped and scheduled as a root is. Unset, nothing is
// rooted beside, and Graph.Beside is empty.
//
// The seventeenth is Options.StandingBodies, the seam an extra build takes
// the host's findings of a confined rule through, inside the function
// bodies its difference does not reach (#e4rd5dw). It answers, for a
// package's ID, what stands there, once for the package, and
// Options.Standing keys that one answer in the ResultOf of every pass on
// the package, as Options.Recorded keys a package's reads, so a
// dispatcher calls a confined rule for nothing inside a standing body and
// the rule reports the host's findings there as its own.
// Options.StandingAfter names an analyzer whose action on a package
// every follower's action there follows, a follower being an analyzer
// Options.FollowsStanding names, cohere-go's dispatchers and the build
// of its representation, which then leaves unbuilt what stands for
// every rule its dispatcher starts: Analyze adds the edge, no analyzer's
// Requires changes, and StandingBodies is asked with that action's
// result. Then only a pass that runs after that action holds the
// answer, a follower's and one that follows a follower, as a rule's own
// follows its dispatcher. Where that action failed, the follower runs
// all the same with nothing standing, and a failure of the added edge is
// no part of its own nor of what it reads under Options.Failed. The
// checker never reads the answer. Analyze refuses a StandingAfter that
// is a follower, or requires one through what it requires, since every
// such follower's action would then wait on one that waits on it. With
// StandingBodies unset, the graph and every pass are as they were.
//
// The eighteenth is facts read where they were exported (#tbsdekj).
// Upstream's inheritFacts copies into every action each fact its vertical
// dependencies hold that exportedFrom passes, and a fact on a method, a
// field, a type or a constant passes every edge, so each action held a
// copy of every such fact of its whole import closure. Here such a fact
// is never copied: each action keeps, for every package below it whose
// objects hold one, the actions that hold them in the order the copy
// would have let win (Action.factHolders), and ObjectFact, AllObjectFacts
// and ExportedFacts read the fact there. A holder is below the action that
// reads it, so it finished before that action started, and no fact is
// written to an action once it has finished (exportObjectFact refuses one
// after Run, and Options.Restore restores inside the action), so every
// read is of a map nothing writes again. Under Options.SanityCheck the
// copy stays, since it is what exercises each fact's encoding. Measured on
// cohere's own tree, every package a root, under ctrlflow, printf and
// deprecated, the analyzers whose facts a cohere-go run pushes, by
// BenchmarkFactInheritance's measure pointed at the tree in place of its
// standard-library package, three runs of two rounds each:
//
//	copied: 395,771 entries, 154.2 MB the graph holds once it returns,
//	        1,799 MB and 4,247,000 objects allocated
//	held:    13,805 entries, 114.1 MB the graph holds once it returns,
//	        1,732 MB and 4,240,000 objects allocated
//
// The nineteenth is Options.RecordBodies, the seam a host's run asks
// U1000 through to record what each function body adds to its graph
// (#xeafx79), for an extra build that leaves the body standing to splice
// in place of walking it. Options.BodyRecords keys the ask in the
// ResultOf of every pass, as Options.Resolved keys the resolver. The
// checker never reads it. Unset, ResultOf holds no ask.
//
// The twentieth is Options.FactRoots, the seam an extra build has the
// analyzers that learn facts run through on a package it checks from
// source but was not given (#xqbqcbt). Options.FactRootAnalyzers are
// rooted on each of them, as Options.Beside is rooted on a package
// given, and kept apart in Graph.FactRoots, which Graph.All walks after
// Roots, so the actions are scheduled, released and read as a
// dependency's are, and a reader of the roots never meets them. Unset,
// nothing is rooted there, and Graph.FactRoots is empty.
//
// The twenty-first is Options.Modules, the seam a rule reads another
// package's module through (#jqmhr86). It keys in every pass's ResultOf
// the module of each package of the pass's package's import closure,
// the pass's package included (moduleLookup), read off the load's
// packages as go list placed them, as the pass's own Module is. The
// checker never reads it. Unset, ResultOf holds no modules.
//
// The twenty-second is Options.FolderPackages, the seam a rule that
// judges folders reads its folder's other package through (#zmryat5). A
// folder holding package p and its external tests p_test is two
// packages and two passes, and each pass sees only its own. For an
// external test package, FolderPackages answers whether p has files in
// this build, by the pass's package's ID, and Options.FolderPackage keys
// that bit in the ResultOf of every pass on the external test package,
// as Options.FactHost keys the host's side, so p_test reports the folder
// only when p's own pass has nothing to report it from. A pass on any
// other package holds nothing under it. The checker never reads it.
// Unset, ResultOf holds no bit.
//
// The twenty-third is Options.Platform, the seam a rule reads the
// build's target through (#s62p0az). One process checks every build of
// a run, so go/build's default context names the host's alone.
// Options.Target keys it in every pass's ResultOf. The checker never
// reads it. Unset, ResultOf holds no platform.
//
// The twenty-fourth is Options.Reported, the seam a run counts every
// finding through as its rule makes it (#p34jyy2), so one lost anywhere
// after is named. When it is set, each finding a pass is given is
// counted in its package's tallies before pass.Report does anything with
// it, and Options.Reported keys those tallies in the pass's ResultOf,
// with a Report that counts nothing, for a finding counted already: a
// dispatched rule's, counted in its dispatcher's walk, and the host's in
// an extra build. The tallies are the package's in this graph, so a
// package a later graph analyzes again is counted afresh, and
// Action.Tally reads one action's. Unset, nothing is counted and every
// pass is upstream's.
//
// What else differs, because this module cannot import x/tools'
// internal packages:
//   - The init that gives analysistest access to Action.pass sets it in
//     the copy of go/analysis/internal in check/internal, which the copy
//     of analysistest in check/analysistest reads.
//   - The helpers from internal/analysis/driverutil that this file
//     calls (ReadFileFunc, CheckedReadFile, ResolveURL, ValidateFixes)
//     are copied unchanged into the driverutil package beside it, one
//     file to each upstream file, so here only its import path differs.
//   - codeFact's type assertion is the comma-ok form, as cohere's own
//     rules require of the code they check.

// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package checker provides an analysis driver based on the
// [golang.org/x/tools/go/packages] representation of a set of
// packages and all their dependencies, as produced by
// [packages.Load].
//
// It is the core of multichecker (the multi-analyzer driver),
// singlechecker (the single-analyzer driver often used to provide a
// convenient command alongside each analyzer), and analysistest, the
// test driver.
//
// By contrast, the 'go vet' command is based on unitchecker, an
// analysis driver that uses separate analysis--analogous to separate
// compilation--with file-based intermediate results. Like separate
// compilation, it is more scalable, especially for incremental
// analysis of large code bases. Commands based on multichecker and
// singlechecker are capable of detecting when they are being invoked
// by "go vet -vettool=exe" and instead dispatching to unitchecker.
//
// Programs built using this package will, in general, not be usable
// in that way. This package is intended only for use in applications
// that invoke the analysis driver as a subroutine, and need to insert
// additional steps before or after the analysis.
//
// See the Example of how to build a complete analysis driver program.
package checker

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"go/types"
	"io"
	"iter"
	"log"
	"os"
	"reflect"
	// cohere: slices orders an action's fact holders (precedeHolders).
	"slices"
	"sort"
	"strings"
	"sync"
	// cohere: atomic counts the readers releaseInputs and releaseSyntax wait on.
	"sync/atomic"
	"time"

	"golang.org/x/tools/go/analysis"
	// cohere: go/analysis/internal is the copy in check/internal, imported below.
	"golang.org/x/tools/go/packages"

	// cohere: x/tools' internal/analysis/driverutil, copied beside this file, and
	// go/analysis/internal, copied beside this package, since this module cannot
	// import x/tools' internal packages.
	"github.com/system-inc/cohere/internal/go_language/bounded"
	"github.com/system-inc/cohere/internal/go_language/check/checker/driverutil"
	"github.com/system-inc/cohere/internal/go_language/check/internal"
	// cohere: the reads Options.Reads records into, and the collector
	// Options.Timing measures into.
	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/timing"
	// cohere: the inheritance Options.Inheritance hands every pass, and the
	// standing bodies Options.StandingBodies hands a package's.
	"github.com/system-inc/cohere/internal/go_language/rule"
	// cohere: the host's side Options.FactHosts hands a package's passes.
	"github.com/system-inc/cohere/internal/go_language/fact_reach"
	// cohere: the tallies Options.Reported counts a package's findings in.
	"github.com/system-inc/cohere/internal/go_language/findings_account"
)

// Options specifies options that control the analysis driver.
type Options struct {
	// These options correspond to existing flags exposed by multichecker:
	Sequential  bool      // disable parallelism
	SanityCheck bool      // check fact encoding is ok and deterministic
	FactLog     io.Writer // if non-nil, log each exported fact to it

	// TODO(adonovan): expose ReadFile so that an Overlay specified
	// in the [packages.Config] can be communicated via
	// Pass.ReadFile to each Analyzer.
	// cohere: exposed, as the TODO above asks. ReadFile, when set, is
	// what every Pass.ReadFile reads through, behind CheckedReadFile's
	// guard on which files a pass may read, so a driver that holds the
	// bytes its load parsed can serve them rather than have each reader
	// read the file from disk again. Unset, it is os.ReadFile.
	ReadFile driverutil.ReadFileFunc

	// cohere: Restored reports whether a package's analysis is restored
	// rather than run. Every action on such a package skips its pass and
	// its horizontal prerequisites, and Restore gives it the package's own
	// facts once it has inherited its prerequisites'. An error Restore
	// returns is the action's Err. Both are nil when nothing is restored.
	Restored func(*packages.Package) bool
	Restore  func(*Action) error

	// cohere: Finished, when set, is called with a package Analyze was
	// given once the last action on it has finished, and the package's
	// syntax and type information are then let go of as a dependency's
	// are (see releaseSyntax). Unset, a given package keeps them.
	Finished func(*packages.Package)

	// cohere: Dependents, when set, keys a set in every pass's ResultOf:
	// a map[*analysis.Analyzer]bool holding each analyzer whose action on
	// the pass's package requires this action, so an analyzer that serves
	// several can serve only those this graph runs. It is a key, never
	// run, and nothing should require it. Unset, ResultOf holds exactly
	// the results of what the analyzer requires, as upstream's does.
	Dependents *analysis.Analyzer

	// cohere: Failed and Tolerant, when both are set, let an action run
	// past a failed prerequisite on its own package. Tolerant reports
	// whether an analyzer's actions do; such an action is failed only by a
	// failed vertical prerequisite, a failed horizontal one's input is
	// absent from its ResultOf, and its ResultOf holds, under Failed, a
	// map[*analysis.Analyzer]error from each failed horizontal
	// prerequisite's analyzer to that dependency's error, nil when none
	// failed. Failed is a key, never run, as Dependents is. Unset, every
	// action fails with a failed prerequisite, as upstream's does.
	Failed   *analysis.Analyzer
	Tolerant func(*analysis.Analyzer) bool

	// cohere: ForDependents, when set, reports whether analyzer requires
	// required only on behalf of the analyzers that require it, as a
	// dispatcher requires each listener's Requires for the rule that reads
	// them. Such an edge, between two actions on one package, is kept only
	// when an action that requires the first on that package requires the
	// second too; every other one is dropped before the graph is
	// scheduled, and an action no kept edge reaches never runs. Unset,
	// every requirement is an edge, as upstream's is.
	ForDependents func(analyzer *analysis.Analyzer, required *analysis.Analyzer) bool

	// cohere: Ready, when set, says when a package is final for
	// analysis: no action on it starts before the channel Ready returns
	// for it is closed, a nil channel being a package ready at once, so
	// the graph can run beside the load that type-checks it (see
	// schedule). Abandon, once closed, grants no package that has not
	// been granted and starts no action that has not started, and
	// Analyze returns as soon as those running finish, with the rest
	// never run.
	Ready   func(*packages.Package) <-chan struct{}
	Abandon <-chan struct{}

	// cohere: Timing, when set, is what each action's call to its
	// analyzer's Run is measured into, its own thread's CPU under the
	// analyzer's name. Timed, when Timing is set too, keys the collector
	// in every pass's ResultOf, a key never run, as Dependents is. Unset,
	// nothing is measured and ResultOf holds no collector.
	Timing *timing.Collector
	Timed  *analysis.Analyzer

	// cohere: Resolver, when set, is told of every action that ran its
	// analyzer to the end without error, before its inputs and its
	// package's syntax are released (see releaseInputs and releaseSyntax).
	// Resolved, when Resolver is set too, keys it in every pass's ResultOf,
	// a key never run, as Dependents is. Unset, nothing is told and
	// ResultOf holds no resolver.
	Resolver Resolver
	Resolved *analysis.Analyzer

	// cohere: Inheritance, when set, is the host's findings an extra
	// build's syntax-only rules take rather than walk a file again.
	// Inherited, when Inheritance is set too, keys it in every pass's
	// ResultOf, a key never run, as Dependents is. Unset, ResultOf holds
	// no inheritance.
	Inheritance rule.Inheritance
	Inherited   *analysis.Analyzer

	// cohere: FactHosts, when set, answers the host's side of the package
	// whose ID is packageId for the facts' reach in an extra build, nil
	// for a package with none. It is called for every action that runs a
	// pass, as the action starts, on the action's goroutine, so it must be
	// safe to call from several at once; an action on a restored package
	// runs none, so it never asks. FactHost, when FactHosts is set too,
	// keys what it answers in the ResultOf of every pass on that package,
	// a key never run, as Dependents is. Unset, ResultOf holds no host's
	// side.
	FactHosts func(packageId string) fact_reach.Host
	FactHost  *analysis.Analyzer

	// cohere: RecordBodies, when set, is a host's ask that U1000 record
	// what each function body adds to its graph. BodyRecords, when
	// RecordBodies is set too, keys it, true, in every pass's ResultOf, a
	// key never run, as Dependents is. Unset, ResultOf holds no ask.
	RecordBodies bool
	BodyRecords  *analysis.Analyzer

	// cohere: BodiesRead, when set, is handed each package Analyze was
	// given once, as the last action on it finishes, while its syntax and
	// type information are still whole: the one point every analyzed
	// package passes before they are let go (releaseSyntax). It is called
	// on that action's goroutine, so it must be safe to call from several
	// at once.
	BodiesRead func(read *packages.Package)

	// cohere: Beside, when set, is rooted on each package Analyze is
	// given that Restored does not name, beside the analyzers, and its
	// actions are Graph.Beside's rather than Graph.Roots'. It must be
	// none of the analyzers, whose root action on a package it would
	// otherwise share.
	Beside *analysis.Analyzer

	// cohere: FactRoots, when set, are packages Analyze was not given on
	// each of which every one of FactRootAnalyzers is rooted, as Beside is
	// rooted on a package given, and kept in Graph.FactRoots rather than
	// Graph.Roots. Their actions are no roots: their Results go as a
	// dependency's do, and their facts are read by whoever reads the
	// graph's actions (Graph.All). Restored must not name any of them.
	FactRoots         []*packages.Package
	FactRootAnalyzers []*analysis.Analyzer

	// cohere: StandingBodies, when set, answers for a package's ID the
	// function bodies an extra build leaves to the host there, whose
	// findings a confined rule takes rather than hear the body again, or
	// nil for a package nothing stands in. It is asked once for a
	// package, by whichever action on it reads the answer first, and
	// Standing, when StandingBodies is set too, keys that one answer in
	// the ResultOf of every pass on the package, a key never run, as
	// Dependents is. StandingAfter, when StandingBodies and
	// FollowsStanding are set too, is an analyzer whose action on a
	// package each action there that FollowsStanding names follows, by an
	// edge Analyze adds where the analyzer does not require it already,
	// and whose result there StandingBodies is asked with as after, nil
	// without StandingAfter. With StandingAfter only a pass that runs
	// after its action holds the answer: one that follows that action,
	// and one that follows such a one, as a rule's own follows its
	// dispatcher. Where that action failed, no pass holds one, and a
	// failure of the edge Analyze added fails no action and is not under
	// Failed. StandingAfter must not be or require an analyzer
	// FollowsStanding names, since that one would then wait on itself,
	// and Analyze refuses one that does, naming it. With StandingBodies
	// unset, no action is added, and unset or where it answers nil,
	// ResultOf holds no standing bodies.
	Standing        *analysis.Analyzer
	StandingBodies  func(packageId string, after any) rule.StandingBodies
	StandingAfter   *analysis.Analyzer
	FollowsStanding func(*analysis.Analyzer) bool

	// cohere: Reads, when set, holds the reads of each package whose
	// fact reads are recorded: every ObjectFact and PackageFact an action
	// on such a package asks of another package's object, or of another
	// package, is added to them, found or not, and the package's type reads
	// are walked into them once its last action has finished (see
	// releaseSyntax). A package it does not hold, and every package while
	// it is nil, records nothing.
	Reads map[*packages.Package]*build_reads.Reads

	// cohere: ListingsRead are the analyzers whose listings of every fact
	// an action inherited (Pass.AllObjectFacts, Pass.AllPackageFacts) are
	// read, by whoever consumes them, one recorded question at a time. A
	// listing by any other analyzer reads facts of the whole import
	// closure that no single read names, so it marks its package's reads
	// never (see markFactListing).
	ListingsRead map[*analysis.Analyzer]bool

	// cohere: Walks, when set, runs each type-read walk under Reads on a
	// goroutine of its own, and the package's syntax and type information
	// are let go of only once its walk ends, which Analyze does not wait
	// for: a reader of the reads waits on Walks. Unset, the walk runs
	// inline, as the last action on the package finishes.
	Walks *build_reads.Walks

	// cohere: Declarations, when set, is called with each package Analyze
	// runs on that has type information, while its syntax and type
	// information are whole, in the package's walk on Walks and before
	// they are let go of, whether or not its type reads are walked: a
	// package whose reads are marked never, one with cgo files say, is
	// walked for it alone (see declareThenWalk). It may be called for one
	// package more than once, and from two walks at once (check's
	// recordUnreachedTypes), so it adds each package once and returns only
	// once that package is added, the syntax whole until then. Unset, as
	// in every run but the must-check census's (#anfjtr3), releaseSyntax
	// is as it was.
	Declarations func(*packages.Package)

	// cohere: Pool, when set, is the run's one set of slots, which every
	// load and check of the run shares (#ckm0hsp): a worker holds one of
	// them while it runs an action, taken at the action's group's priority
	// on the pool's scale and kept across its consecutive actions (see
	// work), so builds side by side never run more actions at once than
	// the run has cores. Unset, the workers alone bound them.
	Pool *bounded.Pool

	// cohere: Recorded, when Reads is set too, keys in every pass's
	// ResultOf the reads Reads holds of the pass's package, nil for a
	// package it does not hold, a key never run, as Dependents is. Unset,
	// ResultOf holds no reads.
	Recorded *analysis.Analyzer

	// cohere: Modules, when set, keys in every pass's ResultOf the module
	// of each package of the pass's package's import closure, itself
	// included (see moduleLookup), a key never run, as Dependents is.
	// Unset, ResultOf holds no modules.
	Modules *analysis.Analyzer

	// cohere: FolderPackages, when set, answers, for the package whose ID
	// is packageId, whether the package it tests has files in this build,
	// and whether it is an external test package at all. It is called for
	// every action that runs a pass, as the action starts, on the action's
	// goroutine, so it must be safe to call from several at once.
	// FolderPackage, when FolderPackages is set too, keys the bit, a bool,
	// in the ResultOf of every pass on an external test package, a key
	// never run, as Dependents is. Unset, ResultOf holds no bit.
	FolderPackages func(packageId string) (hasFiles bool, external bool)
	FolderPackage  *analysis.Analyzer

	// cohere: Platform, when set, is the target of the build the run
	// checks, and Target keys it in every pass's ResultOf, a key never
	// run, as Dependents is. Unset, ResultOf holds no platform.
	Platform any
	Target   *analysis.Analyzer

	// cohere: Reported, when set, has every finding a pass is given counted
	// in its package's tallies as it is reported (Action.Tally), and keys
	// them, with how a finding counted already is replayed, a
	// rule.Reporting, in every pass's ResultOf, a key never run, as
	// Dependents is. Unset, nothing is counted and ResultOf holds none.
	Reported *analysis.Analyzer

	// cohere: slots, workers and observeGroup are the scheduler's test
	// hooks (see schedule). slots, above 0, is how many packages run at once
	// in place of the default; workers, above 0, is how many actions; and
	// observeGroup is called as a package's group starts, with true, and once
	// its last action has finished, with false, before its slot is given back.
	slots        int
	workers      int
	observeGroup func(pkg *packages.Package, running bool)

	// cohere: publishedFacts, nil outside tests, is called each time an
	// action publishes its fact reads (see publishFactReads), with its
	// package and how many reads it published under the one lock.
	publishedFacts func(pkg *packages.Package, published int)
}

// cohere: Resolver is what Options.Resolver is told of: each action that
// finished without error, its Result and its package's syntax and type
// information still in place, on the goroutine that ran it.
type Resolver interface {
	Finished(act *Action)
}

// Graph holds the results of a round of analysis, including the graph
// of requested actions (analyzers applied to packages) plus any
// dependent actions that it was necessary to compute.
type Graph struct {
	// Roots contains the roots of the action graph.
	// Each node (a, p) in the action graph represents the
	// application of one analyzer a to one package p.
	// (A node thus corresponds to one analysis.Pass instance.)
	// Roots holds one action per element of the product
	// of the analyzers × packages arguments to Analyze,
	// in unspecified order.
	//
	// Each element of Action.Deps represents an edge in the
	// action graph: a dependency from one action to another.
	// An edge of the form (a, p) -> (a, p2) indicates that the
	// analysis of package p requires information ("facts") from
	// the same analyzer applied to one of p's dependencies, p2.
	// An edge of the form (a, p) -> (a2, p) indicates that the
	// analysis of package p requires information ("results")
	// from a different analyzer a2 applied to the same package.
	// These two kind of edges are called "vertical" and "horizontal",
	// respectively.
	Roots []*Action

	// cohere: Beside holds Options.Beside's root action on each package
	// given that is not restored, in the order the packages were given,
	// which neither Roots nor All holds.
	Beside []*Action

	// cohere: FactRoots holds Options.FactRootAnalyzers' action on each of
	// Options.FactRoots, which All walks after Roots and Roots never holds.
	FactRoots []*Action

	// cohere: actions is how many actions Analyze made for this graph,
	// every one All can reach and the roots beside too, so All's walk
	// sizes its set of those seen once. A graph made elsewhere holds 0,
	// a set grown from empty as upstream's is.
	actions int
}

// All returns an iterator over the action graph in depth-first postorder.
//
// Example:
//
//	for act := range graph.All() {
//		...
//	}
func (g *Graph) All() iter.Seq[*Action] {
	return func(yield func(*Action) bool) {
		// cohere: sized by the graph's count of actions (see forEach), and
		// from Graph.FactRoots after Roots.
		walked := append(g.Roots[:len(g.Roots):len(g.Roots)], g.FactRoots...)
		forEach(walked, g.actions, func(act *Action) error {
			if !yield(act) {
				return io.EOF // any error will do
			}
			return nil
		}) // ignore error
	}
}

// An Action represents one unit of analysis work by the driver: the
// application of one analysis to one package. It provides the inputs
// to and records the outputs of a single analysis.Pass.
//
// Actions form a DAG, both within a package (as different analyzers
// are applied, either in sequence or parallel), and across packages
// (as dependencies are analyzed).
type Action struct {
	Analyzer    *analysis.Analyzer
	Package     *packages.Package
	IsRoot      bool // whether this is a root node of the graph
	Deps        []*Action
	Result      any   // computed result of Analyzer.run, if any (and if IsRoot)
	Err         error // error result of Analyzer.run
	Diagnostics []analysis.Diagnostic
	Duration    time.Duration // execution time of this step

	opts         *Options
	once         sync.Once
	pass         *analysis.Pass
	objectFacts  map[objectFactKey]analysis.Fact
	packageFacts map[packageFactKey]analysis.Fact

	// cohere: factHolders is, for each package whose objects hold a fact
	// that inheritedEverywhere leaves uncopied, this action among them when
	// it exported or restored one, the actions holding such facts that this
	// one inherits from, the holder whose fact the copy would have kept
	// first. nil under Options.SanityCheck, which copies every fact, and for
	// an action that inherits none.
	factHolders map[*types.Package][]*Action

	// cohere: resultReaders counts the actions still to finish that read
	// this action's Result, its horizontal dependents. The last of them
	// releases a non-root Result (see releaseInputs).
	resultReaders atomic.Int32

	// cohere: dependents is the analyzers of those readers, which a pass
	// reads under Options.Dependents, and nil while that is unset.
	dependents map[*analysis.Analyzer]bool

	// cohere: standingEdge is the prerequisite Analyze added to this action
	// under Options.StandingAfter, which its analyzer does not require, and
	// nil when it added none. Its failure is run past and its Result is no
	// input of the pass, only what Options.StandingBodies is asked with.
	standingEdge *Action

	// cohere: syntax is shared by every action on this action's package,
	// so the last of them to finish can release the package's syntax
	// (see releaseSyntax).
	syntax *syntaxReaders

	// cohere: factReads are the reads of other packages' facts this action
	// made under Options.Reads, each once, gathered on its own goroutine
	// with no lock and published to its package's reads once, as its run
	// ends (publishFactReads), after which factReadsPublished sends any
	// later read straight to them.
	factReads          map[factReadKey]build_reads.Fact
	factReadsPublished bool
}

// cohere: factReadKey is what makes two of an action's fact reads the
// same read: the object, nil for a package fact, its package and the
// fact's type.
type factReadKey struct {
	obj types.Object
	pkg *types.Package
	typ reflect.Type
}

// cohere: syntaxReaders is what the actions on one package share to
// release its syntax: how many of them are still to finish, and which they
// are, since each pass holds the package's files and type information too.
type syntaxReaders struct {
	unfinished atomic.Int32
	actions    []*Action

	// given is whether the package was one Analyze was given, whose syntax
	// the caller still reads once the graph has finished, unless finished
	// is set, to take what it reads before the syntax goes.
	given    bool
	finished func(*packages.Package)

	// cohere: standing is the package's answer under
	// Options.StandingBodies, which standingAsked asks for once, so every
	// pass on the package that holds one holds the same (see
	// Action.standing).
	standingAsked sync.Once
	standing      rule.StandingBodies

	// cohere: tallies count what every analyzer reported on the package in
	// this graph under Options.Reported, nil while that is unset. They hold
	// names and counts alone, so they outlive the package's syntax at no
	// cost.
	tallies *findings_account.PackageTallies
}

func (act *Action) String() string {
	return fmt.Sprintf("%s@%s", act.Analyzer, act.Package)
}

// Analyze runs the specified analyzers on the initial packages.
//
// The initial packages and all dependencies must have been loaded
// using the [packages.LoadAllSyntax] flag, Analyze may need to run
// some analyzer (those that consume and produce facts) on
// dependencies too.
//
// On success, it returns a Graph of actions whose Roots hold one
// item per (a, p) in the cross-product of analyzers and pkgs.
//
// cohere: every package below pkgs comes back without its Syntax and
// TypesInfo, which Analyze let go once it was done with them
// (releaseSyntax); pkgs themselves keep theirs, unless opts.Finished is
// set, which is called with each before it lets go of its too.
//
// If opts is nil, it is equivalent to new(Options).
func Analyze(analyzers []*analysis.Analyzer, pkgs []*packages.Package, opts *Options) (*Graph, error) {
	if opts == nil {
		opts = new(Options)
	}

	if err := analysis.Validate(analyzers); err != nil {
		return nil, err
	}

	// cohere: refuse an Options.StandingAfter that is a follower or
	// requires one, whose edge would have that follower wait on itself.
	if opts.StandingBodies != nil && opts.StandingAfter != nil && opts.FollowsStanding != nil {
		if follower := requiredFollower(opts.StandingAfter, opts.FollowsStanding); follower != nil {
			return nil, fmt.Errorf("the analyzer every follower follows for its standing bodies, %s, "+
				"requires the follower %s, itself or through what it requires, so that follower's action "+
				"would wait on itself", opts.StandingAfter.Name, follower.Name)
		}
	}

	// Construct the action graph.
	//
	// Each graph node (action) is one unit of analysis.
	// Edges express package-to-package (vertical) dependencies,
	// and analysis-to-analysis (horizontal) dependencies.
	type key struct {
		a   *analysis.Analyzer
		pkg *packages.Package
	}
	actions := make(map[key]*Action)
	// cohere: actions are made actionsPerBlock at a time, one allocation for
	// a block rather than one for each action, a graph holding thousands. A
	// block lives while any action in it does, which costs nothing: actions
	// holds every action until Analyze returns, and the graph every one it
	// keeps after, through Roots, Beside and Deps, so none is collected
	// before its block-mates. releaseInputs and releaseSyntax free what an
	// action holds, never the action. The only actions that went sooner are
	// those ForDependents drops, never run, which hold their Deps alone.
	// Only mkAction takes from the block, on Analyze's own goroutine.
	const actionsPerBlock = 32
	var actionBlock []Action

	var mkAction func(a *analysis.Analyzer, pkg *packages.Package) *Action
	mkAction = func(a *analysis.Analyzer, pkg *packages.Package) *Action {
		k := key{a, pkg}
		act, ok := actions[k]
		if !ok {
			// cohere: the block's next action, a new block once it is spent.
			if len(actionBlock) == 0 {
				actionBlock = make([]Action, actionsPerBlock)
			}
			act, actionBlock = &actionBlock[0], actionBlock[1:]
			act.Analyzer, act.Package, act.opts = a, pkg, opts

			// Add a dependency on each required analyzers.
			// cohere: unless the package is restored, since then nothing on it runs.
			if opts.Restored == nil || !opts.Restored(pkg) {
				for _, req := range a.Requires {
					act.Deps = append(act.Deps, mkAction(req, pkg))
				}
			}

			// An analysis that consumes/produces facts
			// must run on the package's dependencies too.
			if len(a.FactTypes) > 0 {
				paths := make([]string, 0, len(pkg.Imports))
				for path := range pkg.Imports {
					paths = append(paths, path)
				}
				sort.Strings(paths) // for determinism
				for _, path := range paths {
					dep := mkAction(a, pkg.Imports[path])
					act.Deps = append(act.Deps, dep)
				}
			}

			actions[k] = act
		}
		return act
	}

	// Build nodes for initial packages.
	var roots []*Action
	for _, a := range analyzers {
		for _, pkg := range pkgs {
			root := mkAction(a, pkg)
			root.IsRoot = true
			roots = append(roots, root)
		}
	}

	// cohere: Options.Beside's roots, on each package given that is not
	// restored, which nothing on it runs, and reached is every root,
	// beside ones too, which the walks below start from.
	var beside []*Action
	if opts.Beside != nil {
		for _, pkg := range pkgs {
			if opts.Restored == nil || !opts.Restored(pkg) {
				root := mkAction(opts.Beside, pkg)
				root.IsRoot = true
				beside = append(beside, root)
			}
		}
	}
	// cohere: Options.FactRootAnalyzers on each of Options.FactRoots, no
	// roots (IsRoot stays false), which start the walks below as the roots
	// beside do.
	var factRoots []*Action
	for _, pkg := range opts.FactRoots {
		for _, a := range opts.FactRootAnalyzers {
			factRoots = append(factRoots, mkAction(a, pkg))
		}
	}
	allRoots := append(roots[:len(roots):len(roots)], beside...)
	allRoots = append(allRoots, factRoots...)

	// cohere: Options.ForDependents, which drops the edges an analyzer
	// holds only for dependents that are not in this graph, and then the
	// actions only those edges reached, so none of them is counted below
	// as a reader of what it required, which it would never release.
	if opts.ForDependents != nil {
		all := make([]*Action, 0, len(actions))
		for _, act := range actions {
			all = append(all, act)
		}
		keepForDependents(all, opts.ForDependents)
		reached := make(map[*Action]bool, len(actions))
		// cohere: from every root, beside ones too, sized by every action
		// made, the most the walk can reach.
		forEach(allRoots, len(actions), func(act *Action) error {
			reached[act] = true
			return nil
		})
		for k, act := range actions {
			if !reached[act] {
				delete(actions, k)
			}
		}
	}

	// cohere: Options.StandingAfter, the action each follower's action on
	// a package follows (Options.FollowsStanding). The edge is added here,
	// once ForDependents has dropped what it drops, so this one stays, and
	// before the readers are counted, so the Result is kept until the
	// follower has read it. A restored package runs nothing, so nothing
	// there follows anything.
	if opts.StandingBodies != nil && opts.StandingAfter != nil && opts.FollowsStanding != nil {
		var followers []*Action
		for _, act := range actions {
			if opts.FollowsStanding(act.Analyzer) && (opts.Restored == nil || !opts.Restored(act.Package)) {
				followers = append(followers, act)
			}
		}
		for _, act := range followers {
			after := mkAction(opts.StandingAfter, act.Package)
			if !requiredByAny([]*Action{act}, after) {
				act.Deps = append(act.Deps, after)
				act.standingEdge = after
			}
		}
	}

	// cohere: count each action's horizontal dependents, the readers
	// of its Result, so the last of them can release it, and, under
	// Options.Dependents, gather their analyzers.
	for _, act := range actions {
		for _, dep := range act.Deps {
			if dep.Package == act.Package {
				dep.resultReaders.Add(1)
				if opts.Dependents != nil {
					if dep.dependents == nil {
						dep.dependents = make(map[*analysis.Analyzer]bool)
					}
					dep.dependents[act.Analyzer] = true
				}
			}
		}
	}

	// cohere: group the actions by package, so the last action on a
	// package that was not given can release its syntax, and the scheduler
	// can start a package's actions together. The groups, and the actions
	// in each, are in depth-first postorder from the roots, so a sequential
	// run takes them in the same order every time.
	given := make(map[*packages.Package]bool, len(pkgs))
	for _, pkg := range pkgs {
		given[pkg] = true
	}
	readers := make(map[*packages.Package]*syntaxReaders)
	var groups []*syntaxReaders
	// cohere: from every root, beside ones too, so each is scheduled, sized
	// by every action kept, each of which the walk reaches.
	forEach(allRoots, len(actions), func(act *Action) error {
		shared, ok := readers[act.Package]
		if !ok {
			shared = &syntaxReaders{given: given[act.Package]}
			if shared.given {
				shared.finished = opts.Finished
			}
			if opts.Reported != nil {
				shared.tallies = &findings_account.PackageTallies{}
			}
			readers[act.Package] = shared
			groups = append(groups, shared)
		}
		shared.unfinished.Add(1)
		shared.actions = append(shared.actions, act)
		act.syntax = shared
		return nil
	})

	// Execute the graph in parallel.
	// cohere: a bounded number of packages at once, largest first, and
	// within them only ready actions, on a bounded pool of workers, longest
	// path first (see schedule), where upstream's execAll(roots) starts
	// every action at once.
	schedule(groups, opts)

	// Ensure that only root Results are visible to caller.
	// (The others are considered temporary intermediaries.)
	// TODO(adonovan): opt: clear them earlier, so we can
	// release large data structures like SSA sooner.
	for _, act := range actions {
		if !act.IsRoot {
			act.Result = nil
		}
	}

	// cohere: the graph keeps the roots beside and the fact roots apart
	// from Roots, and its count of actions for All.
	return &Graph{Roots: roots, Beside: beside, FactRoots: factRoots, actions: len(actions)}, nil
}

func init() {
	// Allow analysistest to access Action.pass,
	// for the legacy analysistest.Result data type,
	// and for internal/checker.ApplyFixes to access pass.ReadFile.
	internal.ActionPass = func(x any) *analysis.Pass { return x.(*Action).pass }
}

type objectFactKey struct {
	obj types.Object
	typ reflect.Type
}

type packageFactKey struct {
	pkg *types.Package
	typ reflect.Type
}

// cohere: execAll, which started a goroutine for each action it was
// given, is gone: Analyze schedules the roots, and execOnce runs its
// prerequisites inline.

func (act *Action) exec() { act.once.Do(act.execOnce) }

func (act *Action) execOnce() {
	// Analyze dependencies.
	// cohere: inline, on this goroutine, where upstream's execAll starts one
	// for each. The scheduler starts an action only once every prerequisite
	// has finished, so each exec here returns at once from its once.Do; one
	// still unfinished, which only a caller outside the scheduler could
	// produce, runs here, or is waited on if another goroutine is running it.
	for _, dep := range act.Deps {
		dep.exec()
	}

	// cohere: however this action ends, a failed prerequisite or an
	// error from Run included, it has read all it will of its inputs, and
	// of its package's syntax. Deferred calls run last first, so the inputs
	// are released before the syntax.
	defer act.releaseSyntax()
	defer act.releaseInputs()

	// Record time spent in this node but not its dependencies.
	// In parallel mode, due to GC/scheduler contention, the
	// time is 5x higher than in sequential mode, even with a
	// semaphore limiting the number of threads here.
	// So use -debug=tp.
	t0 := time.Now()
	defer func() { act.Duration = time.Since(t0) }()

	// Report an error if any dependency failed.
	var failed []string
	// cohere: what a tolerant action runs past, for Options.Failed.
	var tolerated map[*analysis.Analyzer]error
	for _, dep := range act.Deps {
		if dep.Err != nil {
			// cohere: a tolerant action runs past a failed horizontal edge,
			// and any action past the edge Options.StandingAfter added, which
			// no listener requires, so it is not among what was tolerated.
			if act.RanPast(dep) {
				if dep == act.standingEdge {
					continue
				}
				if tolerated == nil {
					tolerated = make(map[*analysis.Analyzer]error)
				}
				tolerated[dep.Analyzer] = dep.Err
				continue
			}
			failed = append(failed, dep.String())
		}
	}
	if failed != nil {
		sort.Strings(failed)
		act.Err = fmt.Errorf("failed prerequisites: %s", strings.Join(failed, ", "))
		return
	}

	// Plumb the output values of the dependencies
	// into the inputs of this action.  Also facts.
	// cohere: an action on a restored package runs no pass, so it makes no
	// inputs, which only a pass reads, nil here and never written; it still
	// inherits its prerequisites' facts below (see Options.Restored).
	restored := act.opts.Restored != nil && act.opts.Restored(act.Package)
	var inputs map[*analysis.Analyzer]any
	if !restored {
		inputs = make(map[*analysis.Analyzer]any)
	}
	act.objectFacts = make(map[objectFactKey]analysis.Fact)
	act.packageFacts = make(map[packageFactKey]analysis.Fact)
	for _, dep := range act.Deps {
		if dep.Package == act.Package {
			// Same package, different analysis (horizontal edge):
			// in-memory outputs of prerequisite analyzers
			// become inputs to this analysis pass.
			// cohere: one that failed, which only a tolerant action reaches, is
			// absent, its error under Options.Failed instead, and so is the
			// edge Options.StandingAfter added, which the analyzer never asked for.
			// A restored action holds no inputs, so every one is absent there.
			if restored || dep.Err != nil || dep == act.standingEdge {
				continue
			}
			inputs[dep.Analyzer] = dep.Result
		} else if dep.Analyzer == act.Analyzer { // (always true)
			// Same analysis, different package (vertical edge):
			// serialized facts produced by prerequisite analysis
			// become available to this analysis pass.
			inheritFacts(act, dep)
		}
	}
	// cohere: a restored package's own facts come from the cache, in
	// place of a pass, on top of those it inherited (see Options.Restored).
	// It returns before the keys below, every one of them an input of the
	// pass it never makes.
	if restored {
		act.Err = act.opts.Restore(act)
		return
	}
	// cohere: Options.Dependents, the set Analyze gathered for this action.
	// An action nothing on its package requires holds a nil map, an empty
	// set, which still reads as one, never as a graph that gathered none.
	if act.opts.Dependents != nil {
		inputs[act.opts.Dependents] = act.dependents
	}
	// cohere: Options.Failed, what a tolerant action ran past, nil when it
	// ran past nothing, which still reads as a map.
	if act.tolerant() {
		inputs[act.opts.Failed] = tolerated
	}
	// cohere: Options.Timed, the collector under Options.Timing.
	if act.opts.Timed != nil && act.opts.Timing != nil {
		inputs[act.opts.Timed] = act.opts.Timing
	}
	// cohere: Options.Resolved, the resolver under Options.Resolver.
	if act.opts.Resolved != nil && act.opts.Resolver != nil {
		inputs[act.opts.Resolved] = act.opts.Resolver
	}
	// cohere: Options.Inherited, the inheritance under Options.Inheritance.
	if act.opts.Inherited != nil && act.opts.Inheritance != nil {
		inputs[act.opts.Inherited] = act.opts.Inheritance
	}
	// cohere: Options.Standing, the package's answer under Options.StandingBodies.
	if standing := act.standing(); standing != nil {
		inputs[act.opts.Standing] = standing
	}
	// cohere: Options.Recorded, the package's reads under Options.Reads.
	if act.opts.Recorded != nil && act.opts.Reads != nil {
		inputs[act.opts.Recorded] = act.opts.Reads[act.Package]
	}
	// cohere: Options.FactHost, the package's host's side under
	// Options.FactHosts, absent for a package it answers nil of.
	if act.opts.FactHost != nil && act.opts.FactHosts != nil {
		if host := act.opts.FactHosts(act.Package.ID); host != nil {
			inputs[act.opts.FactHost] = host
		}
	}
	// cohere: Options.Modules, the modules of the package's closure.
	if act.opts.Modules != nil {
		inputs[act.opts.Modules] = moduleLookup(act.Package)
	}
	// cohere: Options.FolderPackage, whether the package an external test
	// package tests has files, absent on any other package.
	if act.opts.FolderPackage != nil && act.opts.FolderPackages != nil {
		if hasFiles, external := act.opts.FolderPackages(act.Package.ID); external {
			inputs[act.opts.FolderPackage] = hasFiles
		}
	}
	// cohere: Options.Target, the build's target under Options.Platform.
	if act.opts.Target != nil && act.opts.Platform != nil {
		inputs[act.opts.Target] = act.opts.Platform
	}
	// cohere: Options.BodyRecords, the ask under Options.RecordBodies.
	if act.opts.BodyRecords != nil && act.opts.RecordBodies {
		inputs[act.opts.BodyRecords] = true
	}

	// Quick (nonexhaustive) check that the correct go/packages mode bits were used.
	// (If there were errors, all bets are off.)
	if pkg := act.Package; pkg.Errors == nil {
		if pkg.Name == "" || pkg.PkgPath == "" || pkg.Types == nil || pkg.Fset == nil || pkg.TypesSizes == nil {
			panic("packages must be loaded with packages.LoadSyntax mode")
		}
	}

	module := &analysis.Module{} // possibly empty (non nil) in go/analysis drivers.
	if mod := act.Package.Module; mod != nil {
		module = analysisModuleFromPackagesModule(mod)
	}

	// Run the analysis.
	pass := &analysis.Pass{
		Analyzer:     act.Analyzer,
		Fset:         act.Package.Fset,
		Files:        act.Package.Syntax,
		OtherFiles:   act.Package.OtherFiles,
		IgnoredFiles: act.Package.IgnoredFiles,
		Pkg:          act.Package.Types,
		TypesInfo:    act.Package.TypesInfo,
		TypesSizes:   act.Package.TypesSizes,
		TypeErrors:   act.Package.TypeErrors,
		Module:       module,

		ResultOf: inputs,
		Report: func(d analysis.Diagnostic) {
			// Assert that SuggestedFixes are well formed.
			if err := driverutil.ValidateFixes(act.Package.Fset, act.Analyzer, d.SuggestedFixes); err != nil {
				panic(err)
			}
			act.Diagnostics = append(act.Diagnostics, d)
		},
		ImportObjectFact:  act.ObjectFact,
		ExportObjectFact:  act.exportObjectFact,
		ImportPackageFact: act.PackageFact,
		ExportPackageFact: act.exportPackageFact,
		// cohere: a listing of every fact inherited is a read of the
		// whole import closure (see markFactListing).
		AllObjectFacts: func() []analysis.ObjectFact {
			act.markFactListing()
			return act.AllObjectFacts()
		},
		AllPackageFacts: func() []analysis.PackageFact {
			act.markFactListing()
			return act.AllPackageFacts()
		},
	}
	// cohere: Options.Reported, counting what the pass is given.
	if act.opts.Reported != nil {
		act.countReports(pass)
	}
	readFile := os.ReadFile
	// cohere: Options.ReadFile, the field upstream's TODO asks to expose.
	if act.opts.ReadFile != nil {
		readFile = act.opts.ReadFile
	}
	pass.ReadFile = driverutil.CheckedReadFile(pass, readFile)
	act.pass = pass

	act.Result, act.Err = func() (any, error) {
		if act.Package.IllTyped && !pass.Analyzer.RunDespiteErrors {
			return nil, fmt.Errorf("analysis skipped due to errors in package")
		}

		// cohere: under Options.Timing, this call alone is measured, so
		// neither the checks around it nor the prerequisites execOnce ran
		// inline are billed to the analyzer. Unset, it is upstream's call.
		var result any
		var err error
		if act.opts.Timing != nil {
			cpu := act.opts.Timing.Measure(func() { result, err = pass.Analyzer.Run(pass) })
			act.opts.Timing.Analyzer(act.Analyzer.Name, cpu)
		} else {
			result, err = pass.Analyzer.Run(pass)
		}
		if err != nil {
			return nil, err
		}

		// correct result type?
		if got, want := reflect.TypeOf(result), pass.Analyzer.ResultType; got != want {
			return nil, fmt.Errorf(
				"internal error: on package %s, analyzer %s returned a result of type %v, but declared ResultType %v",
				pass.Pkg.Path(), pass.Analyzer, got, want)
		}

		// resolve diagnostic URLs
		for i := range act.Diagnostics {
			url, err := driverutil.ResolveURL(act.Analyzer, act.Diagnostics[i])
			if err != nil {
				return nil, err
			}
			act.Diagnostics[i].URL = url
		}
		return result, nil
	}()

	// cohere: the fact reads the run gathered, published to the package's
	// reads under one lock (see Options.Reads).
	act.publishFactReads()

	// Help detect (disallowed) calls after Run.
	pass.ExportObjectFact = nil
	pass.ExportPackageFact = nil

	// cohere: Options.Resolver, told while the deferred releases have yet
	// to let go of the Result and the package's syntax.
	if act.Err == nil && act.opts.Resolver != nil {
		act.opts.Resolver.Finished(act)
	}
}

// cohere: countReports has every finding pass is given counted as made by
// its analyzer before anything else is done with it, and hands pass the
// tallies, with the Report that counts nothing for a finding counted
// already, under Options.Reported.
//
// Mutates: pass counts what it is given, and its ResultOf gains the tallies
func (act *Action) countReports(pass *analysis.Pass) {
	report := pass.Report
	tallies := act.syntax.tallies
	pass.ResultOf[act.opts.Reported] = rule.Reporting{Tallies: tallies, Replay: report}
	pass.Report = func(d analysis.Diagnostic) {
		tallies.Made(act.Analyzer, rule.FileOf(act.Package.Fset, d.Pos))
		report(d)
	}
}

// cohere: Tally is what act's analyzer reported on its package in this
// graph under Options.Reported, a dispatched rule's counted in its
// dispatcher's walk, and empty while that is unset. It is read once
// Analyze has returned.
func (act *Action) Tally() findings_account.Tally {
	return act.syntax.tallies.Of(act.Analyzer)
}

// cohere: releaseInputs lets go of what act read from its prerequisites
// once it has finished, so that a large intermediate Result, such as
// the intermediate representation of a package, is collected as soon as
// nothing will read it again, rather than when the whole graph finishes.
//
// The pass's ResultOf map is cleared rather than the pass dropped, so
// the guards against fact exports after Run keep working; the map is
// the pass's only reference to its inputs. A root's own Result is kept,
// as upstream keeps it. Facts are untouched: they travel along vertical
// edges, which are not counted as readers.
func (act *Action) releaseInputs() {
	if act.pass != nil {
		act.pass.ResultOf = nil
	}
	for _, dep := range act.Deps {
		if dep.Package == act.Package && dep.resultReaders.Add(-1) == 0 && !dep.IsRoot {
			dep.Result = nil
		}
	}
}

// cohere: releaseSyntax lets go of a package's syntax trees and type
// information once the last action on it has finished, unless Analyze was
// given the package and Options.Finished is unset. A dependency is analyzed
// only by the analyzers that learn facts and what they require, and once
// those have finished its facts are all that is read of it again: an
// importer reads its types, which stay. A given package is the same to its
// importers, whose actions read their own syntax and its facts and types,
// never its syntax, so once Finished has taken what the caller reads of it
// it goes too. Every finding is the same, since every action ran as it
// would have.
//
// The actions' passes are cleared with the package, since each holds its
// files and type information. A Result that holds syntax, such as
// ctrlflow's or build_intermediate_representation's, is released by
// releaseInputs when its last reader, an action on the same package, has
// finished, so by now.
func (act *Action) releaseSyntax() {
	if act.syntax.unfinished.Add(-1) != 0 {
		return
	}
	keeps := act.syntax.given && act.syntax.finished == nil
	// Only a given package's bodies are read: a dependency is analyzed for its facts alone, and no build is handed its
	// side.
	if act.opts.BodiesRead != nil && act.syntax.given && act.Package.TypesInfo != nil {
		act.opts.BodiesRead(act.Package)
	}
	if act.syntax.given && !keeps {
		act.syntax.finished(act.Package)
	}
	// cohere: under Options.Reads, the package's type reads, walked once,
	// while its type information and syntax are whole, a given package's
	// too, and only then let go of (see Options.Walks): the walk reads
	// each use's kind from where it sits in the syntax.
	letGo := func() {
		if !keeps {
			act.letGoOfSyntax()
		}
	}
	reads := act.opts.Reads[act.Package]
	if act.opts.Declarations != nil && act.Package.TypesInfo != nil {
		act.declareThenWalk(reads, letGo)
		return
	}
	if reads == nil || act.Package.TypesInfo == nil || !reads.Claim() {
		letGo()
		return
	}
	if act.opts.Walks == nil {
		reads.Record(act.Package.Types, act.Package.TypesInfo, act.Package.Syntax)
		letGo()
		return
	}
	act.opts.Walks.Go(act.Package, nil, func() {
		reads.Record(act.Package.Types, act.Package.TypesInfo, act.Package.Syntax)
		letGo()
	})
}

// cohere: declareThenWalk is releaseSyntax under Options.Declarations,
// for a package with type information: in one walk on Walks, or inline
// without them, the package is handed to Declarations, then its type
// reads are walked when reads, nil for a package whose reads are not
// recorded, can claim them, then letGo lets its syntax go. A package
// whose reads are marked never fails the claim, and is walked for its
// declarations alone.
func (act *Action) declareThenWalk(reads *build_reads.Reads, letGo func()) {
	walksReads := reads != nil && reads.Claim()
	walk := func() {
		act.opts.Declarations(act.Package)
		if walksReads {
			reads.Record(act.Package.Types, act.Package.TypesInfo, act.Package.Syntax)
		}
		letGo()
	}
	if act.opts.Walks == nil {
		walk()
		return
	}
	act.opts.Walks.Go(act.Package, nil, walk)
}

// cohere: letGoOfSyntax clears act's package's syntax and type
// information, and every action's pass on it, which holds them too.
func (act *Action) letGoOfSyntax() {
	for _, finished := range act.syntax.actions {
		if finished.pass != nil {
			finished.pass.Files = nil
			finished.pass.TypesInfo = nil
		}
	}
	act.Package.Syntax = nil
	act.Package.TypesInfo = nil
}

// cohere: keepForDependents drops, from each of all that holds one, every
// edge forDependents names whose prerequisite no action requiring it on
// its package requires as well. Every decision reads the edges as Analyze
// made them, before any is dropped, so it is the same in any order.
func keepForDependents(all []*Action, forDependents func(analyzer, required *analysis.Analyzer) bool) {
	requirers := make(map[*Action][]*Action)
	for _, act := range all {
		for _, dep := range act.Deps {
			if dep.Package == act.Package {
				requirers[dep] = append(requirers[dep], act)
			}
		}
	}
	kept := make(map[*Action][]*Action)
	for _, act := range all {
		deps := make([]*Action, 0, len(act.Deps))
		for _, dep := range act.Deps {
			if dep.Package != act.Package || !forDependents(act.Analyzer, dep.Analyzer) ||
				requiredByAny(requirers[act], dep) {
				deps = append(deps, dep)
			}
		}
		if len(deps) < len(act.Deps) {
			kept[act] = deps
		}
	}
	for act, deps := range kept {
		act.Deps = deps
	}
}

// cohere: requiredByAny reports whether any of acts requires dep.
func requiredByAny(acts []*Action, dep *Action) bool {
	for _, act := range acts {
		for _, required := range act.Deps {
			if required == dep {
				return true
			}
		}
	}
	return false
}

// cohere: requiredFollower is the first analyzer follows names that after
// is or requires, depth first through what each requires, and nil when
// there is none.
func requiredFollower(after *analysis.Analyzer, follows func(*analysis.Analyzer) bool) *analysis.Analyzer {
	seen := map[*analysis.Analyzer]bool{}
	var find func(current *analysis.Analyzer) *analysis.Analyzer
	find = func(current *analysis.Analyzer) *analysis.Analyzer {
		if seen[current] {
			return nil
		}
		seen[current] = true
		if follows(current) {
			return current
		}
		for _, required := range current.Requires {
			if found := find(required); found != nil {
				return found
			}
		}
		return nil
	}
	return find(after)
}

// cohere: tolerant is whether act runs past a failed prerequisite on its
// own package, which it does only when Options.Failed and Options.Tolerant
// are both set, so it is always told what it ran past.
func (act *Action) tolerant() bool {
	return act.opts.Failed != nil && act.opts.Tolerant != nil && act.opts.Tolerant(act.Analyzer)
}

// cohere: RanPast is whether act runs past dep, a failed prerequisite on
// its own package, as a tolerant action does, and as any action does past
// the edge Options.StandingAfter added to it. dep's failure is then no part
// of act's error: act ran without dep's input, and an error it ends with is
// its own, which a caller tracing a failure to its cause stops at.
func (act *Action) RanPast(dep *Action) bool {
	return dep.Err != nil && (dep == act.standingEdge || act.tolerant() && dep.Package == act.Package)
}

// cohere: standing is what act's pass holds under Options.Standing, nil for
// nothing: the answer of Options.StandingBodies for act's package, asked
// once for the package by the first action here, and the same for every
// action after. Without Options.StandingAfter that is every action on a
// package that runs. With it, it is each action that follows that
// analyzer's action on the package, which is asked with its Result, or
// leaves nothing standing where it failed, and each action that follows
// such an action, a rule's own after its dispatcher, which reads what
// was answered. Any other action may run before the answer, so it holds
// none, whenever it runs.
func (act *Action) standing() rule.StandingBodies {
	opts := act.opts
	if opts.Standing == nil || opts.StandingBodies == nil || (opts.Restored != nil && opts.Restored(act.Package)) {
		return nil
	}
	after := act.standingAfter()
	if opts.StandingAfter != nil && after == nil && !act.followsStanding() {
		return nil
	}
	shared := act.syntax
	// An action that only follows one that follows finds the answer made,
	// since that one finished first. Were it ever here first it would
	// leave nothing standing, for every action on the package alike.
	shared.standingAsked.Do(func() {
		switch {
		case opts.StandingAfter == nil:
			shared.standing = opts.StandingBodies(act.Package.ID, nil)
		case after != nil && after.Err == nil:
			shared.standing = opts.StandingBodies(act.Package.ID, after.Result)
		}
	})
	return shared.standing
}

// cohere: standingAfter is the action of Options.StandingAfter on act's
// package that act follows, by its analyzer's own requirement or by the
// edge Analyze added, and nil when it follows none.
func (act *Action) standingAfter() *Action {
	for _, dep := range act.Deps {
		if dep.Analyzer == act.opts.StandingAfter && dep.Package == act.Package {
			return dep
		}
	}
	return nil
}

// cohere: followsStanding is whether act follows, on its own package, an
// action that follows Options.StandingAfter's there (standingAfter).
func (act *Action) followsStanding() bool {
	for _, dep := range act.Deps {
		if dep.Package == act.Package && dep.standingAfter() != nil {
			return true
		}
	}
	return false
}

// cohere: PackageActions is every action of act's graph on act's package,
// act among them, in the order the scheduler starts them. A Resolver told of
// one action reads it to learn what else runs on the package: the fact
// resolver, whether a root's representation is built for the readers, which
// it then shares rather than build its own (#wt5vaft). Analyze sets it before
// any action runs, and nothing changes it after.
func (act *Action) PackageActions() []*Action {
	return act.syntax.actions
}

// cohere: Dependents is the set act's pass holds under Options.Dependents,
// the analyzers of the actions on its package that read its Result, and
// whether Options.Dependents is set, without which no pass holds one. Like
// PackageActions it is set before any action runs.
func (act *Action) Dependents() (map[*analysis.Analyzer]bool, bool) {
	return act.dependents, act.opts.Dependents != nil
}

// inheritFacts populates act.facts with
// those it obtains from its dependency, dep.
func inheritFacts(act, dep *Action) {
	// cohere: a fact exportedFrom passes along every edge is read where it
	// was exported (factHolders) rather than copied, except under
	// SanityCheck, whose copy is what exercises each fact's encoding.
	if !act.opts.SanityCheck {
		act.inheritHolders(dep)
	}
	for key, fact := range dep.objectFacts {
		// cohere: left uncopied, its holder's (see inheritHolders above).
		if !act.opts.SanityCheck && inheritedEverywhere(key.obj) {
			continue
		}
		// Filter out facts related to objects
		// that are irrelevant downstream
		// (equivalently: not in the compiler export data).
		if !exportedFrom(key.obj, dep.Package.Types) {
			if false {
				log.Printf("%v: discarding %T fact from %s for %s: %s", act, fact, dep, key.obj, fact)
			}
			continue
		}

		// Optionally serialize/deserialize fact
		// to verify that it works across address spaces.
		if act.opts.SanityCheck {
			encodedFact, err := codeFact(fact)
			if err != nil {
				log.Panicf("internal error: encoding of %T fact failed in %v: %v", fact, act, err)
			}
			fact = encodedFact
		}

		if false {
			log.Printf("%v: inherited %T fact for %s: %s", act, fact, key.obj, fact)
		}
		act.objectFacts[key] = fact
	}

	for key, fact := range dep.packageFacts {
		// TODO: filter out facts that belong to
		// packages not mentioned in the export data
		// to prevent side channels.
		//
		// The Pass.All{Object,Package}Facts accessors expose too much:
		// all facts, of all types, for all dependencies in the action
		// graph. Not only does the representation grow quadratically,
		// but it violates the separate compilation paradigm, allowing
		// analysis implementations to communicate with indirect
		// dependencies that are not mentioned in the export data.
		//
		// It's not clear how to fix this short of a rather expensive
		// filtering step after each action that enumerates all the
		// objects that would appear in export data, and deletes
		// facts associated with objects not in this set.

		// Optionally serialize/deserialize fact
		// to verify that it works across address spaces
		// and is deterministic.
		if act.opts.SanityCheck {
			encodedFact, err := codeFact(fact)
			if err != nil {
				log.Panicf("internal error: encoding of %T fact failed in %v: %v", fact, act, err)
			}
			fact = encodedFact
		}

		if false {
			log.Printf("%v: inherited %T fact for %s: %s", act, fact, key.pkg.Path(), fact)
		}
		act.packageFacts[key] = fact
	}
}

// codeFact encodes then decodes a fact,
// just to exercise that logic.
func codeFact(fact analysis.Fact) (analysis.Fact, error) {
	// We encode facts one at a time.
	// A real modular driver would emit all facts
	// into one encoder to improve gob efficiency.
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(fact); err != nil {
		return nil, err
	}

	// Encode it twice and assert that we get the same bits.
	// This helps detect nondeterministic Gob encoding (e.g. of maps).
	var buf2 bytes.Buffer
	if err := gob.NewEncoder(&buf2).Encode(fact); err != nil {
		return nil, err
	}
	if !bytes.Equal(buf.Bytes(), buf2.Bytes()) {
		return nil, fmt.Errorf("encoding of %T fact is nondeterministic", fact)
	}

	// cohere: the comma-ok form, as we assert. A new value of a
	// fact's type is always a fact, so the miss is never taken.
	new, isFact := reflect.New(reflect.TypeOf(fact).Elem()).Interface().(analysis.Fact)
	if !isFact {
		return nil, fmt.Errorf("decoding a %T fact: a new value of its type is not a fact", fact)
	}
	if err := gob.NewDecoder(&buf).Decode(new); err != nil {
		return nil, err
	}
	return new, nil
}

// exportedFrom reports whether obj may be visible to a package that imports pkg.
// This includes not just the exported members of pkg, but also unexported
// constants, types, fields, and methods, perhaps belonging to other packages,
// that find there way into the API.
// This is an overapproximation of the more accurate approach used by
// gc export data, which walks the type graph, but it's much simpler.
//
// TODO(adonovan): do more accurate filtering by walking the type graph.
func exportedFrom(obj types.Object, pkg *types.Package) bool {
	switch obj := obj.(type) {
	case *types.Func:
		return obj.Exported() && obj.Pkg() == pkg ||
			obj.Signature().Recv() != nil
	case *types.Var:
		if obj.IsField() {
			return true
		}
		// we can't filter more aggressively than this because we need
		// to consider function parameters exported, but have no way
		// of telling apart function parameters from local variables.
		return obj.Pkg() == pkg
	case *types.TypeName, *types.Const:
		return true
	}
	return false // Nil, Builtin, Label, or PkgName
}

// cohere: inheritedEverywhere is whether exportedFrom passes a fact on obj
// along every vertical edge, whichever package the edge leads to: a
// method's, a field's, a type's and a constant's, which inheritFacts leaves
// uncopied to be read from their holders (see Action.factHolders).
func inheritedEverywhere(obj types.Object) bool {
	switch obj := obj.(type) {
	case *types.Func:
		return obj.Signature().Recv() != nil
	case *types.Var:
		return obj.IsField()
	case *types.TypeName, *types.Const:
		return true
	}
	return false
}

// cohere: inheritHolders gives act every holder dep has, of every package,
// ahead of those the dependencies inherited before it gave: inheritFacts
// takes the dependencies in order, and the copy let the later one's fact win.
func (act *Action) inheritHolders(dep *Action) {
	for owner, holders := range dep.factHolders {
		if act.factHolders == nil {
			act.factHolders = make(map[*types.Package][]*Action, len(dep.factHolders))
		}
		act.factHolders[owner] = precedeHolders(holders, act.factHolders[owner])
	}
}

// cohere: precedeHolders is first followed by every holder of then that first
// does not hold. Neither is changed, and first itself is the answer when then
// adds nothing to it, so an action shares the slices of those it inherits from.
func precedeHolders(first, then []*Action) []*Action {
	added := 0
	for _, holder := range then {
		if !slices.Contains(first, holder) {
			added++
		}
	}
	if added == 0 {
		return first
	}
	preceded := make([]*Action, 0, len(first)+added)
	preceded = append(preceded, first...)
	for _, holder := range then {
		if !slices.Contains(first, holder) {
			preceded = append(preceded, holder)
		}
	}
	return preceded
}

// cohere: storeObjectFact keeps a fact act exported or restored, and, when it
// is one inheritFacts leaves uncopied, makes act the first holder of its
// object's package, since its own fact wins over every inherited one.
func (act *Action) storeObjectFact(key objectFactKey, fact analysis.Fact) {
	act.objectFacts[key] = fact
	if act.opts.SanityCheck || !inheritedEverywhere(key.obj) {
		return
	}
	owner := key.obj.Pkg()
	holders := act.factHolders[owner]
	if len(holders) > 0 && holders[0] == act {
		return
	}
	if act.factHolders == nil {
		act.factHolders = make(map[*types.Package][]*Action)
	}
	act.factHolders[owner] = precedeHolders([]*Action{act}, holders)
}

// cohere: objectFact is the fact act holds under key, its own or one it
// inherited, the copy's or, for one left uncopied, the first holder's of its
// object's package that holds it, which is the one the copy would have kept.
func (act *Action) objectFact(key objectFactKey) (analysis.Fact, bool) {
	if fact, found := act.objectFacts[key]; found {
		return fact, true
	}
	if !inheritedEverywhere(key.obj) {
		return nil, false
	}
	for _, holder := range act.factHolders[key.obj.Pkg()] {
		if fact, found := holder.objectFacts[key]; found {
			return fact, true
		}
	}
	return nil, false
}

// cohere: appendHeldFacts appends to facts each fact on an object of owner
// that act inherited from holders, owner's holders, without a copy, every key
// once and from the first holder that holds it, and none act holds itself,
// as the copy would have held them.
func (act *Action) appendHeldFacts(facts []analysis.ObjectFact, owner *types.Package,
	holders []*Action) []analysis.ObjectFact {
	// Two holders of one package hold the same keys only where two actions
	// share a types.Package, so only then is a key's first holder looked for.
	// No run has two: a load gives each of its packages, test variants too,
	// its own types.Package (load's check and export_data.Read; unsafe's is
	// types.Unsafe, but a load has one unsafe), holders pass only along one
	// graph's edges, and a graph has one action of an analyzer on each
	// package, so only tests reach this path.
	var listed map[objectFactKey]bool
	if len(holders) > 1 {
		listed = make(map[objectFactKey]bool)
	}
	for _, holder := range holders {
		if holder == act {
			continue
		}
		for key, fact := range holder.objectFacts {
			if key.obj.Pkg() != owner || !inheritedEverywhere(key.obj) {
				continue
			}
			if _, own := act.objectFacts[key]; own || listed[key] {
				continue
			}
			if listed != nil {
				listed[key] = true
			}
			facts = append(facts, analysis.ObjectFact{Object: key.obj, Fact: fact})
		}
	}
	return facts
}

// ObjectFact retrieves a fact associated with obj,
// and returns true if one was found.
// Given a value ptr of type *T, where *T satisfies Fact,
// ObjectFact copies the value to *ptr.
//
// See documentation at ImportObjectFact field of [analysis.Pass].
func (act *Action) ObjectFact(obj types.Object, ptr analysis.Fact) bool {
	if obj == nil {
		panic("nil object")
	}
	key := objectFactKey{obj, factType(ptr)}
	// cohere: copied or not, as the copy would have held it (objectFact).
	if v, ok := act.objectFact(key); ok {
		reflect.ValueOf(ptr).Elem().Set(reflect.ValueOf(v).Elem())
		// cohere: a read of another package's fact (see Options.Reads).
		act.readFact(obj, obj.Pkg(), key.typ, v)
		return true
	}
	// cohere: a miss is a read too (see Options.Reads).
	act.readFact(obj, obj.Pkg(), key.typ, nil)
	return false
}

// exportObjectFact implements Pass.ExportObjectFact.
func (act *Action) exportObjectFact(obj types.Object, fact analysis.Fact) {
	if act.pass.ExportObjectFact == nil {
		log.Panicf("%s: Pass.ExportObjectFact(%s, %T) called after Run", act, obj, fact)
	}

	if obj.Pkg() != act.Package.Types {
		log.Panicf("internal error: in analysis %s of package %s: Fact.Set(%s, %T): can't set facts on objects belonging another package",
			act.Analyzer, act.Package, obj, fact)
	}

	key := objectFactKey{obj, factType(fact)}
	// cohere: clobber any existing entry, and hold it for importers that
	// read it without a copy (storeObjectFact).
	act.storeObjectFact(key, fact)
	if log := act.opts.FactLog; log != nil {
		objstr := types.ObjectString(obj, (*types.Package).Name)
		fmt.Fprintf(log, "%s: object %s has fact %s\n",
			act.Package.Fset.Position(obj.Pos()), objstr, fact)
	}
}

// cohere: ExportedFacts returns the facts act exported itself that an
// importer inherits from it, the object facts filtered as inheritFacts
// filters them, so a restore that adds them back gives every importer
// what a run would have.
func (act *Action) ExportedFacts() ([]analysis.ObjectFact, []analysis.PackageFact) {
	var objectFacts []analysis.ObjectFact
	for key, fact := range act.objectFacts {
		if key.obj.Pkg() == act.Package.Types && exportedFrom(key.obj, act.Package.Types) {
			objectFacts = append(objectFacts, analysis.ObjectFact{Object: key.obj, Fact: fact})
		}
	}
	// Facts on act's own package's objects that it inherited uncopied, which
	// only another action on the same types.Package can have exported.
	objectFacts = act.appendHeldFacts(objectFacts, act.Package.Types, act.factHolders[act.Package.Types])
	var packageFacts []analysis.PackageFact
	for key, fact := range act.packageFacts {
		if key.pkg == act.Package.Types {
			packageFacts = append(packageFacts, analysis.PackageFact{Package: key.pkg, Fact: fact})
		}
	}
	return objectFacts, packageFacts
}

// cohere: RestoreObjectFact gives a restored action a fact its package
// exported in the run the cache holds, obj being of act's own package.
func (act *Action) RestoreObjectFact(obj types.Object, fact analysis.Fact) {
	act.storeObjectFact(objectFactKey{obj, factType(fact)}, fact)
}

// cohere: RestorePackageFact gives a restored action a fact its package
// exported about itself in the run the cache holds.
func (act *Action) RestorePackageFact(fact analysis.Fact) {
	act.packageFacts[packageFactKey{act.Package.Types, factType(fact)}] = fact
}

// AllObjectFacts returns a new slice containing all object facts of
// the analysis's FactTypes in unspecified order.
//
// See documentation at AllObjectFacts field of [analysis.Pass].
func (act *Action) AllObjectFacts() []analysis.ObjectFact {
	facts := make([]analysis.ObjectFact, 0, len(act.objectFacts))
	for k, fact := range act.objectFacts {
		facts = append(facts, analysis.ObjectFact{Object: k.obj, Fact: fact})
	}
	// cohere: and every fact act inherited uncopied, from its holders.
	for owner, holders := range act.factHolders {
		facts = act.appendHeldFacts(facts, owner, holders)
	}
	return facts
}

// PackageFact retrieves a fact associated with package pkg,
// which must be this package or one of its dependencies.
//
// See documentation at ImportObjectFact field of [analysis.Pass].
func (act *Action) PackageFact(pkg *types.Package, ptr analysis.Fact) bool {
	if pkg == nil {
		panic("nil package")
	}
	key := packageFactKey{pkg, factType(ptr)}
	if v, ok := act.packageFacts[key]; ok {
		reflect.ValueOf(ptr).Elem().Set(reflect.ValueOf(v).Elem())
		// cohere: a read of another package's fact (see Options.Reads).
		act.readFact(nil, pkg, key.typ, v)
		return true
	}
	// cohere: a miss is a read too (see Options.Reads).
	act.readFact(nil, pkg, key.typ, nil)
	return false
}

// cohere: readFact adds a fact act asked of obj, or of pkg itself when obj
// is nil, to the reads of act's package under Options.Reads, when pkg is
// another package: found is the fact, nil on a miss. A fact of act's own
// package is no read of another, and an object of no package, the
// universe's, holds no fact in any build.
//
// A read is gathered on the action, the first of reads alike kept, as
// reads.AddFact keeps it: a fact of another package is inherited before
// the run, so a second read of it reads the same. ctrlflow alone asks
// whether every callee returns, the same callee many times over, so the
// action takes no lock per read, only one as its run ends.
func (act *Action) readFact(obj types.Object, pkg *types.Package, typ reflect.Type, found analysis.Fact) {
	reads := act.opts.Reads[act.Package]
	if reads == nil || pkg == nil || pkg == act.Package.Types {
		return
	}
	read := build_reads.Fact{Object: obj, Package: pkg, FactType: typ, Found: found != nil, Value: found}
	if act.factReadsPublished {
		reads.AddFact(read)
		return
	}
	key := factReadKey{obj, pkg, typ}
	if _, gathered := act.factReads[key]; gathered {
		return
	}
	if act.factReads == nil {
		act.factReads = make(map[factReadKey]build_reads.Fact)
	}
	act.factReads[key] = read
}

// cohere: markFactListing marks act's package's reads under Options.Reads
// never, when act's analyzer lists every fact the action inherited and is
// not among Options.ListingsRead: the listing holds the facts of every
// package of the import closure, and what the analyzer makes of them is
// no read the run can name, so neither a verdict nor a dependence set
// could judge it. A read never recorded would let another build restore
// the package, or the walk leave it untouched, over facts that changed.
func (act *Action) markFactListing() {
	reads := act.opts.Reads[act.Package]
	if reads == nil || act.opts.ListingsRead[act.Analyzer] {
		return
	}
	reads.MarkNever("its analyzer " + act.Analyzer.Name + " lists every fact of its import closure, which no read " +
		"names")
}

// cohere: publishFactReads publishes the fact reads act gathered to its
// package's reads under one hold of their lock, once its run has ended,
// before anything reads them: a reader waits for the run.
func (act *Action) publishFactReads() {
	act.factReadsPublished = true
	if len(act.factReads) == 0 {
		return
	}
	gathered := make([]build_reads.Fact, 0, len(act.factReads))
	for _, read := range act.factReads {
		gathered = append(gathered, read)
	}
	act.opts.Reads[act.Package].AddFacts(gathered)
	if act.opts.publishedFacts != nil {
		act.opts.publishedFacts(act.Package, len(gathered))
	}
	act.factReads = nil
}

// exportPackageFact implements Pass.ExportPackageFact.
func (act *Action) exportPackageFact(fact analysis.Fact) {
	if act.pass.ExportPackageFact == nil {
		log.Panicf("%s: Pass.ExportPackageFact(%T) called after Run", act, fact)
	}

	key := packageFactKey{act.pass.Pkg, factType(fact)}
	act.packageFacts[key] = fact // clobber any existing entry
	if log := act.opts.FactLog; log != nil {
		fmt.Fprintf(log, "%s: package %s has fact %s\n",
			act.Package.Fset.Position(act.pass.Files[0].Pos()), act.pass.Pkg.Path(), fact)
	}
}

func factType(fact analysis.Fact) reflect.Type {
	t := reflect.TypeOf(fact)
	if t.Kind() != reflect.Pointer {
		log.Fatalf("invalid Fact type: got %T, want pointer", fact)
	}
	return t
}

// AllPackageFacts returns a new slice containing all package
// facts of the analysis's FactTypes in unspecified order.
//
// See documentation at AllPackageFacts field of [analysis.Pass].
func (act *Action) AllPackageFacts() []analysis.PackageFact {
	facts := make([]analysis.PackageFact, 0, len(act.packageFacts))
	for k, fact := range act.packageFacts {
		facts = append(facts, analysis.PackageFact{Package: k.pkg, Fact: fact})
	}
	return facts
}

// forEach is a utility function for traversing the action graph. It
// applies function f to each action in the graph reachable from
// roots, in depth-first postorder. If any call to f returns an error,
// the traversal is aborted and ForEach returns the error.
//
// cohere: actions is how many actions the walk can reach at most, which
// sizes seen once, where a set grown from empty allocates its table again
// at each doubling; 0 grows it as upstream's does.
func forEach(roots []*Action, actions int, f func(*Action) error) error {
	seen := make(map[*Action]bool, actions)
	var visitAll func(actions []*Action) error
	visitAll = func(actions []*Action) error {
		for _, act := range actions {
			if !seen[act] {
				seen[act] = true
				if err := visitAll(act.Deps); err != nil {
					return err
				}
				if err := f(act); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visitAll(roots)
}

func analysisModuleFromPackagesModule(mod *packages.Module) *analysis.Module {
	if mod == nil {
		return nil
	}

	var modErr *analysis.ModuleError
	if mod.Error != nil {
		modErr = &analysis.ModuleError{
			Err: mod.Error.Err,
		}
	}

	return &analysis.Module{
		Path:      mod.Path,
		Version:   mod.Version,
		Replace:   analysisModuleFromPackagesModule(mod.Replace),
		Time:      mod.Time,
		Main:      mod.Main,
		Indirect:  mod.Indirect,
		Dir:       mod.Dir,
		GoMod:     mod.GoMod,
		GoVersion: mod.GoVersion,
		Error:     modErr,
	}
}

// cohere: moduleLookup is Options.Modules' answer for a pass on root: the
// path of the module a package of root's import closure belongs to, root
// included, empty for one in no module, found by its types, which a pass's
// types name it by and which the run never lets go of. Each ask searches the
// closure breadth first from root and stops at the package asked, almost
// always root or a direct import, and keeps the answer for the pass, since a
// walk of the whole closure on every pass that asks cost the run more than
// the rule's own judging. A package's module is the one go list placed it in,
// which every build of a load reads alike: they list against one go.mod and
// go.work.
func moduleLookup(root *packages.Package) rule.ModuleLookup {
	var mutex sync.Mutex
	found := map[*types.Package]string{}
	return func(declaring *types.Package) (string, bool) {
		mutex.Lock()
		defer mutex.Unlock()
		if modulePath, known := found[declaring]; known {
			return modulePath, true
		}
		visited := map[*packages.Package]bool{root: true}
		queue := []*packages.Package{root}
		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]
			if current.Types == declaring {
				modulePath := ""
				if current.Module != nil {
					modulePath = current.Module.Path
				}
				found[declaring] = modulePath
				return modulePath, true
			}
			for _, imported := range current.Imports {
				if !visited[imported] {
					visited[imported] = true
					queue = append(queue, imported)
				}
			}
		}
		return "", false
	}
}
