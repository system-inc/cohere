package driver

import (
	"encoding/json"
	"fmt"
)

// checkedBuild is one build a Go run checked when it checked more than one, as the lint record's `builds` says it
// (documentation/contract/Contract.md, internal/go_language/contract.BuildRecord), the host's first: its target as go
// env would make it, with ` cgo` when cgo is on and its tags after ` tags `; the files of ours it compiles and the
// packages it analyzed, every package of the workspace in each; and the findings that stand which it kept and the
// host's did not, and those it kept that the merge left out. Then what the build restored from the host's run rather
// than checked, each count written only when not 0: the host's entries kept for the others, and another's packages
// restored, declined by its load and by its check, every decline by why, the loads again it took, by why, the packages
// it wrote through to its own findings cache, the hits whose body it took from the run's decodes, and the files and
// findings it inherited from the host's run. A run of one build writes none, and neither does a Swift run, so their
// output is as it was.
type checkedBuild struct {
	Target           string `json:"target"`
	Host             bool   `json:"host"`
	CompiledFiles    int    `json:"compiledFiles"`
	AnalyzedPackages int    `json:"analyzedPackages"`
	FindingsAdded    int    `json:"findingsAdded"`
	FindingsDropped  int    `json:"findingsDropped"`
	EntriesKept      int    `json:"entriesKept,omitempty"`
	RestoredFromHost int    `json:"restoredFromHost,omitempty"`
	// Untouched and Visited are the packages the host kept that its walk left untouched, handed the host's findings,
	// and those it visited and judged, and TakenFromHost the packages of ours among the untouched, which
	// AnalyzedPackages counts too, each absent when 0.
	Untouched       int            `json:"untouched,omitempty"`
	TakenFromHost   int            `json:"takenFromHost,omitempty"`
	Visited         int            `json:"visited,omitempty"`
	DeclinedAtLoad  int            `json:"declinedAtLoad,omitempty"`
	DeclinedAtCheck int            `json:"declinedAtCheck,omitempty"`
	DeclinedBy      map[string]int `json:"declinedBy,omitempty"`
	ReloadRounds    int            `json:"reloadRounds,omitempty"`
	ReloadRoundsBy  map[string]int `json:"reloadRoundsBy,omitempty"`
	// WrittenThrough is the packages it restored from the host's run whose entry it wrote to its own findings cache,
	// so its next run hits them there, absent when 0.
	WrittenThrough int `json:"writtenThrough,omitempty"`
	// SystemCacheRestored and SystemCacheWritten are the standard-library packages it restored from the system cache's
	// table of its build context and the entries it added to that table (#syscache), each absent when 0.
	SystemCacheRestored int `json:"systemCacheRestored,omitempty"`
	SystemCacheWritten  int `json:"systemCacheWritten,omitempty"`
	// SharedBodyHits is the packages it hit in its own findings cache or the system cache whose body it took from the
	// run's memo of decoded bodies rather than read and decode again (#qqyq61s), under `--no-cache` too, absent when 0.
	SharedBodyHits int `json:"sharedBodyHits,omitempty"`
	// Packs is what another build did with its packs (#b2t9xmf), carried for `--json`, absent on the host's build,
	// which keeps none.
	Packs *buildPacksUse `json:"packs,omitempty"`
	// InheritedFiles and InheritedFindings are the files it took the host's findings of a syntax-only rule on rather
	// than walk again, and the findings it took, each absent when 0.
	InheritedFiles    int `json:"inheritedFiles,omitempty"`
	InheritedFindings int `json:"inheritedFindings,omitempty"`
	// StandingDeclarations and StandingFindings are the standing declarations its confined rules took the host's
	// findings in rather than hear the bodies again, and the findings they took there, each absent when 0.
	StandingDeclarations int `json:"standingDeclarations,omitempty"`
	StandingFindings     int `json:"standingFindings,omitempty"`
	// LoadMilliseconds, LintMilliseconds, DecideMilliseconds (summed across goroutines), KeepMilliseconds and
	// WaitMilliseconds (the host's) are where the build's time went, and ShareGateWaitMilliseconds another build's
	// wait at the share gate, which its load time leaves out (#ghb3rcn), each absent when 0.
	LoadMilliseconds          int `json:"loadMilliseconds,omitempty"`
	LintMilliseconds          int `json:"lintMilliseconds,omitempty"`
	DecideMilliseconds        int `json:"decideMilliseconds,omitempty"`
	KeepMilliseconds          int `json:"keepMilliseconds,omitempty"`
	WaitMilliseconds          int `json:"waitMilliseconds,omitempty"`
	ShareGateWaitMilliseconds int `json:"shareGateWaitMilliseconds,omitempty"`
	// HeldAtLoadEndBytes and HeldAtLintPeakBytes are what another build held beyond the host's live heap as its load
	// ended and at its lint's peak, written only under `--timing` (#rmzehfg), and LintPeakOverLoadEnd the second over
	// the first (#ewkp7w0), each absent when 0.
	HeldAtLoadEndBytes  uint64  `json:"heldAtLoadEndBytes,omitempty"`
	HeldAtLintPeakBytes uint64  `json:"heldAtLintPeakBytes,omitempty"`
	LintPeakOverLoadEnd float64 `json:"lintPeakOverLoadEnd,omitempty"`
	// CheckedFromSource is the packages another build checked from source over every load, a reload's included, and
	// CheckedFromSourceRounds each load's count in order, written only when it was loaded more than once (#k8gty9e).
	// PackagesLoaded is every package its first load loaded, whose share checked from source weighs its lint, and
	// LintWaitMilliseconds and LintWaited how long and whether that lint waited for its weight (#b2t9xmf), each absent
	// when 0 or false, and the host's never written. CheckedFromSourceAtGate is what its first load would check from
	// source as it reached the share gate, whose share over PackagesLoaded the width read (#ghb3rcn).
	CheckedFromSource       int   `json:"checkedFromSource,omitempty"`
	CheckedFromSourceRounds []int `json:"checkedFromSourceRounds,omitempty"`
	PackagesLoaded          int   `json:"packagesLoaded,omitempty"`
	CheckedFromSourceAtGate int   `json:"checkedFromSourceAtGate,omitempty"`
	LintWaitMilliseconds    int   `json:"lintWaitMilliseconds,omitempty"`
	LintWaited              bool  `json:"lintWaited,omitempty"`
	// FilesAlone, NotLinted and NotLintedReason are the files of ours only this build compiled and linted, and those it
	// compiled that no rule ran on, with why (#ytnvt8k), each absent when there is nothing to count.
	FilesAlone      int      `json:"filesAlone,omitempty"`
	NotLinted       []string `json:"notLinted,omitempty"`
	NotLintedReason string   `json:"notLintedReason,omitempty"`
	// Dependence is another build's dependence counts under the child's `--build-dependence` (#qkq4gx5), carried as
	// the child wrote it, since nothing here reads it, absent unless the child wrote it.
	Dependence json.RawMessage `json:"dependence,omitempty"`
}

// line is the build's clause of the --verbose account, after "lint: ". The host's says what it covered, and the
// findings the merge dropped of it only when there were any, since it adds none by definition; another's says what it
// changed of the verdict, which is the point of checking it. Each says where its standard library came from
// (systemCacheClause).
func (build checkedBuild) line() string {
	compiled := counted(build.CompiledFiles, "file compiled", "files compiled")
	if build.Host {
		line := "the host's build, " + build.Target + ": " + compiled + ", " +
			counted(build.AnalyzedPackages, "package analyzed", "packages analyzed")
		if build.FindingsDropped > 0 {
			line += ", " + counted(build.FindingsDropped, "finding", "findings") + " dropped by the merge"
		}
		return line + build.systemCacheClause()
	}
	// A package the host's run answered for is covered here and never analyzed here, so the count says covered, and how
	// many of them that is.
	covered := compiled + ", " + counted(build.AnalyzedPackages, "package covered", "packages covered")
	if build.TakenFromHost > 0 {
		covered += ", " + grouped(build.TakenFromHost) + " taken from the host's run"
	}
	line := fmt.Sprintf("build %s: %s, %s, %s dropped by the merge", build.Target, covered,
		counted(build.FindingsAdded, "finding added", "findings added"), grouped(build.FindingsDropped))
	if build.FilesAlone > 0 {
		line += ", " + counted(build.FilesAlone, "file", "files") + " no other build compiles"
	}
	if len(build.NotLinted) > 0 {
		line += ", " + counted(len(build.NotLinted), "file", "files") + " compiled and not linted"
	}
	return line + build.systemCacheClause()
}

// systemCacheClause is where the build's standard library came from and went (#syscache): the packages it restored
// from its table of the system cache, or none, which says it computed its standard library or took it from the host's
// run, and the entries it added to the table when it added any.
func (build checkedBuild) systemCacheClause() string {
	clause := ", standard library: none from the system cache"
	if build.SystemCacheRestored > 0 {
		clause = ", standard library: " + grouped(build.SystemCacheRestored) + " from the system cache"
	}
	if build.SystemCacheWritten > 0 {
		clause += ", " + counted(build.SystemCacheWritten, "entry", "entries") + " written to it"
	}
	return clause
}
